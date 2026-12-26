package cardcontroller

import (
	"context"
	"os"
	"sync"
	"time"
	"xkeen-panel/internal/landns"
)

// Bounded counters. Recent names live only in the in-memory journal
// (dns_journal.go), which never holds client addresses.
type dnsCounts struct {
	Cached    uint64 `json:"cached"`
	Busy      uint64 `json:"busy"`
	TCPFull   uint64 `json:"tcp_full"`
	Timeout   uint64 `json:"timeout"`
	Invalid   uint64 `json:"invalid"`
	ServFail  uint64 `json:"servfail"`
	OtherCode uint64 `json:"other_code"`
	NoRoute   uint64 `json:"no_route"`
	Upstream  uint64 `json:"upstream"`
	Slow      uint64 `json:"slow"`
}
type dnsStats struct {
	mu     sync.Mutex
	counts dnsCounts
	recent [4]dnsWindow
}
type dnsWindow struct {
	first, last, good time.Time
	issue             landns.Issue
	failures          uint64
}

func (d *dnsStats) snapshot() dnsCounts {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.counts
}
func (d *dnsStats) drain() (result [4]dnsWindow) {
	d.mu.Lock()
	defer d.mu.Unlock()
	result = d.recent
	d.recent = [4]dnsWindow{}
	return
}
func (r *lanDNSRuntime) observe(k landns.Kind, issue landns.Issue, elapsed time.Duration) {
	d := &r.stats
	d.mu.Lock()
	defer d.mu.Unlock()
	w := &d.recent[k]
	now := time.Now()
	if elapsed >= time.Second {
		d.counts.Slow++
	}
	if issue == landns.Cached {
		d.counts.Cached++
		w.good = now
		return
	}
	if issue == landns.Success {
		if k == landns.Local {
			r.local.Add(1)
		} else {
			r.remote.Add(1)
		}
		w.good = now
		return
	}
	r.failed.Add(1)
	if w.first.IsZero() {
		w.first = now
		w.issue = issue
	}
	w.last = now
	w.failures++
	switch issue {
	case landns.Overload:
		d.counts.Busy++
	case landns.TCPFull:
		d.counts.TCPFull++
	case landns.Timeout:
		d.counts.Timeout++
	case landns.Invalid:
		d.counts.Invalid++
	case landns.ServFail:
		d.counts.ServFail++
	case landns.OtherCode:
		d.counts.OtherCode++
	case landns.NoRoute:
		d.counts.NoRoute++
	case landns.Upstream:
		d.counts.Upstream++
	}
}

// Correlation only. A firewall reload need not be a DHCP renewal.
func (c *Controller) nearby(t time.Time) string {
	suffix := ""
	closeTo := func(when time.Time) bool { return t.Sub(when).Abs() <= 15*time.Second }
	if closeTo(time.Unix(c.poolChanged.Load(), 0)) {
		suffix += " · рядом со сменой сервера пула"
	}
	if st, err := os.Lstat("/var/run/xkp-mangle-reload"); err == nil && st.Mode().IsRegular() && closeTo(st.ModTime()) {
		suffix += " · рядом с обновлением сетевых правил"
	}
	return suffix
}

var dnsReasons = [...]string{"", "нет свободных мест", "заняты все TCP-соединения", "маршрут недоступен", "истекло время ожидания", "ошибка пересылки", "некорректный ответ", "SERVFAIL", "отказ DNS"}
var dnsLabels = [...]string{"приём запросов", "роутер", "VPN", "VPN с прокси"}

// Drain fixed-size windows outside the packet path. A failed query and a
// later success in the same window still produce a visible episode.
func (c *Controller) watchDNSOutcomes(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var ongoing [4]dnsWindow
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		c.logDNSWindow(&ongoing, c.lanDNS.stats.drain())
	}
}
func (c *Controller) logDNSWindow(ongoing *[4]dnsWindow, window [4]dnsWindow) {
	for i, w := range window {
		prior := &ongoing[i]
		if w.failures > 0 {
			if prior.first.IsZero() {
				prior.first = w.first
				c.panelLog("DNS · %s · %s. Первая ошибка в %s%s", dnsLabels[i], dnsReasons[w.issue], w.first.Format("15:04:05.000"), c.nearby(w.first))
			}
			prior.last = w.last
			prior.failures += w.failures
		}
		if prior.first.IsZero() {
			continue
		}
		good := w.good
		if i == int(landns.Unknown) {
			for _, other := range window {
				if other.good.After(good) {
					good = other.good
				}
			}
		}
		if good.After(prior.last) {
			c.panelLog("DNS · %s. Снова есть ответы в %s. Ошибок за период %d", dnsLabels[i], good.Format("15:04:05.000"), prior.failures)
			*prior = dnsWindow{}
		}
	}
}
