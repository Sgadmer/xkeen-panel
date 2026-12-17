package cardcontroller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReplacedWorkerRecognisesOnlyAReissue(t *testing.T) {
	a, b, pool := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	w1, w2 := strings.Repeat("1", 64), strings.Repeat("2", 64)
	cases := []struct {
		name                          string
		before, after, previous, want string
		pool                          bool
		worker                        string
	}{
		{"server found again under new keys", a, b, nodePrefix + a, nodePrefix + b, false, a},
		{"pool with a new worker for its members", pool, pool, nodePrefix + pool + "-" + w1, nodePrefix + pool + "-" + w2, true, w1},
		{"nothing changed", a, a, nodePrefix + a, nodePrefix + a, false, ""},
		{"the card was blocked before", a, b, "REJECT", nodePrefix + b, false, ""},
		{"the new server is not available", a, b, nodePrefix + a, "REJECT", false, ""},
		{"direct route", a, directTarget, nodePrefix + a, "DIRECT", false, ""},
		{"the group pointed at another server", a, b, nodePrefix + w1, nodePrefix + b, false, ""},
		{"another pool was chosen", a, pool, nodePrefix + a, nodePrefix + pool + "-" + w2, true, ""},
		{"a pool endpoint of another pool", pool, pool, nodePrefix + a + "-" + w1, nodePrefix + pool + "-" + w2, true, ""},
		{"an unprotected route behind a fallback group", a, b, failoverPrefix + "x", failoverPrefix + "y", false, ""},
		{"no saved choice", "", b, nodePrefix + a, nodePrefix + b, false, ""},
	}
	for _, tc := range cases {
		if got := replacedWorker(tc.before, tc.after, tc.previous, tc.want, tc.pool); got != tc.worker {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.worker)
		}
	}
}

func TestRetiredWorkerLivesWhileItsConnectionsDo(t *testing.T) {
	c := &Controller{retireSweep: true} // no timer in the test
	c.retire("busy", "XKP-endpoint-busy")
	c.retire("idle", "XKP-endpoint-idle")
	now := time.Now()
	chains := [][]string{{"XKP-endpoint-busy", "XKP-card-youtube"}, {"DIRECT"}}

	// The list of connections could not be read: nothing is given up early.
	if kept := c.stillUsed(nil, false, now); len(kept) != 2 {
		t.Fatalf("a worker was dropped without knowing its connections: %v", kept)
	}
	if kept := c.stillUsed(chains, true, now); len(kept) != 1 || kept[0] != "busy" {
		t.Fatalf("kept %v, want only the worker with an open connection", kept)
	}
	if _, left := c.retired["idle"]; left {
		t.Fatal("an unused worker stayed retired")
	}
	// The time limit ends the wait even for a connection that never closes.
	if kept := c.stillUsed(chains, true, now.Add(retireFor+time.Second)); len(kept) != 0 || len(c.retired) != 0 {
		t.Fatalf("a worker outlived the limit: %v", kept)
	}
}

func TestRetiredWorkersAreCapped(t *testing.T) {
	c := &Controller{retireSweep: true}
	for i := 0; i < maxRetired; i++ {
		c.retire(strings.Repeat(string(rune('a'+i)), 4), "endpoint")
	}
	prefix := nodePrefix + allPoolID + "-"
	prev, next := prefix+strings.Repeat("1", 64), prefix+strings.Repeat("2", 64)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"connections":[{"chains":["endpoint"]},{"chains":[%q]}]}`, prev)
	}))
	defer api.Close()
	assign := map[string]string{defaultID: allPoolID}
	p := profile{assigned: assign, api: coreAPI{base: api.URL, client: api.Client()}}
	room := func() bool {
		return c.blockedSwap(context.Background(), p, p, assign, map[string]string{cardPrefix + defaultID: next}, map[string]selector{cardPrefix + defaultID: {Now: prev}}) == nil
	}
	if room() || len(c.retired) != maxRetired || !c.retired["aaaa"].endpoints["endpoint"] {
		t.Fatal("a fifth busy pool must wait, not evict the oldest stream")
	}
	delete(c.retired, "aaaa")
	if !room() {
		t.Fatal("a released slot did not let the automatic refresh proceed")
	}
}

func TestRetiredPoolKeepsProxyAndDependenciesUntilLastConnection(t *testing.T) {
	w1, w2 := strings.Repeat("1", 64), strings.Repeat("2", 64)
	prefix := nodePrefix + allPoolID + "-"
	c := &Controller{retireSweep: true, poolDeps: map[string][]string{w1: {"provider-profile"}}}
	build := func(worker, generation string) (profile, string, string) {
		p := profile{assigned: map[string]string{"openai": allPoolID}, isp: ISPSettings{Generation: generation}}
		hop := prefix + worker
		node := p.ispAdapter(hop)
		primary := str(node["name"])
		group := ispTag(ispFallbackPrefix, primary, hop)
		p.doc = map[string]interface{}{"proxies": []interface{}{node}, "proxy-groups": []interface{}{
			map[string]interface{}{"name": group, "type": "fallback", "proxies": []string{primary, hop}},
		}}
		return p, primary, group
	}
	old, before, group := build(w1, "one")
	next, after, replacement := build(w2, "one")
	other, wrong, _ := build(w2, "other")
	if c.retainRoute(other, old, old.assigned, "openai", before, wrong) ||
		c.retainRoute(next, old, old.assigned, "openai", before, prefix+w2) ||
		c.retainRoute(next, old, old.assigned, "openai", before, "REJECT") ||
		c.retainRoute(next, old, old.assigned, "openai", group, after) {
		t.Fatal("a changed exit, reserve policy or block was retained")
	}
	if !c.retainRoute(next, old, old.assigned, "openai", before, after) ||
		!c.retainRoute(next, old, old.assigned, "openai", group, replacement) {
		t.Fatal("a verified pool behind the same ISP should drain")
	}
	chain := []string{before, group, cardPrefix + "openai"}
	if !c.retainedPrimary(chain, group) || c.retainedPrimary([]string{"DIRECT", group}, group) || c.retainedPrimary([]string{prefix + w1, group}, group) {
		t.Fatal("only the old protected primary should be exempt from fallback cleanup")
	}
	later := time.Now().Add(24 * time.Hour)
	if ids := c.stillUsed([][]string{chain}, true, later); !slices.Contains(ids, w1) || !slices.Contains(ids, "provider-profile") {
		t.Fatalf("ongoing stream lost its pool or profile after 30 minutes: %v", ids)
	}
	if len(c.stillUsed(nil, true, later)) != 0 || len(c.retired) != 0 {
		t.Fatal("unused pool still running")
	}
}
