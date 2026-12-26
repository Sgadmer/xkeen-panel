package cardcontroller

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

// Plan 1.1 / 1.2 / 1.5: whatever is stored in the profile (including the
// legacy "kill switch off" settings), the rendered configuration never has
//   - a health-checked group that can fall back to DIRECT,
//   - a "proxy, then VPN only" reserve group,
//   - any managed group other than the explicit direct terminal that lists DIRECT.
func TestStrictRoutingNeverFallsBack(t *testing.T) {
	key := strings.Repeat("a", 64)
	vpn := nodePrefix + key
	peers := map[string]cardEndpoint{key: {name: vpn, CardProxy: xkeen.CardProxy{Port: 12345}}}
	cards := []xkeen.ServiceRouteView{}
	for _, id := range []string{"claude", "openai", "youtube", "google", "steam"} {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + id + ".example"}}})
	}
	legacyOff := map[string]interface{}{"enabled": false, "services": map[string]interface{}{"openai": "off", "youtube": "inherit", "claude": "off"}}
	isp := func(all bool) ISPSettings {
		return ISPSettings{Protocol: "socks5", Host: "192.0.2.15", Port: 10000, Generation: strings.Repeat("f", 32),
			Username: "synthetic-user", Password: "synthetic-password", KillSwitch: false, AllTraffic: all,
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
		legacy   bool
	}{
		{name: "cards on VPN, legacy kill switch off", assigned: map[string]string{"claude": key, "openai": key, "youtube": key, "steam": directTarget}, legacy: true},
		{name: "default and cards on VPN", assigned: map[string]string{defaultID: key, "claude": key, "openai": key, "steam": directTarget}, legacy: true},
		{name: "inherited cards only", assigned: map[string]string{"claude": key}, legacy: true},
		{name: "VPN + proxy cards, legacy exit kill switch off", assigned: map[string]string{"claude": key, "openai": key, "steam": directTarget}, isp: ptr(isp(false)), legacy: true},
		{name: "VPN + proxy for all VPN traffic", assigned: map[string]string{defaultID: key, "claude": key, "openai": key, "steam": directTarget}, isp: ptr(isp(true)), legacy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := base()
			if tc.legacy {
				doc[killSwitchKey] = legacyOff
			}
			p := profile{doc: doc, assigned: tc.assigned}
			if tc.isp != nil {
				p.isp = *tc.isp
			}
			if _, err := render(&p, cards, peers, true); err != nil {
				t.Fatal(err)
			}
			for _, raw := range list(doc["proxy-groups"]) {
				g := object(raw)
				name, members := str(g["name"]), namesOf(g["proxies"])
				if strings.HasPrefix(name, failoverPrefix) || strings.HasPrefix(name, ispFallbackPrefix) {
					t.Errorf("fallback/reserve group generated: %v", g)
				}
				if str(g["type"]) == "fallback" || str(g["type"]) == "url-test" {
					t.Errorf("health-checked managed group generated: %v", g)
				}
				// The explicit "Напрямую" choice of a card is the owner's route.
				if slices.Contains(members, "DIRECT") && name != cardPrefix+"direct" && tc.assigned[serviceOfTag(name)] != directTarget {
					t.Errorf("managed group %q can send traffic DIRECT: %v", name, members)
				}
			}
			rules := namesOf(doc["rules"])
			// The owner's own direct exception and block stay as they were.
			if !slices.Contains(rules, "DOMAIN,home.example,DIRECT") || !slices.Contains(rules, "DOMAIN,stop.example,REJECT") {
				t.Errorf("owner exception or block disappeared: %v", rules)
			}
			// Every rule that sends traffic to a card group is followed by a
			// terminal for the same predicate, so an adapter without UDP or a
			// missing worker can not continue to a later DIRECT rule.
			for i, rule := range rules {
				fields, end := targetPart(rule)
				target := fields[end]
				if !strings.HasPrefix(target, cardPrefix) || target == cardPrefix+"direct" || target == cardPrefix+"reject" ||
					strings.HasPrefix(target, cardPrefix+"guard-") || target == quicGuardGroup || i+1 >= len(rules) || tc.assigned[serviceOfTag(target)] == directTarget {
					continue
				}
				next, nend := targetPart(rules[i+1])
				if ruleCondition(fields, end) != ruleCondition(next, nend) {
					continue // one predicate with several generated forms
				}
				if t2 := next[nend]; t2 == cardPrefix+"direct" || t2 == "DIRECT" {
					t.Errorf("rule %q is followed by a DIRECT terminal %q", rule, rules[i+1])
				}
			}
			if core := os.Getenv("MIHOMO_TEST_BINARY"); core != "" {
				raw, _ := json.Marshal(doc)
				dir := t.TempDir()
				path := filepath.Join(dir, "config.yaml")
				if err := os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command(core, "-t", "-d", dir, "-f", path).CombinedOutput(); err != nil || bytes.Contains(out, []byte("error")) {
					t.Fatalf("mihomo rejected strict config: %s", out)
				}
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
