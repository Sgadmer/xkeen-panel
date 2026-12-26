package cardcontroller

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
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
