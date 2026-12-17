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

// Probe one VPN and its full exit chain together. Prefer the default route,
// then an explicitly protected card. ProbeServiceRoutes covers other cards.
// Never send a test to a group that might fall back to DIRECT.
type probePair struct {
	vpn, exit, exitHop string
	enabled, dns       bool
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
			if id == defaultID || p.assigned[defaultID] == "" || p.assigned[defaultID] == directTarget {
				if pair.vpn == "" {
					pair.vpn = hop
				}
			}
			pair.exitHop, pair.exit = hop, primary
			break
		}
		if pair.vpn == "" && primary == hop && (id == defaultID || p.assigned[defaultID] == "" || p.assigned[defaultID] == directTarget) {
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
	reason string
	at     time.Time
	state  string
	ms     int
	stale  bool
}

func (c *Controller) measurePaths(parent context.Context, checkURL string) map[string]sample {
	unknown := map[string]sample{"vpn": {state: "unknown", reason: "Нет данных от локального API ядра"}}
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
		var vpn, first, exit, dns, rules sample
		managed := p.doc[lanDNSKey] != nil

		var wg sync.WaitGroup
		if managed {
			wg.Go(func() {
				rules = sample{state: "unknown", reason: "Нет данных от API ядра"}
				active, e := p.api.rules(parent)
				if e != nil {
					return
				}
				rules.state = "bad"
				rules.reason = "Активные правила отличаются от профиля"
				if activeRulesMatch(active, p.doc) {
					rules.state = "ok"
					rules.reason = "Правила маршрутов найдены"
				}
				if policy, e := readKillSwitch(p.doc); e == nil {
					if policy.Enabled {
						rules.reason += " · Kill switch включён"
					} else {
						rules.reason += " · общий Kill switch выключен"
					}
				}
				rules.at = time.Now()
			})
		}
		wg.Go(func() { vpn = c.measured(parent, p.api, pair.vpn, checkURL, mainProbeInterval, before) })
		if pair.enabled {
			wg.Go(func() { exit = c.measured(parent, p.api, pair.exit, checkURL, mainProbeInterval, before) })
			if pair.exitHop != pair.vpn {
				wg.Go(func() { first = c.measured(parent, p.api, pair.exitHop, checkURL, mainProbeInterval, before) })
			}
		}
		if pair.dns {
			wg.Go(func() {
				start := time.Now()
				dns = sample{state: "unknown", reason: "Служба DNS недоступна"}
				if srv := c.lanDNS.server.Load(); srv != nil {
					for _, name := range []string{c.dnsProbeName(), secondDNSName(c.dnsProbeName())} {
						checked, ok, busy := srv.CheckProbe(parent, name)
						if busy {
							dns = sample{state: "unknown", reason: "Очередь DNS занята"}
							break
						}
						if !checked {
							dns = sample{state: "unknown", reason: "Нет защищённого пути для проверки"}
							break
						}
						if ok {
							dns = sample{state: "ok", ms: max(1, int(time.Since(start).Milliseconds()))}
							break
						}
						dns = sample{state: "bad", reason: "DNS не ответил на две проверки"}
					}
				}
				dns.at = time.Now()
			})
		}
		wg.Wait()
		after, _ := os.Lstat(c.path)
		if vpn.stale || first.stale || exit.stale || !sameDNSFile(before, after) {
			continue
		}
		if xkeen.IsRestarting() || parent.Err() != nil {
			return unknown
		}
		if pair.exitHop == pair.vpn {
			first = vpn
		}
		if exit.state == "bad" && first.state != "ok" {
			exit.state = "unknown"
			exit.reason = "Первый участок маршрута не подтверждён"
		}
		result := map[string]sample{"vpn": vpn}
		if managed {
			result["rules"] = rules
		}
		if pair.enabled {
			result["proxy"] = exit
			if pair.exitHop != "" && pair.exitHop != pair.vpn {
				result["proxy_vpn"] = first
			}
		}
		if pair.dns {
			result["dns"] = dns
		}
		return result
	}
	return unknown
}

var pathTitles = map[string]string{"rules": "Правила Mihomo", "vpn": "VPN", "proxy_vpn": "VPN до прокси", "proxy": "VPN с выходным прокси", "dns": "Защищённый DNS"}

func (c *Controller) pathChanges(states map[string]models.PathHealth, results map[string]sample, now time.Time) []models.PathHealth {
	var rows []models.PathHealth
	for _, id := range []string{"vpn", "proxy_vpn", "proxy", "dns", "rules"} {
		result, ok := results[id]
		if !ok {
			delete(states, id)
			continue
		}
		row := states[id]
		if result.at.IsZero() {
			result.at = now
		}
		row.ID, row.State, row.Latency, row.Checked, row.Reason = id, result.state, result.ms, result.at, result.reason
		if result.state == "ok" {
			t := result.at
			row.LastOK = &t
		}
		if result.state == "bad" && row.Since == nil {
			row.Since = &now
			c.panelLog("%s. Подтверждён сбой проверки%s", pathTitles[id], c.nearby(now))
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
	ticker := time.NewTicker(mainProbeInterval)
	defer ticker.Stop()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	go c.watchDNSOutcomes(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-c.recheck:
		case <-ticker.C:
		}
		sub, cancel := context.WithTimeout(ctx, 2*routeTimeout+3*time.Second)
		results := c.measurePaths(sub, checkURL)
		cancel()
		if ctx.Err() != nil {
			return
		}
		publish(c.pathChanges(states, results, time.Now()))
	}
}

func secondDNSName(first string) string {
	if first == "www.cloudflare.com" {
		return "www.gstatic.com"
	}
	return "www.cloudflare.com"
}
