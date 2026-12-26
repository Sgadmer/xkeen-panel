package cardcontroller

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// Plan 2.2: a single server becomes the core's own proxy. Everything else in
// the configuration (groups, rules and their order, REJECT twins, IPv6 and
// QUIC refusals, the exit proxy chain) is exactly what the helper-process
// version produced. Only the endpoint node itself changes.
func TestDirectNodeChangesOnlyTheNode(t *testing.T) {
	key := strings.Repeat("a", 64)
	vpn := nodePrefix + key
	server := models.Server{Name: "NL", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@192.0.2.10:443?security=reality&pbk=G1GsOUOa65aBdfg31BnjfP7jmLtwP2zHEl1OBfwWSX4&sid=ab&sni=www.example.com&flow=xtls-rprx-vision"}
	node, err := xkeen.MihomoProxy(server, "ignored")
	if err != nil {
		t.Fatal(err)
	}
	helper := map[string]cardEndpoint{key: {name: vpn, CardProxy: xkeen.CardProxy{Port: 12345, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", ServerName: "w.invalid", Fingerprint: strings.Repeat("b", 64)}}}
	direct := map[string]cardEndpoint{key: {name: vpn, node: node}}
	cards := []xkeen.ServiceRouteView{}
	for _, id := range []string{"claude", "openai", "youtube", "google", "steam"} {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + id + ".example"}}})
	}
	base := func() map[string]interface{} {
		return map[string]interface{}{
			"mode":         "rule",
			"routing-mark": 255,
			"proxies":      []interface{}{map[string]interface{}{"name": "NativeVPN", "type": "http", "server": "127.0.0.1", "port": 1}},
			"rules":        []interface{}{"DOMAIN,home.example,DIRECT", "DOMAIN,stop.example,REJECT", "MATCH,NativeVPN"},
		}
	}
	isp := ISPSettings{Protocol: "socks5", Host: "192.0.2.15", Port: 10000, Generation: strings.Repeat("f", 32),
		Username: "synthetic-user", Password: "synthetic-password", KillSwitch: true, Services: map[string]bool{"openai": true}}
	for _, tc := range []struct {
		name string
		isp  bool
		ipv6 bool
	}{{name: "cards"}, {name: "cards and exit proxy", isp: true}, {name: "cards, IPv6 blocked", ipv6: true}} {
		t.Run(tc.name, func(t *testing.T) {
			build := func(peers map[string]cardEndpoint) map[string]interface{} {
				p := profile{doc: base(), assigned: map[string]string{defaultID: key, "claude": key, "openai": key, "steam": directTarget}}
				if tc.isp {
					p.isp = isp
				}
				if tc.ipv6 {
					p.doc[ipv6BlockKey] = true
				}
				if _, err := render(&p, cards, peers, true); err != nil {
					t.Fatal(err)
				}
				return p.doc
			}
			before, after := build(helper), build(direct)
			var oldNode, newNode map[string]interface{}
			for _, raw := range list(before["proxies"]) {
				if str(object(raw)["name"]) == vpn {
					oldNode = object(raw)
				}
			}
			for _, raw := range list(after["proxies"]) {
				if str(object(raw)["name"]) == vpn {
					newNode = object(raw)
				}
			}
			if oldNode["server"] != "127.0.0.1" || newNode["server"] != "192.0.2.10" || newNode["flow"] != "xtls-rprx-vision" {
				t.Fatalf("nodes: %v -> %v", oldNode, newNode)
			}
			for _, key := range []string{"dialer-proxy", "interface-name", "routing-mark"} {
				if _, set := newNode[key]; set {
					t.Fatalf("the direct node decides its own route: %s", key)
				}
			}
			strip := func(doc map[string]interface{}) map[string]interface{} {
				out := map[string]interface{}{}
				for k, v := range doc {
					out[k] = v
				}
				nodes := []interface{}{}
				for _, raw := range list(doc["proxies"]) {
					if str(object(raw)["name"]) != vpn {
						nodes = append(nodes, raw)
					}
				}
				out["proxies"] = nodes
				data, _ := json.Marshal(out)
				var shaped map[string]interface{}
				_ = json.Unmarshal(data, &shaped)
				return shaped
			}
			if !reflect.DeepEqual(strip(before), strip(after)) {
				a, _ := json.MarshalIndent(strip(before), "", " ")
				b, _ := json.MarshalIndent(strip(after), "", " ")
				t.Fatalf("more than the node changed\nbefore %s\nafter %s", a, b)
			}
			// The core accepts the result, exit proxy chain included.
			if core := os.Getenv("MIHOMO_TEST_BINARY"); core != "" {
				dir := t.TempDir()
				path := filepath.Join(dir, "config.yaml")
				data, _ := yaml.Marshal(after)
				_ = os.WriteFile(path, data, 0600)
				if out, err := exec.Command(core, "-t", "-d", dir, "-f", path).CombinedOutput(); err != nil {
					t.Fatalf("mihomo -t: %v\n%s", err, out)
				}
			}
		})
	}
}
