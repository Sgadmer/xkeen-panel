package landns

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func policyServer(t *testing.T, p Policy) *Server {
	t.Helper()
	for range 8 {
		s, e := listen(t.Context(), net.ListenConfig{}, []netip.Addr{netip.MustParseAddr("127.0.0.1")}, 0, netip.Addr.IsLoopback, nil, p)
		if e == nil {
			t.Cleanup(s.Close)
			return s
		}
	}
	t.Fatal("listen")
	return nil
}
func waitFor(t *testing.T, fn func() bool) {
	t.Helper()
	until := time.Now().Add(2 * time.Second)
	for !fn() {
		if time.Now().After(until) {
			t.Fatal("timeout")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestClassIsolation(t *testing.T) {
	var slow, fast atomic.Int32
	block := make(chan struct{})
	defer close(block)
	s := policyServer(t, Policy{Plan: func(name string) Route {
		k := VPN
		if name == "slow.test" {
			k = Proxy
		}
		return Route{nil, k, name, "", func(ctx context.Context, n string, _ []byte) ([]byte, error) {
			if k == Proxy {
				slow.Add(1)
				select {
				case <-block:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			} else {
				fast.Add(1)
				for fast.Load() < 8 && ctx.Err() == nil {
					time.Sleep(time.Millisecond)
				}
			}
			return response(n, 1), nil
		}}
	}})
	dial := func(network string) net.Conn {
		c, err := net.DialTimeout(network, s.tcp[0].Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	for range 32 {
		dial("tcp4")
	}
	waitFor(t, func() bool { return s.Load().Idle == 32 })
	for range 40 {
		if _, err := dial("udp4").Write(query("slow.test", 0)); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return slow.Load() == 16 && s.Load().Waiting == 16 })
	var probes []net.Conn
	for range 8 {
		u := dial("udp4")
		probes = append(probes, u)
		if _, err := u.Write(query("fast.test", 0)); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range probes {
		u.SetReadDeadline(time.Now().Add(time.Second))
		b := make([]byte, 512)
		if n, err := u.Read(b); err != nil || n < 12 || b[3]&15 != 0 || word(b, 6) != 1 {
			t.Fatal("fast path affected", err)
		}
	}
	if v := s.Load(); v.Proxy != 16 || v.Peak != 24 || v.Idle != 32 {
		t.Fatal(v)
	}
}
func TestCapacityReservesAndReload(t *testing.T) {
	var local atomic.Bool
	s := policyServer(t, Policy{Plan: func(name string) Route {
		kind := Proxy
		if name == "vpn" {
			kind = VPN
		}
		if local.Load() || name == "local" {
			kind = Local
		}
		return Route{nil, kind, name, "", func(context.Context, string, []byte) ([]byte, error) { return nil, nil }}
	}})
	var active []Route
	for _, name := range []string{"proxy1", "proxy2", "vpn", "local"} {
		count := 0
		for {
			r, ok := s.reserve(name)
			if !ok {
				break
			}
			count++
			active = append(active, r)
		}
		if count != map[string]int{"proxy1": 16, "proxy2": 4, "vpn": 8, "local": localShare}[name] {
			t.Fatal(name, count)
		}
	}
	done := make(chan bool, 1)
	go func() {
		r, ok := s.wait("proxy1", active[0])
		done <- ok && r.Kind == Local
		if ok {
			s.release(r)
		}
	}()
	waitFor(t, func() bool { return s.Load().Waiting == 1 })
	local.Store(true)
	for _, r := range active {
		s.release(r)
	}
	if !<-done || s.Load().Active != 0 {
		t.Fatal("stale admission")
	}
}
func TestBurstAndValidatedOutcome(t *testing.T) {
	var issue atomic.Uint32
	s := policyServer(t, Policy{Plan: func(name string) Route {
		return Route{nil, Proxy, "transport", "", func(ctx context.Context, n string, _ []byte) ([]byte, error) {
			b := response(name, 1)
			if n == "fail.test" {
				b[3] |= 2
			}
			if n == "bad.test" {
				b[0]++
			}
			return b, nil
		}}
	}, Observe: func(_ Kind, i Issue, _ time.Duration) { issue.Store(uint32(i)) }})
	r, _ := s.reserve("one")
	for range 15 {
		s.reserve("one")
	}
	c, err := net.DialTimeout("udp4", s.tcp[0].Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go func() { time.Sleep(45 * time.Millisecond); s.release(r) }()
	for n, i := range map[string]Issue{"ok.test": Success, "fail.test": ServFail, "bad.test": Invalid} {
		reply := exchange(t, c, query(n, 0))
		if Issue(issue.Load()) != i || (reply[3]&15 == 0) != (i == Success) {
			t.Fatal(n, issue.Load())
		}
	}
	for range 15 {
		s.release(r)
	}
}
