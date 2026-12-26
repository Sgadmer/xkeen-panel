package cardcontroller

import (
	"context"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const (
	exitSuccessAge = 5 * time.Minute
	exitFailureAge = 2 * time.Minute
	exitProbeGap   = 15 * time.Second
	// exitCheckBatch members are checked through the exit proxy at once: the
	// active one and its reserves. Small enough for a proxy account that
	// limits parallel connections, large enough that a pool of eight is
	// searched in two rounds instead of seven.
	exitCheckBatch = 4
	// exitRetryCap bounds the pause after every reserve failed too.
	exitRetryCap = time.Minute
)

type exitVerdict struct {
	at time.Time
	ok bool
}

type exitRetry struct {
	member string
	until  time.Time
	wait   time.Duration
}

// Owned by MaintainPools. The key is the complete VPN identity, scoped to
// the actual proxy endpoint (including protocol and credentials). Nothing is
// stored on disk or mixed into the ordinary VPN latency or UDP samples.
type poolExitState struct {
	endpoint xkeen.PoolExit
	cache    map[string]exitVerdict
	retry    map[string]exitRetry
	last     map[string]time.Time
	next     time.Time
	switched map[string]bool
}

func exitEndpoint(s ISPSettings) xkeen.PoolExit {
	return xkeen.PoolExit{
		Protocol: s.Protocol, Host: s.Host, Port: s.Port,
		Username: s.Username, Password: s.Password,
	}
}

func (s *poolExitState) begin(endpoint xkeen.PoolExit, now time.Time) {
	if endpoint != s.endpoint || s.cache == nil {
		*s = poolExitState{endpoint: endpoint, cache: map[string]exitVerdict{}, retry: map[string]exitRetry{}, last: map[string]time.Time{}}
	}
	for id, result := range s.cache {
		// Keep recent expired verdicts as search history, so a long scan
		// does not repeatedly test the same fast but incompatible servers.
		if now.Sub(result.at) >= 10*time.Minute {
			delete(s.cache, id)
		}
	}
	s.switched = map[string]bool{}
}

func (v exitVerdict) fresh(now time.Time) bool {
	age := exitFailureAge
	if v.ok {
		age = exitSuccessAge
	}
	return !v.at.IsZero() && !v.at.After(now) && now.Sub(v.at) < age
}

func (s *poolExitState) failed(id string, now time.Time) bool {
	v := s.cache[id]
	return v.fresh(now) && !v.ok
}

func (s *poolExitState) remember(id string, v exitVerdict) {
	if old := s.cache[id]; old.at.Before(v.at) {
		s.cache[id] = v
	}
}

// Active adapters are discovered through the generated card selectors, not
// merely by the general proxy switch. Inherited routes and per-card overrides
// count too; retained adapters for draining connections do not.
func (p profile) poolExitHops() map[string]string {
	hops := map[string]string{}
	if p.switching != nil || !p.isp.Configured() || p.isp.Generation == "" {
		return hops
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		name := str(object(raw)["name"])
		if hop, proxy := p.dnsHop(name); proxy {
			hops[hop] = ispTag(ispNodePrefix, p.isp.Generation, hop)
		}
	}
	return hops
}

// The normal path check already makes two attempts on the live chain. Use
// those samples while they still refer to the current member and config.
func (c *Controller) cachedExitHealth(w poolWorker, since, now time.Time) sample {
	if since.IsZero() || w.exitTag == "" {
		return sample{}
	}
	file, err := os.Lstat(c.path)
	if err != nil {
		return sample{}
	}
	pc := &c.probes
	pc.mu.Lock()
	defer pc.mu.Unlock()
	var newest sample
	for k, call := range pc.calls {
		if k.tag != w.exitTag || call.epoch != c.probeEpoch.Load() || !sameDNSFile(file, call.file) || call.start.Before(since) {
			continue
		}
		select {
		case <-call.done:
			r := call.result
			if !r.stale && !r.at.After(now) && now.Sub(r.at) < serviceProbeInterval+mainProbeInterval && r.at.After(newest.at) {
				newest = r
			}
		default:
		}
	}
	return newest
}

func (c *Controller) probeExitMembers(ctx context.Context, w poolWorker, ids []string) ([]bool, bool) {
	s := c.exitState(w)
	now := time.Now()
	if now.Before(s.next) || len(ids) == 0 || ctx.Err() != nil {
		return nil, false
	}
	c.mu.Lock()
	stale := w.revision != c.poolRevision
	c.mu.Unlock()
	if stale {
		return nil, false
	}
	before, err := os.Lstat(c.path)
	if err != nil {
		return nil, false
	}
	s.next = now.Add(exitProbeGap)
	s.last[w.key()] = now
	routes, ok := c.memberRoutes(ids)
	if !ok {
		s.next = time.Now()
		return nil, false
	}
	probe := c.probePoolExit
	if probe == nil {
		probe = func(ctx context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error) {
			return checkMemberExits(ctx, routes, exit, nil, nil)
		}
	}
	// A refused server needs both control sites to time out. A shorter limit
	// would leave the whole batch without a verdict.
	probeCtx, cancel := context.WithTimeout(ctx, 19*time.Second)
	defer cancel()
	results, err := probe(probeCtx, routes, s.endpoint)
	c.mu.Lock()
	stale = w.revision != c.poolRevision
	c.mu.Unlock()
	after, _ := os.Lstat(c.path)
	if err != nil || len(results) != len(ids) || stale || !sameDNSFile(before, after) || probeCtx.Err() != nil {
		return nil, false
	}
	at := time.Now()
	for i, id := range ids {
		s.remember(id, exitVerdict{at: at, ok: results[i]})
	}
	return results, true
}

// A real VPN outage may still require the existing recovery path. It must not
// be turned into a ban on the VPN itself just because the external proxy fails.
func confirmedVPNFailure(servers []models.Server) bool {
	return len(servers) != 0 && shownLatency(servers) <= 0 && (xkeen.PingSilent(servers[0]) || servers[0].LoadError != "")
}

func (s *poolExitState) deferExhausted(key, member string, now time.Time) {
	r := s.retry[key]
	if r.member != member {
		r = exitRetry{member: member}
	}
	if now.Before(r.until) {
		return
	}
	r.wait = min(max(30*time.Second, r.wait*2), exitRetryCap)
	r.until = now.Add(r.wait)
	s.retry[key] = r
}

// Normal improvements keep the existing hysteresis as well as a positive
// chain verdict. An active chain failure compares its current member and a
// ranked alternative in one isolated batch. If both fail, neither wins.
func (c *Controller) choosePoolExit(ctx context.Context, w poolWorker, previous poolPin, best string, ids []string, score map[string]int, lookup func(string) []models.Server, now time.Time) (string, bool) {
	if w.exitTag == "" {
		return best, false
	}
	s := c.exitState(w)
	old := previous.member
	if old == "" || !slices.Contains(ids, old) {
		return c.recoverVPNWithExit(ctx, w, best, ids, score, lookup, now), false
	}
	if confirmedVPNFailure(lookup(old)) {
		// The old VPN itself is dead. Prefer a verified complete chain among
		// the working reserves, but allow ordinary VPN recovery if the proxy
		// is globally down. Protected traffic still follows its existing guard.
		return c.recoverVPNWithExit(ctx, w, best, ids, score, lookup, now), false
	}
	health := c.cachedExitHealth(w, previous.memberSince, now)
	if health.state == "ok" {
		s.remember(old, exitVerdict{at: health.at, ok: true})
		delete(s.retry, w.key())
	}
	active := s.cache[old]
	bad := health.state != "ok" && (health.state == "bad" && (!active.ok || !active.at.After(health.at)) ||
		active.fresh(now) && !active.ok || !active.fresh(now))
	if !bad {
		if best == "" || best == old {
			return old, false
		}
		known := s.cache[best]
		if known.fresh(now) {
			if known.ok {
				return best, false
			}
			return old, false
		}
		if result, checked := c.probeExitMembers(ctx, w, []string{best}); checked && result[0] {
			return best, false
		}
		return old, false
	}

	// Do not rotate through a whole pool while a shared exit is unavailable.
	// A negative verdict excludes only this pair and expires automatically.
	if r := s.retry[w.key()]; r.member == old && now.Before(r.until) {
		return old, false
	}
	candidates := s.rankCompatible(ids, old, score, lookup, now)
	if len(candidates) == 0 {
		s.deferExhausted(w.key(), old, now)
		return old, false
	}
	// The active member and the best ranked reserves in one batch: a
	// failing chain is not left in place while reserves are tried one by one.
	if len(candidates) > exitCheckBatch-1 {
		candidates = candidates[:exitCheckBatch-1]
	}
	results, checked := c.probeExitMembers(ctx, w, append([]string{old}, candidates...))
	if !checked {
		return old, false
	}
	if results[0] {
		delete(s.retry, w.key())
		return old, false
	}
	for i, candidate := range candidates {
		if results[i+1] {
			delete(s.retry, w.key())
			return candidate, true
		}
	}
	return old, false
}

func (s *poolExitState) rankCompatible(ids []string, old string, score map[string]int, lookup func(string) []models.Server, now time.Time) []string {
	var candidates []string
	for _, id := range ids {
		if id != old && shownLatency(lookup(id)) > 0 && !s.failed(id, now) {
			candidates = append(candidates, id)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		av, bv := s.cache[a], s.cache[b]
		aGood, bGood := av.ok && av.fresh(now), bv.ok && bv.fresh(now)
		if aGood != bGood {
			return aGood
		}
		// Prefer untested members over previously failed ones during a scan.
		if !aGood && av.at.IsZero() != bv.at.IsZero() {
			return av.at.IsZero()
		}
		if !aGood && !av.at.Equal(bv.at) {
			return av.at.Before(bv.at)
		}
		if score[a] != score[b] {
			return score[a] < score[b]
		}
		return shownLatency(lookup(a)) < shownLatency(lookup(b))
	})
	return candidates
}

func (c *Controller) recoverVPNWithExit(ctx context.Context, w poolWorker, best string, ids []string, score map[string]int, lookup func(string) []models.Server, now time.Time) string {
	s := c.exitState(w)
	candidates := s.rankCompatible(ids, "", score, lookup, now)
	for _, id := range candidates {
		v := s.cache[id]
		if v.fresh(now) && v.ok {
			return id
		}
	}
	if len(candidates) > exitCheckBatch {
		candidates = candidates[:exitCheckBatch]
	}
	if results, checked := c.probeExitMembers(ctx, w, candidates); checked {
		for i, ok := range results {
			if ok {
				return candidates[i]
			}
		}
	}
	return best
}

// The maintenance goroutine owns its working cache. Publish a copy for API
// readers, without sharing maps or performing network tests on page loads.
type poolExitSnapshot struct {
	endpoint xkeen.PoolExit
	cache    map[string]exitVerdict
}

type PoolExitCheck struct {
	OK bool      `json:"ok"`
	At time.Time `json:"checked_at"`
}

// PoolExitView describes the proxy twin of a pool the cards with the proxy
// use (see compatPoolID): the servers it chooses from, how many of them are
// proven with the exit proxy right now, and which one those cards use. It
// does not depend on the main route: with a server pinned there, the cards
// may still take a pool.
type PoolExitView struct {
	Label *ExitProxyLabel `json:"label,omitempty"`
	Pool  string          `json:"pool"`
	// For names the ordinary pool the twin was made from.
	For string `json:"for,omitempty"`
	// Total servers to choose from; Compatible proven now; Checked with a
	// current verdict either way.
	Total      int `json:"total"`
	Compatible int `json:"compatible"`
	Checked    int `json:"checked"`
	// Current is the server in use; Blocked means the cards with the proxy
	// are paused because no server is proven yet.
	Current  string   `json:"current,omitempty"`
	Blocked  bool     `json:"blocked"`
	Reserves []string `json:"reserves"`
}

func (c *Controller) publishPoolExit() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.poolExitPublished = poolExitSnapshot{endpoint: c.poolExit.endpoint, cache: maps.Clone(c.poolExit.cache)}
	devices := map[string]poolExitSnapshot{}
	for card, s := range c.deviceExits.states {
		devices[card] = poolExitSnapshot{endpoint: s.endpoint, cache: maps.Clone(s.cache)}
	}
	// Checks made just before an assignment, not yet taken over by a round.
	for card, seed := range c.deviceExits.published {
		if _, taken := devices[card]; !taken && len(seed.cache) > 0 {
			devices[card] = seed
		}
	}
	c.deviceExits.published = devices
}

// provenMember names the first member with a fresh positive chain check for
// the current exit proxy, or "" when there is none. Called under mu.
func (c *Controller) provenMember(p profile, card string, members []poolMember) string {
	snapshot, exit := c.poolExitPublished, p.isp
	if card != "" {
		exit = p.devices.Endpoints[card].on(ISPSettings{}, card)
		// The common proxy given to a device has been checked already.
		if snapshot.endpoint != exitEndpoint(exit) {
			snapshot = c.deviceExits.published[card]
		}
	}
	if snapshot.endpoint != exitEndpoint(exit) || len(snapshot.cache) == 0 {
		snapshot = c.exitCandidate // checked before this proxy was chosen
	}
	if snapshot.endpoint != exitEndpoint(exit) {
		return ""
	}
	now := time.Now()
	for _, m := range members {
		if v := snapshot.cache[m.key]; v.ok && v.fresh(now) {
			return m.name
		}
	}
	return ""
}

// Called under mu with the current configuration and live selections. A
// service sharing the default pool may require the proxy even when the
// general proxy switch is disabled.
func (c *Controller) poolExitView(p profile, state DefaultRoute, live map[string]selector) *PoolExitView {
	base := p.shownCompatBase(state)
	if base == "" {
		return nil
	}
	twin := nodePrefix + compatPoolID(base)
	var members []string
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		if str(g["name"]) == twin {
			for _, name := range namesOf(g["proxies"]) {
				if id, ok := strings.CutPrefix(name, nodePrefix); ok && validHash(id) {
					members = append(members, id)
				}
			}
		}
	}
	view := &PoolExitView{Label: c.activeExitLabel(p), Pool: compatPoolName, Total: len(members), Reserves: []string{}}
	if pool := p.ownPool(base); pool != nil {
		view.For = pool.Name
	}
	now, selected := live[twin].Now, ""
	view.Blocked = now == "REJECT"
	if id, ok := strings.CutPrefix(now, nodePrefix); ok {
		selected = id
	}
	lookup := c.targetServers().lookup(c.catalog())
	name := func(id string) string {
		for _, s := range lookup(id) {
			if label := publicRouteName(s.Name, nil); label != "" {
				return label
			}
		}
		return ""
	}
	if selected != "" {
		view.Current = name(selected)
	}
	snapshot := c.poolExitPublished
	if snapshot.endpoint != exitEndpoint(p.isp) {
		return view
	}
	at := time.Now()
	var proven []string
	for _, id := range members {
		v := snapshot.cache[id]
		if v.fresh(at) {
			view.Checked++
		}
		if v.ok && v.fresh(at) {
			view.Compatible++
			if id != selected {
				proven = append(proven, id)
			}
		}
	}
	sortByRoute(proven, nil, lookup)
	for _, id := range proven {
		if label := name(id); label != "" && len(view.Reserves) < compatReserves {
			view.Reserves = append(view.Reserves, label)
		}
	}
	return view
}

// shownCompatBase picks the pool whose twin the servers page shows: the pool
// of the main route when it chooses from one, else «Все локации», else the
// first in order. Only a twin the live profile routes cards through counts.
func (p profile) shownCompatBase(state DefaultRoute) string {
	hops := p.poolExitHops()
	var used []string
	for base := range p.compatNeeded() {
		if _, ok := hops[nodePrefix+compatPoolID(base)]; ok {
			used = append(used, base)
		}
	}
	if len(used) == 0 {
		return ""
	}
	slices.Sort(used)
	for _, prefer := range []string{state.ScopeID, allPoolID} {
		if (prefer != state.ScopeID || state.SelectionKind == "auto") && slices.Contains(used, prefer) {
			return prefer
		}
	}
	return used[0]
}
