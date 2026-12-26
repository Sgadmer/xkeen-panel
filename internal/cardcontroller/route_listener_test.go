package cardcontroller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const fixtureEntrancePassword = "fixture-entrance-password-0123456789abcdef"

// fakeEntrance pretends to be the core's private SOCKS5 entrance. It
// verifies the panel's account, then reports where the panel asked to go.
func fakeEntrance(t *testing.T) (net.Listener, routeListener) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("1", 64)
	return ln, routeListener{Name: serviceListenerName(key), Node: nodePrefix + key, Port: ln.Addr().(*net.TCPAddr).Port, Password: fixtureEntrancePassword}
}

// acceptEntrance performs the server side of the handshake and CONNECT.
func acceptEntrance(conn net.Conn) (netip.AddrPort, bool) {
	var hello [3]byte
	if _, err := io.ReadFull(conn, hello[:]); err != nil || hello != [3]byte{5, 1, 2} {
		return netip.AddrPort{}, false
	}
	if _, err := conn.Write([]byte{5, 2}); err != nil {
		return netip.AddrPort{}, false
	}
	var n [2]byte
	if _, err := io.ReadFull(conn, n[:]); err != nil || n[0] != 1 {
		return netip.AddrPort{}, false
	}
	user := make([]byte, int(n[1]))
	if _, err := io.ReadFull(conn, user); err != nil || string(user) != serviceListenerUser {
		return netip.AddrPort{}, false
	}
	if _, err := io.ReadFull(conn, n[:1]); err != nil {
		return netip.AddrPort{}, false
	}
	pass := make([]byte, int(n[0]))
	if _, err := io.ReadFull(conn, pass); err != nil || string(pass) != fixtureEntrancePassword {
		conn.Write([]byte{1, 1})
		return netip.AddrPort{}, false
	}
	if _, err := conn.Write([]byte{1, 0}); err != nil {
		return netip.AddrPort{}, false
	}
	var head [4]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil || head[0] != 5 || head[1] != 1 || head[3] != 1 {
		return netip.AddrPort{}, false
	}
	var addr [6]byte
	if _, err := io.ReadFull(conn, addr[:]); err != nil {
		return netip.AddrPort{}, false
	}
	if _, err := conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil {
		return netip.AddrPort{}, false
	}
	ip, _ := netip.AddrFromSlice(addr[:4])
	return netip.AddrPortFrom(ip, binary.BigEndian.Uint16(addr[4:])), true
}

func TestRouteListenerShape(t *testing.T) {
	key := strings.Repeat("a", 64)
	good := routeListener{Name: serviceListenerName(key), Node: nodePrefix + key, Port: 30000, Password: fixtureEntrancePassword}.entry()
	if l, ok := parseRouteListener(good); !ok || l.Node != nodePrefix+key || l.Port != 30000 {
		t.Fatal("panel entrance not recognised")
	}
	for name, mutate := range map[string]func(map[string]interface{}){
		"wildcard address": func(m map[string]interface{}) { m["listen"] = "0.0.0.0" },
		"LAN address":      func(m map[string]interface{}) { m["listen"] = "192.168.1.1" },
		"other node":       func(m map[string]interface{}) { m["proxy"] = "DIRECT" },
		"foreign node":     func(m map[string]interface{}) { m["proxy"] = nodePrefix + strings.Repeat("b", 64) },
		"no password":      func(m map[string]interface{}) { m["users"] = []interface{}{} },
		"short password": func(m map[string]interface{}) {
			m["users"] = []interface{}{map[string]interface{}{"username": serviceListenerUser, "password": "short"}}
		},
		"other type": func(m map[string]interface{}) { m["type"] = "mixed" },
	} {
		bad := map[string]interface{}{}
		for k, v := range good {
			bad[k] = v
		}
		mutate(bad)
		if _, ok := parseRouteListener(bad); ok {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestNeutralRouteIgnoresServiceAssignments(t *testing.T) {
	first, other := strings.Repeat("1", 64), strings.Repeat("2", 64)
	node := func(name string) map[string]interface{} {
		return map[string]interface{}{"name": name, "type": "vless", "server": "192.0.2.1", "port": 443, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
	}
	entrance := func(key, name string, port int) map[string]interface{} {
		return routeListener{Name: serviceListenerName(key), Node: name, Port: port, Password: fixtureEntrancePassword}.entry()
	}
	nFirst, nOther := node(nodePrefix+first), node(nodePrefix+other)
	p := profile{doc: map[string]interface{}{
		"proxies":   []interface{}{nOther, nFirst},
		"listeners": []interface{}{entrance(other, nodePrefix+other, 30002), entrance(first, nodePrefix+first, 30001)},
	}, assigned: map[string]string{"claude": other, defaultID: first}}
	got, err := neutralRoute(p)
	if err != nil || got.Node != nodePrefix+first {
		t.Fatal("neutral probe did not use configured default VPN")
	}
	delete(p.assigned, "claude")
	if got, err = neutralRoute(p); err != nil || got.Node != nodePrefix+first {
		t.Fatal("neutral probe requires a service assignment")
	}
	delete(p.assigned, defaultID)
	if _, err = neutralRoute(p); err == nil {
		t.Fatal("an unmanaged profile was used as the neutral VPN")
	}
	p.doc[stateKey] = map[string]any{}
	if got, err = neutralRoute(p); err != nil || got.Node != nodePrefix+first {
		t.Fatal("direct default did not choose a deterministic managed route")
	}
	p.assigned[defaultID] = strings.Repeat("f", 64)
	if _, err = neutralRoute(p); err == nil {
		t.Fatal("a missing explicit VPN was silently replaced")
	}
	delete(p.assigned, defaultID)
	// The general automatic pool is a select group over leaf server nodes.
	poolNode := nodePrefix + allPoolID
	nPool := node(nodePrefix + strings.Repeat("a", 64))
	p.doc["proxies"] = []interface{}{nOther, nPool}
	p.doc["proxy-groups"] = []interface{}{map[string]interface{}{"name": poolNode, "type": "select", "proxies": []string{str(nPool["name"])}}}
	p.doc["listeners"] = []interface{}{entrance(other, nodePrefix+other, 30002), entrance(allPoolID, poolNode, 30003)}
	if got, err = neutralRoute(p); err != nil || got.Node != poolNode {
		t.Fatal("general automatic pool not found")
	}
	// A chained member or an entrance in an unexpected shape is never used.
	nPool["dialer-proxy"] = "DIRECT"
	object(list(p.doc["listeners"])[0])["listen"] = "0.0.0.0"
	if _, err = neutralRoute(p); err == nil {
		t.Fatal("unexpected route accepted")
	}
}

// Plan 2.2: the private entrance exists only on 127.0.0.1, needs the
// password, and carries traffic only through its own node: with that node
// down the core refuses, it never connects directly.
func TestRouteListenerRealMihomo(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	target, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	hits := make(chan struct{}, 8)
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			hits <- struct{}{}
			c.Close()
		}
	}()
	dead, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := dead.Addr().(*net.TCPAddr).Port
	dead.Close() // the VPN server is down: nothing listens there
	echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := echo.ReadFrom(buf)
			if err != nil {
				return
			}
			echo.WriteTo(append([]byte("echo:"), buf[:n]...), from)
		}
	}()
	// The live "VPN server" is a plain SOCKS5 entrance of the same core.
	upstream, err := assignRouteListener(nil, strings.Repeat("e", 64), "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	key, liveKey := strings.Repeat("c", 64), strings.Repeat("d", 64)
	l, err := assignRouteListener(nil, key, nodePrefix+key)
	if err != nil {
		t.Fatal(err)
	}
	live, err := assignRouteListener(nil, liveKey, nodePrefix+liveKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg := map[string]interface{}{
		"mode": "rule", "log-level": "warning", "ipv6": false,
		"proxies": []interface{}{
			map[string]interface{}{"name": nodePrefix + key, "type": "socks5", "server": "127.0.0.1", "port": deadPort, "udp": true},
			map[string]interface{}{"name": nodePrefix + liveKey, "type": "socks5", "server": "127.0.0.1", "port": upstream.Port, "udp": true},
		},
		"listeners": []interface{}{l.entry(), live.entry(),
			map[string]interface{}{"name": "fixture-upstream", "type": "socks", "listen": "127.0.0.1", "port": upstream.Port, "udp": true, "proxy": "DIRECT"}},
		"rules": []string{"MATCH,REJECT"}, // rules must not matter for the entrance
	}
	data, _ := yaml.Marshal(cfg)
	path := filepath.Join(dir, "config.yaml")
	_ = os.WriteFile(path, data, 0600)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		c, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(l.Port)), 200*time.Millisecond)
		if err == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("entrance did not open")
		}
		time.Sleep(100 * time.Millisecond)
	}
	dest := netip.MustParseAddr("127.0.0.1")
	port := target.Addr().(*net.TCPAddr).Port
	// A live node carries TCP and UDP through the entrance.
	short, stop := context.WithTimeout(ctx, 3*time.Second)
	conn, err := dialRouteTCP(short, live, dest, port)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	select {
	case <-hits:
	case <-time.After(2 * time.Second):
		t.Fatal("a live node did not carry TCP")
	}
	udp, err := dialRouteUDP(short, live, dest, echo.LocalAddr().(*net.UDPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = udp.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 64)
	n, err := udp.Read(reply)
	if err != nil || string(reply[:n]) != "echo:ping" {
		t.Fatalf("a live node did not carry UDP: %q %v", reply[:n], err)
	}
	udp.Close()
	stop()
	wrong := l
	wrong.Password = strings.Repeat("x", 43)
	short, stop = context.WithTimeout(ctx, 3*time.Second)
	if _, err := dialRouteTCP(short, wrong, dest, port); err == nil {
		t.Fatal("entrance accepted a wrong password")
	}
	stop()
	short, stop = context.WithTimeout(ctx, 3*time.Second)
	if conn, err := dialRouteTCP(short, l, dest, port); err == nil {
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Read(make([]byte, 1))
		conn.Close()
	}
	stop()
	select {
	case <-hits:
		t.Fatal("with its node down the entrance reached the target directly")
	case <-time.After(500 * time.Millisecond):
	}
	// The entrance listens on loopback only.
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			ip, ok := netip.AddrFromSlice(a.(*net.IPNet).IP)
			if !ok || ip.Unmap().IsLoopback() || !ip.Unmap().Is4() {
				continue
			}
			if c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.Unmap().String(), strconv.Itoa(l.Port)), 300*time.Millisecond); err == nil {
				c.Close()
				t.Fatalf("entrance answered on %s", ip)
			}
		}
	}
}

// A real reconcile writes the entrance for the card's endpoint, the core
// opens it on loopback, and the next reconcile keeps the same port and
// password (the panel's DNS clients must not be cut on every reload).
func TestReconcileKeepsRouteListenerRealMihomo(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	controller := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeTCPPort(t)))
	servers := []models.Server{{Name: "first", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:9989?type=tcp"}}
	first := xkeen.ServiceTargetID(servers[0])
	base := map[string]interface{}{
		"external-controller": controller, "secret": "synthetic-entrance", "mode": "rule",
		"rules":  []string{"MATCH,DIRECT"},
		stateKey: map[string]string{"claude": first},
	}
	raw, _ := json.Marshal(base)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	c := New(path, filepath.Join(dir, "state"), xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return servers })
	c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", path).Run()
	}
	p, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	for !p.api.ruleMode(ctx) {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(20 * time.Millisecond)
	}
	entrance := func() routeListener {
		t.Helper()
		saved, err := c.read()
		if err != nil {
			t.Fatal(err)
		}
		routes := saved.routeListeners()
		l, ok := routes[nodePrefix+first]
		if !ok || len(routes) != 1 {
			t.Fatalf("no private entrance for the card endpoint: %v", saved.doc["listeners"])
		}
		return l
	}
	if _, err := c.apply(ctx, "claude", first, nil); err != nil {
		t.Fatal(err)
	}
	before := entrance()
	deadline := time.Now().Add(10 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(serviceListenerHost, strconv.Itoa(before.Port)), 200*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the core did not open the entrance")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := c.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if after := entrance(); after != before {
		t.Fatal("a reconcile replaced the entrance")
	}
	// Anthropic is never reached directly: that request is refused and
	// nothing changes.
	if _, err := c.apply(ctx, "claude", directTarget, nil); err == nil {
		t.Fatal("Claude was assigned DIRECT")
	}
	if after := entrance(); after != before {
		t.Fatal("a refused change touched the entrance")
	}
	// Moving the last card off the server removes its endpoint and entrance.
	if _, err := c.apply(ctx, "openai", first, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.apply(ctx, "claude", "", nil); err != nil {
		t.Fatal(err)
	}
	if after := entrance(); after != before {
		t.Fatal("the endpoint still in use lost its entrance")
	}
	if _, err := c.apply(ctx, "openai", directTarget, nil); err != nil {
		t.Fatal(err)
	}
	saved, _ := c.read()
	if len(saved.routeListeners()) != 0 {
		t.Fatal("an entrance outlived its endpoint")
	}
}
