package cardcontroller

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// fakeHop is a card's private entrance: it accepts the panel's login and then
// plays the proxy with serve, or closes when the proxy does not take the VPN.
func fakeHop(t *testing.T, serve func(net.Conn)) routeListener {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				b := make([]byte, 300)
				_, _ = io.ReadFull(conn, b[:3])
				_, _ = conn.Write([]byte{5, 2})
				_, _ = io.ReadFull(conn, b[:2])
				user := int(b[1])
				_, _ = io.ReadFull(conn, b[:user+1])
				_, _ = io.ReadFull(conn, b[:int(b[user])])
				_, _ = conn.Write([]byte{1, 0})
				_, _ = io.ReadFull(conn, b[:10])
				_, _ = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				if serve != nil {
					serve(conn)
				}
			}()
		}
	}()
	return routeListener{Node: nodePrefix + "x", Port: l.Addr().(*net.TCPAddr).Port, Password: strings.Repeat("p", 40)}
}

func TestExitProxyFailureReason(t *testing.T) {
	socks := func(method, status byte) func(net.Conn) {
		return func(c net.Conn) {
			b := make([]byte, 100)
			_, _ = io.ReadFull(c, b[:3])
			_, _ = c.Write([]byte{5, method})
			if method == 2 {
				_, _ = c.Read(b)
				_, _ = c.Write([]byte{1, status})
			}
		}
	}
	web := func(status string) func(net.Conn) {
		return func(c net.Conn) {
			r, err := http.ReadRequest(bufio.NewReader(c))
			if err == nil && r.Method == http.MethodConnect && r.Header.Get("Proxy-Authorization") != "" {
				_, _ = io.WriteString(c, "HTTP/1.1 "+status+"\r\nContent-Length: 0\r\n\r\n")
			}
		}
	}
	s5 := xkeen.PoolExit{Protocol: "socks5", Host: "192.0.2.10", Port: 1080, Username: "user", Password: "secret"}
	hp := s5
	hp.Protocol = "http"
	for _, tc := range []struct {
		name   string
		exit   xkeen.PoolExit
		serve  func(net.Conn)
		direct bool
		noVPN  bool
		want   string
		asked  int // bare connections from the router
	}{
		{name: "wrong password", exit: s5, serve: socks(2, 1), want: troubleLogin},
		{name: "no login accepted", exit: s5, serve: socks(0xff, 0), want: troubleLogin},
		{name: "login fine", exit: s5, serve: socks(2, 0), want: troubleSites},
		{name: "http wrong password", exit: hp, serve: web("407 Proxy Authentication Required"), want: troubleLogin},
		{name: "http login fine", exit: hp, serve: web("200 OK"), want: troubleSites},
		{name: "http login fine, site refused", exit: hp, serve: web("503 No"), want: troubleSites},
		{name: "white list of addresses", exit: s5, direct: true, want: troubleRefuses, asked: 1},
		{name: "proxy is down", exit: s5, want: troubleDown, asked: 1},
		{name: "no VPN server answers", exit: s5, direct: true, noVPN: true, want: troubleVPN},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(t.TempDir()+"/x.yaml", t.TempDir(), xkeen.Runtime{}, nil)
			asked := 0
			c.reachDirect = func(_ context.Context, address string) bool {
				if asked++; address != "192.0.2.10:1080" {
					t.Error("a wrong address was contacted outside the VPN", address)
				}
				return tc.direct
			}
			hops := []routeListener{fakeHop(t, tc.serve)}
			if tc.noVPN {
				hops = nil
			}
			if got := c.exitReason(t.Context(), tc.exit, hops); got != tc.want || asked != tc.asked {
				t.Fatal(got, asked)
			}
			if troubleTexts[tc.want] == "" {
				t.Fatal("no text for the owner")
			}
		})
	}
}

// The bare connection carries nothing: no login may leave outside the VPN.
func TestDirectReachSendsNothing(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan int, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		b, _ := io.ReadAll(conn)
		got <- len(b)
	}()
	if !reachDirect(t.Context(), l.Addr().String()) {
		t.Fatal("an open port was not reached")
	}
	if n := <-got; n != 0 {
		t.Fatal("bytes were sent outside the VPN:", n)
	}
}

// A reload during a round must not make the panel forget that a twin is
// paused: it announced the same pause again after every reload.
func TestPauseSurvivesAReloadDuringTheRound(t *testing.T) {
	c := New(t.TempDir()+"/x.yaml", t.TempDir(), xkeen.Runtime{}, nil)
	w := poolWorker{id: strings.Repeat("a", 64), compat: true, revision: 1}
	c.poolRevision = 2
	c.poolPinned = map[string]poolPin{w.key(): {member: compatBlock, at: time.Now()}}
	c.pinBestMembers(t.Context(), []poolWorker{w}, map[poolWorker][]string{w: {strings.Repeat("b", 64)}},
		func(string) []models.Server { return nil }, func(context.Context, poolWorker, string) error { t.Fatal("pinned on stale data"); return nil })
	if c.poolPinned[w.key()].member != compatBlock {
		t.Fatal("the pause was forgotten")
	}
}

func TestLiveFailuresAskForACheck(t *testing.T) {
	now := time.Now()
	event := func(host, reason string) GuardEvent { return GuardEvent{Host: host, Reason: reason} }
	var f liveFailures
	for range 10 {
		if f.note(event("one.test", "timeout"), now) {
			t.Fatal("a single dead site is not a failure of the route")
		}
	}
	if !f.note(event("two.test", "timeout"), now) {
		t.Fatal("failures to several sites were ignored")
	}
	for _, host := range []string{"a", "b", "c", "d"} {
		if f.note(event(host, "vpn_error"), now.Add(5*time.Second)) {
			t.Fatal("checks follow each other too closely")
		}
	}
	f = liveFailures{}
	for i, host := range []string{"a", "b", "c", "d"} {
		if f.note(event(host, "timeout"), now.Add(time.Duration(i)*20*time.Second)) {
			t.Fatal("rare failures were added up")
		}
	}
	for _, host := range []string{"a", "b", "c"} {
		if f.note(event(host, "guard_reject"), now) {
			t.Fatal("the panel's own block is not a failure")
		}
	}
}
