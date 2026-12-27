package cardcontroller

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xkeen-panel/internal/landns"
)

func TestSilentRouterDNSIsATimeout(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	old := routerDNS
	routerDNS = pc.LocalAddr().String()
	defer func() { routerDNS = old }()
	if _, err := askRouter(t.Context(), make([]byte, 30)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("silence is reported as %v", err)
	}
}

func TestDNSJournalKeepsFailuresOfABurst(t *testing.T) {
	var j dnsJournal
	local := landns.Route{Kind: landns.Local}
	j.add("stuck.example", 1, local, landns.Timeout, time.Second)
	for range 3 * dnsJournalSize {
		j.add("fine.example", 1, local, landns.Success, time.Millisecond)
	}
	if got := j.failures(); len(got) != 1 || got[0].Name != "stuck.example" || got[0].Result != "timeout" {
		t.Fatalf("the cause of the burst is lost: %+v", got)
	}
	for range 2 * dnsJournalSize {
		j.add("other.example", 1, local, landns.Overload, 0)
	}
	if got := j.failures(); len(got) != dnsJournalSize || got[0].Name != "other.example" {
		t.Fatalf("failures are not bounded: %d", len(got))
	}
	j.clear()
	if len(j.failures()) != 0 {
		t.Fatal("cleared journal still holds names")
	}
}

func TestRouterNamesStayAtHome(t *testing.T) {
	const panel = "panel.xk-0123abcd.netcraze.link"
	for host, want := range map[string]bool{
		"my.netcraze.net": true, "my.keenetic.net": true, "xk-0123abcd.netcraze.link": true,
		"0123456789abcdef01234567.netcraze.io": true, "0123456789abcdef01234567.keenetic.io": true,
		"netcraze.link": false, "other.netcraze.link": false, "www.netcraze.io": false, "netcraze.net": false,
		"0123456789abcdef01234567.netcraze.io.evil.test": false, "x.my.netcraze.net": false, "my.netcraze.net.evil.test": false,
	} {
		if routerName(host, panel) != want {
			t.Errorf("%s: want %v", host, want)
		}
	}
	if routerName("link", "panel.link") || routerName("example.com", "panel.example.com") {
		t.Error("a short panel name made a whole zone local")
	}
}

func TestRouterAnswersWithHomeAddress(t *testing.T) {
	service, home, wan := netip.MustParseAddr("198.51.100.37"), netip.MustParseAddr("192.168.1.1"), netip.MustParseAddr("203.0.113.9")
	own := func() ([]netip.Addr, netip.Addr) { return []netip.Addr{service, home, wan}, home }
	answer := func(addrs ...netip.Addr) []byte {
		b := []byte{0, 9, 0x81, 0x80, 0, 1, 0, byte(len(addrs)), 0, 0, 0, 0, 2, 'm', 'y', 8, 'n', 'e', 't', 'c', 'r', 'a', 'z', 'e', 3, 'n', 'e', 't', 0, 0, 1, 0, 1}
		for _, a := range addrs {
			v := a.As4()
			b = append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 2, 0x58, 0, 4, v[0], v[1], v[2], v[3])
		}
		return b
	}
	foreign := netip.MustParseAddr("93.184.216.34")
	if got := lanAddress(answer(service, foreign, home), own); !bytes.Equal(got, answer(home, foreign, home)) {
		t.Fatalf("got %v", got)
	}
	for _, broken := range [][]byte{nil, {1, 2, 3}, answer(service)[:40]} {
		if got := lanAddress(broken, own); !bytes.Equal(got, broken) {
			t.Fatal("an unreadable answer was changed")
		}
	}
	if got := lanAddress(answer(service), func() ([]netip.Addr, netip.Addr) { return []netip.Addr{service}, netip.Addr{} }); !bytes.Equal(got, answer(service)) {
		t.Fatal("changed without a known home address")
	}
	// The whole way: the router's DNS answers, the device gets the home address;
	// a site that merely shares the router's DNS keeps its own.
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		b := make([]byte, 600)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			reply := append([]byte(nil), b[:n]...)
			reply[2], reply[3], reply[7] = 0x81, 0x80, 1
			v := service.As4()
			reply = append(reply, 0xc0, 12, 0, 1, 0, 1, 0, 0, 2, 0x58, 0, 4, v[0], v[1], v[2], v[3])
			_, _ = pc.WriteTo(reply, from)
		}
	}()
	old := routerDNS
	routerDNS = pc.LocalAddr().String()
	defer func() { routerDNS = old }()
	r := &lanDNSResolver{own: own}
	for name, want := range map[string]netip.Addr{"my.netcraze.net": home, "printer.lan": service} {
		route := r.localRoute(&lanDNSPlan{localName: "panel.xk-0123abcd.netcraze.link"})
		wire := []byte{0, 9, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
		for label := range strings.SplitSeq(name, ".") {
			wire = append(append(wire, byte(len(label))), label...)
		}
		wire = append(wire, 0, 0, 1, 0, 1)
		reply, err := route.Resolve(t.Context(), name, wire)
		if err != nil || netip.AddrFrom4([4]byte(reply[len(reply)-4:])) != want {
			t.Fatalf("%s: %v %v, want %s", name, reply, err, want)
		}
	}
}

// routerStub stands for the firmware's DNS: reply gets the number of the
// packet, from 1, and returns when and with which code to answer; a negative
// delay is silence.
func routerStub(t *testing.T, reply func(n int) (time.Duration, byte)) *atomic.Int32 {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	old, asked := routerDNS, new(atomic.Int32)
	routerDNS = pc.LocalAddr().String()
	t.Cleanup(func() { routerDNS = old; pc.Close() })
	go func() {
		b := make([]byte, 600)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			delay, code := reply(int(asked.Add(1)))
			if delay < 0 {
				continue
			}
			answer := append([]byte(nil), b[:n]...)
			answer[2], answer[3] = 0x81, 0x80|code
			time.AfterFunc(delay, func() { _, _ = pc.WriteTo(answer, from) })
		}
	}()
	return asked
}

// The firmware asks all its servers before it says that there is no such name.
// That answer has to reach the device, and a lost packet must not cost the
// whole wait.
func TestRouterIsGivenItsTime(t *testing.T) {
	// With seven servers «no such name» takes 3.2 s; the firmware's own limit is 7 s.
	if routerPatience <= 7*time.Second || routerRepeat <= 3200*time.Millisecond || routerRepeat > routerPatience/2 {
		t.Fatalf("the panel waits %v and repeats after %v", routerPatience, routerRepeat)
	}
	patience, repeat := routerPatience, routerRepeat
	routerPatience, routerRepeat = 1800*time.Millisecond, 800*time.Millisecond
	t.Cleanup(func() { routerPatience, routerRepeat = patience, repeat })
	const ms = time.Millisecond
	for name, c := range map[string]struct {
		reply       func(n int) (time.Duration, byte)
		asked       int32
		least, most time.Duration
		code        byte
		silent      bool
	}{
		"at once":                              {func(int) (time.Duration, byte) { return 0, 0 }, 1, 0, 500 * ms, 0, false},
		"no such name":                         {func(int) (time.Duration, byte) { return 350 * ms, 3 }, 1, 340 * ms, 790 * ms, 3, false},
		"no such name at the firmware's limit": {func(int) (time.Duration, byte) { return 1400 * ms, 3 }, 2, 1390 * ms, 1790 * ms, 3, false},
		"first packet lost": {func(n int) (time.Duration, byte) {
			if n == 1 {
				return -1, 0
			}
			return 0, 0
		}, 2, 790 * ms, 1400 * ms, 0, false},
		"silence": {func(int) (time.Duration, byte) { return -1, 0 }, 2, 1790 * ms, 2600 * ms, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			asked, start := routerStub(t, c.reply), time.Now()
			answer, err := askRouter(t.Context(), dnsQuestion("printer.lan", 1))
			took := time.Since(start)
			if c.silent != errors.Is(err, context.DeadlineExceeded) || !c.silent && (err != nil || len(answer) < 12 || answer[3]&15 != c.code) {
				t.Fatalf("got %v, %v", answer, err)
			}
			if took < c.least || took > c.most || asked.Load() != c.asked {
				t.Fatalf("answered after %v with %d packets", took, asked.Load())
			}
		})
	}
}

// Browsers ask for an HTTPS record of every address they open. The panel's own
// has none, and the question must not wander off to public servers.
func TestOwnAddressHasNoServiceRecord(t *testing.T) {
	const panel = "panel.xk-0123abcd.netcraze.link"
	asked := routerStub(t, func(int) (time.Duration, byte) { return 0, 0 })
	resolver := &lanDNSResolver{own: func() ([]netip.Addr, netip.Addr) { return nil, netip.Addr{} }}
	for _, c := range []struct {
		panel, name string
		kind        uint16
		here        bool
	}{
		{panel, panel, 65, true}, {panel, panel, 64, true}, {panel, "_8443._https." + panel, 65, true},
		{panel, "xk-0123abcd.netcraze.link", 65, true}, {panel, "my.netcraze.net", 65, true},
		{panel, panel, 1, false}, {panel, panel, 28, false},
		{panel, "www.example.ru", 65, false}, {panel, "x." + panel, 65, false}, {panel, "_sip._udp", 65, false},
		{"", "printer.lan", 65, false}, {"", "_a._b", 65, false},
	} {
		before, wire := asked.Load(), dnsQuestion(c.name, c.kind)
		reply, err := resolver.localRoute(&lanDNSPlan{localName: c.panel}).Resolve(t.Context(), c.name, wire)
		if err != nil || len(reply) < 12 || reply[3]&15 != 0 || reply[2]&0x80 == 0 || !bytes.Equal(reply[:2], wire[:2]) || !bytes.Equal(reply[12:], wire[12:]) {
			t.Errorf("%s type %d: %v %v", c.name, c.kind, reply, err)
		}
		if here := asked.Load() == before; here != c.here {
			t.Errorf("%s type %d: answered by the panel itself: %v, want %v", c.name, c.kind, here, c.here)
		}
	}
}
