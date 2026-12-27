package cardcontroller

import (
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

// 3.1 in the generated profile: a card with the proxy reaches it through the
// pool's twin «Совместимые с прокси»; a VPN-only card on the same pool keeps
// the pool itself; a manually chosen server is used as it is.
func TestCompatTwinRender(t *testing.T) {
	key := allPoolID
	twinID := compatPoolID(key)
	pool, twin := nodePrefix+key, nodePrefix+twinID
	var members []poolMember
	for i, port := range []string{"12001", "12002", "12003"} {
		s := poolServer("s", []string{"DE", "NL", "SE"}[i], port)
		id := xkeen.ServiceTargetID(s)
		node, err := xkeen.MihomoProxy(s, nodePrefix+id)
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, poolMember{key: id, name: nodePrefix + id, node: node})
	}
	manual := members[2]
	password := strings.Repeat("p", 40)
	peers := map[string]cardEndpoint{
		key:        {name: pool, members: members[:1], listener: routeListener{Name: serviceListenerName(key), Node: pool, Port: 40001, Password: password}},
		twinID:     {name: twin, members: members, compat: true, listener: routeListener{Name: serviceListenerName(twinID), Node: twin, Port: 40002, Password: password}},
		manual.key: {name: manual.name, node: manual.node, listener: routeListener{Name: serviceListenerName(manual.key), Node: manual.name, Port: 40003, Password: password}},
	}
	cards := []xkeen.ServiceRouteView{}
	for _, id := range []string{"claude", "openai", "github"} {
		cards = append(cards, xkeen.ServiceRouteView{RoutingService: xkeen.RoutingService{ID: id, Domains: []string{"domain:" + id + ".example"}}})
	}
	testProfile := func() profile {
		return profile{
			assigned: map[string]string{"claude": key, "openai": key, "github": manual.key},
			isp: ISPSettings{Protocol: "socks5", Host: "192.0.2.15", Port: 10000, Generation: strings.Repeat("f", 32), KillSwitch: true,
				Services: map[string]bool{"claude": true, "github": true}},
			doc: map[string]interface{}{
				"proxies": []interface{}{map[string]interface{}{"name": "NativeVPN", "type": "vless"}},
				"rules":   []interface{}{"MATCH,NativeVPN"},
			},
		}
	}
	p := testProfile()
	if need := p.compatNeeded(); len(need) != 1 || !need[key] {
		t.Fatalf("twins needed: %v", need)
	}
	if tw := p.pool(twinID); tw == nil || tw.Name != compatPoolName || tw.compatOf != key || p.ownPool(twinID) != nil {
		t.Fatal("the twin is not a pool of its own, or it can be chosen as one")
	}
	want, err := render(&p, cards, peers, true)
	if err != nil {
		t.Fatal(err)
	}
	if exit := want[cardPrefix+"claude"]; !strings.HasPrefix(exit, ispNodePrefix) || p.firstHop(exit) != twin {
		t.Fatalf("the proxy card does not go through the twin: %q → %q", exit, p.firstHop(exit))
	}
	if want[cardPrefix+"openai"] != pool {
		t.Fatalf("the VPN-only card left its pool: %q", want[cardPrefix+"openai"])
	}
	if exit := want[cardPrefix+"github"]; p.firstHop(exit) != manual.name {
		t.Fatalf("a manually chosen server was substituted: %q → %q", exit, p.firstHop(exit))
	}
	groups := map[string][]string{}
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		groups[str(g["name"])] = namesOf(g["proxies"])
	}
	if got := groups[twin]; len(got) != 4 || got[3] != "REJECT" || got[0] != members[0].name {
		t.Fatalf("twin group %v", got)
	}
	if slices.Contains(groups[pool], "REJECT") {
		t.Fatalf("the ordinary pool got REJECT: %v", groups[pool])
	}
	routes := p.routeListeners()
	if routes[twin].Port != 40002 || routes[pool].Port != 40001 {
		t.Fatalf("entrances %v", routes)
	}
	if !p.endpointName(key, twin) || !p.endpointName(key, pool) || p.endpointName(manual.key, twin) {
		t.Fatal("the twin is not recognised as the pool's endpoint on the way to the proxy")
	}
	if hop, proxy := p.dnsHop(cardPrefix + "claude"); hop != twin || !proxy {
		t.Fatalf("the card's DNS would not follow its chain: %q %v", hop, proxy)
	}

	// No twin while the proxy is kept as a VPN-only reserve, while it is
	// being switched, or when there is no proxy at all.
	for name, change := range map[string]func(*profile){
		"vacant":    func(p *profile) { p.isp.Vacant = true },
		"switching": func(p *profile) { p.switching = &exitTransition{} },
		"no proxy":  func(p *profile) { p.isp.Host = "" },
	} {
		p := testProfile()
		change(&p)
		if need := p.compatNeeded(); len(need) != 0 {
			t.Fatalf("%s: twins %v", name, need)
		}
	}
	// Without a twin among the endpoints the card keeps the old chain
	// through the pool: nothing is invented during an upgrade.
	p = testProfile()
	delete(peers, twinID)
	want, err = render(&p, cards, peers, true)
	if err != nil {
		t.Fatal(err)
	}
	if exit := want[cardPrefix+"claude"]; p.firstHop(exit) != pool {
		t.Fatalf("without a twin the chain changed: %q", p.firstHop(exit))
	}
}

// The main route with the proxy uses the twin. The panel names the server in
// use there, also one the ordinary pool does not hold, and none while the twin
// is paused.
func TestMainRouteThroughTwinNamesItsServer(t *testing.T) {
	f := newDeviceFixture(t, func(string) string { return allPoolID }, map[string]any{
		"protocol": "socks5", "host": "192.0.2.10", "port": 1080, "generation": strings.Repeat("1", 32), "all_traffic": true, "kill_switch": true,
		"default_services": true, "individual_modes": true, "services": map[string]any{},
	}, "spare")
	if err := f.c.ChangeAutoPoolLimit(f.ctx, 1); err != nil {
		t.Fatal(err)
	}
	p, err := f.c.read()
	if err != nil {
		t.Fatal(err)
	}
	live, err := p.api.selectors(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	twin := nodePrefix + compatPoolID(allPoolID)
	if len(live[twin].All) != 3 || len(live[nodePrefix+allPoolID].All) != 1 {
		t.Fatalf("fixture: twin %v, pool %v", live[twin].All, live[nodePrefix+allPoolID].All)
	}
	outside := false
	for _, s := range f.c.catalog() {
		id := xkeen.ServiceTargetID(s)
		outside = outside || live[nodePrefix+allPoolID].All[0] != nodePrefix+id
		if err := p.api.request(f.ctx, "PUT", "/proxies/"+twin, map[string]string{"name": nodePrefix + id}, nil); err != nil {
			t.Fatal(err)
		}
		state, err := f.c.Default(f.ctx)
		if err != nil || state.SelectionKind != "auto" || state.ScopeID != allPoolID || state.Current != id || state.Name != s.Name || state.SourceName != s.SourceName {
			t.Fatalf("server %s is shown as %+v %v", s.Name, state, err)
		}
		// The cards without the proxy keep the ordinary pool's own choice.
		if nodePrefix+state.MainServer != live[nodePrefix+allPoolID].Now {
			t.Fatalf("main server %q, the pool uses %q", state.MainServer, live[nodePrefix+allPoolID].Now)
		}
	}
	if !outside {
		t.Fatal("no server outside the ordinary pool was tried")
	}
	if err := p.api.request(f.ctx, "PUT", "/proxies/"+twin, map[string]string{"name": "REJECT"}, nil); err != nil {
		t.Fatal(err)
	}
	if state, err := f.c.Default(f.ctx); err != nil || state.Current != allPoolID {
		t.Fatalf("a paused twin is shown as %+v %v", state, err)
	}
}
