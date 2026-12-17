package cardcontroller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestStaleHealthProbeRetriesWithoutReportingOutage(t *testing.T) {
	key := strings.Repeat("a", 64)
	hop := nodePrefix + key
	group := cardPrefix + defaultID
	var hits, reads atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/configs":
			fmt.Fprint(w, `{"mode":"rule"}`)
		case "/proxies":
			reads.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]selector{group: {Now: hop, Type: "Selector"}, hop: {Type: "Vless"}}})
		case "/proxies/" + hop:
			detail := map[string]any{"alive": true, "history": []any{map[string]any{"time": time.Now(), "delay": 90}}}
			json.NewEncoder(w).Encode(map[string]any{"extra": map[string]any{"https://test.example": detail, secondControl("https://test.example"): detail}})
		case "/proxies/" + hop + "/delay":
			if hits.Add(1) == 1 {
				w.WriteHeader(404)
				return
			}
			fmt.Fprint(w, `{"delay":90}`)
		default:
			t.Errorf("unexpected path")
			w.WriteHeader(500)
		}
	}))
	defer api.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.yaml")
	doc := map[string]any{"external-controller": strings.TrimPrefix(api.URL, "http://"), "secret": "test-only", "mode": "rule", stateKey: map[string]string{defaultID: key}, "proxy-groups": []map[string]any{{"name": group, "type": "select", "proxies": []string{hop}}}, "rules": []string{"MATCH," + group}}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	c := New(path, dir, xkeen.Runtime{}, func() []models.Server { return nil })
	result := c.measurePaths(t.Context(), "https://test.example")
	if len(result) != 1 || result["vpn"].state != "ok" || hits.Load() != 2 || reads.Load() != 2 {
		t.Fatal(result, hits.Load(), reads.Load())
	}
}
func TestHealthEpisode(t *testing.T) {
	c := &Controller{}
	var logs []string
	c.SetPanelLogger(func(s string, v ...any) { logs = append(logs, fmt.Sprintf(s, v...)) })
	states := map[string]models.PathHealth{}
	now := time.Now()
	for i, state := range []string{"ok", "bad", "unknown", "bad", "ok", "ok"} {
		c.pathChanges(states, map[string]sample{"vpn": {state: "ok"}, "proxy": {state: state}}, now.Add(time.Duration(i)*time.Second))
	}
	if len(logs) != 2 || !strings.Contains(logs[1], "3s") || states["proxy"].Since != nil || states["proxy"].Recovered == nil {
		t.Fatal(logs)
	}
	c.lanDNS.observe(landns.Proxy, landns.ServFail, time.Millisecond)
	c.lanDNS.observe(landns.Proxy, landns.Invalid, time.Second)
	c.lanDNS.observe(landns.VPN, landns.Success, time.Millisecond)
	var ongoing [4]dnsWindow
	c.logDNSWindow(&ongoing, c.lanDNS.stats.drain())
	if len(logs) != 3 || ongoing[3].failures != 2 {
		t.Fatal(logs)
	}
	time.Sleep(time.Millisecond)
	c.lanDNS.observe(landns.Proxy, landns.Success, time.Millisecond)
	c.logDNSWindow(&ongoing, c.lanDNS.stats.drain())
	if len(logs) != 4 || c.lanDNS.failed.Load() != 2 || c.lanDNS.stats.snapshot().Slow != 1 {
		t.Fatal(logs)
	}
}
