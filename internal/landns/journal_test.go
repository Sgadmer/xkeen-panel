package landns

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// Every answered question reaches the journal with its own name and the path
// it took, including refusals for which no path exists.
func TestJournalSeesEveryAnswer(t *testing.T) {
	type seen struct {
		name  string
		typ   uint16
		kind  Kind
		label string
		issue Issue
	}
	var mu sync.Mutex
	var got []seen
	s := policyServer(t, Policy{Plan: func(name string) Route {
		if name == "blocked.test" {
			return Route{Label: "claude"}
		}
		return Route{Kind: VPN, Key: "worker", Label: "default", Resolve: func(context.Context, string, []byte) ([]byte, error) {
			return response(name, 1), nil
		}}
	}, Journal: func(name string, typ uint16, r Route, issue Issue, _ time.Duration) {
		if r.Resolve != nil || r.Cache != nil {
			t.Error("journal must get a description of the path, not the transport")
		}
		mu.Lock()
		got = append(got, seen{name, typ, r.Kind, r.Label, issue})
		mu.Unlock()
	}})
	c, err := net.DialTimeout("udp4", s.tcp[0].Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	exchange(t, c, query("ok.test", 0))
	if reply := exchange(t, c, query("blocked.test", 0)); reply[3]&15 == 0 {
		t.Fatal("a question without a path must fail")
	}
	mu.Lock()
	defer mu.Unlock()
	want := []seen{{"ok.test", 1, VPN, "default", Success}, {"blocked.test", 1, Unknown, "claude", NoRoute}}
	if len(got) != len(want) {
		t.Fatalf("journal %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}
