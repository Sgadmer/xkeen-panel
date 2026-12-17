package landns

import (
	"context"
	"encoding/binary"
	"testing"
	"time"
)

func TestRouteCacheExpiry(t *testing.T) {
	now := time.Now()
	q := query("video.test", 0)
	a := response("video.test", 2)
	binary.BigEndian.PutUint32(a[len(q)+6:], 3)
	var c Cache
	c.Put("vpn", q, a, now)
	q[0]++
	if c.Get("proxy", q, now) != nil {
		t.Fatal("crossed policy")
	}
	b := c.Get("vpn", q, now.Add(1100*time.Millisecond))
	if len(b) != len(a) || b[0] != q[0] || binary.BigEndian.Uint32(b[len(q)+6:]) != 1 || binary.BigEndian.Uint32(b[len(q)+22:]) != 28 {
		t.Fatal("id or ttl")
	}
	b[1]++
	if c.Get("vpn", q, now)[1] != q[1] || c.Get("vpn", q, now.Add(3*time.Second)) != nil {
		t.Fatal("stale or shared reply")
	}
	for _, mode := range []string{"expired", "servfail", "truncated", "empty", "invalid", "other"} {
		q = query("video.test", 0)
		a = response("video.test", 1)
		switch mode {
		case "expired":
			binary.BigEndian.PutUint32(a[len(q)+6:], 0)
		case "servfail":
			a[3] |= 2
		case "truncated":
			a[2] |= 2
		case "empty":
			a = response("video.test", 0)
		case "invalid":
			a = a[:len(a)-1]
		case "other":
			q = query("wrong.test", 0)
		}
		c.Put("vpn", q, a, now)
		if c.Get("vpn", q, now) != nil {
			t.Fatal(mode)
		}
	}
}
func TestProbeNeverUsesDirect(t *testing.T) {
	for _, kind := range []Kind{VPN, Proxy, Local} {
		calls := 0
		s := policyServer(t, Policy{Plan: func(name string) Route {
			return Route{Kind: kind, Key: "test", Resolve: func(ctx context.Context, _ string, b []byte) ([]byte, error) {
				calls++
				a := response(name, 1)
				copy(a[:2], b[:2])
				return a, nil
			}}
		}})
		tested, ok := s.Probe(t.Context(), "host.example")
		if ok != (kind != Local) || ok != tested || (calls == 1) != ok || s.Load().Active != 0 {
			t.Fatal(kind, tested, ok, calls)
		}
	}
}
