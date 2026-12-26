package cardcontroller

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLANPolicyUsesAssignedWorkerAndNoDirectFallback(t *testing.T) {
	key := strings.Repeat("a", 64)
	worker := nodePrefix + key
	node := map[string]interface{}{"name": worker, "type": "vless", "server": "127.0.0.1", "tls": true, "port": 12345, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "fingerprint": strings.Repeat("a", 64)}
	proxy := ISPSettings{AllTraffic: true, IndividualModes: true, KillSwitch: true, Host: "192.0.2.1", Port: 1080, Protocol: "socks5", Generation: "test", Services: map[string]bool{"github": false}}
	isp := (profile{isp: proxy}).ispAdapter(worker)
	exit := str(isp["name"])
	build := func(id, to string) interface{} {
		return map[string]interface{}{"name": cardPrefix + id, "type": "select", "proxies": []string{to}}
	}
	p := profile{assigned: map[string]string{defaultID: key, "github": key, "steam": directTarget, "youtube": key}, isp: proxy,
		doc: map[string]interface{}{
			"proxies":      []interface{}{node, isp},
			"listeners":    []interface{}{routeListener{Name: serviceListenerName(key), Node: worker, Port: 12346, Password: fixtureEntrancePassword}.entry()},
			"proxy-groups": []interface{}{build(defaultID, exit), build("github", worker), build("steam", "DIRECT"), build("youtube", "REJECT"), build("exclusion-vpn", worker)},
			"rules":        []string{"DOMAIN,keep.example,DIRECT", "DOMAIN-SUFFIX,allowed.example,DIRECT", "DOMAIN-SUFFIX,only-vpn.example," + exclusionVPNGroup, "DOMAIN-SUFFIX,service.example,XKP-card-github", "DOMAIN,game.example,XKP-card-steam", "DOMAIN,blocked.example,XKP-card-youtube", "MATCH,XKP-card-default", "DOMAIN,secret.example,DIRECT"},
			lanDNSKey:      map[string]interface{}{"panel": "panel.test"},
		}}
	if name, through := p.dnsHop(cardPrefix + defaultID); name != worker || !through {
		t.Fatal("lost proxy requirement")
	}
	if name, through := p.dnsHop(cardPrefix + "github"); name != worker || through {
		t.Fatal("individual VPN-only choice lost")
	}
	live := map[string]selector{worker: {Type: "Vless"}, exit: {Type: "Socks5"}, cardPrefix + defaultID: {Now: exit}}
	if pair := p.pathTargets(live); pair.vpn != worker || pair.exit != exit || !pair.enabled {
		t.Fatal("missing paired probe")
	}
	live[exit] = selector{Type: "Direct"}
	if pair := p.pathTargets(live); pair.exit != "" {
		t.Fatal("unsafe probe")
	}
	// Without the card's private entrance there is no DNS path at all:
	// names are refused, never resolved directly.
	entrances := p.doc["listeners"]
	delete(p.doc, "listeners")
	bare, err := (&lanDNSAssets{}).compile(t.TempDir(), p)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unallowed.example", "service.example", "only-vpn.example"} {
		if got := bare.target(name); got != "" {
			t.Errorf("without an entrance %q resolved via %q", name, got)
		}
	}
	bare.close()
	p.doc["listeners"] = entrances
	plan, err := (&lanDNSAssets{}).compile(t.TempDir(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.close()
	for name, want := range map[string]string{
		"panel.test": dnsLocal, "workstation": dnsLocal, "printer.home.arpa": dnsLocal, "2.1.168.192.in-addr.arpa": dnsLocal, "4.1.16.172.in-addr.arpa": dnsLocal,
		"8.8.8.8.in-addr.arpa": cardPrefix + defaultID, "keep.example": dnsLocal, "foo.allowed.example": dnsLocal, "unallowed.example": cardPrefix + defaultID,
		"only-vpn.example": exclusionVPNGroup, "a.only-vpn.example": exclusionVPNGroup, "service.example": cardPrefix + "github", "game.example": dnsLocal, "blocked.example": "", "secret.example": cardPrefix + defaultID,
	} {
		if got := plan.target(name); got != want {
			t.Errorf("name %q got %q want %q", name, got, want)
		}
	}
	if plan.clients[exclusionVPNGroup] == nil || plan.clients[exclusionVPNGroup] != plan.clients[cardPrefix+"github"] {
		t.Fatal("VPN-only exclusion must reuse the VPN resolver")
	}
	if plan.clients[cardPrefix+defaultID] == nil || plan.clients[cardPrefix+"github"] == nil || plan.clients[cardPrefix+defaultID] == plan.clients[cardPrefix+"github"] {
		t.Fatal("incorrect sharing of VPN and proxy clients")
	}
	p.isp.Generation = "changed"
	if name, _ := p.dnsHop(cardPrefix + defaultID); name != "" {
		t.Fatal("stale proxy allowed")
	}
	delete(p.assigned, defaultID)
	if name, _ := p.dnsHop(exclusionVPNGroup); name != "" {
		t.Fatal("VPN-only exclusion must block without assigned VPN")
	}
	if name, _ := p.dnsHop(cardPrefix + defaultID); name != "" {
		t.Fatal("arbitrary spare allowed")
	}
}

func TestLANFailureDoesNotUseSystemDNS(t *testing.T) {
	f := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(f, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(f)
	r := lanDNSResolver{file: st, reader: &Controller{path: f}, plan: &lanDNSPlan{clients: map[string]*http.Client{}}}
	if route := r.route("example.org"); route.Resolve != nil {
		t.Fatal("no worker must mean no public answer")
	}
	if err := os.WriteFile(f, []byte("invalid profile replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	if route := r.route("example.org"); route.Resolve != nil || r.plan != nil {
		t.Fatal("stale plan in use")
	}
}

func TestLANServiceSuffixRules(t *testing.T) {
	set := map[string]bool{"+.service.example": true, "only.example": true}
	for name, want := range map[string]bool{"service.example": true, "a.service.example": true, "only.example": true, "notservice.example": false, "a.only.example": false} {
		if inDNSSet(name, set) != want {
			t.Fatal(name)
		}
	}
}
