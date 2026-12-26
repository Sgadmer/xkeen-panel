package cardcontroller

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

const macA, macB = "02:00:00:00:00:0a", "02:00:00:00:00:0b"

func TestDeviceRulesLeaveNoDirectPath(t *testing.T) {
	direct := map[string]bool{"DIRECT": true, "REJECT": true, "card-direct": true, "card-block": true}
	rules := []string{
		"IP-CIDR6,2000::/3,card-block,no-resolve",
		"DOMAIN-SUFFIX,bank.test,DIRECT",
		"DOMAIN-SUFFIX,video.test,card-video",
		"DOMAIN-SUFFIX,video.test,card-block",
		"AND,((NETWORK,udp),(DST-PORT,443)),card-block",
		"SUB-RULE,(DST-PORT,8080),owner-rules",
		"IP-CIDR,10.0.0.0/8,card-direct,no-resolve",
		"RULE-SET,late,card-late,no-resolve",
		"RULE-SET,late,card-block,no-resolve",
		"MATCH,card-default",
		"MATCH,card-block",
		"DOMAIN,unreachable.test,DIRECT",
	}
	got, err := deviceCopy(rules, "own", func(s string) bool { return direct[s] })
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"IP-CIDR6,2000::/3,card-block,no-resolve",
		"DOMAIN-SUFFIX,bank.test,DIRECT",
		"DOMAIN-SUFFIX,video.test,own",
		"DOMAIN-SUFFIX,video.test,card-block",
		"AND,((NETWORK,udp),(DST-PORT,443)),card-block",
		"DST-PORT,8080,own",
		"IP-CIDR,10.0.0.0/8,card-direct,no-resolve",
		"MATCH,own",
		"MATCH," + deviceBlock,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A profile whose rest goes directly keeps that for the device as well,
	// but anything meant for the VPN still uses its own proxy.
	got, _ = deviceCopy([]string{"DOMAIN,a.test,card-a", "MATCH,DIRECT"}, "own", func(s string) bool { return direct[s] })
	if !slices.Equal(got, []string{"DOMAIN,a.test,own", "MATCH,DIRECT", "MATCH,own", "MATCH," + deviceBlock}) {
		t.Fatal(got)
	}
}

func TestDeviceExitsSetting(t *testing.T) {
	id := strings.Repeat("ab", 16)
	exits := deviceExits{
		Devices:   []deviceExit{{MAC: macA, Card: id, Addresses: []string{"192.168.1.7"}}},
		Endpoints: map[string]ExitProxyEndpoint{id: {Protocol: "socks5", Host: "192.0.2.10", Port: 1080, Username: "u", Password: "p"}, strings.Repeat("cd", 16): {Protocol: "http", Host: "192.0.2.11", Port: 80}},
	}
	doc := map[string]interface{}{}
	exits.write(doc)
	raw, _ := yaml.Marshal(doc)
	var stored map[string]interface{}
	if err := yaml.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	back, err := readDeviceExits(stored)
	if err != nil || len(back.Endpoints) != 1 || back.Endpoints[id] != exits.Endpoints[id] || back.byAddress()["192.168.1.7"] != id {
		t.Fatal(back, err)
	}
	for name, damage := range map[string]func(map[string]interface{}){
		"unknown proxy":  func(m map[string]interface{}) { m["endpoints"] = map[string]interface{}{} },
		"public address": func(m map[string]interface{}) { object(list(m["devices"])[0])["addresses"] = []interface{}{"8.8.8.8"} },
		"no devices":     func(m map[string]interface{}) { m["devices"] = []interface{}{} },
		"wrong hardware": func(m map[string]interface{}) { object(list(m["devices"])[0])["mac"] = "x" },
	} {
		var broken map[string]interface{}
		_ = yaml.Unmarshal(raw, &broken)
		damage(object(broken[deviceExitsKey]))
		if _, err := readDeviceExits(broken); err == nil {
			t.Fatal("accepted: " + name)
		}
	}
	deviceExits{}.write(doc)
	if len(doc) != 0 {
		t.Fatal("credentials outlived the last device", doc)
	}
}

func TestDevicesAreFollowedByHardwareAddress(t *testing.T) {
	table, err := parseNeighbours(strings.NewReader("IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.7      0x1         0x2         02:00:00:00:00:0A     *        br0\n" +
		"192.168.1.8      0x1         0x0         00:00:00:00:00:00     *        br0\n" +
		"203.0.113.1      0x1         0x2         02:00:00:00:00:0b     *        eth3\n"))
	if err != nil || len(table) != 1 || table["192.168.1.7"] != macA {
		t.Fatal(table, err)
	}
	d := deviceExits{Devices: []deviceExit{{MAC: macA, Addresses: []string{"192.168.1.7"}}}}
	for _, tc := range []struct {
		name    string
		seen    map[string]string
		want    []string
		changed bool
	}{
		{"same", map[string]string{"192.168.1.7": macA}, []string{"192.168.1.7"}, false},
		{"asleep keeps its address", nil, []string{"192.168.1.7"}, false},
		{"moved", map[string]string{"192.168.1.9": macA}, []string{"192.168.1.9"}, true},
		{"address given to another device", map[string]string{"192.168.1.7": macB}, []string{}, true},
	} {
		next, changed := d.follow(tc.seen)
		if changed != tc.changed || !slices.Equal(next.Devices[0].Addresses, tc.want) {
			t.Fatal(tc.name, next, changed)
		}
	}
	if d.Devices[0].Addresses[0] != "192.168.1.7" {
		t.Fatal("the original was changed")
	}
}

// recordingSOCKS notes the names it is asked for and answers "ok".
func recordingSOCKS(t *testing.T, note func(string)) (port int, stop func()) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stop = sync.OnceFunc(func() { l.Close() })
	t.Cleanup(stop)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				b := make([]byte, 300)
				if _, err := io.ReadFull(conn, b[:2]); err != nil {
					return
				}
				_, _ = io.ReadFull(conn, b[:b[1]])
				_, _ = conn.Write([]byte{5, 0})
				if _, err := io.ReadFull(conn, b[:5]); err != nil {
					return
				}
				host := ""
				if b[3] == 3 {
					n := int(b[4])
					_, _ = io.ReadFull(conn, b[:n+2])
					host = string(b[:n])
				} else {
					first := b[4]
					_, _ = io.ReadFull(conn, b[:5])
					host = netip.AddrFrom4([4]byte{first, b[0], b[1], b[2]}).String()
				}
				note(host)
				_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				for {
					n, err := conn.Read(b)
					if err != nil {
						return
					}
					if strings.HasPrefix(string(b[:n]), "GET ") { // a control site
						_, _ = io.WriteString(conn, "HTTP/1.1 204 No Content\r\n\r\n")
						return
					}
					_, _ = conn.Write([]byte("ok"))
				}
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, stop
}

type deviceFixture struct {
	t          *testing.T
	ctx        context.Context
	c          *Controller
	entry      int
	directPort int
	echoPort   int
	stopProxy  func()
	neighbours func(map[string]string)
	mu         sync.Mutex
	seen       []string
	core       func()
}

const deviceProxyID = "aabbccddeeff00112233445566778899"

// refusing adds faster servers that do not reach the device's proxy: like the
// real ones, they leave the connection hanging.
func newDeviceFixture(t *testing.T, target func(key string) string, isp map[string]any, refusing ...string) *deviceFixture {
	t.Helper()
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	type obj = map[string]any
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	f := &deviceFixture{t: t, ctx: ctx}
	free := func() int {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	note := func(where string) func(string) {
		return func(host string) { f.mu.Lock(); f.seen = append(f.seen, where+" "+host); f.mu.Unlock() }
	}
	vpnExit, _ := recordingSOCKS(t, note("VPN"))
	ownExit, stop := recordingSOCKS(t, note("OWN"))
	f.stopProxy = stop
	direct, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { direct.Close() })
	f.directPort = direct.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := direct.Accept()
			if err != nil {
				return
			}
			note("DIRECT")("")
			_, _ = conn.Write([]byte("ok"))
			conn.Close()
		}
	}()
	echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { echo.Close() })
	f.echoPort = echo.LocalAddr().(*net.UDPAddr).Port
	go func() {
		b := make([]byte, 100)
		for {
			n, from, err := echo.ReadFrom(b)
			if err != nil {
				return
			}
			note("UDP")("")
			_, _ = echo.WriteTo(b[:n], from)
		}
	}()
	start := func(bin string, args ...string) func() {
		cmd := exec.CommandContext(ctx, bin, args...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		t.Cleanup(stop)
		return stop
	}
	write := func(name string, value obj) string {
		raw, _ := json.Marshal(value)
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	vpnPort := free()
	inbound := func(tag string, port int) obj {
		return obj{"tag": tag, "protocol": "vless", "listen": "127.0.0.1", "port": port,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}}}}
	}
	hang, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hang.Close() })
	go func() {
		for {
			conn, err := hang.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(io.Discard, conn); conn.Close() }()
		}
	}()
	inbounds, servers := []obj{inbound("vpn", vpnPort)}, []models.Server{}
	for i, name := range refusing {
		port := free()
		s := poolServer(name, "DE", strconv.Itoa(port))
		s.ID, s.ProbeKind, s.Latency, s.LastChecked = i+2, "https", 5+i, time.Now()
		servers = append(servers, s)
		inbounds = append(inbounds, inbound(name, port))
	}
	first := []obj{}
	if len(refusing) > 0 {
		first = append(first, obj{"type": "field", "inboundTag": refusing, "ip": []string{"192.0.2.10/32"}, "outboundTag": "hang"})
	}
	start(xray, "run", "-config", write("vpn.json", obj{
		"inbounds": inbounds,
		"outbounds": []obj{{"tag": "exit", "protocol": "socks", "settings": obj{"servers": []obj{{"address": "127.0.0.1", "port": vpnExit}}}},
			{"tag": "own", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(ownExit), "finalRules": xrayLoopbackAllowed}},
			{"tag": "hang", "protocol": "freedom", "settings": obj{"redirect": hang.Addr().String(), "finalRules": xrayLoopbackAllowed}},
			{"tag": "udp", "protocol": "freedom", "settings": obj{"redirect": "127.0.0.1:" + strconv.Itoa(f.echoPort), "finalRules": xrayLoopbackAllowed}}},
		"routing": obj{"rules": append(first, obj{"type": "field", "ip": []string{"192.0.2.10/32"}, "outboundTag": "own"}, obj{"type": "field", "network": "udp", "outboundTag": "udp"})},
	}))
	waitPort(t, vpnPort)
	server := poolServer("vpn", "DE", strconv.Itoa(vpnPort))
	server.ID, server.ProbeKind, server.Latency, server.LastChecked = 1, "https", 20, time.Now()
	servers = append(servers, server)
	f.entry = free()
	config := obj{
		"mixed-port": f.entry, "bind-address": "127.0.0.1", "external-controller": "127.0.0.1:" + strconv.Itoa(free()), "mode": "rule",
		"secret": "test-controller", "log-level": "silent", "ipv6": false,
		"rules":  []string{"DST-PORT," + strconv.Itoa(f.directPort) + ",DIRECT", "MATCH,REJECT"},
		stateKey: map[string]string{defaultID: target(xkeen.ServiceTargetID(server))},
	}
	if isp != nil {
		config[ispKey] = isp
	}
	path := write("mihomo.yaml", config)
	stopCore := start(mihomo, "-d", dir, "-f", path)
	f.core = func() { stopCore(); start(mihomo, "-d", dir, "-f", path) }
	f.c = New(path, dir, xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return servers })
	f.c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, mihomo, "-t", "-d", dir, "-f", path).Run()
	}
	table, tableMu := map[string]string{}, sync.Mutex{}
	f.neighbours = func(next map[string]string) { tableMu.Lock(); table = next; tableMu.Unlock() }
	f.c.neighbours = func() (map[string]string, error) { tableMu.Lock(); defer tableMu.Unlock(); return table, nil }
	previous, probeURL := deviceNetwork, poolProbeURL
	deviceNetwork, poolProbeURL = netip.Addr.IsLoopback, "http://127.0.0.1:9/"
	t.Cleanup(func() { deviceNetwork, poolProbeURL = previous, probeURL })
	p, err := f.c.read()
	if err != nil {
		t.Fatal(err)
	}
	for !p.api.ruleMode(ctx) {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err = f.c.saveExitCards(exitCardsFile{Cards: []savedExitCard{{ID: deviceProxyID, Endpoint: ExitProxyEndpoint{Protocol: "socks5", Host: "192.0.2.10", Port: 1080}}}}); err != nil {
		t.Fatal(err)
	}
	if err = f.c.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *deviceFixture) take() []string {
	time.Sleep(150 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.seen
	f.seen = nil
	return out
}

func (f *deviceFixture) dial(from string, command byte, host string, port int) (net.Conn, int) {
	f.t.Helper()
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: time.Second}
	conn, err := d.Dial("tcp4", "127.0.0.1:"+strconv.Itoa(f.entry))
	if err != nil {
		f.t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	b := make([]byte, 10)
	_, _ = conn.Write([]byte{5, 1, 0})
	_, _ = io.ReadFull(conn, b[:2])
	request := append([]byte{5, command, 0, 3, byte(len(host))}, host...)
	_, _ = conn.Write(binary.BigEndian.AppendUint16(request, uint16(port)))
	_, _ = io.ReadFull(conn, b)
	return conn, int(binary.BigEndian.Uint16(b[8:]))
}

// open connects from a device and reports where the connection came out.
func (f *deviceFixture) open(from, host string, port int) []string {
	f.t.Helper()
	f.take()
	conn, _ := f.dial(from, 1, host, port)
	_, _ = conn.Write([]byte("hello"))
	_, _ = conn.Read(make([]byte, 2))
	conn.Close()
	return f.take()
}

func (f *deviceFixture) udp(from string) bool {
	f.t.Helper()
	f.take()
	control, relay := f.dial(from, 3, "0.0.0.0", 0)
	defer control.Close()
	conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: net.ParseIP(from)}, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: relay})
	if err != nil {
		f.t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write(append([]byte{0, 0, 0, 1, 192, 0, 2, 77, 0x13, 0x88}, "hi"...))
	return slices.Contains(f.take(), "UDP ")
}

// П.3 on real cores.
func TestDeviceOwnProxyRealCores(t *testing.T) {
	f := newDeviceFixture(t, func(key string) string { return key }, nil)
	const first, second, other = "127.0.0.2", "127.0.0.4", "127.0.0.3"
	expect := func(what string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("%s: came out at %q, want %q", what, got, want)
		}
	}
	expect("before", f.open(first, "a.test", 443), "VPN a.test")
	if !f.udp(first) {
		t.Fatal("the fixture does not carry UDP")
	}
	f.neighbours(map[string]string{first: macA, other: macB})
	held, _ := f.dial(first, 1, "long.test", 443)
	defer held.Close()
	_, _ = held.Write([]byte("hello"))
	if _, err := io.ReadFull(held, make([]byte, 2)); err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetDeviceExit(f.ctx, macA, deviceProxyID); err != nil {
		t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := held.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("a connection opened before keeps the previous exit", err)
	}
	expect("the device", f.open(first, "a.test", 443), "OWN a.test")
	expect("another device", f.open(other, "a.test", 443), "VPN a.test")
	expect("a direct exception", f.open(first, "127.0.0.1", f.directPort), "DIRECT ")

	// The device got another address.
	f.neighbours(map[string]string{second: macA, first: macB})
	if card, ok := f.c.deviceCard(netip.MustParseAddr(second)); !ok || card != deviceProxyID {
		t.Fatal("a DNS question did not bring the rules to the new address", card, ok)
	}
	expect("the new address", f.open(second, "a.test", 443), "OWN a.test")
	expect("the old address, now another device's", f.open(first, "a.test", 443), "VPN a.test")
	if card, ok := f.c.deviceCard(netip.MustParseAddr(first)); !ok || card != "" {
		t.Fatal(card, ok)
	}

	// The core restarts by itself from the same profile.
	f.core()
	p, _ := f.c.read()
	for !p.api.ruleMode(f.ctx) && f.ctx.Err() == nil {
		time.Sleep(20 * time.Millisecond)
	}
	expect("after a restart of the core", f.open(second, "a.test", 443), "OWN a.test")

	// The saved card can not disappear from under the device, nor IPv6 open.
	if _, err := f.c.DeleteExitProxyCard(f.ctx, deviceProxyID, "saved", true, false); err == nil {
		t.Fatal("a proxy in use by a device was deleted")
	}
	if _, err := f.c.SetIPv6Block(f.ctx, ipv6BlockOff); err == nil {
		t.Fatal("IPv6 was opened past the device's proxy")
	}

	// The proxy is down: blocked, no other way out.
	f.stopProxy()
	if got := f.open(second, "a.test", 443); len(got) != 0 {
		t.Fatal("with its proxy down the device got out", got)
	}
	expect("another device meanwhile", f.open(first, "a.test", 443), "VPN a.test")

	if err := f.c.SetDeviceExit(f.ctx, macA, ""); err != nil {
		t.Fatal(err)
	}
	expect("after removal", f.open(second, "a.test", 443), "VPN a.test")
	raw, _ := os.ReadFile(f.c.path)
	if strings.Contains(string(raw), "192.0.2.10") || strings.Contains(string(raw), deviceRules) {
		t.Fatal("the device's proxy was left in the profile")
	}
}

// A proxy that can not carry UDP must not let it out through the common VPN.
func TestDeviceUDPIsNotCarriedAround(t *testing.T) {
	f := newDeviceFixture(t, func(key string) string { return key }, nil)
	const http = "00112233445566778899aabbccddeeff"
	if err := f.c.saveExitCards(exitCardsFile{Cards: []savedExitCard{{ID: http, Endpoint: ExitProxyEndpoint{Protocol: "http", Host: "192.0.2.10", Port: 1080}}}}); err != nil {
		t.Fatal(err)
	}
	f.neighbours(map[string]string{"127.0.0.2": macA})
	if err := f.c.SetDeviceExit(f.ctx, macA, http); err != nil {
		t.Fatal(err)
	}
	if f.udp("127.0.0.2") {
		t.Fatal("UDP of the device went out through the common VPN")
	}
	if !f.udp("127.0.0.3") {
		t.Fatal("UDP of the others is broken")
	}
}

// The common proxy is removed and its cards wait: the device with its own
// proxy keeps working, everybody else stays blocked. Its server comes from a
// twin of its own, and a proxy no server works with blocks only the device.
func TestDeviceProxyWithPoolAndPausedCommonProxy(t *testing.T) {
	f := newDeviceFixture(t, func(string) string { return allPoolID }, map[string]any{
		"vacant": true, "paused": true, "protocol": "socks5", "host": "", "port": 10000, "all_traffic": true, "kill_switch": true,
		"default_services": true, "individual_modes": true, "services": map[string]any{},
	})
	works := true
	f.c.probePoolExit = func(_ context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error) {
		if exit.Host != "192.0.2.10" {
			t.Error("a wrong proxy was checked", exit.Host)
		}
		return slices.Repeat([]bool{works}, len(routes)), nil
	}
	f.neighbours(map[string]string{"127.0.0.2": macA})
	if err := f.c.SetDeviceExit(f.ctx, macA, deviceProxyID); err != nil {
		t.Fatal(err)
	}
	f.c.reachDirect = func(context.Context, string) bool {
		t.Error("the router went to the proxy directly without need")
		return false
	}
	round := func() {
		t.Helper()
		if s := f.c.deviceExits.states[deviceProxyID]; s != nil {
			s.next = time.Time{}
			for id, v := range s.cache {
				v.at = v.at.Add(-deviceRecheck)
				s.cache[id] = v
			}
		}
		if _, err := f.c.MaintainPools(f.ctx); err != nil {
			t.Fatal(err)
		}
	}
	round()
	if got := f.open("127.0.0.2", "a.test", 443); !slices.Equal(got, []string{"OWN a.test"}) {
		t.Fatal(got)
	}
	if got := f.open("127.0.0.3", "a.test", 443); len(got) != 0 {
		t.Fatal("a paused route let traffic out", got)
	}
	held, _ := f.dial("127.0.0.2", 1, "long.test", 443)
	defer held.Close()
	if err := f.c.Reconcile(f.ctx); err != nil {
		t.Fatal(err)
	}
	_, _ = held.Write([]byte("still here"))
	if _, err := held.Read(make([]byte, 2)); err != nil {
		t.Fatal("ordinary maintenance closed the device's connection", err)
	}
	works = false
	for range 4 {
		round()
	}
	view, err := f.c.DeviceExits(f.ctx)
	if err != nil || len(view) != 1 || !view[0].Blocked {
		t.Fatal("no server works with the proxy, yet the device is not paused", view, err)
	}
	if got := f.open("127.0.0.2", "a.test", 443); len(got) != 0 {
		t.Fatal(got)
	}
	trouble := func() *ExitTrouble {
		t.Helper()
		cards, err := f.c.ExitProxyCards()
		if err != nil || len(cards.Cards) != 1 {
			t.Fatal(cards, err)
		}
		return cards.Cards[0].Trouble
	}
	for i := 0; trouble() == nil && i < 60; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if found := trouble(); found == nil || found.Reason != troubleSites {
		t.Fatal("the owner is not told why the device waits", found)
	}
	works = true
	s := f.c.deviceExits.states[deviceProxyID]
	for id, v := range s.cache { // the refusal has expired
		v.at = v.at.Add(-compatRefusedHold)
		s.cache[id] = v
	}
	for range 3 {
		round()
	}
	if got := f.open("127.0.0.2", "a.test", 443); !slices.Equal(got, []string{"OWN a.test"}) {
		t.Fatal("the device did not resume by itself", got)
	}
	if trouble() != nil {
		t.Fatal("the reason stayed after the proxy recovered")
	}
}

func TestDeviceDNSUsesItsOwnProxy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.yaml")
	if err := os.WriteFile(path, []byte("x: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Lstat(path)
	own := dnsClient{path: dnsPath{"own", landns.Proxy}}
	r := &lanDNSResolver{reader: &Controller{path: path}, file: st, plan: &lanDNSPlan{fallback: "", fake: -1, devices: map[string]dnsClient{"card": own}}}
	ruled := true
	r.device = func(a netip.Addr) (string, bool) {
		if a.String() == "192.168.1.7" {
			return "card", ruled
		}
		return "", true
	}
	if got := r.routeFor("site.test", netip.MustParseAddr("192.168.1.7")); got.Key != "own" || got.Resolve == nil {
		t.Fatal("the device does not ask through its own proxy", got)
	}
	if got := r.routeFor("site.test", netip.MustParseAddr("192.168.1.8")); got.Resolve != nil {
		t.Fatal("another device got an answer though the common route has no path", got)
	}
	if got := r.routeFor("printer.lan", netip.MustParseAddr("192.168.1.7")); got.Kind != landns.Local {
		t.Fatal("a local name left the house", got)
	}
	ruled = false
	if got := r.routeFor("site.test", netip.MustParseAddr("192.168.1.7")); got.Resolve != nil {
		t.Fatal("answered before the rules know the device's address", got)
	}
}

// As on the owner's router: most VPN servers do not get through to the proxy
// and just keep silent. The real checks, with their real time limits, must
// find the one that does, before the device is moved and also afterwards.
func TestDeviceProxyFindsAWorkingServerRealChecks(t *testing.T) {
	previous := exitControlTargets
	exitControlTargets = []string{"http://one.check.test/", "http://two.check.test/"}
	t.Cleanup(func() { exitControlTargets = previous })
	f := newDeviceFixture(t, func(string) string { return allPoolID }, nil, "silent1", "silent2", "silent3")
	const device = "127.0.0.2"
	f.neighbours(map[string]string{device: macA})
	if err := f.c.SetDeviceExit(f.ctx, macA, deviceProxyID); err != nil {
		t.Fatal(err)
	}
	if got := f.open(device, "a.test", 443); !slices.Contains(got, "OWN a.test") {
		t.Fatal("the device was moved to a server that does not reach its proxy", got)
	}

	// The server in use stops reaching the proxy, and nothing is known.
	p, err := f.c.read()
	if err != nil {
		t.Fatal(err)
	}
	twin := p.deviceHop(deviceProxyID)
	live, err := p.api.selectors(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	works := live[nodePrefix+twin].Now
	for _, name := range live[nodePrefix+twin].All {
		if name != works && name != "REJECT" {
			if err = p.api.selectPoolMember(f.ctx, nodePrefix+twin, strings.TrimPrefix(name, nodePrefix)); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	f.c.deviceExits.published, f.c.deviceExits.states, f.c.poolPinned = nil, nil, nil
	for range 4 {
		if s := f.c.deviceExits.states[deviceProxyID]; s != nil {
			s.next = time.Time{} // the test runs rounds back to back
		}
		if _, err = f.c.MaintainPools(f.ctx); err != nil {
			t.Fatal(err)
		}
		if live, _ = p.api.selectors(f.ctx); live[nodePrefix+twin].Now == works {
			break
		}
	}
	if live[nodePrefix+twin].Now != works {
		t.Fatal("the background check did not find the working server")
	}
	if got := f.open(device, "b.test", 443); !slices.Contains(got, "OWN b.test") {
		t.Fatal(got)
	}

	// The device goes back and gets the proxy again later. The core remembers
	// what this group used last; that must not win over what is known to work.
	for _, name := range live[nodePrefix+twin].All {
		if name != works && name != "REJECT" {
			if err = p.api.selectPoolMember(f.ctx, nodePrefix+twin, strings.TrimPrefix(name, nodePrefix)); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err = f.c.SetDeviceExit(f.ctx, macA, ""); err != nil {
		t.Fatal(err)
	}
	if err = f.c.SetDeviceExit(f.ctx, macA, deviceProxyID); err != nil {
		t.Fatal(err)
	}
	if got := f.open(device, "c.test", 443); !slices.Contains(got, "OWN c.test") {
		t.Fatal("the core's memory of an old server won over a working one", got)
	}
}
