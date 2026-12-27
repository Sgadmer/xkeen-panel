package cardcontroller

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// What the home page shows about the way out: the server of the main route,
// the server the cards with the proxy use, and the proxy itself, both behind
// that server and seen from the router.
type Overview struct {
	Main   *OverviewServer `json:"main,omitempty"`
	Server *OverviewServer `json:"proxy_server,omitempty"`
	Proxy  *OverviewProxy  `json:"proxy,omitempty"`
	// Unrecognized traffic goes through the proxy; otherwise only some cards do.
	DefaultProxied bool `json:"default_proxied"`
}

type OverviewServer struct {
	Name    string        `json:"name,omitempty"`
	Country string        `json:"country,omitempty"`
	Source  string        `json:"source,omitempty"`
	Pool    string        `json:"pool,omitempty"`
	Check   OverviewCheck `json:"check"`
}

type OverviewProxy struct {
	Label *ExitProxyLabel `json:"label,omitempty"`
	// Via: a site opened through the server and the proxy. Direct: the proxy
	// accepts a connection from the router itself.
	Via    OverviewCheck `json:"via"`
	Direct OverviewCheck `json:"direct"`
}

type OverviewCheck struct {
	State  string    `json:"state"` // ok, bad, unknown
	MS     int       `json:"ms,omitempty"`
	At     time.Time `json:"checked_at"`
	Reason string    `json:"reason,omitempty"`
}

func overviewCheck(s sample) OverviewCheck {
	if s.state == "" {
		s.state = "unknown"
	}
	return OverviewCheck{State: s.state, MS: s.ms, At: s.at, Reason: s.reason}
}

// MountOverview serves the view. Only the home page asks with direct=1: the
// themes show the way out on every page, and nothing goes past the core there.
func (c *Controller) MountOverview(r chi.Router, checkURL func() string) {
	r.Get("/overview", func(w http.ResponseWriter, r *http.Request) {
		look := c.OverviewThroughCore
		if r.URL.Query().Get("direct") == "1" {
			look = c.Overview
		}
		view, err := look(r.Context(), checkURL())
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(view)
	})
}

// Overview is the view for the home page, with the direct check of the proxy.
func (c *Controller) Overview(ctx context.Context, checkURL string) (Overview, error) {
	return c.overview(ctx, checkURL, true)
}

// OverviewThroughCore opens no connection past the core: whether the proxy
// answers the router itself stays unknown.
func (c *Controller) OverviewThroughCore(ctx context.Context, checkURL string) (Overview, error) {
	return c.overview(ctx, checkURL, false)
}

// overview measures through the same cache as the regular path checks, so an
// open page adds at most one check of the main pool per interval.
func (c *Controller) overview(ctx context.Context, checkURL string, direct bool) (Overview, error) {
	var view Overview
	before, err := os.Lstat(c.path)
	if err != nil {
		return view, err
	}
	c.mu.Lock()
	p, err := c.read()
	var label *ExitProxyLabel
	if err == nil && p.isp.Configured() {
		label = c.activeExitLabel(p)
	}
	c.mu.Unlock()
	if err != nil {
		return view, err
	}
	live, err := p.api.selectors(ctx)
	if err != nil {
		return view, err
	}
	workers := newWorkerSnapshot(p, func() []models.Server {
		if c.catalog == nil {
			return nil
		}
		return c.catalog()
	})
	server := func(tag string) *OverviewServer {
		route := workers.current(tag, live, func(string) selector { return selector{} })
		out := &OverviewServer{Check: OverviewCheck{State: "unknown"}}
		if route != nil {
			out.Name, out.Country, out.Source, out.Pool = route.Name, route.Country, route.Source, route.Pool
		}
		return out
	}
	pair := p.pathTargets(live)
	exitHop := pair.exitHop
	main := ""
	if key := p.assigned[defaultID]; validHash(key) {
		main = nodePrefix + key
	}
	if exitHop == "" && p.isp.Configured() {
		// A paused twin carries nothing; it is still the one to report on.
		for base := range p.compatNeeded() {
			if tag := nodePrefix + compatPoolID(base); live[tag].Now == compatBlock && (exitHop == "" || nodePrefix+base == main) {
				exitHop = tag
			}
		}
	}
	if _, found := live[main]; !found {
		main = ""
	}
	// The page may be closed at any moment, and others wait for the same
	// measurement: it is finished whoever asked for it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*routeTimeout+3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	measure := func(tag string, into *OverviewCheck) {
		wg.Go(func() { *into = overviewCheck(c.measured(ctx, p.api, tag, checkURL, mainProbeInterval, before)) })
	}
	paused := OverviewCheck{State: "bad", At: time.Now(), Reason: "Нет серверов, совместимых с прокси"}
	fill := func(tag string) *OverviewServer {
		out := server(tag)
		if live[tag].Now == compatBlock {
			out.Check = paused
		} else {
			measure(tag, &out.Check)
		}
		return out
	}
	if main != "" {
		view.Main = fill(main)
	}
	if p.isp.Configured() {
		if exitHop != "" {
			view.Server = fill(exitHop)
		}
		view.DefaultProxied = p.ispCovers(defaultID)
		view.Proxy = &OverviewProxy{Label: label, Via: OverviewCheck{State: "unknown"}, Direct: OverviewCheck{State: "unknown"}}
		switch {
		case p.switching != nil:
			view.Proxy.Via.Reason = "Идёт замена прокси"
		case pair.exit != "":
			measure(pair.exit, &view.Proxy.Via)
		case exitHop != "":
			view.Proxy.Via = paused
		}
		if direct {
			wg.Go(func() { view.Proxy.Direct = c.directProxyCheck(ctx, exitEndpoint(p.isp)) })
		}
	}
	wg.Wait()
	if view.Proxy != nil && view.Proxy.Via.State == "bad" {
		if trouble := c.troubles.get(p.activeExitCardID()); trouble != nil {
			view.Proxy.Via.Reason = trouble.Text
		}
	}
	return view, nil
}

const directCheckEvery = time.Minute

type directCheck struct {
	mu     sync.Mutex
	target string
	result OverviewCheck
}

// directProxyCheck opens one bare TCP connection from the router to the proxy
// and closes it at once: no login and no other byte leaves the tunnel, and no
// site is reached this way. Made only while the owner looks at the home page,
// at most once a minute.
func (c *Controller) directProxyCheck(parent context.Context, exit xkeen.PoolExit) OverviewCheck {
	if addr, err := netip.ParseAddr(exit.Host); err != nil || !addr.IsValid() || c.reachDirect == nil {
		return OverviewCheck{State: "unknown"}
	}
	target := net.JoinHostPort(exit.Host, strconv.Itoa(exit.Port))
	d := &c.directProxy
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.target == target && time.Since(d.result.At) < directCheckEvery {
		return d.result
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	start := time.Now()
	result := OverviewCheck{State: "bad", Reason: "Прокси не принял подключение с роутера"}
	if c.reachDirect(ctx, target) {
		result = OverviewCheck{State: "ok", MS: max(1, int(time.Since(start).Milliseconds()))}
	}
	result.At = time.Now()
	d.target, d.result = target, result
	return result
}
