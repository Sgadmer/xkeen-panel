package cardcontroller

import (
	"strconv"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

// Plan 1.7: a UDP datagram follows its path or is rejected; it never leaves
// directly unless the owner chose «Напрямую» for that destination.
//
// Mihomo skips a matched rule when its adapter has no UDP (or is PASS) and,
// when no rule is left, sends the datagram DIRECT. The test evaluates the
// rendered rules the same way, in the worst case where no VPN or proxy adapter
// supports UDP, so every escape to DIRECT would show up.
func TestUDPNeverEscapesDirect(t *testing.T) {
	key := strings.Repeat("a", 64)
	vpn := nodePrefix + key
	peers := map[string]cardEndpoint{key: {name: vpn, CardProxy: xkeen.CardProxy{Port: 12345}}}
	ids := []string{"claude", "openai", "youtube", "google", "steam"}
	cards := []xkeen.ServiceRouteView{}
	for _, id := range ids {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + id + ".example"}}})
	}
	isp := func(all bool) *ISPSettings {
		return &ISPSettings{Protocol: "socks5", Host: "192.0.2.15", Port: 10000, Generation: strings.Repeat("f", 32),
			Username: "synthetic-user", Password: "synthetic-password", AllTraffic: all,
			Services: map[string]bool{"claude": true, "openai": true}}
	}
	base := func() map[string]interface{} {
		return map[string]interface{}{
			"mode":    "rule",
			"proxies": []interface{}{map[string]interface{}{"name": "NativeVPN", "type": "http", "server": "127.0.0.1", "port": 1}},
			"rules":   []interface{}{"DOMAIN,home.example,DIRECT", "DOMAIN,stop.example,REJECT", "DOMAIN-SUFFIX,video.example,NativeVPN", "MATCH,NativeVPN"},
		}
	}
	for _, tc := range []struct {
		name     string
		assigned map[string]string
		isp      *ISPSettings
	}{
		{name: "cards on VPN, default inherited", assigned: map[string]string{"claude": key, "openai": key, "youtube": key, "steam": directTarget}},
		{name: "default and cards on VPN", assigned: map[string]string{defaultID: key, "claude": key, "openai": key, "steam": directTarget}},
		{name: "inherited cards only", assigned: map[string]string{"claude": key}},
		{name: "VPN + proxy cards", assigned: map[string]string{"claude": key, "openai": key, "steam": directTarget}, isp: isp(false)},
		{name: "VPN + proxy for all VPN traffic", assigned: map[string]string{defaultID: key, "claude": key, "openai": key, "steam": directTarget}, isp: isp(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := base()
			p := profile{doc: doc, assigned: tc.assigned}
			if tc.isp != nil {
				p.isp = *tc.isp
			}
			if _, err := render(&p, cards, peers, true); err != nil {
				t.Fatal(err)
			}
			leaf := map[string]string{}
			for _, raw := range list(doc["proxy-groups"]) {
				g := object(raw)
				if members := namesOf(g["proxies"]); len(members) > 0 {
					leaf[str(g["name"])] = members[0]
				}
			}
			resolve := func(name string) string {
				for i := 0; i < 16; i++ {
					next, ok := leaf[name]
					if !ok {
						return name
					}
					name = next
				}
				t.Fatalf("group loop at %s", name)
				return ""
			}
			rules := namesOf(doc["rules"])
			hosts := map[string]string{"home.example": "", "stop.example": "", "video.example": "", "unlisted.example": ""}
			for _, id := range ids {
				hosts["app."+id+".example"] = id
			}
			// Controls: the evaluator must see the owner's direct exception, the
			// owner's block, and that a direct-only rule set would fall to DIRECT.
			if got, rule := udpMatch(t, rules, resolve, "home.example", 3478); got != "DIRECT" {
				t.Fatalf("control: owner exception should be DIRECT, got %s via %q", got, rule)
			}
			if got, _ := udpMatch(t, rules, resolve, "stop.example", 3478); got != "REJECT" && got != "REJECT-DROP" {
				t.Fatalf("control: owner block should be REJECT, got %s", got)
			}
			if got, _ := udpMatch(t, []string{"DOMAIN,x.example,NativeVPN"}, resolve, "x.example", 3478); got != "DIRECT" {
				t.Fatal("control: unsupported UDP with no terminal must model Mihomo's DIRECT default")
			}
			if got, _ := udpMatch(t, rules, resolve, "unlisted.example", 443); got != "REJECT" {
				t.Fatalf("control: QUIC must be rejected, got %s", got)
			}
			for host, id := range hosts {
				for _, port := range []int{443, 3478, 27015, 50000} {
					target, rule := udpMatch(t, rules, resolve, host, port)
					allowedDirect := host == "home.example" || id != "" && tc.assigned[id] == directTarget
					if target == "DIRECT" && !allowedDirect {
						t.Errorf("UDP %s:%d leaves DIRECT via %q", host, port, rule)
					}
				}
			}
		})
	}
}

// udpMatch returns the adapter Mihomo would use for a UDP datagram to host:port
// when no proxy adapter supports UDP, and the rule that picked it.
func udpMatch(t *testing.T, rules []string, resolve func(string) string, host string, port int) (string, string) {
	t.Helper()
	for _, rule := range rules {
		fields, end := targetPart(rule)
		if !udpPredicate(t, strings.Join(fields[:end], ","), host, port) {
			continue
		}
		switch adapter := resolve(fields[end]); adapter {
		case "DIRECT", "REJECT", "REJECT-DROP":
			return adapter, rule
		default:
			continue // no UDP (or PASS): Mihomo tries the next rule
		}
	}
	return "DIRECT", "<no rule matched: Mihomo default>"
}

func udpPredicate(t *testing.T, cond, host string, port int) bool {
	t.Helper()
	kind, arg, _ := strings.Cut(cond, ",")
	arg = strings.TrimSuffix(arg, ",no-resolve")
	switch kind {
	case "MATCH":
		return true
	case "DOMAIN":
		return host == arg
	case "DOMAIN-SUFFIX":
		return host == arg || strings.HasSuffix(host, "."+arg)
	case "DOMAIN-KEYWORD":
		return strings.Contains(host, arg)
	case "DOMAIN-REGEX":
		if arg == ".+" {
			return true
		}
		t.Fatalf("unsupported regex in test: %s", cond)
	case "IP-CIDR", "IP-CIDR6", "IP-ASN", "GEOIP":
		return false // destinations here are names; IP rules use no-resolve
	case "NETWORK":
		return strings.EqualFold(arg, "udp")
	case "DST-PORT":
		for _, part := range strings.Split(arg, "/") {
			lo, hi, isRange := strings.Cut(part, "-")
			if !isRange {
				hi = lo
			}
			a, _ := strconv.Atoi(lo)
			b, _ := strconv.Atoi(hi)
			if port >= a && port <= b {
				return true
			}
		}
		return false
	case "IN-NAME", "IN-TYPE", "IN-USER", "SRC-IP-CIDR", "PROCESS-NAME":
		return false // transparent LAN traffic arrives on the tproxy inbound
	case "AND", "OR", "NOT":
		parts := logicalParts(t, arg)
		switch kind {
		case "AND":
			for _, part := range parts {
				if !udpPredicate(t, part, host, port) {
					return false
				}
			}
			return true
		case "OR":
			for _, part := range parts {
				if udpPredicate(t, part, host, port) {
					return true
				}
			}
			return false
		default:
			return !udpPredicate(t, parts[0], host, port)
		}
	}
	t.Fatalf("rule type not modelled in test: %s", cond)
	return false
}

// logicalParts splits "((A,x),(B,y))" into "A,x" and "B,y".
func logicalParts(t *testing.T, arg string) []string {
	t.Helper()
	arg = strings.TrimSpace(arg)
	if !strings.HasPrefix(arg, "(") || !strings.HasSuffix(arg, ")") {
		t.Fatalf("bad logical rule %q", arg)
	}
	inner := arg[1 : len(arg)-1]
	var parts []string
	depth, start := 0, -1
	for i, r := range inner {
		switch r {
		case '(':
			if depth == 0 {
				start = i + 1
			}
			depth++
		case ')':
			depth--
			if depth == 0 {
				parts = append(parts, inner[start:i])
			}
		}
	}
	return parts
}
