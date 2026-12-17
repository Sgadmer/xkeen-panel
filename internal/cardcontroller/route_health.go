package cardcontroller

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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
	p, err := c.read()
	var live map[string]selector
	if err == nil {
		live, err = p.api.selectors(ctx)
	}
	skip := ""
	if err == nil {
		skip = c.defaultRoute(p, live).probeTarget
	}
	c.mu.Unlock()
	if err != nil {
		return nil
	}
	routes := map[string]*ServiceRouteHealth{}
	order := []string{}
	add := func(endpoint, label string, pool bool) {
		if !strings.HasPrefix(endpoint, nodePrefix) || endpoint == skip {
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
			add(endpoint, label+" (выходной прокси)", false)
			endpoint = p.firstHop(endpoint)
		}
		add(endpoint, label, p.pool(key) != nil)
	}
	sort.Strings(order)
	results := make([]ServiceRouteHealth, len(order))
	var wg sync.WaitGroup
	for i, endpoint := range order {
		wg.Add(1)
		go func(i int, endpoint string) {
			defer wg.Done()
			route := *routes[endpoint]
			sort.Strings(route.Services)
			path := "/proxies/" + url.PathEscape(endpoint) + "/delay?timeout=8000&url=" + url.QueryEscape(checkURL)
			for attempt := 0; attempt < 2 && !route.OK; attempt++ {
				// A miss during a reload of Mihomo fails at once; the second
				// try waits for the reload to finish instead of failing too.
				if attempt > 0 {
					select {
					case <-ctx.Done():
						results[i] = route
						return
					case <-time.After(3 * time.Second):
					}
				}
				var result struct{ Delay int }
				err := p.api.request(ctx, "GET", path, nil, &result)
				var status apiResponseError
				if err != nil && (!errors.As(err, &status) || status != http.StatusServiceUnavailable && status != http.StatusGatewayTimeout) {
					// A controller error or retired worker is not an outage.
					// Do not advance the watchdog's pool recovery counter.
					results[i] = ServiceRouteHealth{}
					return
				}
				if err == nil && result.Delay > 0 {
					route.OK, route.Latency = true, result.Delay
				}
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
