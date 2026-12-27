package landns

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	scanner = netip.MustParseAddr("192.168.1.104")
	phone   = netip.MustParseAddr("192.168.1.33")
	tablet  = netip.MustParseAddr("192.168.1.34")
)

// A program goes through every address of the home network, and the router
// takes seconds to say that there is no such name. Another device opens sites
// meanwhile and must not notice.
func TestScannerLeavesSeatsToOthers(t *testing.T) {
	router := make(chan struct{})
	s := &Server{ctx: t.Context(), preparing: make(chan struct{}, 2*maxClients), pending: make(chan struct{}, maxClients)}
	s.policy = Policy{Plan: func(string) Route {
		return Route{Kind: Local, Key: "DIRECT", Resolve: func(ctx context.Context, name string, wire []byte) ([]byte, error) {
			answers, code := 1, byte(0)
			if strings.HasSuffix(name, ".in-addr.arpa") {
				answers, code = 0, 3
				select {
				case <-router:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			b := response(name, answers)
			b[3] |= code
			copy(b[:2], wire[:2])
			return b, nil
		}}
	}}
	ask := func(client netip.Addr, name string) byte {
		packet := query(name, 0)
		q, ok := parseQuery(packet)
		if !ok {
			t.Error("bad fixture question", name)
			return 255
		}
		return s.answer(q, packet, false, client)[3] & 15
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[byte]int{}
	for i := range 254 {
		wg.Go(func() {
			code := ask(scanner, fmt.Sprintf("%d.1.168.192.in-addr.arpa", i+1))
			mu.Lock()
			codes[code]++
			mu.Unlock()
		})
	}
	waitFor(t, func() bool { return s.Load().Local == localShare })
	start := time.Now()
	for i := range 40 {
		if code := ask(phone, fmt.Sprintf("site%d.example", i)); code != 0 {
			t.Fatalf("site %d is refused during the search: code %d", i, code)
		}
	}
	if took := time.Since(start); took > 300*time.Millisecond {
		t.Errorf("40 answers took %v: they waited for a seat", took)
	}
	if load := s.Load(); load.Local != localShare {
		t.Errorf("the search holds %d seats, want %d", load.Local, localShare)
	}
	// The rest of the search gets its refusal without waiting for the router.
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return codes[2] == 254-localShare })
	close(router)
	wg.Wait()
	if codes[3] != localShare || codes[2] != 254-localShare {
		t.Errorf("answers by code: %v", codes)
	}
	if load := s.Load(); load.Active != 0 || load.Local != 0 || load.Waiting != 0 || len(s.limits.byDevice) != 0 {
		t.Errorf("seats were not returned: %+v %v", load, s.limits.byDevice)
	}
}

// Questions for the router and encrypted lookups never take each other's seats.
func TestRouterSeatsAreSeparate(t *testing.T) {
	s := &Server{ctx: t.Context(), preparing: make(chan struct{}, 2*maxClients), pending: make(chan struct{}, maxClients)}
	s.policy = Policy{Plan: func(name string) Route {
		kind := map[string]Kind{"home": Local, "vpn": VPN, "proxy": Proxy}[name]
		return Route{Kind: kind, Key: name, Resolve: func(context.Context, string, []byte) ([]byte, error) { return nil, nil }}
	}}
	type seat struct {
		route  Route
		client netip.Addr
	}
	var taken []seat
	fill := func(name string, client netip.Addr) (count int) {
		for {
			r, ok := s.reserve(name, client)
			if !ok {
				return
			}
			taken, count = append(taken, seat{r, client}), count+1
		}
	}
	if a, b, c := fill("home", scanner), fill("home", phone), fill("home", tablet); a != localShare || b != localShare || c != 0 {
		t.Fatalf("seats for the router's DNS: %d, %d and %d", a, b, c)
	}
	// The limits of the encrypted lookups are the same as with an idle router.
	if v, p := fill("vpn", tablet), fill("proxy", tablet); v != 16 || p != encryptedSeats-16 {
		t.Fatalf("encrypted seats beside a busy router: %d and %d", v, p)
	}
	if load := s.Load(); load.Active != localSeats+encryptedSeats || load.Peak != load.Active {
		t.Fatalf("load %+v", load)
	}
	// A freed seat goes to whoever is below the share.
	s.release(taken[0].route, taken[0].client)
	taken = taken[1:]
	if got := fill("home", tablet); got != 1 {
		t.Fatalf("a freed seat was given out %d times", got)
	}
	for _, v := range taken {
		s.release(v.route, v.client)
	}
	if load := s.Load(); load.Active != 0 || load.Local != 0 || load.VPN != 0 || load.Proxy != 0 || len(s.limits.byDevice) != 0 || len(s.limits.byWorker) != 0 {
		t.Fatalf("seats were not returned: %+v %v %v", load, s.limits.byDevice, s.limits.byWorker)
	}
}
