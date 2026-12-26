package ipv6block

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookScriptShape(t *testing.T) {
	s := string(Script())
	if strings.Contains(s, "\r") {
		t.Fatal("hook must be LF-encoded")
	}
	for _, net := range []string{"::1/128", "fc00::/7", "fe80::/10", "ff00::/8"} {
		if !strings.Contains(s, net) {
			t.Fatalf("local IPv6 range %s must stay open", net)
		}
	}
	// Only forwarded IPv6, only in the filter table; never the router's own
	// traffic and never IPv4.
	for _, forbidden := range []string{"OUTPUT", "INPUT", "iptables -", "tool=iptables", "-t mangle", "-t nat"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("hook must not touch %q", forbidden)
		}
	}
	if !strings.Contains(s, `[ "${table:-}" = filter ] || exit 0`) || !strings.Contains(s, `[ "${type:-}" = ip6tables ] || exit 0`) {
		t.Fatal("ndm hook must act only on the IPv6 filter table")
	}
	// The jump goes below the Anthropic filter's leading drops.
	if !strings.Contains(s, `-I FORWARD "$(position)"`) || !strings.Contains(s, `-j DROP$/) n++`) {
		t.Fatal("jump must be inserted after the Anthropic filter's head")
	}
	// Local destinations return before the refusal.
	if strings.Index(s, "-j RETURN") > strings.Index(s, "-j REJECT") {
		t.Fatal("local ranges must be returned before the refusal")
	}
}

func TestApplyInstallsChecksAndRemoves(t *testing.T) {
	dir := t.TempDir()
	var calls []string
	r := Router{Path: filepath.Join(dir, "zz-xkp-ipv6-block.sh"), run: func(_ context.Context, _, path, verb string) error {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s called before the hook exists", verb)
		}
		calls = append(calls, verb)
		return nil
	}}
	if err := r.Apply(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(r.Path)
	if err != nil || string(raw) != string(Script()) {
		t.Fatal("hook not installed verbatim")
	}
	if strings.Join(calls, ",") != "apply,check" {
		t.Fatalf("install must apply then verify, got %v", calls)
	}
	if !r.Active(context.Background()) {
		t.Fatal("installed hook must report active")
	}
	if err := os.WriteFile(r.Path, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if r.Active(context.Background()) {
		t.Fatal("a foreign or outdated hook is not active")
	}
	calls = nil
	if err := r.Apply(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "remove" {
		t.Fatalf("removal must clear the rules first, got %v", calls)
	}
	if _, err := os.Stat(r.Path); !os.IsNotExist(err) {
		t.Fatal("hook file must be gone")
	}
	calls = nil
	if err := r.Apply(context.Background(), false); err != nil || len(calls) != 0 {
		t.Fatalf("removing an absent hook is a no-op: %v %v", err, calls)
	}
}
