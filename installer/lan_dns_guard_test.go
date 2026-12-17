package installer

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestLANHookRequiresExactInstalledCopy(t *testing.T) {
	raw := bytes.ReplaceAll(lanDNSTemplate, []byte("@BRIDGE@"), []byte("br1"))
	raw = bytes.ReplaceAll(raw, []byte("@MARK@"), []byte("0x123"))
	if got := lanDNSMark(raw, "br1"); got != "0x123" {
		t.Fatal("valid local policy not recognized")
	}
	if lanDNSMark(raw, "br2") != "" || lanDNSMark(lanDNSTemplate, "br1") != "" {
		t.Fatal("accepted different interface or template")
	}
	for _, changed := range [][]byte{append(bytes.Clone(raw), '#'), bytes.ReplaceAll(raw, []byte("0x123"), []byte("0x1 extra")), bytes.ReplaceAll(raw, []byte("0x123"), []byte("0x123456789"))} {
		if lanDNSMark(changed, "br1") != "" {
			t.Fatal("accepted untrusted or edited script")
		}
	}
}
func TestLANHookReturnDetectionAndShutdown(t *testing.T) {
	rows := []byte("-A PREROUTING -p udp --dport 53 -m comment --comment \"xkp-dns-udp-v1\" -j RETURN\n-A PREROUTING -j xkeen\n-A xkeen --comment xkp-dns-udp-v1 -j RETURN\n-A PREROUTING --comment xkp-dns-udp-v1 -j DROP\n")
	if dnsReturnCount(rows) != 1 {
		t.Fatal("count included foreign rules")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	done := make(chan struct{})
	go func() { WatchLANDNS(ctx, "br1", func(string, bool) { t.Error("unexpected event") }); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("did not stop with DNS listener")
	}
}

func TestDNSReturnStatusDuringNDMRebuild(t *testing.T) {
	for _, counts := range [][]int{{1}, {0, 1}, {0, 0}} {
		calls := 0
		got, err := dnsReturnStatus(t.Context(), 1, func() (int, error) {
			calls++
			return counts[calls-1], nil
		})
		if err != nil || calls != len(counts) || got != counts[len(counts)-1] {
			t.Fatalf("status %v: got %d after %d reads, err %v", counts, got, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := dnsReturnStatus(ctx, 1, func() (int, error) { return 0, nil }); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
