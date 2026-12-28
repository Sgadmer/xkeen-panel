package cardcontroller

import (
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"testing"

	"xkeen-panel/internal/models"
)

func keptIDs(nodes []poolNode) []string {
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.id
	}
	return ids
}

func TestPoolKeepsItsServers(t *testing.T) {
	node := func(id string, ms int) poolNode {
		return poolNode{id: id, allowed: true, server: models.Server{Latency: ms, ProbeKind: "https"}}
	}
	silent := node("quiet", 40)
	silent.silent = true
	for _, tc := range []struct {
		name     string
		eligible []poolNode // best first
		kept     []string
		limit    int
		want     []string
	}{
		{"new pool takes the fastest", []poolNode{node("a", 50), node("b", 60), node("c", 70)}, nil, 2, []string{"a", "b"}},
		{"another order", []poolNode{node("a", 50), node("b", 60)}, []string{"b", "a"}, 2, []string{"b", "a"}},
		{"slightly faster outsider", []poolNode{node("a", 50), node("c", 60), node("b", 70)}, []string{"a", "b"}, 2, []string{"a", "b"}},
		{"clearly faster outsider", []poolNode{node("a", 50), node("c", 60), node("b", 200)}, []string{"b", "a"}, 2, []string{"c", "a"}},
		{"excluded by the owner", []poolNode{node("a", 50), node("c", 60)}, []string{"b", "a"}, 2, []string{"a", "c"}},
		{"stopped answering", []poolNode{node("a", 50), node("c", 60), node("b", -1)}, []string{"b", "a"}, 2, []string{"a", "c"}},
		{"silent for the router", []poolNode{node("a", 50), node("c", 60), silent}, []string{"quiet", "a"}, 2, []string{"a", "c"}},
		{"nothing answers", []poolNode{node("a", -1), node("b", -1), node("c", -1)}, []string{"c"}, 2, []string{"a", "b"}},
		{"all fit, one is down", []poolNode{node("a", 50), node("b", -1)}, []string{"b", "a"}, 2, []string{"b", "a"}},
		{"smaller limit", []poolNode{node("a", 50), node("b", 60), node("c", 70)}, []string{"c", "b", "a"}, 1, []string{"c"}},
		{"empty", nil, []string{"a"}, 2, []string{}},
	} {
		if got := keptIDs(keepMembers(tc.eligible, tc.kept, tc.limit)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A day of checks, one a minute, of 60 servers whose latency breathes by a
// tenth. On the router the plain ranking reloaded the core 1535 times a day.
func TestBreathingLatencyDoesNotRebuildPool(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var ranked, kept []string
	oldChanges, changes := 0, 0
	for range 24 * 60 {
		nodes := make([]poolNode, 60)
		for i := range nodes {
			base := 80 + 4*i
			nodes[i] = poolNode{id: strconv.Itoa(i), server: models.Server{Latency: base + r.IntN(base/5+1) - base/10, ProbeKind: "https"}}
		}
		sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].server.Latency < nodes[j].server.Latency })
		if top := keptIDs(nodes[:8]); !slices.Equal(top, ranked) {
			ranked, oldChanges = top, oldChanges+1
		}
		if now := keptIDs(keepMembers(nodes, kept, 8)); !slices.Equal(now, kept) {
			kept, changes = now, changes+1
		}
	}
	if oldChanges < 1000 {
		t.Fatal("the fixture does not reproduce the churn", oldChanges)
	}
	if changes > 5 {
		t.Fatalf("the pool changed %d times a day, plain ranking %d", changes, oldChanges)
	}
}
