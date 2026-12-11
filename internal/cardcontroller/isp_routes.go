package cardcontroller

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const ispNodePrefix = nodePrefix + "isp-"
const ispFallbackPrefix = cardPrefix + "isp-reserve-"
const ispNativePrefix = cardPrefix + "isp-native-"
const ispFilterKey = "x-xkeen-panel-isp-filter"

func (p profile) ispCovers(id string) bool {
	if p.switching != nil && (p.switching.AllTraffic || slices.Contains(p.switching.Services, id)) {
		return true
	}
	return (p.isp.Configured() || p.isp.Vacant) && (p.isp.AllTraffic || id != defaultID && id != "native" && p.isp.ServiceEnabled(id))
}

func ispTag(prefix, first, second string) string {
	sum := sha256.Sum256([]byte(first + "\x00" + second))
	return fmt.Sprintf("%s%x", prefix, sum[:16])
}

// The ISP adapter connects out through the already selected VPN. Giving the
// local VLESS worker a dialer-proxy instead would reverse the two hops.
func (p profile) ispAdapter(route string) map[string]interface{} {
	node := map[string]interface{}{
		"name": ispTag(ispNodePrefix, p.isp.Generation, route), "type": p.isp.Protocol,
		"server": p.isp.Host, "port": p.isp.Port, "dialer-proxy": route,
	}
	if p.isp.Username != "" {
		node["username"], node["password"] = p.isp.Username, p.isp.Password
	}
	if p.isp.Protocol == "socks5" {
		node["udp"] = true
	}
	return node
}

func (p profile) firstHop(name string) string {
	if strings.HasPrefix(name, ispHoldPrefix) {
		for _, raw := range list(p.doc["proxy-groups"]) {
			g := object(raw)
			if str(g["name"]) == name {
				return str(g[holdFirstHopKey])
			}
		}
	}
	if strings.HasPrefix(name, ispNodePrefix) {
		for _, raw := range list(p.doc["proxies"]) {
			node := object(raw)
			if str(node["name"]) == name {
				return str(node["dialer-proxy"])
			}
		}
	}
	return name
}

func ispLiveMode(group string, live map[string]selector) string {
	active := fallbackSelection(group, live)
	switch {
	case strings.HasPrefix(active, ispNodePrefix):
		return "proxy"
	case active == "REJECT" || active == "REJECT-DROP":
		return "blocked"
	case strings.HasPrefix(group, ispFallbackPrefix) && active != "" && active != "DIRECT":
		return "vpn_fallback"
	}
	return ""
}

// Native selectors can contain DIRECT, provider-expanded members or an empty
// fallback. Only a graph terminating in known VPN nodes or a block may dial
// the ISP. Panel workers already eliminate direct outbounds in their profiles.
func verifiedISPDialer(name string, groups, nodes []interface{}, seen map[string]bool) bool {
	if strings.HasPrefix(name, nodePrefix) && !strings.HasPrefix(name, ispNodePrefix) || name == "REJECT" || name == "REJECT-DROP" {
		return true
	}
	if seen[name] {
		return false
	}
	seen[name] = true
	defer delete(seen, name)
	for _, raw := range nodes {
		node := object(raw)
		if str(node["name"]) == name {
			return nativeConnectionExit(name, str(node["type"])).Kind == "server" && str(node["dialer-proxy"]) == ""
		}
	}
	for _, raw := range groups {
		g := object(raw)
		if str(g["name"]) != name {
			continue
		}
		switch str(g["type"]) {
		case "select", "url-test", "fallback", "load-balance":
		default:
			return false
		}
		if len(namesOf(g["use"])) > 0 || g["include-all"] == true || g["include-all-providers"] == true || g["include-all-proxies"] == true {
			return false
		}
		members := namesOf(g["proxies"])
		if len(members) == 0 {
			return str(g["empty-fallback"]) == "REJECT"
		}
		for _, child := range members {
			if !verifiedISPDialer(child, groups, nodes, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// A native include-all group must not start selecting the ISP adapter as
// another first-hop VPN. Preserve the owner's filter exactly on removal.
func filterISPAdapters(groups []interface{}, enabled bool) error {
	const filter = "^" + ispNodePrefix
	for _, raw := range groups {
		g := object(raw)
		if saved, exists := g[ispFilterKey]; exists {
			current, ok := g["exclude-filter"].(string)
			s, valid := saved.(string)
			if !ok || !valid {
				return errors.New("повреждён фильтр выходного прокси Mihomo")
			}
			if current == filter && s == "" {
				delete(g, "exclude-filter")
			} else if current == s+"`"+filter {
				g["exclude-filter"] = s
			}
			delete(g, ispFilterKey)
		}
		if !enabled || g["include-all"] != true && g["include-all-proxies"] != true {
			continue
		}
		old := str(g["exclude-filter"])
		if v, ok := g["exclude-filter"]; ok && v != old {
			return errors.New("неподдерживаемый фильтр группы Mihomo")
		}
		g[ispFilterKey] = old
		g["exclude-filter"] = strings.TrimPrefix(old+"`"+filter, "`")
	}
	return nil
}

// A fallback's selected member can change without a profile reload. Close
// only connections positively identified as using its VPN-only reserve when
// the same group once again selects its ISP. Both TCP and UDP trackers carry
// the group in their chain. The next poll retries failed closes after restart.
func (c *Controller) drainRecoveredISP(ctx context.Context, p profile) {
	const pending = "isp-reserve"
	if !p.isp.Configured() || p.isp.KillSwitch {
		delete(c.pending, pending)
		return
	}
	var reserves []string
	for _, raw := range list(p.doc["proxy-groups"]) {
		name := str(object(raw)["name"])
		if strings.HasPrefix(name, ispFallbackPrefix) {
			reserves = append(reserves, name)
		}
	}
	if len(reserves) == 0 {
		delete(c.pending, pending)
		return
	}
	live, err := p.api.selectors(ctx)
	if err != nil {
		c.pending[pending] = true
		return
	}
	primary := make(map[string]string)
	for _, name := range reserves {
		g := live[name]
		if len(g.All) == 2 && ispTag(ispFallbackPrefix, g.All[0], g.All[1]) == name && g.Now == g.All[0] {
			primary[name] = g.Now
		}
	}
	if len(primary) == 0 {
		delete(c.pending, pending)
		return
	}
	var snapshot struct{ Connections []connectionTracker }
	if p.api.request(ctx, "GET", "/connections", nil, &snapshot) != nil {
		c.pending[pending] = true
		return
	}
	delete(c.pending, pending)
	for _, flow := range snapshot.Connections {
		for _, hop := range flow.Chains {
			if want := primary[hop]; want != "" && !slices.Contains(flow.Chains, want) {
				if flow.ID == "" {
					c.pending[pending] = true
					break
				}
				err := p.api.request(ctx, "DELETE", "/connections/"+url.PathEscape(flow.ID), nil, nil)
				if err != nil && !errors.Is(err, apiResponseError(404)) {
					c.pending[pending] = true
				}
				break
			}
		}
	}
}
