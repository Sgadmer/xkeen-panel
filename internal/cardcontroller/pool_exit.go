package cardcontroller

import (
	"context"
	"errors"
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
	s := &c.poolExit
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
	probe := c.probePoolExit
	if probe == nil {
		probe = xkeen.CheckPoolExitPaths
	}
	probeCtx, cancel := context.WithTimeout(ctx, 19*time.Second)
	defer cancel()
	results, err := probe(probeCtx, c.rt, w.id, w.port, ids, s.endpoint)
	if errors.Is(err, xkeen.ErrPoolUDPBusy) {
		// A busy shared test slot is not a network attempt. Let the next
		// maintenance round try again without a full probe cooldown.
		s.next = time.Now()
	}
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
	r.wait = min(max(30*time.Second, r.wait*2), 5*time.Minute)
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
	s := &c.poolExit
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
	candidate := candidates[0]
	results, checked := c.probeExitMembers(ctx, w, []string{old, candidate})
	if !checked {
		return old, false
	}
	if results[0] {
		delete(s.retry, w.key())
		return old, false
	}
	if results[1] {
		delete(s.retry, w.key())
		return candidate, true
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
	s := &c.poolExit
	candidates := s.rankCompatible(ids, "", score, lookup, now)
	for _, id := range candidates {
		v := s.cache[id]
		if v.fresh(now) && v.ok {
			return id
		}
	}
	if len(candidates) > xkeen.PoolExitBatch {
		candidates = candidates[:xkeen.PoolExitBatch]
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

type PoolExitView struct {
	Label  *ExitProxyLabel          `json:"label,omitempty"`
	Checks map[string]PoolExitCheck `json:"checks"`
}

func (c *Controller) publishPoolExit() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.poolExitPublished = poolExitSnapshot{endpoint: c.poolExit.endpoint, cache: maps.Clone(c.poolExit.cache)}
}

// Called under mu with the current configuration. A service sharing the default
// pool may require the proxy even when the general proxy switch is disabled.
func (c *Controller) poolExitView(p profile, state DefaultRoute) *PoolExitView {
	if state.SelectionKind != "auto" || state.ScopeID == "" {
		return nil
	}
	prefix := nodePrefix + state.ScopeID + "-"
	usesProxy := false
	for hop := range p.poolExitHops() {
		if strings.HasPrefix(hop, prefix) {
			usesProxy = true
			break
		}
	}
	if !usesProxy {
		return nil
	}
	view := &PoolExitView{Label: c.activeExitLabel(p), Checks: map[string]PoolExitCheck{}}
	snapshot := c.poolExitPublished
	if snapshot.endpoint != exitEndpoint(p.isp) {
		return view
	}
	now := time.Now()
	for _, node := range state.Nodes {
		v := snapshot.cache[node.Tag]
		if v.fresh(now) {
			view.Checks[node.Tag] = PoolExitCheck{OK: v.ok, At: v.at}
		}
	}
	return view
}
