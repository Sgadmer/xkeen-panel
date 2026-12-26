package cardcontroller

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/xkeen"
)

func dnsQuestion(name string, kind uint16) []byte {
	b := []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for label := range strings.SplitSeq(name, ".") {
		b = append(append(b, byte(len(label))), label...)
	}
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(append(b, 0), kind), 1)
}

func dnsReplyA(q []byte, addr string) []byte {
	b := bytes.Clone(q)
	b[2], b[3], b[7] = 0x81, 0x80, 1
	a := netip.MustParseAddr(addr).As4()
	return append(append(b, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4), a[:]...)
}

func fakeDoc() map[string]interface{} {
	return map[string]interface{}{lanDNSKey: map[string]interface{}{"version": 1, "interface": "br0"}}
}

func TestFakeDNSSection(t *testing.T) {
	doc := fakeDoc()
	doc["profile"] = map[string]interface{}{"store-selected": true}
	applyFakeDNS(doc)
	section := object(doc["dns"])
	// UDP makes the core look a name up itself. The only server it may ask is
	// the panel on loopback, never the router's or a public one.
	if !slices.Equal(section["nameserver"].([]string), []string{"127.0.0.1:11554"}) || section["fallback"] != nil {
		t.Fatal("the core could ask somebody else for a site's address", section)
	}
	if section["listen"] != "127.0.0.1:11555" || section["ipv6"] != false || section["fake-ip-range"] != "198.18.0.1/18" {
		t.Fatal(section)
	}
	if object(doc["profile"])["store-fake-ip"] != false || object(doc["profile"])["store-selected"] != true {
		t.Fatal("profile settings", doc["profile"])
	}
	if view := readDNS(doc); view.Foreign || view.Mode != dnsModeRouter {
		t.Fatal("the panel took its own section for a foreign one", view)
	}
	if rules := fakeRules(doc); len(rules) != 1 || rules[0] != "IP-CIDR,198.18.0.0/15,"+fakeGuardGroup+",no-resolve" {
		t.Fatal(rules)
	}
	// The owner's encrypted DNS stays in charge of the core's own servers.
	writeDNS(doc, DNSSettings{Mode: dnsModeSecure, Preset: "quad9"}, presetServers("quad9"))
	applyFakeDNS(doc)
	section = object(doc["dns"])
	if !slices.Equal(section["proxy-server-nameserver"].([]string), presetServers("quad9")) || section["nameserver"].([]string)[0] != "127.0.0.1:11554" || readDNS(doc).Preset != "quad9" {
		t.Fatal(section)
	}
	setFakeDNS(doc, "off", true)
	applyFakeDNS(doc)
	if section = object(doc["dns"]); section["listen"] != nil || section["enhanced-mode"] != nil || len(fakeRules(doc)) != 1 {
		t.Fatal("switched off, but still in the core, or stale addresses not refused", section)
	}
	// LAN DNS removed: nothing of the panel's section may remain.
	doc = fakeDoc()
	applyFakeDNS(doc)
	delete(doc, lanDNSKey)
	applyFakeDNS(doc)
	if doc["dns"] != nil {
		t.Fatal("the core is left asking a DNS that is not there")
	}
	// Somebody's own DNS section is never touched.
	doc = fakeDoc()
	doc["dns"] = map[string]interface{}{"enable": true, "nameserver": []interface{}{"9.9.9.9"}}
	applyFakeDNS(doc)
	if object(doc["dns"])["listen"] != nil || fakeRules(doc) != nil || !readDNS(doc).Foreign {
		t.Fatal("a foreign DNS section was changed", doc)
	}
}

func TestFakeSlices(t *testing.T) {
	seen := map[netip.Prefix]bool{}
	for i := range fakeSlices {
		s := fakeSlice(i)
		if seen[s] || !fakeRange.Contains(s.Addr()) || !fakeRange.Contains(s.Addr().Next()) {
			t.Fatal(i, s)
		}
		for other := range seen {
			if other.Overlaps(s) {
				t.Fatal("slices overlap", other, s)
			}
		}
		seen[s] = true
	}
	if fakeSlice(7).String() != "198.19.192.0/18" {
		t.Fatal(fakeSlice(7))
	}
}

func TestFakeTableNoticesRestartedCore(t *testing.T) {
	c := New(t.TempDir()+"/config.yaml", t.TempDir(), xkeen.Runtime{}, nil)
	table := &c.fakeDNS
	core := map[string]string{"a.test": "198.18.0.4", "b.test": "198.18.0.5"}
	asked := 0
	table.ask = func(_ context.Context, wire []byte) ([]byte, error) {
		asked++
		for name, addr := range core {
			if bytes.Contains(wire, dnsQuestion(name, 1)[12:]) {
				return dnsReplyA(wire, addr), nil
			}
		}
		return nil, errors.New("no answer")
	}
	get := func(slice int, name string, kind uint16) ([]byte, error) {
		return table.answer(t.Context(), slice, name, dnsQuestion(name, kind))
	}
	if _, err := get(0, "a.test", 1); err == nil || asked != 0 {
		t.Fatal("an address was given before the core was moved to a fresh slice")
	}
	table.start(0)
	for range 2 {
		for _, name := range []string{"a.test", "b.test"} {
			if _, err := get(0, name, 1); err != nil {
				t.Fatal(name, err)
			}
		}
	}
	for _, kind := range []uint16{28, 64, 65} {
		if b, err := get(0, "a.test", kind); err != nil || b[3]&15 != 0 || binary.BigEndian.Uint16(b[6:]) != 0 {
			t.Fatal("an IPv6 or HTTPS question must get an empty answer", kind, b, err)
		}
	}
	for _, c := range []struct {
		name string
		kind uint16
	}{{"a.test", 16}, {"dns.msftncsi.com", 1}} {
		if _, err := get(0, c.name, c.kind); err == nil {
			t.Fatal("must be answered with real data", c)
		}
	}
	if _, err := get(1, "a.test", 1); err == nil {
		t.Fatal("an address of another slice was accepted")
	}
	// The core restarted and gave a's address to b.
	core = map[string]string{"b.test": "198.18.0.4"}
	if _, err := get(0, "b.test", 1); err == nil {
		t.Fatal("an address already issued to another site was given out")
	}
	if _, err := get(0, "a.test", 28); err == nil || table.usable(0) {
		t.Fatal("service addresses stayed in use after the contradiction")
	}
	select {
	case <-table.rotate:
	default:
		t.Fatal("no move was requested")
	}
	table.start(1)
	core = map[string]string{"b.test": "198.18.0.9"}
	if _, err := get(1, "b.test", 1); err == nil {
		t.Fatal("an address outside the current slice was accepted")
	}
}

// Whatever goes wrong with a service address, the device gets the same answer
// as without them, through the same card. Local names never get one.
func TestFakeRouteFallsBackToTheSameCard(t *testing.T) {
	table := &fakeTable{rotate: make(chan struct{}, 1)}
	table.start(0)
	broken := false
	table.ask = func(_ context.Context, wire []byte) ([]byte, error) {
		if broken {
			return nil, errors.New("core down")
		}
		return dnsReplyA(wire, "198.18.0.4"), nil
	}
	calls := 0
	plan := &lanDNSPlan{}
	real := landns.Route{Cache: &plan.cache, Kind: landns.Proxy, Key: "card", Resolve: func(_ context.Context, _ string, wire []byte) ([]byte, error) {
		calls++
		return dnsReplyA(wire, "203.0.113.7"), nil
	}}
	ask := func(route landns.Route) string {
		q := dnsQuestion("site.test", 1)
		b, err := withFake(table, 0, route).Resolve(t.Context(), "site.test", q)
		if err != nil {
			t.Fatal(err)
		}
		addr, ok := singleA(b, len(q))
		if !ok {
			t.Fatal(b)
		}
		return addr.String()
	}
	if got := ask(real); got != "198.18.0.4" || calls != 0 {
		t.Fatal("no service address, or a needless question through the proxy", got, calls)
	}
	broken = true
	if got := ask(real); got != "203.0.113.7" || calls != 1 {
		t.Fatal(got, calls)
	}
	if route := withFake(table, 0, real); route.Key != "card" || route.Kind != landns.Proxy || route.Cache != nil {
		t.Fatal("another path, or the cache would keep a service address", route)
	}
	local := real
	local.Kind = landns.Local
	broken = false
	if got := ask(local); got != "203.0.113.7" {
		t.Fatal("a direct name got a service address", got)
	}
}
