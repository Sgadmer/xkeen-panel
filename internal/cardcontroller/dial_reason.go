package cardcontroller

import (
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Only fixed codes cross the log boundary. Mihomo's error may include
// upstream addresses, authentication details or a URL with a query string.
func dialReason(detail string) string {
	s := strings.ToLower(detail)
	switch {
	case strings.Contains(s, "connection refused"), strings.Contains(s, "actively refused"):
		return "refused"
	case strings.Contains(s, "timed out"), strings.Contains(s, "timeout"), strings.Contains(s, "deadline exceeded"):
		return "timeout"
	default:
		return "connection_error"
	}
}

var failedDialAddress = regexp.MustCompile(`(?i)\bdial (?:tcp|udp)[46]? (\[[0-9a-f:]+\]|[0-9.]+):([0-9]+):`)

// A protected route alone says nothing about which hop failed. Attribute
// an error to a particular hop only when it is explicitly identified.
func protectedDialReason(detail, tag string, p profile) string {
	reason := dialReason(detail)
	dial := failedDialAddress.FindStringSubmatch(detail)
	if dial == nil && !strings.Contains(strings.ToLower(detail), "auth") {
		return reason
	}
	var selected string
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := object(raw)
		if str(group["name"]) == tag {
			if members := namesOf(group["proxies"]); len(members) == 1 {
				selected = members[0]
			}
			break
		}
	}
	if !strings.HasPrefix(selected, nodePrefix) {
		return reason
	}
	worker := p.firstHop(selected)
	if strings.HasPrefix(selected, ispNodePrefix) {
		if !p.isp.Configured() || worker == "" || selected != ispTag(ispNodePrefix, p.isp.Generation, worker) {
			return reason
		}
		if dial != nil && dial[1]+":"+dial[2] == net.JoinHostPort(p.isp.Host, strconv.Itoa(p.isp.Port)) {
			return "proxy_error"
		}
		s := strings.ToLower(detail)
		if strings.Contains(s, "proxy authentication required") || strings.Contains(s, "socks5 authentication failed") ||
			strings.Contains(s, "socks5: authentication failed") || strings.Contains(s, "socks5: username/password authentication failed") {
			return "proxy_error"
		}
	}
	// The VPN hop failed: its server (the card's server, or a member of the
	// card's pool) did not accept the connection.
	if dial != nil && strings.HasPrefix(worker, nodePrefix) {
		servers := map[string]bool{worker: true}
		for _, raw := range list(p.doc["proxy-groups"]) {
			if g := object(raw); str(g["name"]) == worker {
				for _, member := range namesOf(g["proxies"]) {
					servers[member] = true
				}
			}
		}
		for _, raw := range list(p.doc["proxies"]) {
			node := object(raw)
			port, ok := node["port"].(int)
			if ok && servers[str(node["name"])] && strings.HasPrefix(str(node["name"]), nodePrefix) &&
				str(node["server"]) == dial[1] && strconv.Itoa(port) == dial[2] {
				return "vpn_error"
			}
		}
	}
	return reason
}
