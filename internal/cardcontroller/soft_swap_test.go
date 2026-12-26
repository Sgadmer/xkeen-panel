package cardcontroller

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReplacedWorkerRecognisesOnlyAReissue(t *testing.T) {
	a, b, pool := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	w1 := strings.Repeat("1", 64)
	cases := []struct {
		name                          string
		before, after, previous, want string
		pool                          bool
		worker                        string
	}{
		{"server found again under new keys", a, b, nodePrefix + a, nodePrefix + b, false, a},
		// A pool is one group whatever its members: never a reissue.
		{"pool keeps its group", pool, pool, nodePrefix + pool, nodePrefix + pool, true, ""},
		{"nothing changed", a, a, nodePrefix + a, nodePrefix + a, false, ""},
		{"the card was blocked before", a, b, "REJECT", nodePrefix + b, false, ""},
		{"the new server is not available", a, b, nodePrefix + a, "REJECT", false, ""},
		{"direct route", a, directTarget, nodePrefix + a, "DIRECT", false, ""},
		{"the group pointed at another server", a, b, nodePrefix + w1, nodePrefix + b, false, ""},
		{"another pool was chosen", a, pool, nodePrefix + a, nodePrefix + pool, true, ""},
		{"a different group under the same pool", pool, pool, nodePrefix + a, nodePrefix + pool, true, ""},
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

// A server found again under new keys behind the same exit proxy keeps its
// open connections through the old proxy adapter and its fallback, never
// through DIRECT, and only until the last of them ends.
func TestReissuedServerKeepsProxyUntilLastConnection(t *testing.T) {
	w1, w2 := strings.Repeat("1", 64), strings.Repeat("2", 64)
	c := &Controller{retireSweep: true}
	build := func(worker, generation string) (profile, string, string) {
		p := profile{assigned: map[string]string{"openai": worker}, isp: ISPSettings{Generation: generation}}
		hop := nodePrefix + worker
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
		c.retainRoute(next, old, old.assigned, "openai", before, nodePrefix+w2) ||
		c.retainRoute(next, old, old.assigned, "openai", before, "REJECT") ||
		c.retainRoute(next, old, old.assigned, "openai", group, after) {
		t.Fatal("a changed exit, reserve policy or block was retained")
	}
	if !c.retainRoute(next, old, old.assigned, "openai", before, after) ||
		!c.retainRoute(next, old, old.assigned, "openai", group, replacement) {
		t.Fatal("a reissued server behind the same exit proxy should drain")
	}
	chain := []string{before, group, cardPrefix + "openai"}
	if !c.retainedPrimary(chain, group) || c.retainedPrimary([]string{"DIRECT", group}, group) || c.retainedPrimary([]string{nodePrefix + w1, group}, group) {
		t.Fatal("only the old protected primary should be exempt from fallback cleanup")
	}
	if ids := c.stillUsed([][]string{chain}, true, time.Now()); !slices.Contains(ids, w1) {
		t.Fatalf("ongoing stream lost its route: %v", ids)
	}
	if len(c.stillUsed(nil, true, time.Now())) != 0 || len(c.retired) != 0 {
		t.Fatal("an unused route is still retained")
	}
}
