package cardcontroller

import (
	"context"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

type ServiceRouteHealth = models.ServiceRouteHealth

// ProbeServiceRoutes checks every distinct VPN route the cards use now, once
// per route and the way ProbeDefault checks the default one: a URL test
// through the card's own proxy in Mihomo. A route the default route shares is
// left out, its check already covers it. Controller errors yield no results:
// they say nothing about the routes themselves.
func (c *Controller) ProbeServiceRoutes(ctx context.Context, checkURL string) []ServiceRouteHealth {
	c.mu.Lock()
	before, _ := os.Lstat(c.path)
	p, err := c.read()
	c.mu.Unlock()
	var live map[string]selector
	if err == nil {
		live, err = p.api.selectors(ctx)
	}
	skip := ""
	if err == nil {
		c.mu.Lock()
		skip = c.defaultRoute(p, live).probeTarget
		c.mu.Unlock()
	}
	if err != nil {
		return nil
	}
	routes := map[string]*ServiceRouteHealth{}
	order := []string{}
	add := func(endpoint, label string, pool bool) {
		if !strings.HasPrefix(endpoint, nodePrefix) || endpoint == skip || !isLeaf(live[endpoint]) {
			return
		}
		route := routes[endpoint]
		if route == nil {
			route = &ServiceRouteHealth{Pool: pool, Latency: -1}
			routes[endpoint] = route
			order = append(order, endpoint)
		}
		route.Services = append(route.Services, label)
	}
	for service, key := range p.assigned {
		if service == defaultID || key == directTarget {
			continue
		}
		endpoint := live[cardPrefix+service].Now
		if strings.HasPrefix(endpoint, ispFallbackPrefix) && len(live[endpoint].All) == 2 {
			// Always test the ISP leg so that a healthy reserve cannot mask
			// a broken relay. The ordinary pool checks cover the first hop.
			endpoint = live[endpoint].All[0]
		}
		label := serviceTitle(service)
		if strings.HasPrefix(endpoint, ispNodePrefix) {
			// Only the independent first-hop check is allowed to schedule
			// pool recovery. Invalid ISP credentials affect the chain alone.
			add(endpoint, label+" (VPN + Proxy)", false)
			endpoint = p.firstHop(endpoint)
		}
		add(endpoint, label, p.pool(key) != nil)
	}
	// An unassigned card can still explicitly require the default pool's
	// exit proxy. Cover that actual leaf too, sharing its cached probe with
	// every other card on the same chain.
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := str(object(raw)["name"])
		id, inherited := strings.CutSuffix(strings.TrimPrefix(group, cardPrefix), "-inherited")
		if !inherited || !strings.HasPrefix(group, cardPrefix) || !knownCard(id) {
			continue
		}
		hop, proxy := p.dnsHop(group)
		if !proxy {
			continue
		}
		exit := ispTag(ispNodePrefix, p.isp.Generation, hop)
		if p.routePrimary(id, live[group].Now) != exit {
			continue
		}
		label := serviceTitle(id)
		add(exit, label+" (VPN + Proxy)", false)
		add(hop, label, p.pool(p.assigned[defaultID]) != nil)
	}
	sort.Strings(order)
	results := make([]ServiceRouteHealth, len(order))
	pair := p.pathTargets(live)
	var wg sync.WaitGroup
	for i, endpoint := range order {
		wg.Add(1)
		go func(i int, endpoint string) {
			defer wg.Done()
			route := *routes[endpoint]
			sort.Strings(route.Services)
			interval := serviceProbeInterval
			if endpoint == pair.vpn || endpoint == pair.exit || endpoint == pair.exitHop {
				interval = mainProbeInterval
			}
			result := c.measured(ctx, p.api, endpoint, checkURL, interval, before)
			if result.state == "unknown" {
				route.Unknown = true
				results[i] = route
				return
			}
			route.OK, route.Latency = result.state == "ok", result.ms
			if !route.OK && route.Pool && time.Since(result.at) < mainProbeInterval {
				c.requestReserve(endpoint)
			}
			results[i] = route
		}(i, endpoint)
	}
	wg.Wait()
	real := results[:0]
	for _, route := range results {
		if len(route.Services) > 0 {
			real = append(real, route)
		}
	}
	return real
}

func serviceTitle(id string) string {
	if name := groupNames[id]; name != "" {
		return name
	}
	for _, service := range xkeen.CustomServices() {
		if service.ID == id {
			return service.Name
		}
	}
	return id
}
