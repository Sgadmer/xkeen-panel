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
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// 2.9 on real cores: a device's connection to a service address reaches the
// far side of the VPN by name, the provider's DNS (the router's) never hears
// of the name, neither for TCP nor for UDP, and a killed core can not send a
// device that kept an old address to somebody else's site.
func TestFakeDNSRealCores(t *testing.T) {
	mihomo, xray := os.Getenv("MIHOMO_TEST_BINARY"), os.Getenv("XRAY_TEST_BINARY")
	if mihomo == "" || xray == "" {
		t.Skip("set MIHOMO_TEST_BINARY and XRAY_TEST_BINARY")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	type obj = map[string]any
	freePort := func() int {
		t.Helper()
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	var mu sync.Mutex
	var reached, routerAsked []string
	take := func(list *[]string) []string {
		time.Sleep(200 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		out := *list
		*list = nil
		return out
	}

	// The router's DNS: records every question it gets.
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		b := make([]byte, 2048)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			mu.Lock()
			routerAsked = append(routerAsked, string(b[12:n]))
			mu.Unlock()
			_, _ = pc.WriteTo(dnsReplyA(slices.Clone(b[:n]), "203.0.113.9"), from)
		}
	}()

	// Beyond the VPN server: a SOCKS5 recorder of what was asked for.
	far, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { far.Close() })
	go func() {
		for {
			conn, err := far.Accept()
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
				mu.Lock()
				reached = append(reached, host)
				mu.Unlock()
				_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				_, _ = conn.Read(b)
				_, _ = conn.Write([]byte("ok"))
			}()
		}
	}()

	run := func(bin string, args ...string) *exec.Cmd {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, args...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		return cmd
	}
	write := func(name string, value obj) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	vpnPort, entry := freePort(), freePort()
	run(xray, "run", "-config", write("vpn.json", obj{
		"inbounds": []obj{{"protocol": "vless", "listen": "127.0.0.1", "port": vpnPort,
			"settings": obj{"decryption": "none", "clients": []obj{{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}}}}},
		"outbounds": []obj{{"protocol": "socks", "settings": obj{"servers": []obj{{"address": "127.0.0.1", "port": far.Addr().(*net.TCPAddr).Port}}}}},
	}))
	waitPort(t, vpnPort)

	oldRouter, oldCore, oldPanel := routerDNS, fakeCorePort, fakePanelPort
	routerDNS, fakeCorePort, fakePanelPort = pc.LocalAddr().String(), freePort(), freePort()
	t.Cleanup(func() { routerDNS, fakeCorePort, fakePanelPort = oldRouter, oldCore, oldPanel })

	server := poolServer("vpn", "DE", strconv.Itoa(vpnPort))
	server.ID = 1
	key := xkeen.ServiceTargetID(server)
	path := write("mihomo.yaml", obj{
		"mixed-port": entry, "bind-address": "127.0.0.1", "external-controller": "127.0.0.1:" + strconv.Itoa(freePort()), "mode": "rule",
		"secret": "test-controller", "log-level": "silent", "ipv6": false,
		"rules":   []string{"DOMAIN-SUFFIX,direct.test,DIRECT", "MATCH,REJECT"},
		stateKey:  map[string]string{defaultID: key},
		lanDNSKey: obj{"version": 1, "interface": "br0"},
	})
	core := run(mihomo, "-d", dir, "-f", path)
	c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: xray, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return []models.Server{server} })
	c.validate = func(ctx context.Context, path string) error {
		return exec.CommandContext(ctx, mihomo, "-t", "-d", dir, "-f", path).Run()
	}
	c.fakeRoute = func(context.Context) error { return nil }
	ready := func() {
		t.Helper()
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
	}
	ready()
	resolver := &lanDNSResolver{reader: &Controller{path: c.path, http: c.http}, iface: "br0", fake: &c.fakeDNS}
	local, err := landns.ListenLocal(ctx, fakePanelPort, landns.Policy{Plan: resolver.realRoute})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(local.Close)
	if err = c.moveFakeDNS(ctx); err != nil {
		t.Fatal(err)
	}
	p, err := c.read()
	if err != nil {
		t.Fatal(err)
	}
	if rules := namesOf(p.doc["rules"]); len(rules) == 0 || !slices.Contains(rules, fakeRules(p.doc)[0]) {
		t.Fatal("stale addresses are not refused", rules)
	}

	ask := func(name string) (netip.Addr, error) {
		q := dnsQuestion(name, 1)
		answer, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		b, err := resolver.route(name).Resolve(answer, name, q)
		if err != nil {
			return netip.Addr{}, err
		}
		addr, _ := singleA(b, len(q))
		return addr, nil
	}
	dial := func(command byte, addr netip.Addr, port uint16) (net.Conn, int) {
		t.Helper()
		conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(entry), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		b := make([]byte, 10)
		_, _ = conn.Write([]byte{5, 1, 0})
		_, _ = io.ReadFull(conn, b[:2])
		ip := addr.As4()
		_, _ = conn.Write(binary.BigEndian.AppendUint16(append([]byte{5, command, 0, 1}, ip[:]...), port))
		_, _ = io.ReadFull(conn, b)
		return conn, int(binary.BigEndian.Uint16(b[8:]))
	}
	tcp := func(addr netip.Addr) []string {
		t.Helper()
		take(&reached)
		conn, _ := dial(1, addr, 443)
		_, _ = conn.Write([]byte("not a TLS hello"))
		_, _ = conn.Read(make([]byte, 4))
		conn.Close()
		return take(&reached)
	}
	quiet := func(when string) {
		t.Helper()
		if asked := take(&routerAsked); len(asked) != 0 {
			t.Fatalf("%s: the router's DNS was asked: %q", when, asked)
		}
	}

	a, err := ask("a.test")
	if err != nil || !fakeSlice(1).Contains(a) {
		t.Fatal("no service address", a, err)
	}
	if got := take(&reached); len(got) != 0 {
		t.Fatal("answering needed a question through the VPN", got)
	}
	if got := tcp(a); !slices.Equal(got, []string{"a.test"}) {
		t.Fatal("the far side did not get the name", got)
	}
	quiet("TCP")

	// UDP: the core looks the name up, and does it through the name's card:
	// the encrypted DNS is contacted from beyond the VPN.
	control, relay := dial(3, netip.AddrFrom4([4]byte{}), 0)
	udp, err := net.Dial("udp4", "127.0.0.1:"+strconv.Itoa(relay))
	if err != nil {
		t.Fatal(err)
	}
	ip := a.As4()
	_, _ = udp.Write(append(append([]byte{0, 0, 0, 1}, ip[:]...), 0x13, 0x88, 'h', 'i'))
	time.Sleep(time.Second)
	udp.Close()
	control.Close()
	if got := take(&reached); !slices.Contains(got, lanDoHPrimary) {
		t.Fatal("UDP: the name was not looked up through the VPN", got)
	}
	quiet("UDP")

	if route := resolver.route("site.direct.test"); route.Kind != landns.Local {
		t.Fatal("a direct exception got the VPN's answer", route.Kind)
	}

	// The core dies and comes back with an empty table.
	_ = core.Process.Kill()
	_ = core.Wait()
	run(mihomo, "-d", dir, "-f", path)
	ready()
	if got, err := ask("b.test"); err == nil && got == a {
		t.Fatal("b got the address a device still uses for a")
	}
	select {
	case <-c.fakeDNS.rotate:
	default:
		t.Fatal("the restart was not noticed")
	}
	begin := time.Now()
	if err = c.moveFakeDNS(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("moved to a fresh part of the range in %v", time.Since(begin).Round(time.Millisecond))
	if got := tcp(a); len(got) != 0 {
		t.Fatal("an old address led somewhere", got)
	}
	for _, name := range []string{"b.test", "a.test"} {
		addr, err := ask(name)
		if err != nil || !fakeSlice(2).Contains(addr) {
			t.Fatal(name, addr, err)
		}
		if got := tcp(addr); !slices.Equal(got, []string{name}) {
			t.Fatal(name, got)
		}
	}
	// The core remembers a limited number of names. One it dropped gets a new
	// address; that is not a restart, and the old address opens nothing else.
	old, err := ask("a.test")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[netip.Addr]string{old: "a.test"}
	for i := range 1500 {
		name := "n" + strconv.Itoa(i) + ".test"
		addr, err := ask(name)
		if err != nil {
			t.Fatal(name, err)
		}
		if holder, taken := seen[addr]; taken {
			t.Fatal("one address for two names", addr, holder, name)
		}
		seen[addr] = name
	}
	if addr, err := ask("A.Test"); err != nil || !slices.Equal(tcp(addr), []string{"a.test"}) {
		t.Fatal("a name the core dropped can not be opened again", addr, err)
	} else if addr != old {
		if got := tcp(old); len(got) != 0 {
			t.Fatal("a dropped address led somewhere", got)
		}
	}
	if !c.fakeDNS.live() {
		t.Fatal("many names were taken for a restart of the core")
	}
	quiet("many names")
	// An ordinary reload keeps the addresses devices already have.
	c.mu.Lock()
	_, err = c.apply(ctx, "", "", func(p *profile) error { p.doc["log-level"] = "error"; return nil })
	c.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if addr, err := ask("b.test"); err != nil || !slices.Equal(tcp(addr), []string{"b.test"}) {
		t.Fatal("a reload lost the table", addr, err)
	}
	quiet("after the restart")

	// The owner's switch: real addresses through the same card, and what was
	// issued before leads nowhere.
	if a, err = ask("a.test"); err != nil {
		t.Fatal(err)
	}
	if err = c.SetFakeDNS(ctx, false); err != nil {
		t.Fatal(err)
	}
	if p, err = c.read(); err != nil || p.doc["dns"] != nil {
		t.Fatal("the core still has the panel's DNS section", err)
	}
	take(&reached)
	if addr, err := ask("a.test"); err == nil {
		t.Fatal("the fixture has no DNS beyond the VPN, yet an address came", addr)
	}
	if got := take(&reached); !slices.Contains(got, lanDoHPrimary) {
		t.Fatal("the real address was not asked through the VPN", got)
	}
	if got := tcp(a); len(got) != 0 {
		t.Fatal("an address issued before the switch led somewhere", got)
	}
	if err = c.SetFakeDNS(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ask("a.test"); err == nil {
		t.Fatal("addresses were issued before the move to a fresh slice")
	}
	if err = c.moveFakeDNS(ctx); err != nil {
		t.Fatal(err)
	}
	if addr, err := ask("a.test"); err != nil || !fakeSlice(3).Contains(addr) || !slices.Equal(tcp(addr), []string{"a.test"}) {
		t.Fatal(addr, err)
	}
	quiet("after the switch")
}
