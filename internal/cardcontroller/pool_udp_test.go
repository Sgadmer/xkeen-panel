package cardcontroller

import (
	"context"
	"fmt"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/trafficlog"
	"xkeen-panel/internal/xkeen"
)

func TestPoolUDPDecisionAndJournal(t *testing.T) {
	c := &Controller{}
	w := poolWorker{pool: "one", id: "worker", port: 1010}
	workers := []poolWorker{w}
	members := map[poolWorker][]string{w: {"a", "b", "c"}}
	c.updateUDPMembers(workers, members)
	delays := map[string]int{"a": 80, "b": 140, "c": -1}
	checkedAt := time.Now().Add(-time.Second)
	lookup := func(id string) []models.Server {
		return []models.Server{{Latency: delays[id], Name: id, LastChecked: checkedAt, PingSamples: []models.PingSample{{Ms: delays[id]}, {Ms: delays[id]}}}}
	}
	var journal []trafficlog.Entry
	c.SetTrafficRecorder(func() bool { return true }, func(e trafficlog.Entry) { journal = append(journal, e) })
	both := xkeen.PoolUDPResult{STUN: true}
	partial := xkeen.PoolUDPResult{}
	off := xkeen.PoolUDPResult{}
	current := "a"
	pin := func(_ context.Context, _ xkeen.Runtime, _ string, _ int, id string) error { current = id; return nil }
	check := func(want string, results ...xkeen.PoolUDPResult) {
		t.Helper()
		prior := current
		c.finishUDP(w, members[w], results, time.Now())
		chosen := c.pinBestMembers(t.Context(), workers, members, lookup, pin)
		c.recordPoolChoices(workers, map[poolWorker]string{w: prior}, chosen, lookup)
		if current != want || chosen[w] != want {
			t.Fatalf("got %s/%v want %s", current, chosen, want)
		}
	}
	check("a", both, both, both)
	check("a", partial, both, both)
	if len(journal) != 0 || c.PoolUDPStatus()["a"].STUN != "retry" {
		t.Fatal("one lost packet changed the route")
	}
	check("b", partial, both, both)
	if len(journal) != 1 || journal[0].Reason != "udp_unavailable" {
		t.Fatal(journal)
	}
	check("b")                   // local test core failure is not a negative sample
	check("b", both, both, both) // recovery is not a reason to return
	check("b", off, off, both)
	check("b", off, off, both) // control failure is neutral
	check("b", off, both, both)
	delays["b"] = -1
	check("a", off, both, both) // UDP cannot rescue a failed HTTPS path
	delays["a"] = -1
	check("a", both, both, both) // all down: keep the last confirmed selection
}

func TestPoolUDPFairnessAndGeneration(t *testing.T) {
	c := &Controller{}
	now := time.Now()
	a := poolWorker{id: "one", port: 3000}
	b := poolWorker{id: "two", port: 4000}
	var ids []string
	for i := 0; i < 256; i++ {
		ids = append(ids, fmt.Sprintf("%064x", i))
	}
	c.updateUDPMembers([]poolWorker{a, b}, map[poolWorker][]string{a: ids, b: ids[:4]})
	if len(c.udp.entries) != 256 {
		t.Fatal("aliases not deduplicated")
	}
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		stamp := now.Add(time.Duration(i) * time.Second * 5)
		w, batch := c.udp.batch(stamp, 0)
		if len(batch) != 16 || w != a {
			t.Fatal("bad batch", i, len(batch))
		}
		for _, id := range batch {
			if seen[id] {
				t.Fatal("starvation")
			}
			seen[id] = true
		}
		c.finishUDP(a, batch, make([]xkeen.PoolUDPResult, len(batch)), stamp)
	}
	if len(seen) != 256 {
		t.Fatal("incomplete sweep")
	}
	c.poolRevision++
	c.finishUDP(a, ids[:1], []xkeen.PoolUDPResult{{STUN: true}}, now)
	if len(c.PoolUDPStatus()) != 0 || c.udp.entries[ids[0]].history.stun.answered {
		t.Fatal("accepted obsolete result")
	}
	b.revision = 1
	c.updateUDPMembers([]poolWorker{b}, map[poolWorker][]string{b: ids[2:3]})
	if len(c.udp.entries) != 1 {
		t.Fatal("retained retired server")
	}
	c.updateUDPMembers(nil, nil)
	if len(c.udp.entries) != 0 {
		t.Fatal("manual selection still probed")
	}
}

func TestPoolUDPExpiryAndCommonOutage(t *testing.T) {
	now := time.Now()
	c := &Controller{}
	w := poolWorker{id: "both"}
	names := []string{"a", "b"}
	c.updateUDPMembers([]poolWorker{w}, map[poolWorker][]string{w: names})
	for i := 0; i < 2; i++ {
		c.finishUDP(w, names, []xkeen.PoolUDPResult{{}, {STUN: true}}, now)
	}
	live := func(string) []models.Server { return []models.Server{{Latency: 90}} }
	if s := c.udp.penalties(names, live, now); s["a"] != 2 || s["b"] != 0 {
		t.Fatal(s)
	}
	if scores := c.udp.penalties([]string{"a", "b", "pending"}, live, now); scores["pending"] != 1 {
		t.Fatal("pending result ranked incorrectly", scores)
	}
	if scores := c.udp.penalties(names, live, now.Add(udpMaxAge)); scores["a"] != 0 || scores["b"] != 0 {
		t.Fatal("expired measurements retained")
	}
	c.finishUDP(w, names, []xkeen.PoolUDPResult{{}, {}}, now.Add(udpMaxAge))
	if c.udp.entries["a"].history.stun.misses != 1 {
		t.Fatal("old loss carried forward")
	}
}

func TestPoolUDPDueAndExpiry(t *testing.T) {
	c := &Controller{}
	w := poolWorker{id: "pool"}
	c.poolPinned = map[string]poolPin{w.key(): {member: "a"}}
	c.updateUDPMembers([]poolWorker{w}, map[poolWorker][]string{w: {"a", "b"}})
	now := time.Now()
	c.finishUDP(w, []string{"a", "b"}, []xkeen.PoolUDPResult{{STUN: true}, {STUN: true}}, now)
	if _, ids := c.udp.batch(now.Add(time.Minute), 0); len(ids) != 1 || ids[0] != "a" {
		t.Fatal(ids)
	}
	if _, ids := c.udp.batch(now.Add(5*time.Minute), 0); len(ids) != 2 {
		t.Fatal(ids)
	}
	c.finishUDP(w, []string{"a"}, []xkeen.PoolUDPResult{{STUN: true}}, now.Add(-udpMaxAge))
	if c.PoolUDPStatus()["a"].STUN != "stale" {
		t.Fatal("stale result marked fresh")
	}
}
