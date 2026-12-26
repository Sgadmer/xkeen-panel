package landns

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The router does not answer one name and an application keeps asking for it.
// Other sites must not lose their turn because of that.
func TestOneStuckNameDoesNotBlockOthers(t *testing.T) {
	var stuck, peak atomic.Int32
	var mu sync.Mutex
	issues := map[Issue]int{}
	s := &Server{ctx: t.Context(), preparing: make(chan struct{}, 2*maxClients), pending: make(chan struct{}, maxClients)}
	s.policy = Policy{
		Plan: func(string) Route {
			return Route{Kind: Local, Key: "DIRECT", Resolve: func(ctx context.Context, name string, wire []byte) ([]byte, error) {
				if strings.HasPrefix(name, "stuck") {
					peak.Store(max(peak.Load(), stuck.Add(1)))
					defer stuck.Add(-1)
					select {
					case <-time.After(700 * time.Millisecond):
					case <-ctx.Done():
					}
					return nil, context.DeadlineExceeded
				}
				b := response(name, 1)
				copy(b[:2], wire[:2])
				return b, nil
			}}
		},
		Observe: func(_ Kind, issue Issue, _ time.Duration) { mu.Lock(); issues[issue]++; mu.Unlock() },
	}
	client := netip.MustParseAddr("192.168.1.20")
	ask := func(name string, id byte) []byte {
		packet := query(name, 0)
		packet[1] = id
		q, ok := parseQuery(packet)
		if !ok {
			t.Error("bad fixture question", name)
			return nil
		}
		return s.answer(q, packet, false, client)
	}
	var wg sync.WaitGroup
	for i := range 60 {
		wg.Go(func() {
			if reply := ask("stuck.example", byte(i)); len(reply) < 12 || reply[1] != byte(i) || reply[3]&15 != 2 {
				t.Errorf("client %d got a wrong failure: %v", i, reply)
			}
		})
	}
	time.Sleep(100 * time.Millisecond)
	if reply := ask("fine.example", 200); len(reply) < 12 || reply[1] != 200 || reply[3]&15 != 0 {
		t.Errorf("a healthy site was refused during the storm: %v", reply)
	}
	wg.Wait()
	if peak.Load() != 1 {
		t.Errorf("the same question was sent to the router %d times at once", peak.Load())
	}
	if issues[Overload] != 0 || issues[Timeout] != 60 || issues[Success] != 1 {
		t.Errorf("outcomes %v", issues)
	}
	if load := s.Load(); load.Active != 0 || load.Local != 0 || load.Waiting != 0 {
		t.Errorf("seats were not returned: %+v", load)
	}
}

// Every program gets the shared answer under its own number; another record
// type and questions of a VPN route are never shared.
func TestSharedAnswersAreNotMixed(t *testing.T) {
	var local, vpn atomic.Int32
	gate := make(chan struct{})
	s := &Server{ctx: t.Context(), preparing: make(chan struct{}, 2*maxClients), pending: make(chan struct{}, maxClients)}
	s.policy = Policy{Plan: func(name string) Route {
		kind, count := Local, &local
		if strings.HasPrefix(name, "vpn") {
			kind, count = VPN, &vpn
		}
		return Route{Kind: kind, Key: "k", Resolve: func(_ context.Context, name string, wire []byte) ([]byte, error) {
			count.Add(1)
			<-gate
			b := response(name, 1)
			copy(b[:2], wire[:2])
			if wire[len(wire)-3] == 28 { // AAAA: no such record
				b = b[:len(wire)]
				b[7], b[len(wire)-3] = 0, 28
			}
			return b, nil
		}}
	}}
	client := netip.MustParseAddr("192.168.1.20")
	ask := func(name string, id, typ byte, answers uint16) {
		packet := query(name, 0)
		packet[1], packet[len(packet)-3] = id, typ
		q, _ := parseQuery(packet)
		reply := s.answer(q, packet, false, client)
		if len(reply) < 12 || reply[1] != id || reply[3]&15 != 0 || word(reply, 6) != answers {
			t.Errorf("%s type %d id %d got %v", name, typ, id, reply)
		}
	}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() { ask("home.example", byte(i), 1, 1) })
		wg.Go(func() { ask("home.example", byte(20+i), 28, 0) })
	}
	for i := range 3 {
		wg.Go(func() { ask("vpn.example", byte(40+i), 1, 1) })
	}
	waitFor(t, func() bool { return local.Load() == 2 && vpn.Load() == 3 })
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	if local.Load() != 2 || vpn.Load() != 3 {
		t.Errorf("sent %d local and %d VPN questions, want 2 and 3", local.Load(), vpn.Load())
	}
	if len(s.shared.flights) != 0 || s.shared.joined != 0 || s.Load().Active != 0 {
		t.Error("a finished question left something behind")
	}
}
