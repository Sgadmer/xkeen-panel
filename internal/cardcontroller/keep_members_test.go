package cardcontroller

import (
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func keptIDs(servers []models.Server) []string {
	ids := make([]string, len(servers))
	for i, s := range servers {
		ids[i] = s.Name
	}
	return ids
}

// measured is a server with the given answers, the last one just now.
func measured(id string, ms ...int) poolNode {
	n := poolNode{id: id, allowed: true, server: models.Server{Name: id}}
	for i, v := range ms {
		xkeen.ApplyPing(&n.server, v, "", time.Now().Add(time.Duration(i-len(ms))*time.Minute))
	}
	return n
}

func TestPoolKeepsItsServers(t *testing.T) {
	silent := measured("q", 40, 40, 40)
	silent.silent = true
	banned := measured("b", 60, 60, 60)
	banned.allowed = false
	stale := measured("c", 20)
	stale.server.LastChecked = time.Now().Add(-3 * time.Hour)
	a, b, c := measured("a", 50, 50, 50), measured("b", 70, 70, 70), measured("c", 60, 60, 60)
	broken := measured("b", 70, 70, 70)
	broken.server.LoadError = "no page"
	xkeen.RecomputePing(&broken.server)
	twin := MultiPool{ID: "twin", compatOf: allPoolID, limit: 2}
	all := MultiPool{ID: allPoolID, limit: 2}
	for _, tc := range []struct {
		name string
		pool MultiPool
		all  []poolNode // best first
		kept []string
		want []string
	}{
		{"new pool takes the fastest", all, []poolNode{a, c, b}, nil, []string{"a", "c"}},
		{"another order", all, []poolNode{a, b}, []string{"b", "a"}, []string{"b", "a"}},
		{"slightly faster outsider", all, []poolNode{a, c, b}, []string{"a", "b"}, []string{"a", "b"}},
		{"clearly faster outsider", all, []poolNode{c, measured("a", 200, 200, 200), measured("b", 200, 210, 220)}, []string{"b", "a"}, []string{"c", "a"}},
		{"faster than a spare only", all, []poolNode{a, c, measured("b", 200, 210, 220)}, []string{"b", "a"}, []string{"b", "a"}},
		{"faster three hours ago", all, []poolNode{stale, measured("a", 200, 200, 200), measured("b", 200, 210, 220)}, []string{"b", "a"}, []string{"b", "a"}},
		{"one slow answer", all, []poolNode{c, measured("a", 900), measured("b", 950)}, []string{"b", "a"}, []string{"b", "a"}},
		{"one missed check", all, []poolNode{a, c, measured("b", 70, 70, -1)}, []string{"b", "a"}, []string{"b", "a"}},
		{"outsider that failed", all, []poolNode{a, measured("b", 70, 70, -1)}, []string{"a"}, []string{"a"}},
		{"silent for the router", all, []poolNode{silent, a, c}, []string{"q", "a"}, []string{"a", "c"}},
		{"excluded by the owner", all, []poolNode{a, banned, c}, []string{"b", "a"}, []string{"a", "c"}},
		{"smaller limit", MultiPool{ID: allPoolID, limit: 1}, []poolNode{a, c, b}, []string{"c", "b", "a"}, []string{"c"}},
		{"twin with enough servers", twin, []poolNode{a, c, measured("b", 70, -1, -1)}, []string{"b", "a"}, []string{"b", "a"}},
		{"twin, excluded by the owner", twin, []poolNode{a, banned, c}, []string{"b", "a"}, []string{"a", "c"}},
		{"nothing eligible", all, nil, []string{"a"}, []string{}},
	} {
		tc.pool.kept = tc.kept
		if got := keptIDs(tc.pool.members(tc.all)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	// Pools other than «Все локации» have no separate replacement of silent
	// servers, so two missed checks or a page that does not load are enough.
	strict := keepRule{now: time.Now(), lost: func(n poolNode) bool { return xkeen.PingSilent(n.server) || n.server.LoadError != "" }}
	for name, tc := range map[string]struct {
		all  []poolNode
		want []string
	}{
		"two missed checks": {[]poolNode{a, c, measured("b", 70, -1, -1)}, []string{"a", "c"}},
		"page not loaded":   {[]poolNode{a, c, broken}, []string{"a", "c"}},
		"no internet":       {[]poolNode{measured("a", -1, -1), measured("b", -1, -1), c}, []string{"b", "a"}},
	} {
		var got []string
		for _, n := range strict.members(tc.all, []string{"b", "a"}, 2) {
			got = append(got, n.id)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// A day like the ones on the router: 138 servers, members checked once a
// minute, the rest every six hours; answers breathe, spike and get lost, some
// servers are dead. The plain ranking reloaded the core 1535 times a day.
func TestPoolStaysQuietForADay(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 7))
	start := time.Now().Add(-24 * time.Hour)
	nodes := make([]poolNode, 138)
	for i := range nodes {
		nodes[i] = poolNode{id: strconv.Itoa(1000 + i), allowed: true, server: models.Server{Name: strconv.Itoa(1000 + i)}}
	}
	check := func(n *poolNode, at time.Time) {
		i, _ := strconv.Atoi(n.id)
		i -= 1000
		ms := 60 + 5*i
		ms += r.IntN(ms/3+1) - ms/6
		if r.IntN(25) == 0 {
			ms *= 4
		}
		if i%4 == 3 || r.IntN(20) == 0 {
			ms = -1
		}
		xkeen.ApplyPing(&n.server, ms, "", at)
	}
	silentUntil := map[string]time.Time{}
	var kept, twin, ranked []string
	changes, twinChanges, plain, best, chosen := 0, 0, 0, 0, 0
	for minute := range 24 * 60 {
		at := start.Add(time.Duration(minute) * time.Minute)
		for i := range nodes {
			n := &nodes[i]
			if minute%360 == 0 || slices.Contains(kept, n.id) || slices.Contains(twin, n.id) {
				check(n, at)
			}
			if xkeen.PingSilent(n.server) && slices.Contains(kept, n.id) && !at.Before(silentUntil[n.id]) {
				silentUntil[n.id] = at.Add(silentFor)
			}
			n.silent = at.Before(silentUntil[n.id])
		}
		sort.SliceStable(nodes, func(i, j int) bool {
			a, b := nodes[i].server, nodes[j].server
			if probeRank(a) != probeRank(b) {
				return probeRank(a) < probeRank(b)
			}
			return a.Latency < b.Latency
		})
		choose := func(pool MultiPool) []string {
			pool.at = at
			return keptIDs(pool.members(nodes))
		}
		if top := choose(MultiPool{ID: allPoolID, limit: 8}); !slices.Equal(top, ranked) {
			ranked, plain = top, plain+1
		}
		if now := choose(MultiPool{ID: allPoolID, limit: 8, kept: kept}); !slices.Equal(now, kept) {
			kept, changes = now, changes+1
		}
		if now := choose(MultiPool{ID: "twin", compatOf: allPoolID, limit: 32, kept: twin}); !slices.Equal(now, twin) {
			twin, twinChanges = now, twinChanges+1
		}
		// The price of the calm: how much slower the best member is.
		fastest := func(ids []string) int {
			ms := 0
			for _, n := range nodes {
				if slices.Contains(ids, n.id) && n.server.Latency > 0 && (ms == 0 || n.server.Latency < ms) {
					ms = n.server.Latency
				}
			}
			return ms
		}
		best, chosen = best+fastest(ranked), chosen+fastest(kept)
	}
	t.Logf("changes a day: pool %d, proxy twin %d, plain ranking %d; best member %d ms on average, by plain ranking %d ms",
		changes, twinChanges, plain, chosen/1440, best/1440)
	if plain < 500 {
		t.Error("the fixture does not reproduce the churn", plain)
	}
	if changes > 60 || twinChanges > 60 {
		t.Errorf("the pools changed %d and %d times a day", changes, twinChanges)
	}
}
