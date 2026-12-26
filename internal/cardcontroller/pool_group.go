package cardcontroller

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// A pool is a select group of the core. Its members are the servers' own
// nodes, the same nodes a card gets when it chooses one server. The panel
// picks the member through the core's API; the core checks every member
// itself and leaves connections already open on the member they started on.

// poolMembers builds the core node of every pool member. poolNodes already
// left out what the core cannot carry exactly; this is the last guard.
func (c *Controller) poolMembers(servers []models.Server) []poolMember {
	out := make([]poolMember, 0, len(servers))
	for _, s := range servers {
		id := xkeen.ServiceTargetID(s)
		if id == "" {
			continue
		}
		node, err := c.convert(s, nodePrefix+id)
		if err != nil {
			continue
		}
		out = append(out, poolMember{key: id, name: nodePrefix + id, node: node})
	}
	return out
}

// coreCarries reports whether the core can carry the server exactly as the
// subscription describes it. A server it cannot carry never takes a place in
// a pool: the next server takes it instead.
func (c *Controller) coreCarries(s models.Server, id string) bool {
	c.carryMu.Lock()
	defer c.carryMu.Unlock()
	if ok, known := c.carries[id]; known {
		return ok
	}
	if c.carries == nil || len(c.carries) > 4096 {
		c.carries = map[string]bool{}
	}
	_, err := c.convert(s, nodePrefix+id)
	c.carries[id] = err == nil
	return err == nil
}

// coreProxy is what the core reports about a proxy or a group.
type coreProxy struct {
	Type  string
	Now   string
	All   []string
	Extra map[string]struct {
		Alive   bool
		History []struct {
			Time  time.Time
			Delay int
		}
	}
}

var errPoolGroup = errors.New("группа пула не найдена в ядре")

// poolProbeURL is what every pool group checks its members with. Tests point
// it at a local server so they never reach the internet.
var poolProbeURL = xkeen.PoolProbeURL

// poolGroupInterval is how often, in seconds, the core checks each pool
// member itself. Two missed checks replace a member, so a dead server leaves
// the pool within about two minutes.
const poolGroupInterval = 60

// poolState reads a pool group: the member it uses now and what the core's
// own check measured for every member (milliseconds, -1 for no answer).
func (a coreAPI) poolState(ctx context.Context, group string) (string, map[string]xkeen.PoolObservation, error) {
	var resp struct{ Proxies map[string]coreProxy }
	if err := a.request(ctx, "GET", "/proxies", nil, &resp); err != nil {
		return "", nil, err
	}
	g, ok := resp.Proxies[group]
	if !ok || !strings.EqualFold(g.Type, "selector") {
		return "", nil, errPoolGroup
	}
	observed := map[string]xkeen.PoolObservation{}
	for _, name := range g.All {
		id, ok := strings.CutPrefix(name, nodePrefix)
		if !ok || !validHash(id) {
			continue
		}
		o := xkeen.PoolObservation{Delay: -1}
		check := resp.Proxies[name].Extra[poolProbeURL]
		if n := len(check.History); n > 0 {
			last := check.History[n-1]
			o.Tried = last.Time
			switch {
			case last.Delay > 0:
				o.Delay = last.Delay
			case check.Alive:
				o.Delay = 1 // answered within the first millisecond
			}
		}
		observed[id] = o
	}
	current, _ := strings.CutPrefix(g.Now, nodePrefix)
	if _, ok := observed[current]; !ok {
		current = ""
	}
	return current, observed, nil
}

// selectPoolMember makes new connections of the pool use member. Open
// connections stay on the member they started on.
func (a coreAPI) selectPoolMember(ctx context.Context, group, member string) error {
	name := nodePrefix + member
	if member == compatBlock {
		name = "REJECT" // a proxy twin pauses its cards
	}
	return a.request(ctx, "PUT", "/proxies/"+url.PathEscape(group), map[string]string{"name": name}, nil)
}

// memberRoutes returns the entrances of the given members, in order. It
// fails when any member has none: then nothing about them is decided.
func (c *Controller) memberRoutes(ids []string) ([]routeListener, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]routeListener, 0, len(ids))
	for _, id := range ids {
		l, ok := c.poolRoutes[nodePrefix+id]
		if !ok {
			return nil, false
		}
		out = append(out, l)
	}
	return out, len(out) > 0
}

// routeEndpoint reports a card endpoint the panel can measure: a server node,
// or a pool group of the panel whose live choice is a server node.
func (p profile) routeEndpoint(name string, live map[string]selector) bool {
	if isLeaf(live[name]) {
		return true
	}
	id, ok := strings.CutPrefix(name, nodePrefix)
	g := live[name]
	return ok && p.pool(id) != nil && strings.EqualFold(g.Type, "selector") &&
		strings.HasPrefix(g.Now, nodePrefix) && isLeaf(live[g.Now])
}

// convert turns a server into the core's node, with the built-in converter
// unless a test gave another.
func (c *Controller) convert(s models.Server, name string) (map[string]interface{}, error) {
	if c.node == nil {
		return xkeen.MihomoProxy(s, name)
	}
	return c.node(s, name)
}
