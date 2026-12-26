package cardcontroller

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/trafficlog"
	"xkeen-panel/internal/xkeen"
)

func exitTestFixture(t *testing.T) (*Controller, poolWorker, poolPin, func(string) []models.Server, time.Time) {
	t.Helper()
	now := time.Now()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	c := &Controller{path: path}
	c.poolExit.begin(xkeen.PoolExit{Protocol: "socks5", Host: "192.0.2.1", Port: 1080}, now)
	w := poolWorker{id: "worker", pool: "pool", port: 4321, exitTag: "exit"}
	old := poolPin{member: "a", memberSince: now.Add(-time.Minute), at: now.Add(-time.Minute)}
	c.poolPinned = map[string]poolPin{w.key(): old}
	c.poolRoutes = fixtureMemberRoutes("a", "b", "c", "d", "e")
	lookup := func(id string) []models.Server {
		return []models.Server{{Name: id, Latency: map[string]int{"a": 200, "b": 100, "c": 150}[id], LastChecked: now}}
	}
	return c, w, old, lookup, now
}

func setExitPathSample(t *testing.T, c *Controller, w poolWorker, health string, at time.Time) {
	t.Helper()
	file, err := os.Lstat(c.path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	close(done)
	c.probes.calls = map[probeKey]*probeCall{
		{tag: w.exitTag}: {done: done, start: at.Add(-time.Second), file: file, epoch: c.probeEpoch.Load(), result: sample{state: health, at: at}},
	}
}

func TestPoolExitCompatibilityAndCache(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	ids := []string{"a", "b", "c"}
	calls := 0
	c.probePoolExit = func(_ context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error) {
		members := routeMembers(routes)
		calls++
		if !reflect.DeepEqual(members, []string{"b"}) || exit.Host != "192.0.2.1" {
			t.Fatal("wrong isolated path", members, exit.Host)
		}
		return []bool{false}, nil
	}
	setExitPathSample(t, c, w, "ok", now.Add(-time.Second))
	if got, recovery := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now); got != "a" || recovery || calls != 0 {
		t.Fatal("healthy active route generated additional traffic", got, calls)
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, now); got != "a" || calls != 1 {
		t.Fatal("unchecked/failed candidate selected", got, calls)
	}
	c.poolExit.next = time.Time{}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, time.Now()); got != "a" || calls != 1 {
		t.Fatal("negative verdict not cached")
	}
	c.poolExit.begin(c.poolExit.endpoint, time.Now())
	if !c.poolExit.failed("b", time.Now()) || c.poolExit.failed("new-vpn-identity", time.Now()) {
		t.Fatal("unchanged identity was lost or new identity inherited a negative verdict")
	}
	endpoint := c.poolExit.endpoint
	endpoint.Password = "new-password"
	c.poolExit.begin(endpoint, time.Now())
	if c.poolExit.failed("b", time.Now()) {
		t.Fatal("changed credentials inherited cache")
	}
	c.poolExit.remember("b", exitVerdict{at: now.Add(-exitFailureAge), ok: false})
	c.poolExit.begin(endpoint, time.Now())
	if c.poolExit.failed("b", time.Now()) {
		t.Fatal("expired negative verdict retained")
	}
	c.poolExit.remember("b", exitVerdict{at: time.Now(), ok: true})
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, time.Now()); got != "b" || calls != 1 {
		t.Fatal("positive chain verdict not used", got, calls)
	}
	w.exitTag = ""
	if got, _ := c.choosePoolExit(t.Context(), w, old, "c", ids, nil, lookup, time.Now()); got != "c" || calls != 1 {
		t.Fatal("VPN-only pool required an exit check", got, calls)
	}
}

func TestPoolExitRecoveryAndJournal(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	ids := []string{"a", "b", "c"}
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	var checked [][]string
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		members := routeMembers(routes)
		checked = append(checked, append([]string(nil), members...))
		out := make([]bool, len(members))
		for i, m := range members {
			out[i] = m == "c"
		}
		return out, nil
	}
	// The active member and its reserves are checked together; only the
	// reserve proven to reach the proxy replaces it.
	got, recovered := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now)
	if got != "c" || !recovered || !reflect.DeepEqual(checked, [][]string{{"a", "b", "c"}}) {
		t.Fatal("failed chain not replaced by the proven reserve", got, checked)
	}
	c.poolExit.next = time.Time{}
	var logs []trafficlog.Entry
	c.SetTrafficRecorder(func() bool { return true }, func(e trafficlog.Entry) { logs = append(logs, e) })
	workers := []poolWorker{w}
	chosen := c.pinBestMembers(t.Context(), workers, map[poolWorker][]string{w: ids}, lookup, func(_ context.Context, _ poolWorker, member string) error {
		if member != "c" {
			t.Fatal("incorrect candidate", member)
		}
		return nil
	})
	c.recordPoolChoices(workers, map[poolWorker]string{w: "a"}, chosen, lookup)
	if checked[len(checked)-1][0] != "a" || chosen[w] != "c" || len(logs) != 1 || logs[0].Reason != "proxy_unavailable" {
		t.Fatal("recovery not confirmed or journal reason lost", checked, chosen, logs)
	}
}

func TestPoolExitSearchStartsOnNewSelection(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	// There is no live path sample yet. A newly selected proxy must start
	// searching even when the ordinary VPN is considered healthy.
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		members := routeMembers(routes)
		if !reflect.DeepEqual(members, []string{"a", "c"}) {
			t.Fatal("search left the selected pool or ignored its candidate", members)
		}
		return []bool{false, true}, nil
	}
	c.poolExit.remember("b", exitVerdict{at: now, ok: true})
	if got, recovered := c.choosePoolExit(t.Context(), w, old, "a", []string{"a", "c"}, nil, lookup, now); got != "c" || !recovered {
		t.Fatal("new proxy did not trigger a scoped search", got, recovered)
	}
}

func TestPoolExitRecoveryPrioritizesConfirmedAndUntestedMembers(t *testing.T) {
	c, _, _, lookup, now := exitTestFixture(t)
	c.poolExit.remember("b", exitVerdict{at: now.Add(-exitFailureAge - time.Second), ok: false})
	c.poolExit.begin(c.poolExit.endpoint, now)
	if got := c.poolExit.rankCompatible([]string{"b", "c"}, "a", nil, lookup, now); !reflect.DeepEqual(got, []string{"c", "b"}) {
		t.Fatal("expired failure starved an untested server", got)
	}
	c.poolExit.remember("c", exitVerdict{at: now, ok: true})
	if got := c.poolExit.rankCompatible([]string{"b", "c"}, "a", nil, lookup, now); !reflect.DeepEqual(got, []string{"c", "b"}) {
		t.Fatal("known working candidate did not receive priority", got)
	}
}

func TestPoolExitRecoveredAndStaleChecks(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	ids := []string{"a", "b"}
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		return []bool{true, true}, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now); got != "a" {
		t.Fatal("transient failure rotated a healthy member")
	}
	c.poolExit.next = time.Time{}
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		t.Fatal("isolated result newer than failed live check should suppress another probe")
		return nil, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, time.Now()); got != "a" {
		t.Fatal("unexpected switch")
	}
	// A subscription revision changed while the probe was running.
	c, w, old, lookup, now = exitTestFixture(t)
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		c.mu.Lock()
		c.poolRevision++
		c.mu.Unlock()
		return []bool{false, true}, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now); got != "a" || len(c.poolExit.cache) != 0 {
		t.Fatal("stale result survived a changed subscription")
	}
}

// Behaviour change of 3.1 (owner's decision of 2026-12-19): the ordinary
// pool shows no proxy verdicts any more. The cards with the proxy, inherited
// ones included, reach it through the pool's twin «Совместимые с прокси», and
// the view counts the twin's proven servers.
func TestPoolExitHonorsIndividualAndInheritedRoutes(t *testing.T) {
	key := allPoolID
	twin := nodePrefix + compatPoolID(key)
	servers := []models.Server{poolServer("a", "DE", "10001"), poolServer("b", "SE", "10002"), poolServer("c", "NL", "10003")}
	servers[0].Name, servers[1].Name, servers[2].Name = "Berlin", "Stockholm", "Amsterdam"
	servers[0].ID, servers[1].ID, servers[2].ID = 1, 2, 3
	ids := make([]string, len(servers))
	names := make([]string, len(servers))
	proxies := []interface{}{}
	for i, s := range servers {
		ids[i] = xkeen.ServiceTargetID(s)
		names[i] = nodePrefix + ids[i]
		proxies = append(proxies, map[string]interface{}{"name": names[i], "type": "vless"})
	}
	isp := ISPSettings{Host: "192.0.2.1", Port: 1080, Protocol: "socks5", Generation: "fixture", IndividualModes: true, Services: map[string]bool{"github": true}}
	p := profile{assigned: map[string]string{defaultID: key}, isp: isp}
	exit := p.ispAdapter(twin)
	build := func(id, to string) interface{} {
		return map[string]interface{}{"name": cardPrefix + id, "type": "select", "proxies": []string{to}}
	}
	p.doc = map[string]interface{}{
		"proxies": append(proxies, exit),
		"proxy-groups": []interface{}{build(defaultID, nodePrefix+key), build("github-inherited", str(exit["name"])),
			map[string]interface{}{"name": nodePrefix + key, "type": "select", "proxies": names},
			map[string]interface{}{"name": twin, "type": "select", "proxies": append(slices.Clone(names), "REJECT")}},
	}
	hops := p.poolExitHops()
	if hops[twin] != str(exit["name"]) || len(hops) != 1 {
		t.Fatal("individual inherited proxy route did not mark the pool's twin alone", hops)
	}
	c := &Controller{stateDir: t.TempDir(), catalog: func() []models.Server { return servers }}
	now := time.Now()
	c.poolExit.begin(exitEndpoint(p.isp), now)
	c.poolExit.remember(ids[0], exitVerdict{at: now.Add(-time.Second), ok: true})
	c.poolExit.remember(ids[1], exitVerdict{at: now.Add(-time.Second), ok: false})
	c.poolExit.remember(ids[2], exitVerdict{at: now.Add(-time.Second), ok: true})
	c.poolExit.remember("outside", exitVerdict{at: now, ok: true})
	c.publishPoolExit()
	state := DefaultRoute{ScopeID: key, SelectionKind: "auto"}
	live := map[string]selector{twin: {Type: "Selector", Now: names[0]}}
	view := c.poolExitView(p, state, live)
	if view == nil || view.Label == nil || view.Pool != compatPoolName || view.Total != 3 || view.Compatible != 2 || view.Checked != 3 ||
		view.Current != "Berlin" || view.Blocked || !reflect.DeepEqual(view.Reserves, []string{"Amsterdam"}) {
		t.Fatalf("unexpected twin view %+v", view)
	}
	live[twin] = selector{Type: "Selector", Now: "REJECT"}
	if view := c.poolExitView(p, state, live); view == nil || !view.Blocked || view.Current != "" || len(view.Reserves) != 2 {
		t.Fatalf("a paused twin was not shown as paused: %+v", view)
	}
	c.poolExitPublished.endpoint.Password = "different"
	if view := c.poolExitView(p, state, live); view == nil || view.Compatible != 0 || view.Checked != 0 || view.Total != 3 {
		t.Fatal("verdicts from another proxy endpoint were exposed")
	}
	if view.For != "Все локации" {
		t.Fatalf("the view does not name the pool its twin was made from: %+v", view)
	}
	// local.27 on the owner's router: the main route pinned to one server,
	// the cards with the proxy on a pool. The twin is still shown.
	p.assigned = map[string]string{defaultID: ids[0], "github": key}
	pinned := DefaultRoute{SelectionKind: "manual", Pinned: ids[0], Current: ids[0]}
	if view := c.poolExitView(p, pinned, live); view == nil || view.For != "Все локации" || view.Total != 3 {
		t.Fatalf("a pinned main route hid the twin the cards use: %+v", view)
	}
	p.assigned = map[string]string{defaultID: key}
	p.isp.Services["github"] = false
	if len(p.poolExitHops()) != 0 || c.poolExitView(p, state, live) != nil {
		t.Fatal("VPN-only pool was marked as using a proxy")
	}
}

func TestPoolExitAllUnavailableAndBusy(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	ids := []string{"a", "b"}
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	calls := 0
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		calls++
		if calls == 1 {
			return nil, xkeen.ErrPoolUDPBusy
		}
		return []bool{false, false}, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, now); got != "a" || len(c.poolExit.cache) != 0 {
		t.Fatal("busy isolated core was interpreted as a failed route")
	}
	c.poolExit.next = time.Time{}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, time.Now()); got != "a" || calls != 2 {
		t.Fatal("common proxy outage caused a switch", got, calls)
	}
	c.poolExit.next = time.Time{}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, time.Now()); got != "a" || calls != 2 || c.poolExit.retry[w.key()].wait != 30*time.Second {
		t.Fatal("exhausted candidates caused repeated network checks")
	}
	c.poolExit.retry[w.key()] = exitRetry{member: "a", until: time.Now().Add(-time.Second), wait: 30 * time.Second}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", ids, nil, lookup, time.Now()); got != "a" || calls != 2 || c.poolExit.retry[w.key()].wait != time.Minute {
		t.Fatal("retry backoff did not increase")
	}
	// A later successful live diagnostic ends recovery without probing.
	setExitPathSample(t, c, w, "ok", time.Now())
	if got, _ := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, time.Now()); got != "a" || calls != 2 || c.poolExit.retry[w.key()].wait != 0 {
		t.Fatal("successful diagnostics did not clear retry state")
	}
}

func TestPoolExitPreservesVPNRecovery(t *testing.T) {
	c, w, old, lookup, now := exitTestFixture(t)
	dead := func(id string) []models.Server {
		if id == "a" {
			return []models.Server{{Name: "a", Latency: -1, LastChecked: now, PingSamples: []models.PingSample{{Ms: -1}, {Ms: -1}}}}
		}
		return lookup(id)
	}
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		ids := routeMembers(routes)
		if !reflect.DeepEqual(ids, []string{"b", "c"}) {
			t.Fatal("wrong recovery candidates", ids)
		}
		return []bool{false, true}, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", []string{"a", "b", "c"}, nil, dead, now); got != "c" {
		t.Fatal("recovery bypassed verified proxy candidate", got)
	}
	c.poolExit.begin(xkeen.PoolExit{Protocol: "http", Host: "192.0.2.1", Port: 1080}, time.Now())
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		return []bool{false, false}, nil
	}
	if got, _ := c.choosePoolExit(t.Context(), w, old, "b", []string{"a", "b", "c"}, nil, dead, time.Now()); got != "b" {
		t.Fatal("shared VPN-only routes lost normal recovery", got)
	}
}

// fixtureMemberRoutes gives the named pool members private entrances the
// way render does; the hooks get these entrances, never the core itself.
func fixtureMemberRoutes(ids ...string) map[string]routeListener {
	out := map[string]routeListener{}
	for i, id := range ids {
		out[nodePrefix+id] = routeListener{Name: serviceListenerName(id), Node: nodePrefix + id, Port: 40000 + i, Password: fixtureEntrancePassword}
	}
	return out
}

// routeMembers names the members behind the entrances a check received.
func routeMembers(routes []routeListener) []string {
	out := make([]string, 0, len(routes))
	for _, r := range routes {
		out = append(out, strings.TrimPrefix(r.Node, nodePrefix))
	}
	return out
}

// The router incident of 2026-12-20: after the update the active member could
// not reach the exit proxy and the panel tried one reserve per round, with
// pauses, for ten minutes. Now a pool of eight is searched in two rounds.
func TestPoolExitFindsWorkingReserveInTwoRounds(t *testing.T) {
	c, w, old, _, now := exitTestFixture(t)
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	c.poolRoutes = fixtureMemberRoutes(ids...)
	lookup := func(id string) []models.Server {
		return []models.Server{{Name: id, Latency: 100 + int(id[0]), LastChecked: now}}
	}
	setExitPathSample(t, c, w, "bad", now.Add(-time.Second))
	var batches [][]string
	c.probePoolExit = func(_ context.Context, routes []routeListener, _ xkeen.PoolExit) ([]bool, error) {
		var batch []string
		out := make([]bool, len(routes))
		for i, r := range routes {
			id := strings.TrimPrefix(r.Node, nodePrefix)
			batch = append(batch, id)
			out[i] = id == "g"
		}
		batches = append(batches, batch)
		return out, nil
	}
	got, recovered := c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now)
	if got != "a" || recovered || len(batches) != 1 || len(batches[0]) != exitCheckBatch || batches[0][0] != "a" {
		t.Fatalf("first round: got %s, batches %v", got, batches)
	}
	c.poolExit.next = time.Time{}
	got, recovered = c.choosePoolExit(t.Context(), w, old, "a", ids, nil, lookup, now.Add(20*time.Second))
	if got != "g" || !recovered || len(batches) != 2 {
		t.Fatalf("second round: got %s, batches %v", got, batches)
	}
	for _, b := range batches {
		if len(b) > exitCheckBatch {
			t.Fatalf("a batch of %d members strains the proxy account", len(b))
		}
	}
}

// When no reserve reaches the proxy either, the search pauses at most a
// minute before it starts again.
func TestPoolExitRetryPauseIsShort(t *testing.T) {
	var s poolExitState
	s.begin(xkeen.PoolExit{Protocol: "socks5", Host: "192.0.2.1", Port: 1080}, time.Now())
	at := time.Now()
	for range 6 {
		s.deferExhausted("w", "a", at)
		at = s.retry["w"].until
	}
	if s.retry["w"].wait != time.Minute {
		t.Fatalf("pause grew to %v", s.retry["w"].wait)
	}
}
