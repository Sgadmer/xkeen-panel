package cardcontroller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/xkeen"
)

// Plan 2.3 on the real cores: a pool is a select group of the panel's own
// shape. The panel reads what the core's check measured, moves the group to
// another member, and checks every member through that member's private
// entrance: the exit proxy chain over TCP and STUN over UDP. Server A works;
// server B drops everything, so every check must tell them apart.
//
// Nothing here leaves the machine: the "servers" are Xray inbounds on
// 127.0.0.1, the exit proxy, the check site and the STUN server are local,
// and the client's only rule is MATCH,REJECT.
func TestPoolGroupStateAndMemberChecksRealCores(t *testing.T) {
	core, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if core == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer site.Close()
	sitePort := site.Listener.Addr().(*net.TCPAddr).Port
	previous := poolProbeURL
	poolProbeURL = site.URL + "/check"
	defer func() { poolProbeURL = previous }()
	stun := startFixtureSTUN(t)

	// The two "servers" and the exit proxy behind them.
	pA, pB, pExit, pAuth, pDead := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)
	// Three exit proxies as server A sees them: an open one, one that needs
	// a password, and one that is down (nothing listens on its port).
	const exitHost, authHost, deadHost, exitPort = "192.0.2.9", "192.0.2.10", "192.0.2.11", 10000
	const login, password = "fixture", "fixture-exit-password"
	type obj = map[string]any
	xcfg := obj{
		"log": obj{"loglevel": "warning"},
		"inbounds": []obj{
			{"tag": "a", "protocol": "socks", "listen": "127.0.0.1", "port": pA, "settings": obj{"auth": "noauth", "udp": true, "ip": "127.0.0.1"}},
			{"tag": "b", "protocol": "socks", "listen": "127.0.0.1", "port": pB, "settings": obj{"auth": "noauth", "udp": true, "ip": "127.0.0.1"}},
			{"tag": "exit", "protocol": "http", "listen": "127.0.0.1", "port": pExit, "settings": obj{}},
			{"tag": "exit-auth", "protocol": "http", "listen": "127.0.0.1", "port": pAuth, "settings": obj{"accounts": []obj{{"user": login, "pass": password}}}},
		},
		"outbounds": []obj{
			{"tag": "deny", "protocol": "blackhole"},
			{"tag": "bridge", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(pExit), "finalRules": xrayLoopbackAllowed}},
			{"tag": "bridge-auth", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(pAuth), "finalRules": xrayLoopbackAllowed}},
			{"tag": "bridge-dead", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(pDead), "finalRules": xrayLoopbackAllowed}},
			{"tag": "local", "protocol": "freedom", "settings": obj{"finalRules": xrayLoopbackAllowed}},
		},
		"routing": obj{"domainStrategy": "AsIs", "rules": []obj{
			{"type": "field", "inboundTag": []string{"a"}, "network": "tcp", "ip": []string{exitHost + "/32"}, "port": exitPort, "outboundTag": "bridge"},
			{"type": "field", "inboundTag": []string{"a"}, "network": "tcp", "ip": []string{authHost + "/32"}, "port": exitPort, "outboundTag": "bridge-auth"},
			{"type": "field", "inboundTag": []string{"a"}, "network": "tcp", "ip": []string{deadHost + "/32"}, "port": exitPort, "outboundTag": "bridge-dead"},
			{"type": "field", "inboundTag": []string{"a", "exit", "exit-auth"}, "ip": []string{"127.0.0.1/32"}, "outboundTag": "local"},
		}},
	}
	xdir := t.TempDir()
	raw, err := json.Marshal(xcfg)
	if err != nil {
		t.Fatal(err)
	}
	xpath := filepath.Join(xdir, "servers.json")
	if err := os.WriteFile(xpath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	xproc := exec.CommandContext(ctx, xray, "run", "-config", xpath)
	if err := xproc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = xproc.Process.Kill(); _ = xproc.Wait() })
	waitPort(t, pA)
	waitPort(t, pB)

	// The client core with the pool exactly as render builds it.
	idA, idB, pool := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	group := nodePrefix + pool
	members := []poolMember{{key: idA, name: nodePrefix + idA}, {key: idB, name: nodePrefix + idB}}
	routes := map[string]routeListener{}
	var listeners []any
	for key, node := range map[string]string{pool: group, idA: nodePrefix + idA, idB: nodePrefix + idB} {
		l, err := assignRouteListener(nil, key, node)
		if err != nil {
			t.Fatal(err)
		}
		routes[key] = l
		listeners = append(listeners, l.entry())
	}
	controller := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeTCPPort(t)))
	startFixtureCore(ctx, t, core, t.TempDir(), map[string]interface{}{
		"mode": "rule", "log-level": "warning", "ipv6": false,
		"external-controller": controller, "secret": "fixture-member-checks",
		"proxies": []interface{}{
			map[string]interface{}{"name": nodePrefix + idA, "type": "socks5", "server": "127.0.0.1", "port": pA, "udp": true},
			map[string]interface{}{"name": nodePrefix + idB, "type": "socks5", "server": "127.0.0.1", "port": pB, "udp": true},
		},
		"proxy-groups": []interface{}{poolGroup(group, members)},
		"listeners":    listeners,
		"rules":        []string{"MATCH,REJECT"},
	})
	for _, l := range routes {
		waitPort(t, l.Port)
	}
	api := coreAPI{base: "http://" + controller, secret: "fixture-member-checks", client: &http.Client{Timeout: 5 * time.Second}}

	// 1. The core's own check of the group, as the panel reads it.
	var current string
	var seen map[string]xkeen.PoolObservation
	deadline := time.Now().Add(20 * time.Second)
	for {
		current, seen, err = api.poolState(ctx, group)
		if err == nil && seen[idA].Delay > 0 && !seen[idB].Tried.IsZero() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core's check did not report both members: %v %+v", err, seen)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if current != idA || seen[idB].Delay != -1 || len(seen) != 2 {
		t.Fatalf("wrong pool state: current %q, %+v", current, seen)
	}
	// 2. The panel moves the group; an unknown member or group is refused.
	if err := api.selectPoolMember(ctx, group, idB); err != nil {
		t.Fatal(err)
	}
	if current, _, err = api.poolState(ctx, group); err != nil || current != idB {
		t.Fatalf("the group did not move to the chosen member: %q %v", current, err)
	}
	if api.selectPoolMember(ctx, group, strings.Repeat("d", 64)) == nil {
		t.Fatal("a server outside the pool was accepted")
	}
	if _, _, err = api.poolState(ctx, nodePrefix+strings.Repeat("e", 64)); !errors.Is(err, errPoolGroup) {
		t.Fatalf("a missing group was not reported: %v", err)
	}

	check := []routeListener{routes[idA], routes[idB]}
	// 3. Member → exit proxy → site, each through its own entrance.
	exit := xkeen.PoolExit{Protocol: "http", Host: exitHost, Port: exitPort}
	target := "http://127.0.0.1:" + strconv.Itoa(sitePort) + "/generate_204"
	got, err := checkMemberExits(ctx, check, exit, nil, []string{target})
	if err != nil || len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("exit chain check: %v %v", got, err)
	}
	// A whole batch (the active member and three reserves) in one check,
	// each entrance answering for its own server.
	batch := []routeListener{routes[idB], routes[idA], routes[idB], routes[idA]}
	if got, err = checkMemberExits(ctx, batch, exit, nil, []string{target}); err != nil || !slices.Equal(got, []bool{false, true, false, true}) {
		t.Fatalf("batch of %d: %v %v", len(batch), got, err)
	}
	if _, err = checkMemberExits(ctx, append(batch, routes[idA]), exit, nil, []string{target}); err == nil {
		t.Fatal("a batch larger than the proxy account allows was checked")
	}
	// The same working server fails the check when the proxy wants another
	// password or is down, and passes with the right password.
	for _, tc := range []struct {
		name string
		exit xkeen.PoolExit
		want bool
	}{
		{"right password", xkeen.PoolExit{Protocol: "http", Host: authHost, Port: exitPort, Username: login, Password: password}, true},
		{"wrong password", xkeen.PoolExit{Protocol: "http", Host: authHost, Port: exitPort, Username: login, Password: "not-the-password"}, false},
		{"no password", xkeen.PoolExit{Protocol: "http", Host: authHost, Port: exitPort}, false},
		{"proxy down", xkeen.PoolExit{Protocol: "http", Host: deadHost, Port: exitPort}, false},
	} {
		got, err := checkMemberExits(ctx, check[:1], tc.exit, nil, []string{target})
		if err != nil || len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%s: got %v %v, want %v", tc.name, got, err, tc.want)
		}
	}
	// 4. STUN over UDP, each through its own entrance.
	udp, err := checkMembersUDPVia(ctx, check, func(context.Context, routeListener) (netip.AddrPort, error) { return stun, nil })
	if err != nil || len(udp) != 2 || !udp[0].STUN || udp[1].STUN {
		t.Fatalf("UDP check: %+v %v", udp, err)
	}
	// An entrance that does not belong to the core is never used.
	bad := routes[idA]
	bad.Password = strings.Repeat("x", 32)
	if got, err := checkMemberExits(ctx, []routeListener{bad}, exit, nil, []string{target}); err != nil || got[0] {
		t.Fatalf("a wrong password passed the exit check: %v %v", got, err)
	}
}

// startFixtureSTUN answers binding requests on 127.0.0.1 with the sender's
// address, like a real STUN server.
func startFixtureSTUN(t *testing.T) netip.AddrPort {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < 20 || binary.BigEndian.Uint16(buf) != 1 {
				continue
			}
			reply := make([]byte, 32)
			binary.BigEndian.PutUint16(reply, 0x101)
			binary.BigEndian.PutUint16(reply[2:], 12)
			copy(reply[4:20], buf[4:20])
			binary.BigEndian.PutUint16(reply[20:], 0x20)
			binary.BigEndian.PutUint16(reply[22:], 8)
			reply[25] = 1
			binary.BigEndian.PutUint16(reply[26:], uint16(from.Port)^0x2112)
			ip := from.IP.To4()
			for i := range 4 {
				reply[28+i] = ip[i] ^ []byte{0x21, 0x12, 0xa4, 0x42}[i]
			}
			_, _ = conn.WriteToUDP(reply, from)
		}
	}()
	return netip.MustParseAddrPort(conn.LocalAddr().String())
}
