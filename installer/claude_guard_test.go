package installer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// Owner's rule: no device, direct ones included, and not the router itself
// ever reaches Anthropic directly. The embedded filter must drop every
// published Anthropic network in both FORWARD and OUTPUT with no condition
// that could exempt a device. These are static checks; the behaviour is
// exercised by installer/tests/test_strict_guard.py where a POSIX shell exists.
func TestEmbeddedGuardDropsAnthropicForEveryone(t *testing.T) {
	raw, err := guardScripts.ReadFile("strict-guard.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	if strings.Contains(script, "\r") {
		t.Fatal("strict-guard.sh must be LF-encoded")
	}
	if legacyGuard("strict-guard.sh", raw) {
		t.Fatal("the current filter must not be recognised as a legacy one")
	}
	for _, scope := range []string{"connmark", "--mac-source", "-m mark", "-s ", "-i ", "! -d"} {
		if strings.Contains(script, scope) {
			t.Fatalf("filter must not exempt any device or source: found %q", scope)
		}
	}
	inserts := regexp.MustCompile(`print "-I (FORWARD|OUTPUT) [^\n]*`).FindAllString(script, -1)
	want := map[string]bool{
		`print "-I FORWARD -d " pool[i] " -j DROP"`: true,
		`print "-I OUTPUT -d " pool[i] " -j DROP"`:  true,
	}
	if len(inserts) != len(want) {
		t.Fatalf("expected exactly one FORWARD and one OUTPUT insert, got %q", inserts)
	}
	for _, line := range inserts {
		if !want[line] {
			t.Fatalf("insert must be an unconditional drop: %s", line)
		}
	}
	for _, net := range []string{"160.79.104.0/23", "153.61.224.0/22", "2607:6bc0::/48"} {
		if !strings.Contains(script, net) {
			t.Fatalf("Anthropic network %s missing", net)
		}
	}
	// `check` must fail unless the unconditional drops head both chains.
	if !strings.Contains(script, `"-A " $2 " -d " pool[++seen[$2]] " -j DROP"`) {
		t.Fatal("readiness check must require unconditional drops at the head")
	}
}

// Only the release that predates the API mode is replaced; the embedded
// filter itself is never treated as legacy.
func TestOnlyOlderGuardIsUpgraded(t *testing.T) {
	raw, err := guardScripts.ReadFile("strict-guard.sh")
	if err != nil {
		t.Fatal(err)
	}
	if legacyGuard("strict-guard.sh", raw) {
		t.Fatal("embedded filter must not be upgradable")
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got == "e992747abdeccd061c9fa0a424aa69558c29e6f89941154f565dad95b773e564" {
		t.Fatal("embedded filter must differ from the legacy one")
	}
	if legacyGuard("S01xkeen-panel-guard", raw) {
		t.Fatal("only the filter script is matched against legacy sums")
	}
}

// The panel never suspends the filter: a request to disable it changes
// nothing and is never reported as pending work.
func TestPanelNeverSuspendsAnthropicFilter(t *testing.T) {
	if err := SetInstalledClaudeFirewall(context.Background(), false); err != nil {
		t.Fatalf("disable request must be a no-op, got %v", err)
	}
	if ClaudeFirewallNeedsSync(false) {
		t.Fatal("disabling the filter must never be scheduled")
	}
}
