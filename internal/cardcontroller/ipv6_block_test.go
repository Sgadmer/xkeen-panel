package cardcontroller

import (
	"bufio"
	"bytes"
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
	"strings"
	"sync"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func TestIPv6BlockModes(t *testing.T) {
	for in, want := range map[any]string{nil: ipv6BlockPolicy, "": ipv6BlockPolicy, "bogus": ipv6BlockPolicy, "off": "off", "all": "all", "policy": "policy", true: ipv6BlockPolicy} {
		doc := map[string]interface{}{}
		if in != nil {
			doc[ipv6BlockKey] = in
		}
		if got := readIPv6Block(doc); got != want {
			t.Errorf("%v → %s, want %s", in, got, want)
		}
	}
	// The refused prefixes can never contain an IPv4 address, and never a
	// local IPv6 range.
	for _, raw := range ipv6InternetPrefixes {
		p := netip.MustParsePrefix(raw)
		for _, local := range []string{"::1", "fd00::1", "fdc9:cbe5:97ea::1", "fe80::1", "ff02::1", "::ffff:192.168.1.1", "::ffff:8.8.8.8"} {
			if p.Contains(netip.MustParseAddr(local)) {
				t.Fatalf("%s must not refuse %s", raw, local)
			}
		}
		if p.Addr().Is4() || p.Addr().Is4In6() {
			t.Fatalf("%s is not an IPv6 internet prefix", raw)
		}
	}
	if !netip.MustParsePrefix("2000::/3").Contains(netip.MustParseAddr("2a00:1450:4001::5")) {
		t.Fatal("global unicast must be refused")
	}
}

func TestIPv6BlockRenderedFirst(t *testing.T) {
	key := strings.Repeat("a", 64)
	peers := map[string]cardEndpoint{key: {name: nodePrefix + key, CardProxy: xkeen.CardProxy{Port: 12345}}}
	cards := []xkeen.ServiceRouteView{{RoutingService: xkeen.RoutingService{ID: "claude", Domains: []string{"domain:claude.example"}}}}
	for _, mode := range []string{"", ipv6BlockPolicy, ipv6BlockAll, ipv6BlockOff} {
		doc := map[string]interface{}{"mode": "rule",
			"proxies": []interface{}{map[string]interface{}{"name": "NativeVPN", "type": "http", "server": "127.0.0.1", "port": 1}},
			"rules":   []interface{}{"DOMAIN,home.example,DIRECT", "MATCH,NativeVPN"}}
		if mode != "" {
			doc[ipv6BlockKey] = mode
		}
		p := profile{doc: doc, assigned: map[string]string{defaultID: key, "claude": key}}
		expected, err := render(&p, cards, peers, true)
		if err != nil {
			t.Fatal(err)
		}
		rules := namesOf(doc["rules"])
		blocked := mode != ipv6BlockOff
		if got := len(rules) >= 2 && rules[0] == "IP-CIDR6,2000::/3,"+ipv6GuardGroup+",no-resolve" && rules[1] == "IP-CIDR6,64:ff9b::/96,"+ipv6GuardGroup+",no-resolve"; got != blocked {
			t.Fatalf("mode %q: IPv6 refusal first=%v, want %v: %v", mode, got, blocked, rules[:3])
		}
		if blocked && expected[ipv6GuardGroup] != "REJECT" {
			t.Fatalf("mode %q: guard group must be REJECT", mode)
		}
		if !blocked && (slices.ContainsFunc(rules, func(r string) bool { return strings.Contains(r, ipv6GuardGroup) }) || expected[ipv6GuardGroup] != "") {
			t.Fatalf("mode off must add nothing: %v", rules)
		}
	}
}

type fakeIPv6Router struct {
	mu     sync.Mutex
	calls  []string
	path   string
	active bool
}

func (f *fakeIPv6Router) Apply(_ context.Context, all bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := os.ReadFile(f.path)
	f.calls = append(f.calls, strconv.FormatBool(all)+"@"+readIPv6BlockRaw(raw))
	f.active = all
	return nil
}
func (f *fakeIPv6Router) Active(context.Context) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func readIPv6BlockRaw(raw []byte) string {
	var doc map[string]interface{}
	if json.Unmarshal(raw, &doc) != nil {
		// YAML on disk: look for the key textually.
		for _, line := range strings.Split(string(raw), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), ipv6BlockKey+":"); ok {
				return strings.Trim(strings.TrimSpace(v), `"'`)
			}
		}
		return ipv6BlockPolicy
	}
	return readIPv6Block(doc)
}

// On the real core: the refusal rule rejects IPv6 to the internet and does
// not catch IPv4 (TCP and UDP); the setting moves to «all» only after the
// router rule is on, and leaves it only after the core is reconfigured.
func TestIPv6BlockRealMihomo(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	t.Run("rule semantics", func(t *testing.T) {
		echoTCP, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer echoTCP.Close()
		go func() {
			for {
				c, err := echoTCP.Accept()
				if err != nil {
					return
				}
				go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
			}
		}()
		echoUDP, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer echoUDP.Close()
		go func() {
			buf := make([]byte, 2048)
			for {
				n, from, err := echoUDP.ReadFrom(buf)
				if err != nil {
					return
				}
				_, _ = echoUDP.WriteTo(buf[:n], from)
			}
		}()
		dir := t.TempDir()
		port := freeTCPPort(t)
		rules := ipv6BlockRules(map[string]interface{}{})
		rules = append(rules, "MATCH,DIRECT")
		cfg := map[string]any{"socks-port": port, "allow-lan": false, "mode": "rule", "log-level": "info", "ipv6": true,
			"proxy-groups": []any{map[string]any{"name": ipv6GuardGroup, "type": "select", "proxies": []string{"REJECT"}}},
			"rules":        rules}
		raw, _ := json.Marshal(cfg)
		path := filepath.Join(dir, "config.yaml")
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
		var logs syncBuffer
		cmd.Stdout, cmd.Stderr = &logs, &logs
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { cancel(); _ = cmd.Wait() }()
		if !socksUDPRoundTrip(t, port, echoUDP.LocalAddr().(*net.UDPAddr)) {
			t.Fatal("IPv4 UDP must not be caught by the IPv6 refusal")
		}
		if !socksTCPEcho(t, port, []byte{1, 127, 0, 0, 1}, echoTCP.Addr().(*net.TCPAddr).Port) {
			t.Fatal("IPv4 TCP must not be caught by the IPv6 refusal")
		}
		v6 := append([]byte{4}, netip.MustParseAddr("2001:db8::1").AsSlice()...)
		_ = socksTCPEcho(t, port, v6, 80)
		deadline := time.Now().Add(3 * time.Second)
		for !strings.Contains(logs.String(), "2001:db8::1") && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		var line string
		sc := bufio.NewScanner(strings.NewReader(logs.String()))
		for sc.Scan() {
			if strings.Contains(sc.Text(), "2001:db8::1") {
				line = sc.Text()
			}
		}
		if !strings.Contains(line, ipv6GuardGroup) {
			t.Fatalf("IPv6 internet connection was not refused by the guard: %q", line)
		}
	})
	t.Run("setting order", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		controller := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeTCPPort(t)))
		servers := []models.Server{{Name: "first", RawURI: "vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@127.0.0.1:9989?type=tcp"}}
		first := xkeen.ServiceTargetID(servers[0])
		base := map[string]interface{}{
			"external-controller": controller, "secret": "synthetic-ipv6", "mode": "rule",
			"rules":  []string{"DOMAIN-SUFFIX,direct.fixture,DIRECT", "MATCH,DIRECT"},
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
		c := New(path, dir, xkeen.Runtime{Core: xkeen.CoreMihomo, XrayConfDir: filepath.Join(dir, "configs")}, func() []models.Server { return servers })
		c.validate = func(ctx context.Context, path string) error {
			return exec.CommandContext(ctx, core, "-t", "-d", dir, "-f", path).Run()
		}
		c.prepare = func(_ xkeen.Runtime, _ string, _ models.Server) (xkeen.CardProxy, error) {
			return xkeen.CardProxy{Port: 59999, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", ServerName: "test.invalid", Fingerprint: strings.Repeat("a", 64)}, nil
		}
		router := &fakeIPv6Router{path: path}
		c.ipv6Router = router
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
		if view, err := c.IPv6Block(ctx); err != nil || view.Mode != ipv6BlockPolicy {
			t.Fatalf("default must be policy: %+v %v", view, err)
		}
		if _, err := c.SetIPv6Block(ctx, "bogus"); err == nil {
			t.Fatal("unknown mode accepted")
		}
		view, err := c.SetIPv6Block(ctx, ipv6BlockAll)
		if err != nil || view.Mode != ipv6BlockAll || !view.RouterActive {
			t.Fatalf("all: %+v %v", view, err)
		}
		if len(router.calls) != 1 || router.calls[0] != "true@"+ipv6BlockPolicy {
			t.Fatalf("router rule must be on before the core leaves the old mode: %v", router.calls)
		}
		if view, err = c.SetIPv6Block(ctx, ipv6BlockOff); err != nil || view.Mode != ipv6BlockOff {
			t.Fatalf("off: %+v %v", view, err)
		}
		if len(router.calls) != 2 || router.calls[1] != "false@"+ipv6BlockOff {
			t.Fatalf("router rule must be removed only after the core changed: %v", router.calls)
		}
		disk, _ := os.ReadFile(path)
		if bytes.Contains(disk, []byte(ipv6GuardGroup)) {
			t.Fatal("mode off must leave no IPv6 refusal in the core configuration")
		}
		if _, err = c.SetIPv6Block(ctx, ipv6BlockPolicy); err != nil {
			t.Fatal(err)
		}
		if len(router.calls) != 2 {
			t.Fatalf("policy mode needs no router rule: %v", router.calls)
		}
		disk, _ = os.ReadFile(path)
		if !bytes.Contains(disk, []byte("2000::/3")) {
			t.Fatal("policy mode must refuse internet IPv6 in the core")
		}
	})
}

// socksTCPEcho opens a SOCKS5 CONNECT and reports whether an echo returns.
func socksTCPEcho(t *testing.T, port int, addr []byte, dstPort int) bool {
	t.Helper()
	c, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err = c.Write([]byte{5, 1, 0}); err != nil {
		return false
	}
	hello := make([]byte, 2)
	if _, err = io.ReadFull(c, hello); err != nil {
		return false
	}
	req := append([]byte{5, 1, 0}, addr...)
	req = binary.BigEndian.AppendUint16(req, uint16(dstPort))
	if _, err = c.Write(req); err != nil {
		return false
	}
	head := make([]byte, 4)
	if _, err = io.ReadFull(c, head); err != nil || head[1] != 0 {
		return false
	}
	skip := map[byte]int{1: 4 + 2, 4: 16 + 2}[head[3]]
	if skip == 0 {
		return false
	}
	if _, err = io.ReadFull(c, make([]byte, skip)); err != nil {
		return false
	}
	if _, err = c.Write([]byte("xkp-tcp")); err != nil {
		return false
	}
	got := make([]byte, 7)
	_, err = io.ReadFull(c, got)
	return err == nil && bytes.Equal(got, []byte("xkp-tcp"))
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
