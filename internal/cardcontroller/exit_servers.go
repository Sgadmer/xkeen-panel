package cardcontroller

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"xkeen-panel/internal/xkeen"
)

const (
	exitSearchTime = 45 * time.Second
	// exitSearchEnough working servers end a search early: the current one
	// and a reserve.
	exitSearchEnough = 2
)

// ExitServers is the result of looking for VPN servers that work with a proxy.
type ExitServers struct {
	Found   int `json:"found"`
	Checked int `json:"checked"`
	Total   int `json:"total"`
}

// ExitProxyCardServers looks for VPN servers that work with a saved proxy. It
// changes no route: each check goes through the server's own entrance.
func (c *Controller) ExitProxyCardServers(ctx context.Context, id string) (ExitServers, error) {
	c.mu.Lock()
	p, _, card, err := c.savedExitCard(id)
	c.mu.Unlock()
	if err != nil {
		return ExitServers{}, err
	}
	return c.findExitServers(ctx, p, exitEndpoint(card.Endpoint.on(ISPSettings{}, card.ID)))
}

// findExitServers remembers what it finds, so the replacement that follows
// starts on a server proven with the new proxy.
func (c *Controller) findExitServers(ctx context.Context, p profile, exit xkeen.PoolExit) (ExitServers, error) {
	routes := p.routeListeners()
	ids := p.exitServerIDs(routes)
	result := ExitServers{Total: len(ids)}
	if len(ids) == 0 {
		return result, errors.New("для проверки прокси нужен работающий VPN-сервер")
	}
	if c.catalog != nil {
		sortByRoute(ids, nil, c.targetServers().lookup(c.catalog()))
	}
	c.mu.Lock()
	found := poolExitSnapshot{endpoint: exit, cache: map[string]exitVerdict{}}
	if c.exitCandidate.endpoint == exit {
		found.cache = maps.Clone(c.exitCandidate.cache)
	}
	c.mu.Unlock()
	now := time.Now()
	var untested []string
	for _, id := range ids {
		switch v := found.cache[id]; {
		case !v.fresh(now):
			untested = append(untested, id)
		case v.ok:
			result.Found++
			fallthrough
		default:
			result.Checked++
		}
	}
	ctx, cancel := context.WithTimeout(ctx, exitSearchTime)
	defer cancel()
	for batch := range slices.Chunk(untested, exitCheckBatch) {
		if result.Found >= exitSearchEnough || ctx.Err() != nil {
			break
		}
		results, err := c.checkExitBatch(ctx, routes, batch, exit)
		if err != nil {
			break
		}
		for i, id := range batch {
			found.cache[id] = exitVerdict{at: time.Now(), ok: results[i]}
			result.Checked++
			if results[i] {
				result.Found++
			}
		}
	}
	c.mu.Lock()
	c.exitCandidate = found
	c.mu.Unlock()
	return result, nil
}

// provenCandidate: a server was seen working with this proxy a moment ago.
// Called under mu.
func (c *Controller) provenCandidate(exit xkeen.PoolExit) bool {
	if c.exitCandidate.endpoint != exit {
		return false
	}
	now := time.Now()
	for _, v := range c.exitCandidate.cache {
		if v.ok && v.fresh(now) {
			return true
		}
	}
	return false
}

func (c *Controller) checkExitBatch(ctx context.Context, routes map[string]routeListener, ids []string, exit xkeen.PoolExit) ([]bool, error) {
	hops := make([]routeListener, len(ids))
	for i, id := range ids {
		hops[i] = routes[nodePrefix+id]
	}
	probe := c.probePoolExit
	if probe == nil {
		probe = func(ctx context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error) {
			return checkMemberExits(ctx, routes, exit, nil, nil)
		}
	}
	results, err := probe(ctx, hops, exit)
	if err == nil && len(results) != len(ids) {
		err = errors.New("неполный ответ проверки")
	}
	return results, err
}

// exitServerIDs lists the VPN servers the routes with the proxy may use:
// members of their pools and servers chosen by hand.
func (p profile) exitServerIDs(routes map[string]routeListener) []string {
	groups := map[string][]string{}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		groups[str(g["name"])] = namesOf(g["proxies"])
	}
	var ids []string
	add := func(name string) {
		if id, ok := strings.CutPrefix(name, nodePrefix); ok && validHash(id) && routes[name].valid() && !slices.Contains(ids, id) && groups[name] == nil {
			ids = append(ids, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.assigned)) {
		key := p.assigned[id]
		covered := p.ispCovers(id)
		if id == defaultID {
			covered = p.ispCovers("native")
		}
		if !covered || !validHash(key) {
			continue
		}
		for _, group := range []string{nodePrefix + compatPoolID(key), nodePrefix + key} {
			for _, name := range groups[group] {
				add(name)
			}
		}
		add(nodePrefix + key)
	}
	if len(ids) == 0 {
		// The routes are held during a switch: any server of the panel will do.
		for _, name := range slices.Sorted(maps.Keys(routes)) {
			add(name)
		}
	}
	return ids
}
