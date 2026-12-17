package cardcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/xkeen"
)

func TestResumeActivePools(t *testing.T) {
	prevID, curID := strings.Repeat("1", 64), strings.Repeat("2", 64)
	prefix := nodePrefix + allPoolID + "-"
	prev, cur := prefix+prevID, prefix+curID
	card := cardPrefix + "openai"
	p := profile{assigned: map[string]string{"openai": allPoolID}, isp: ISPSettings{Generation: "one", Host: "example.com", AllTraffic: true}}
	adapter := p.ispAdapter(cur)
	isp := str(adapter["name"])
	oldISP := ispTag(ispNodePrefix, p.isp.Generation, prev)
	old := []string{prev, oldISP, card}
	p.doc = map[string]interface{}{
		"proxies":      []interface{}{map[string]interface{}{"name": cur}, adapter},
		"proxy-groups": []interface{}{map[string]interface{}{"name": card, "type": "select", "proxies": []string{isp}}},
	}
	var fail atomic.Bool
	fail.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/connections" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"connections": []any{map[string]any{"chains": old}, map[string]any{"chains": []string{cur, isp, card}}}})
	}))
	defer srv.Close()
	p.api = coreAPI{base: srv.URL, client: srv.Client()}
	c := &Controller{retireSweep: true, poolDeps: map[string][]string{prevID: {"profile"}}}
	if c.resumeActivePools(context.Background(), p) == nil {
		t.Fatal("unavailable snapshot allowed worker cleanup")
	}
	fail.Store(false)
	if err := c.resumeActivePools(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(c.retired) != 1 || !c.resumedPoolFlow(p, "openai", isp, old) {
		t.Fatal("failed to resume old generation")
	}
	if got := c.stillUsed([][]string{old}, true, time.Now().Add(24*time.Hour)); !slices.Contains(got, "profile") || !slices.Contains(got, prevID) {
		t.Fatalf("worker or profile lost %v", got)
	}
	for _, chain := range [][]string{
		{prev, card}, {prev, oldISP, card, "DIRECT"}, {prev, oldISP, "REJECT"}, {prev, oldISP, cardPrefix + "youtube"},
		{prev, ispTag(ispNodePrefix, "changed", prev), card}, {prev, oldISP, card, cardPrefix + "youtube"},
		{cur, isp, card}, {prefix + "bad", oldISP, card},
	} {
		if c.resumedPoolFlow(p, "openai", isp, chain) {
			t.Fatal("accepted an unrelated or unprotected chain")
		}
	}
	if c.resumedPoolFlow(p, "openai", "REJECT", old) || c.resumedPoolFlow(p, "openai", cur, old) {
		t.Fatal("route change retained")
	}
	p.isp.Generation = "other"
	if c.resumedPoolFlow(p, "openai", isp, old) {
		t.Fatal("changed ISP retained")
	}
	if len(c.stillUsed(nil, true, time.Now())) != 0 {
		t.Fatal("empty generation retained")
	}
}

func TestResumePoolPrimaryOnly(t *testing.T) {
	id := strings.Repeat("a", 64)
	prefix := nodePrefix + allPoolID + "-"
	old, cur := prefix+id, prefix+strings.Repeat("b", 64)
	card := cardPrefix + defaultID
	wrapper := failoverName(defaultID, cur)
	prev := failoverName(defaultID, old)
	p := profile{assigned: map[string]string{defaultID: allPoolID}, doc: map[string]any{
		"proxies":      []any{map[string]any{"name": cur}},
		"proxy-groups": []any{map[string]any{"name": wrapper, "type": "fallback", "proxies": []string{cur, "DIRECT"}}},
	}}
	for _, test := range []struct {
		want  string
		chain []string
		ok    bool
	}{
		{cur, []string{old, card}, true},
		{cur, []string{old, prev, card}, false},
		{wrapper, []string{old, prev, card}, true},
		{wrapper, []string{"DIRECT", prev, card}, false},
		{wrapper, []string{old, wrapper, card}, false},
	} {
		worker, _, _ := p.resumablePoolHop(defaultID, test.want, test.chain)
		if (worker == id) != test.ok {
			t.Fatalf("wrong decision %q", test.chain)
		}
	}
}

func TestResumeSplitPoolTrackersSurviveFirstDrain(t *testing.T) {
	const service = "youtube"
	card := cardPrefix + service
	prefix := nodePrefix + allPoolID + "-"
	oldID := strings.Repeat("4", 64)
	prev, current := prefix+oldID, prefix+strings.Repeat("1", 64)
	p := profile{assigned: map[string]string{service: allPoolID}, isp: ISPSettings{Generation: "one", Host: "example.com", AllTraffic: true}, resumeFlows: true}
	exit := p.ispAdapter(current)
	primary := str(exit["name"])
	old := ispTag(ispNodePrefix, p.isp.Generation, prev)
	p.doc = map[string]any{
		"proxies":      []any{map[string]any{"name": current}, exit},
		"proxy-groups": []any{map[string]any{"name": card, "type": "select", "proxies": []string{primary}}},
	}
	flows := []connectionTracker{
		{ID: "tcp", Chains: []string{old, card}},
		{ID: "dialer", Chains: []string{prev}},
		{ID: "old-exit", Chains: []string{ispTag(ispNodePrefix, "changed", prev), card}},
		{ID: "unmatched", Chains: []string{ispTag(ispNodePrefix, "one", prefix+strings.Repeat("f", 64)), card}},
	}
	deleted := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/connections" {
			json.NewEncoder(w).Encode(map[string]any{"connections": flows})
		} else if r.Method == "DELETE" {
			deleted <- strings.TrimPrefix(r.URL.Path, "/connections/")
			w.WriteHeader(204)
		} else {
			t.Error("unexpected operation")
		}
	}))
	defer srv.Close()
	p.api = coreAPI{base: srv.URL, client: srv.Client()}
	c := &Controller{retireSweep: true}
	if err := c.resumeActivePools(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if len(c.retired) != 1 || !c.retired[oldID].endpoints[old] {
		t.Fatal("failed to pair ISP and dialer")
	}
	var view xkeen.ServiceRouteView
	view.ID = service
	c.drainChanged(context.Background(), p, map[string]string{service: primary}, []xkeen.ServiceRouteView{view})
	if len(deleted) != 2 || <-deleted != "old-exit" || <-deleted != "unmatched" {
		t.Fatal("first drain must keep matching dialer and ISP flow only")
	}
	if kept := c.stillUsed([][]string{flows[0].Chains, flows[1].Chains}, true, time.Now()); !slices.Equal(kept, []string{oldID}) {
		t.Fatal("old worker omitted from prune protection")
	}
}

func TestResumePoolProfileMembers(t *testing.T) {
	root := t.TempDir()
	worker, child := strings.Repeat("a", 64), strings.Repeat("b", 64)
	base := filepath.Join(root, "xkeen-panel-cards", "xkeen-panel-service-workers", worker, strings.Repeat("c", 64))
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	tag := "xkp-" + worker + "-ob-member-"
	conf := `{"outbounds":[{"protocol":"vless","tag":"` + tag + child + `","settings":{"address":"127.0.0.1"}},{"protocol":"vless","tag":"` + tag + worker + `","settings":{"address":"example.com"}}]}`
	if err := os.WriteFile(filepath.Join(base, "config.json"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Controller{rt: xkeen.Runtime{XrayConfDir: filepath.Join(root, "configs")}}
	if deps := c.resumePoolDeps(worker); !slices.Equal(deps, []string{child}) {
		t.Fatal("lost child worker or preserved unrelated worker")
	}
}
