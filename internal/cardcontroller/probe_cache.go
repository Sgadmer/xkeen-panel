package cardcontroller

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const routeTimeout = 8 * time.Second
const mainProbeInterval = 20 * time.Second
const serviceProbeInterval = 120 * time.Second

type probeKey struct{ base, tag, url string }
type probeCall struct {
	done   chan struct{}
	result sample
	start  time.Time
	file   os.FileInfo
	epoch  uint64
}
type probeCache struct {
	mu    sync.Mutex
	calls map[probeKey]*probeCall
}

func secondControl(primary string) string {
	u, _ := url.Parse(primary)
	if u != nil && strings.HasSuffix(strings.ToLower(u.Hostname()), "cloudflare.com") {
		return "https://www.gstatic.com/generate_204"
	}
	return "https://cp.cloudflare.com/generate_204"
}

// A positive /delay number measures the round trip even for an HTTP 500.
// In 1.19.34 only the per-URL extra.history observes the expected HTTP status.
func testPath(ctx context.Context, a coreAPI, tag, endpoint string) sample {
	unknown := sample{state: "unknown", reason: "Нет подтверждения от API ядра"}
	if tag == "" || endpoint == "" {
		return unknown
	}
	path := "/proxies/" + url.PathEscape(tag)
	expected := "200/204"
	if strings.HasSuffix(endpoint, "/generate_204") {
		expected = "204"
	}
	query := url.Values{"timeout": {strconv.FormatInt(routeTimeout.Milliseconds(), 10)}, "expected": {expected}, "url": {endpoint}}
	var reply struct{ Delay int }
	start := time.Now()
	err := a.request(ctx, http.MethodGet, path+"/delay?"+query.Encode(), nil, &reply)
	if err != nil {
		var status apiResponseError
		if errors.As(err, &status) {
			if status == 503 || status == 504 {
				return sample{state: "bad", reason: "Нет ответа от контрольного адреса"}
			}
			if status == 404 {
				unknown.stale = true
			}
		}
		return unknown
	}
	if reply.Delay < 1 {
		return unknown
	}
	var detail struct {
		Extra map[string]struct {
			Alive   bool
			History []struct {
				Time  time.Time
				Delay int
			}
		}
	}
	if a.request(ctx, http.MethodGet, path, nil, &detail) != nil {
		return unknown
	}
	extra := detail.Extra[endpoint]
	if len(extra.History) == 0 {
		return unknown
	}
	last := extra.History[len(extra.History)-1]
	if last.Time.Before(start.Add(-time.Second)) || last.Time.After(time.Now().Add(time.Second)) {
		return unknown
	}
	if !extra.Alive && last.Delay == 0 {
		return sample{state: "bad", reason: "Неожиданный ответ контрольного сайта"}
	}
	if !extra.Alive || last.Delay != reply.Delay {
		return unknown
	}
	return sample{state: "ok", ms: reply.Delay}
}

func (c *Controller) measured(ctx context.Context, a coreAPI, tag, endpoint string, interval time.Duration, file os.FileInfo) sample {
	unknown := sample{state: "unknown", reason: "Маршрут изменился или недоступен"}
	if tag == "" || endpoint == "" || file == nil || ctx.Err() != nil {
		return unknown
	}
	key := probeKey{a.base, tag, endpoint}
	pc := &c.probes
	pc.mu.Lock()
	if pc.calls == nil {
		pc.calls = map[probeKey]*probeCall{}
	}
	epoch := c.probeEpoch.Load()
	for k, v := range pc.calls {
		if time.Since(v.start) > 3*time.Minute {
			delete(pc.calls, k)
		}
	}
	if v := pc.calls[key]; v != nil && sameDNSFile(file, v.file) && v.epoch == epoch {
		select {
		case <-v.done:
			if time.Since(v.start) < interval-time.Second && v.result.state != "unknown" {
				pc.mu.Unlock()
				return v.result
			}
		default:
			pc.mu.Unlock()
			select {
			case <-v.done:
				return v.result
			case <-ctx.Done():
				return unknown
			}
		}
	}
	v := &probeCall{done: make(chan struct{}), start: time.Now(), file: file, epoch: epoch}
	pc.calls[key] = v
	pc.mu.Unlock()
	defer close(v.done)
	v.result = testPath(ctx, a, tag, endpoint)
	if v.result.state == "bad" {
		c.panelLog("Контрольный адрес не ответил ожидаемым образом. Повтор через тот же маршрут")
		v.result = testPath(ctx, a, tag, secondControl(endpoint))
		if v.result.state == "bad" {
			v.result.reason = "Оба контрольных адреса не дали ожидаемого ответа"
		}
		if v.result.state == "ok" {
			v.result.reason = "Подтверждено вторым адресом"
		}
	}
	after, _ := os.Lstat(c.path)
	if !sameDNSFile(file, after) || epoch != c.probeEpoch.Load() || ctx.Err() != nil {
		v.result = unknown
		v.result.stale = true
	}
	v.result.at = time.Now()
	return v.result
}

// A manual check bypasses completed cached probes, and joins an in-flight
// measurement for the same generation. Never run parallel checks on demand.
func (c *Controller) RecheckPaths() {
	pc := &c.probes
	pc.mu.Lock()
	for k, v := range pc.calls {
		select {
		case <-v.done:
			delete(pc.calls, k)
		default:
		}
	}
	pc.mu.Unlock()
	select {
	case c.recheck <- struct{}{}:
	default:
	}
}
