package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/xkeen"
)

func TestOverviewNamesBothServersAndProxy(t *testing.T) {
	proxy := func(all bool) map[string]any {
		return map[string]any{"protocol": "socks5", "host": "192.0.2.10", "port": 1080, "generation": strings.Repeat("1", 32), "all_traffic": all, "kill_switch": true,
			"default_services": all, "individual_modes": true, "services": map[string]any{"ai": true, "youtube": false}}
	}
	const site = "" // names only: no delay is measured
	for _, tc := range []struct {
		name string
		all  bool
	}{
		{"main route without the proxy", false},
		{"everything through the proxy", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeviceFixture(t, func(string) string { return allPoolID }, proxy(tc.all), "spare")
			var asked atomic.Int32
			f.c.reachDirect = func(_ context.Context, target string) bool {
				if target != "192.0.2.10:1080" {
					t.Error("a direct connection to", target)
				}
				asked.Add(1)
				return true
			}
			if _, err := f.c.apply(f.ctx, "", "", func(p *profile) error {
				p.assigned["ai"] = allPoolID
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			p, err := f.c.read()
			if err != nil {
				t.Fatal(err)
			}
			// The two pools stand on different servers.
			ids := map[string]string{}
			for _, s := range f.c.catalog() {
				ids[s.Name] = nodePrefix + xkeen.ServiceTargetID(s)
			}
			choose := func(tag, name string) {
				t.Helper()
				if err := p.api.request(f.ctx, "PUT", "/proxies/"+tag, map[string]string{"name": name}, nil); err != nil {
					t.Fatal(tag, err)
				}
			}
			twin := nodePrefix + compatPoolID(allPoolID)
			choose(twin, ids["vpnDE"])
			choose(nodePrefix+allPoolID, ids["spareDE"])
			view, err := f.c.Overview(f.ctx, site)
			if err != nil {
				t.Fatal(err)
			}
			if view.Main == nil || view.Main.Name != "spareDE" || view.Server == nil || view.Server.Name != "vpnDE" ||
				view.Server.Pool != compatPoolName || view.DefaultProxied != tc.all || view.Proxy == nil || view.Proxy.Label == nil || view.Proxy.Direct.State != "ok" || view.Proxy.Direct.MS < 1 {
				t.Fatalf("overview %+v main %+v server %+v proxy %+v", view, view.Main, view.Server, view.Proxy)
			}
			if _, err = f.c.Overview(f.ctx, site); err != nil || asked.Load() != 1 {
				t.Fatalf("the proxy was reached directly %d times within a minute: %v", asked.Load(), err)
			}
			choose(twin, compatBlock)
			view, err = f.c.Overview(f.ctx, site)
			if err != nil || view.Server == nil || view.Server.Name != "" || view.Server.Check.State != "bad" || view.Proxy.Via.State == "ok" {
				t.Fatalf("a paused pool is shown as working: %+v %+v %v", view.Server, view.Proxy, err)
			}
			for _, seen := range f.take() {
				if strings.HasPrefix(seen, "DIRECT") {
					t.Fatal("a check of the home page went directly", seen)
				}
			}
		})
	}
}

func TestOverviewWithoutProxyMakesNoDirectConnection(t *testing.T) {
	f := newDeviceFixture(t, func(key string) string { return key }, nil)
	f.c.reachDirect = func(context.Context, string) bool { t.Error("a direct connection without a proxy"); return false }
	view, err := f.c.Overview(f.ctx, "")
	if err != nil || view.Main == nil || view.Main.Name != "vpnDE" || view.Main.Pool != "" || view.Server != nil || view.Proxy != nil || view.DefaultProxied {
		t.Fatalf("overview %+v %v", view, err)
	}
}

// The themes ask for the way out on every page. Only the home page may make
// the router knock at the proxy past the core.
func TestOverviewReachesProxyDirectlyOnlyForHomePage(t *testing.T) {
	f := newDeviceFixture(t, func(string) string { return allPoolID }, map[string]any{"protocol": "socks5", "host": "192.0.2.10", "port": 1080,
		"generation": strings.Repeat("1", 32), "all_traffic": true, "kill_switch": true, "default_services": true, "individual_modes": true, "services": map[string]any{}}, "spare")
	var asked atomic.Int32
	f.c.reachDirect = func(context.Context, string) bool { asked.Add(1); return true }
	r := chi.NewRouter()
	f.c.MountOverview(r, func() string { return "" })
	ask := func(query, state string, times int32) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/overview"+query, nil))
		var view Overview
		if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || w.Code != 200 {
			t.Fatal(w.Code, w.Body.String(), err)
		}
		if view.Main == nil || view.Server == nil || view.Proxy == nil || view.Proxy.Direct.State != state || asked.Load() != times {
			t.Fatalf("%q: direct state %+v after %d direct connections", query, view.Proxy, asked.Load())
		}
	}
	for range 3 {
		ask("", "unknown", 0)
	}
	ask("?direct=1", "ok", 1)
	ask("", "unknown", 1)
	for _, seen := range f.take() {
		if strings.HasPrefix(seen, "DIRECT") {
			t.Fatal("a check of the way out went directly", seen)
		}
	}
}
