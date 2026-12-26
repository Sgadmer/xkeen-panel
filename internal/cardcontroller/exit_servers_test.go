package cardcontroller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"xkeen-panel/internal/xkeen"
)

func TestFindExitServersStopsEarlyAndRemembers(t *testing.T) {
	password := strings.Repeat("p", 40)
	p := profile{assigned: map[string]string{"claude": allPoolID, "github": strings.Repeat("f", 64)},
		isp: ISPSettings{Host: "192.0.2.15", Port: 1080, Protocol: "socks5", Generation: strings.Repeat("1", 32), IndividualModes: true, Services: map[string]bool{"claude": true, "github": false}}}
	var proxies, members []interface{}
	var listeners []interface{}
	var names []string
	node := func(id string) {
		name := nodePrefix + id
		proxies = append(proxies, map[string]interface{}{"name": name, "type": "vless"})
		listeners = append(listeners, map[string]interface{}{"name": serviceListenerName(id), "type": "socks", "listen": serviceListenerHost, "port": 41000 + len(listeners),
			"proxy": name, "users": []interface{}{map[string]interface{}{"username": serviceListenerUser, "password": password}}})
	}
	for i := range 10 {
		id := fmt.Sprintf("%064x", i+1)
		node(id)
		names, members = append(names, nodePrefix+id), append(members, nodePrefix+id)
	}
	node(strings.Repeat("f", 64)) // the VPN-only card's server is not a candidate
	p.doc = map[string]interface{}{"proxies": proxies, "listeners": listeners,
		"proxy-groups": []interface{}{map[string]interface{}{"name": nodePrefix + allPoolID, "type": "select", "proxies": members}}}
	if got := len(p.routeListeners()); got < 11 {
		t.Fatalf("fixture entrances: %d", got)
	}
	exit := xkeen.PoolExit{Protocol: "http", Host: "192.0.2.40", Port: 8080}
	accept := map[string]bool{}
	var asked int
	c := &Controller{probePoolExit: func(_ context.Context, routes []routeListener, got xkeen.PoolExit) ([]bool, error) {
		if got != exit {
			t.Fatal("another proxy was checked")
		}
		asked += len(routes)
		out := make([]bool, len(routes))
		for i, r := range routes {
			out[i] = accept[r.Node]
		}
		return out, nil
	}}
	none, err := c.findExitServers(t.Context(), p, exit)
	if err != nil || none != (ExitServers{Checked: 10, Total: 10}) || c.provenCandidate(exit) {
		t.Fatalf("nothing works: %+v %v", none, err)
	}
	c.exitCandidate, asked = poolExitSnapshot{}, 0
	accept[names[4]], accept[names[5]] = true, true
	found, err := c.findExitServers(t.Context(), p, exit)
	if err != nil || found != (ExitServers{Found: 2, Checked: 8, Total: 10}) || asked != 8 || !c.provenCandidate(exit) {
		t.Fatalf("found %+v after %d checks: %v", found, asked, err)
	}
	if again, err := c.findExitServers(t.Context(), p, exit); err != nil || again != found || asked != 8 {
		t.Fatalf("a repeated search checked again: %+v %d %v", again, asked, err)
	}
	p.isp = ISPSettings{Protocol: exit.Protocol, Host: exit.Host, Port: exit.Port}
	var pool []poolMember
	for _, name := range names {
		pool = append(pool, poolMember{key: strings.TrimPrefix(name, nodePrefix), name: name})
	}
	if lead := c.provenMember(p, "", pool); lead != names[4] {
		t.Fatalf("the new proxy starts on %q", lead)
	}
	other := exit
	other.Password = "other"
	if c.provenCandidate(other) {
		t.Fatal("a result was used for another login")
	}
}
