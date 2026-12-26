package cardcontroller

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// The pool design rests on two properties of the core itself, checked here
// on the real binary so a core update that changes them fails loudly:
//  1. switching a select group sends new connections to the new member and
//     leaves the open ones on the old member;
//  2. a reload that removes the old member does not cut its open
//     connections either.
//
// Neither property may ever open a path outside the members: the group has no
// DIRECT member and the fixture's rules reject everything.
func TestPoolGroupKeepsOpenConnectionsRealMihomo(t *testing.T) {
	core := os.Getenv("MIHOMO_TEST_BINARY")
	if core == "" {
		t.Skip("set MIHOMO_TEST_BINARY")
	}
	echo, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if _, err := c.Write([]byte("echo:" + line)); err != nil {
						return
					}
				}
			}()
		}
	}()
	// Two "VPN servers": plain SOCKS5 entrances of a second, separate core.
	upA, err := assignRouteListener(nil, strings.Repeat("a", 64), "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	upB, err := assignRouteListener(nil, strings.Repeat("b", 64), "DIRECT")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	upDir := t.TempDir()
	upCfg := map[string]interface{}{
		"mode": "rule", "log-level": "warning", "ipv6": false, "rules": []string{"MATCH,DIRECT"},
		"listeners": []interface{}{
			map[string]interface{}{"name": "server-a", "type": "socks", "listen": "127.0.0.1", "port": upA.Port, "udp": true, "proxy": "DIRECT"},
			map[string]interface{}{"name": "server-b", "type": "socks", "listen": "127.0.0.1", "port": upB.Port, "udp": true, "proxy": "DIRECT"},
		},
	}
	startFixtureCore(ctx, t, core, upDir, upCfg)
	waitPort(t, upA.Port)
	waitPort(t, upB.Port)

	pool := strings.Repeat("p", 64)
	memberA, memberB := nodePrefix+strings.Repeat("a", 64), nodePrefix+strings.Repeat("b", 64)
	group := nodePrefix + pool
	entrance, err := assignRouteListener(nil, pool, group)
	if err != nil {
		t.Fatal(err)
	}
	controller := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeTCPPort(t)))
	dir := t.TempDir()
	clientCfg := func(members ...string) map[string]interface{} {
		nodes := []interface{}{}
		for _, m := range members {
			port := upA.Port
			if m == memberB {
				port = upB.Port
			}
			nodes = append(nodes, map[string]interface{}{"name": m, "type": "socks5", "server": "127.0.0.1", "port": port})
		}
		return map[string]interface{}{
			"mode": "rule", "log-level": "warning", "ipv6": false,
			"external-controller": controller, "secret": "fixture-pool-group",
			"proxies":      nodes,
			"proxy-groups": []interface{}{map[string]interface{}{"name": group, "type": "select", "proxies": members}},
			"listeners":    []interface{}{entrance.entry()},
			"rules":        []string{"MATCH,REJECT"},
		}
	}
	path := startFixtureCore(ctx, t, core, dir, clientCfg(memberA, memberB))
	waitPort(t, entrance.Port)
	api := coreAPI{base: "http://" + controller, secret: "fixture-pool-group", client: &http.Client{Timeout: 5 * time.Second}}

	dest := netip.MustParseAddr("127.0.0.1")
	port := echo.Addr().(*net.TCPAddr).Port
	open := func() (net.Conn, *bufio.Reader) {
		t.Helper()
		short, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		c, err := dialRouteTCP(short, entrance, dest, port)
		if err != nil {
			t.Fatal(err)
		}
		return c, bufio.NewReader(c)
	}
	alive := func(c net.Conn, r *bufio.Reader, word string) bool {
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Write([]byte(word + "\n")); err != nil {
			return false
		}
		line, err := r.ReadString('\n')
		return err == nil && line == "echo:"+word+"\n"
	}
	// The chain the core reports for open connections through the entrance.
	chains := func() [][]string {
		t.Helper()
		var resp struct {
			Connections []struct{ Chains []string }
		}
		if err := api.request(ctx, "GET", "/connections", nil, &resp); err != nil {
			t.Fatal(err)
		}
		var out [][]string
		for _, c := range resp.Connections {
			out = append(out, c.Chains)
		}
		return out
	}
	through := func(member string) int {
		n := 0
		for _, c := range chains() {
			if slices.Contains(c, member) {
				n++
			}
		}
		return n
	}

	first, firstR := open()
	defer first.Close()
	if !alive(first, firstR, "one") || through(memberA) != 1 {
		t.Fatalf("the first member did not carry the connection: %v", chains())
	}
	// 1. Switch the group: the open connection stays on A, a new one uses B.
	if err := api.request(ctx, "PUT", "/proxies/"+group, map[string]string{"name": memberB}, nil); err != nil {
		t.Fatal(err)
	}
	second, secondR := open()
	defer second.Close()
	if !alive(second, secondR, "two") || through(memberB) != 1 {
		t.Fatalf("a new connection did not use the new member: %v", chains())
	}
	if !alive(first, firstR, "three") || through(memberA) != 1 {
		t.Fatalf("switching the group cut or moved an open connection: %v", chains())
	}
	// 2. Reload without A: its open connection keeps working to its end.
	writeFixtureConfig(t, path, clientCfg(memberB))
	if err := api.reload(ctx, path); err != nil {
		t.Fatal(err)
	}
	waitPort(t, entrance.Port)
	if !alive(first, firstR, "four") {
		t.Fatal("a reload that removed the member cut its open connection")
	}
	third, thirdR := open()
	defer third.Close()
	if !alive(third, thirdR, "five") || through(memberB) < 2 {
		t.Fatalf("after the reload new connections must use the remaining member: %v", chains())
	}
}

func writeFixtureConfig(t *testing.T, path string, cfg map[string]interface{}) {
	t.Helper()
	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func startFixtureCore(ctx context.Context, t *testing.T, core, dir string, cfg map[string]interface{}) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	writeFixtureConfig(t, path, cfg)
	cmd := exec.CommandContext(ctx, core, "-d", dir, "-f", path)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return path
}

func waitPort(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		c, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err == nil {
			c.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("port %d did not open", port)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
