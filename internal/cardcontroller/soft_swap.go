package cardcontroller

import (
	"context"
	"crypto/sha256"
	"slices"
	"sort"
	"strings"
	"time"

	"xkeen-panel/internal/xkeen"
)

// A subscription refresh can replace the keys of a server, or of the members
// of a pool, while the owner's choice stays the same. The route then gets a
// new worker. Connections that are already open still run through the previous
// worker and leave through the same provider, so they are left alone: closing
// them would interrupt every download and call. A busy pool worker lives as
// long as its connections do. A single reissued server keeps its old grace
// period. Neither kind can reach a direct exit.
//
// Anything the owner changes — another server, another pool, a country
// excluded — is not a reissue and closes the affected connections as before.

const (
	retireFor  = 30 * time.Minute
	retireStep = time.Minute
	maxRetired = 4
)

type retiredWorker struct {
	endpoints map[string]bool   // a shared worker can serve both ISP and ordinary VPN cards
	wrappers  map[string]string // old fallback -> its verified VPN or ISP primary
	deps      []string          // provider profiles reached through this pool
	until     time.Time
}

type deferredSwap struct {
	proposed map[string]retiredWorker
	profile  [32]byte
}

func (*deferredSwap) Error() string {
	return "обновление пула отложено до завершения открытых соединений"
}

func (p profile) hasPoolEndpoint(key string) bool {
	for _, raw := range list(p.doc["proxies"]) {
		if id, ok := strings.CutPrefix(str(object(raw)["name"]), nodePrefix+key+"-"); ok && validHash(id) {
			return true
		}
	}
	return false
}

// replacedWorker names the worker behind a route whose endpoint changed only
// because its keys were reissued. It returns "" for a real change of route.
//
// before and after are the saved choice of the card around the refresh,
// previous and want the proxies its group pointed at. A pool keeps its
// identifier and gets a new worker for its members; a single server is found
// again under its new fingerprint.
func replacedWorker(before, after, previous, want string, pool bool) string {
	if before == "" || after == "" || previous == want ||
		!strings.HasPrefix(previous, nodePrefix) || !strings.HasPrefix(want, nodePrefix) {
		return ""
	}
	if pool {
		prefix := nodePrefix + after + "-"
		worker, found := strings.CutPrefix(previous, prefix)
		if before != after || !found || !validHash(worker) || !strings.HasPrefix(want, prefix) || !validHash(strings.TrimPrefix(want, prefix)) {
			return ""
		}
		return worker
	}
	if before == after || !validHash(before) || !validHash(after) ||
		previous != nodePrefix+before || want != nodePrefix+after {
		return ""
	}
	return before
}

func (p profile) reissuedRoute(prior profile, before, after, previous, want string) string {
	if strings.HasPrefix(previous, ispNodePrefix) || strings.HasPrefix(want, ispNodePrefix) {
		if !strings.HasPrefix(previous, ispNodePrefix) || !strings.HasPrefix(want, ispNodePrefix) || prior.isp.Generation != p.isp.Generation {
			return ""
		}
		prev, next := prior.firstHop(previous), p.firstHop(want)
		if previous != ispTag(ispNodePrefix, prior.isp.Generation, prev) || want != ispTag(ispNodePrefix, p.isp.Generation, next) {
			return ""
		}
		previous, want = prev, next
	}
	return replacedWorker(before, after, previous, want, p.pool(after) != nil)
}

// Only the protected primary of a known fallback can carry over. An old
// DIRECT socket or a bypass of the ISP is never grandfathered in.
func (p profile) routePrimary(service, tag string) string {
	if !strings.HasPrefix(tag, failoverPrefix) && !strings.HasPrefix(tag, ispFallbackPrefix) {
		return tag
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		if str(g["name"]) != tag || str(g["type"]) != "fallback" {
			continue
		}
		nodes := namesOf(g["proxies"])
		if len(nodes) == 2 && (nodes[1] == "DIRECT" && failoverName(service, nodes[0]) == tag ||
			strings.HasPrefix(nodes[0], ispNodePrefix) && nodes[1] == p.firstHop(nodes[0]) && ispTag(ispFallbackPrefix, nodes[0], nodes[1]) == tag) {
			return nodes[0]
		}
	}
	return ""
}

func (p profile) swap(prior profile, chosen map[string]string, service, previous, want string) (worker, primary string) {
	if previous == want || p.switching != nil || p.isp.Vacant {
		return "", ""
	}
	for _, prefix := range []string{failoverPrefix, ispFallbackPrefix} {
		if strings.HasPrefix(previous, prefix) != strings.HasPrefix(want, prefix) {
			return "", ""
		}
	}
	before, after := chosen[service], p.assigned[service]
	if before == "" && after == "" {
		before, after = chosen[defaultID], p.assigned[defaultID]
	}
	primary = prior.routePrimary(service, previous)
	return p.reissuedRoute(prior, before, after, primary, p.routePrimary(service, want)), primary
}

func (c *Controller) retainRoute(p, prior profile, chosen map[string]string, service, previous, want string) bool {
	id, primary := p.swap(prior, chosen, service, previous, want)
	if id == "" {
		return false
	}
	c.retire(id, primary)
	item := c.retired[id]
	if primary != previous {
		if item.wrappers == nil {
			item.wrappers = map[string]string{}
		}
		item.wrappers[previous] = primary
	}
	if key := p.assigned[service]; p.pool(key) != nil || key == "" && p.pool(p.assigned[defaultID]) != nil {
		item.until = time.Time{}
		item.deps = c.poolDeps[id]
	}
	c.retired[id] = item
	return true
}

// Under memory pressure defer the next automatic reload instead of evicting
// a worker carrying a call. Shared routes count once, idle workers don't count.
func (c *Controller) blockedSwap(ctx context.Context, p, prior profile, chosen, expected map[string]string, live map[string]selector) *deferredSwap {
	proposed := map[string]retiredWorker{}
	for name, want := range expected {
		service, ok := strings.CutPrefix(name, cardPrefix)
		if !ok || live[name].Now == "" || live[name].Now == want {
			continue
		}
		id, primary := p.swap(prior, chosen, strings.TrimSuffix(service, "-inherited"), live[name].Now, want)
		if id != "" {
			addEndpoint(proposed, id, primary)
		}
	}
	if len(proposed) == 0 || len(proposed)+len(c.retired) <= maxRetired {
		return nil
	}
	chains, known := c.openChains(ctx, p.api)
	keep := map[string]bool{}
	for _, id := range c.stillUsed(chains, known, time.Now()) {
		keep[id] = true
	}
	wait := &deferredSwap{proposed: proposed, profile: sha256.Sum256(p.raw)}
	if wait.fits(c.retired, chains, known, time.Now()) {
		return nil
	}
	if len(c.pending) == 0 && known && c.liveWorkers == nil {
		// A full drain list can prevent the first commit after a restart.
		// Keep every worker referenced by disk, the live core or a flow.
		// Never infer that other kinds of worker are idle before a commit.
		protect := func(name string) {
			parts := strings.Split(strings.TrimPrefix(name, nodePrefix), "-")
			if strings.HasPrefix(name, nodePrefix) && len(parts) == 2 && validHash(parts[0]) && validHash(parts[1]) {
				keep[parts[1]] = true
			}
		}
		for _, node := range list(prior.doc["proxies"]) {
			protect(str(object(node)["name"]))
		}
		for name := range live {
			protect(name)
		}
		for _, chain := range chains {
			for _, hop := range chain {
				protect(hop)
			}
		}
		if err := xkeen.PruneIdleCardPools(c.rt, keep); err != nil {
			c.panelLog("Не удалось освободить ресурсы неиспользуемых пулов. Причина — %s", poolUpdateReason(err))
		}
	} else if c.liveWorkers != nil && len(c.pending) == 0 && known {
		for id := range c.liveWorkers {
			keep[id] = true
		}
		_ = xkeen.PruneCardProxies(c.rt, keep)
	}
	return wait
}

// Check both existing and proposed workers. The currently selected pool can
// also become idle, making a swap possible with all four old slots occupied.
func (w *deferredSwap) fits(retired map[string]retiredWorker, chains [][]string, known bool, now time.Time) bool {
	busy := 0
	for id, item := range retired {
		if (item.until.IsZero() || now.Before(item.until)) && (!known || item.used(chains)) {
			busy++
		} else if next, ok := w.proposed[id]; ok && (!known || next.used(chains)) {
			busy++
		}
	}
	for id, item := range w.proposed {
		if _, exists := retired[id]; !exists && (!known || item.used(chains)) {
			busy++
		}
	}
	return busy <= maxRetired
}

func addEndpoint(workers map[string]retiredWorker, worker, endpoint string) {
	item := workers[worker]
	if item.endpoints == nil {
		item.endpoints = map[string]bool{}
	}
	item.endpoints[endpoint] = true
	workers[worker] = item
}

// retire keeps a replaced worker for the connections still using it.
// The caller holds c.mu.
func (c *Controller) retire(worker, endpoint string) {
	if c.retired == nil {
		c.retired = map[string]retiredWorker{}
	}
	if _, exists := c.retired[worker]; !exists {
		c.retired[worker] = retiredWorker{until: time.Now().Add(retireFor)}
	}
	addEndpoint(c.retired, worker, endpoint)
	if !c.retireSweep {
		c.retireSweep = true
		time.AfterFunc(retireStep, c.sweepRetired)
	}
}

func (item retiredWorker) used(chains [][]string) bool {
	for _, chain := range chains {
		if slices.ContainsFunc(chain, func(hop string) bool { return item.endpoints[hop] }) {
			return true
		}
	}
	return false
}

func (c *Controller) retainedPrimary(chain []string, wrapper string) bool {
	for _, item := range c.retired {
		if primary := item.wrappers[wrapper]; primary != "" && slices.Contains(chain, primary) && !slices.Contains(chain, "DIRECT") {
			return true
		}
	}
	return false
}

// stillUsed drops the retired workers that no open connection needs any more
// and returns the rest. The caller holds c.mu.
func (c *Controller) stillUsed(chains [][]string, known bool, now time.Time) []string {
	var kept []string
	for id, item := range c.retired {
		if known && !item.used(chains) || !item.until.IsZero() && !now.Before(item.until) {
			delete(c.retired, id)
			continue
		}
		kept = append(kept, id)
		kept = append(kept, item.deps...)
	}
	sort.Strings(kept)
	return kept
}

func (c *Controller) openChains(ctx context.Context, api coreAPI) ([][]string, bool) {
	var snapshot struct{ Connections []connectionTracker }
	if err := api.request(ctx, "GET", "/connections", nil, &snapshot); err != nil {
		return nil, false
	}
	chains := make([][]string, 0, len(snapshot.Connections))
	for _, flow := range snapshot.Connections {
		chains = append(chains, flow.Chains)
	}
	return chains, true
}

// sweepRetired stops the retired workers nobody uses, once a minute while any remain.
func (c *Controller) sweepRetired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.retireSweep = false
	if len(c.retired) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	before := len(c.retired)
	if p, err := c.read(); err == nil {
		chains, known := c.openChains(ctx, p.api)
		kept := c.stillUsed(chains, known, time.Now())
		// The live set is known only after a completed reload; until then
		// nothing is stopped.
		if len(c.retired) != before && c.liveWorkers != nil && len(c.pending) == 0 {
			keep := map[string]bool{}
			for id := range c.liveWorkers {
				keep[id] = true
			}
			for _, id := range kept {
				keep[id] = true
			}
			_ = xkeen.PruneCardProxies(c.rt, keep)
		}
	}
	if len(c.retired) > 0 {
		c.retireSweep = true
		time.AfterFunc(retireStep, c.sweepRetired)
	}
}
