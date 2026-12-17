package cardcontroller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/trafficlog"
	"xkeen-panel/internal/xkeen"
)

func TestPoolSwitchJournalUsesConfirmedMembers(t *testing.T) {
	c := &Controller{}
	var events []trafficlog.Entry
	c.SetTrafficRecorder(func() bool { return true }, func(e trafficlog.Entry) { events = append(events, e) })
	nodes := map[string]models.Server{
		"a": {Name: "North", SourceName: "One", Latency: 135, LastChecked: time.Now().Add(-2 * time.Minute)},
		"b": {Name: "West", SourceName: "Two", Latency: 160, LastChecked: time.Now().Add(-2 * time.Minute)},
	}
	lookup := func(id string) []models.Server {
		if node, ok := nodes[id]; ok {
			return []models.Server{node}
		}
		return nil
	}
	w := poolWorker{pool: allPoolID, name: "Все локации", id: "first", port: 1234}
	round := func(observed string, fail bool) {
		t.Helper()
		workers := []poolWorker{w}
		best := c.pinBestMembers(context.Background(), workers, map[poolWorker][]string{w: {"a", "b"}}, lookup, func(context.Context, xkeen.Runtime, string, int, string) error {
			if fail {
				return errors.New("test refusal")
			}
			return nil
		})
		c.recordPoolChoices(workers, map[poolWorker]string{w: observed}, best, lookup)
	}
	round("a", false)
	round("a", false)
	w.id = "second"
	round("a", false)
	nodes["b"] = models.Server{Name: "West", SourceName: "Two", Latency: 12}
	now := time.Now().Add(-time.Minute)
	for i := range 3 {
		for id, s := range nodes {
			s.LastChecked = now.Add(time.Duration(i) * time.Second)
			nodes[id] = s
		}
		round("a", true)
	}
	if len(events) != 0 {
		t.Fatalf("startup, repeated pin, same member or failed pin logged: %+v", events)
	}
	round("a", false)
	round("b", false)
	if len(events) != 1 || events[0].Reason != "faster" || events[0].Kind != "pool_switch" || events[0].PoolSwitch == nil ||
		*events[0].PoolSwitch != (trafficlog.PoolSwitch{Pool: "Все локации", From: "One (North)", To: "Two (West)", FromMS: 135, ToMS: 12}) {
		t.Fatalf("bad switch: %+v", events)
	}
	nodes["b"] = models.Server{Name: "West", Latency: -1, LastChecked: time.Now().Add(-time.Second), PingSamples: []models.PingSample{{Ms: -1}, {Ms: -1}}}
	round("b", false)
	if len(events) != 2 || events[1].Reason != "unavailable" {
		t.Fatalf("availability: %+v", events)
	}
	w.id = "third"
	delete(nodes, "a")
	nodes["b"] = models.Server{Name: "West", Latency: 110, LastChecked: time.Now().Add(-time.Second)}
	round("b", false)
	if len(events) != 3 || events[2].Reason != "pool_update" || events[2].PoolSwitch.From != "One (North)" {
		t.Fatalf("pool replacement: %+v", events)
	}
	c.poolRevision++
	c.recordPoolChoices([]poolWorker{w}, nil, map[poolWorker]string{w: "c"}, lookup)
	if len(events) != 3 {
		t.Fatal("stale choice after a concurrent reload")
	}
}

func TestPoolSwitchJournalDoesNotPublishConfiguration(t *testing.T) {
	for _, raw := range []string{"XKP-endpoint-id", "vless://example.org", "example@example.org", "192.0.2.1", "2001:db8::1", "token=private", strings.Repeat("d", 64)} {
		if journalLabel(raw) != "" {
			t.Fatal("private label was not discarded")
		}
	}
	if journalLabel("New York #2") != "New York #2" {
		t.Fatal("normal label was discarded")
	}
}
