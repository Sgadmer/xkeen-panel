package keenetic

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestPolicyTablesParseAsNumberOrText(t *testing.T) {
	var raw map[string]Policy
	body := `{"Policy0":{"description":"XKeen","mark":"ffffaaa","table4":4096,"table6":"4096"},"Policy1":{"description":"XKP-Locked","mark":"ffffaab","table4":{"odd":1}}}`
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("an odd field must not break the listing: %v", err)
	}
	if raw["Policy0"].Table4 != "4096" || raw["Policy0"].Table6 != "4096" || raw["Policy1"].Table4 != "" {
		t.Fatalf("tables: %+v", raw)
	}
}

func TestVPNPolicyPrefersTheClosedPolicy(t *testing.T) {
	xk := Policy{Name: "Policy0", Description: "XKeen"}
	locked := Policy{Name: "Policy1", Description: "xkp-locked"}
	other := Policy{Name: "Policy2", Description: "Guests"}

	if _, _, ok := VPNPolicy([]Policy{other}); ok {
		t.Fatal("without the XKeen policy there is no VPN policy")
	}
	target, names, ok := VPNPolicy([]Policy{xk, other})
	if !ok || target.Name != "Policy0" || !slices.Equal(names, []string{"Policy0"}) {
		t.Fatalf("before the closed policy: %v %v %v", target, names, ok)
	}
	target, names, ok = VPNPolicy([]Policy{other, locked, xk})
	if !ok || target.Name != "Policy1" || !slices.Equal(names, []string{"Policy0", "Policy1"}) {
		t.Fatalf("with the closed policy: %v %v %v", target, names, ok)
	}
}

func TestDevicesCountBothVPNPolicies(t *testing.T) {
	var cfg HotspotConfig
	_ = json.Unmarshal([]byte(`{"host":[{"mac":"m1","policy":"Policy0"},{"mac":"m2","policy":"Policy1"},{"mac":"m3","policy":false}]}`), &cfg)
	hosts := []Host{{MAC: "m1", Registered: true}, {MAC: "m2", Registered: true}, {MAC: "m3", Registered: true}}
	vpn := map[string]bool{}
	for _, d := range Devices(hosts, cfg, "Policy0", "Policy1") {
		vpn[d.MAC] = d.VPN
	}
	if !vpn["m1"] || !vpn["m2"] || vpn["m3"] {
		t.Fatalf("VPN flags: %v", vpn)
	}
}
