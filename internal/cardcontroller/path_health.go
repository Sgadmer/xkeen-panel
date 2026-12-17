package cardcontroller

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// Probe one VPN and its full exit chain together. Prefer the default route,
// then an explicitly protected card. ProbeServiceRoutes covers other cards.
// Never send a test to a group that might fall back to DIRECT.
type probePair struct {
	vpn, exit    string
	enabled, dns bool
}

func (p profile) pathTargets(live map[string]selector) probePair {
	pair := probePair{dns: p.doc[lanDNSKey] != nil}
	if p.switching != nil {
		pair.enabled = true
		return pair
	}
	ids := []string{defaultID}
	for id := range p.assigned {
		if id != defaultID {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids[1:])
	for _, id := range ids {
		if p.assigned[id] == directTarget {
			continue
		}
		tag := cardPrefix + id
		required := p.ispCovers(id)
		pair.enabled = pair.enabled || required
		hop, proxy := p.dnsHop(tag)
		if hop == "" || hop == dnsLocal || !isLeaf(live[hop]) || proxy != required {
			continue
		}
		primary := p.routePrimary(id, live[tag].Now)
		if proxy {
			if primary != ispTag(ispNodePrefix, p.isp.Generation, hop) || !isLeaf(live[primary]) {
				continue
			}
			pair.vpn, pair.exit = hop, primary
			break
		}
		if pair.vpn == "" && primary == hop {
			pair.vpn = hop
		}
	}
	return pair
}
func isLeaf(s selector) bool {
	if s.Now != "" || len(s.All) > 0 {
		return false
	}
	switch strings.ToLower(s.Type) {
	case "", "direct", "reject", "rejectdrop", "pass", "compatible", "selector", "fallback", "urltest", "loadbalance", "relay":
		return false
	}
	return true
}

type sample struct {
	state string
	ms    int
	stale bool
}

func testPath(ctx context.Context, a coreAPI, tag, checkURL string) sample {
	if tag == "" || checkURL == "" {
		return sample{state: "unknown"}
	}
	path := "/proxies/" + url.PathEscape(tag) + "/delay?timeout=5000&url=" + url.QueryEscape(checkURL)
	var result struct{ Delay int }
	err := a.request(ctx, http.MethodGet, path, nil, &result)
	if err == nil && result.Delay > 0 {
		return sample{state: "ok", ms: result.Delay}
	}
	var status apiResponseError
	if errors.As(err, &status) {
		if status == 503 || status == 504 {
			return sample{state: "bad"}
		}
		if status == 404 {
			return sample{stale: true}
		}
	}
	return sample{state: "unknown"}
}

func (c *Controller) measurePaths(parent context.Context, checkURL string) map[string]sample {
	unknown := map[string]sample{"vpn": {state: "unknown"}, "proxy": {state: "unknown"}, "dns": {state: "unknown"}}
	for range 2 {
		if parent.Err() != nil || xkeen.IsRestarting() {
			return unknown
		}
		// No controller mutex across network I/O. Detect atomic file changes
		// and re-resolve selectors instead of reporting obsolete worker IDs.
		before, err := os.Lstat(c.path)
		if err != nil {
			return unknown
		}
		c.mu.Lock()
		p, err := c.read()
		c.mu.Unlock()
		if err != nil {
			return unknown
		}
		live, err := p.api.selectors(parent)
		if err != nil || !p.api.ruleMode(parent) {
			return unknown
		}
		pair := p.pathTargets(live)
		var vpn, exit, dns sample
		var wg sync.WaitGroup
		wg.Go(func() { vpn = testPath(parent, p.api, pair.vpn, checkURL) })
		if pair.enabled {
			wg.Go(func() { exit = testPath(parent, p.api, pair.exit, checkURL) })
		}
		if pair.dns {
			wg.Go(func() {
				start := time.Now()
				dns.state = "bad"
				if srv := c.lanDNS.server.Load(); srv != nil {
					checked, ok := srv.Probe(parent, c.dnsProbeName())
					if !checked {
						dns.state = "unknown"
					} else if ok {
						dns = sample{state: "ok", ms: max(1, int(time.Since(start).Milliseconds()))}
					}
				}
			})
		}
		wg.Wait()
		after, _ := os.Lstat(c.path)
		if vpn.stale || exit.stale || !sameDNSFile(before, after) {
			continue
		}
		if xkeen.IsRestarting() || parent.Err() != nil {
			return unknown
		}
		if exit.state == "bad" && vpn.state != "ok" {
			exit.state = "unknown"
		}
		result := map[string]sample{"vpn": vpn}
		if pair.enabled {
			result["proxy"] = exit
		}
		if pair.dns {
			result["dns"] = dns
		}
		return result
	}
	return unknown
}

var pathTitles = map[string]string{"vpn": "VPN", "proxy": "VPN с выходным прокси", "dns": "Защищённый DNS"}

func (c *Controller) pathChanges(states map[string]models.PathHealth, results map[string]sample, now time.Time) []models.PathHealth {
	var rows []models.PathHealth
	for _, id := range []string{"vpn", "proxy", "dns"} {
		result, ok := results[id]
		if !ok {
			delete(states, id)
			continue
		}
		row := states[id]
		row.ID, row.State, row.Latency, row.Checked = id, result.state, result.ms, now
		if result.state == "bad" && row.Since == nil {
			row.Since = &now
			c.panelLog("%s. Первая неудачная проверка%s", pathTitles[id], c.nearby(now))
		}
		if result.state == "ok" && row.Since != nil {
			c.panelLog("%s. Связь восстановлена. Между проверками %s", pathTitles[id], now.Sub(*row.Since).Round(time.Second))
			row.Recovered = &now
			row.Since = nil
		}
		states[id] = row
		rows = append(rows, row)
	}
	return rows
}

func (c *Controller) RunPathHealth(ctx context.Context, checkURL string, publish func([]models.PathHealth)) {
	states := map[string]models.PathHealth{}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	go c.watchDNSOutcomes(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-ticker.C:
		}
		sub, cancel := context.WithTimeout(ctx, 14*time.Second)
		results := c.measurePaths(sub, checkURL)
		cancel()
		if ctx.Err() != nil {
			return
		}
		publish(c.pathChanges(states, results, time.Now()))
	}
}
