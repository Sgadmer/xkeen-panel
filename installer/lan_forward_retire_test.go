package installer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeTables keeps filter rules per family the way iptables -S prints them
// and applies -D, -F and -X to them.
type fakeTables struct {
	rules map[string][]string
	calls []string
	// readd puts the chain back after the first removal, as a hook run that
	// had already started could.
	readd   map[string]bool
	failDel bool
}

func (f *fakeTables) run(_ context.Context, tool string, args ...string) (string, error) {
	f.calls = append(f.calls, tool+" "+strings.Join(args, " "))
	rules, ok := f.rules[tool]
	if !ok {
		return "", errors.New("no such tool")
	}
	if len(args) < 4 || args[0] != "-w" || args[1] != "-t" || args[2] != "filter" {
		return "", errors.New("unexpected call")
	}
	switch args[3] {
	case "-S":
		return strings.Join(rules, "\n") + "\n", nil
	case "-D":
		if f.failDel {
			return "", errors.New("busy")
		}
		rule := "-A " + strings.Join(args[4:], " ")
		i := slices.Index(rules, rule)
		if i < 0 {
			return "", errors.New("no such rule")
		}
		f.rules[tool] = slices.Delete(rules, i, i+1)
	case "-F":
		f.rules[tool] = slices.DeleteFunc(rules, func(r string) bool { return strings.HasPrefix(r, "-A "+args[4]+" ") })
	case "-X":
		f.rules[tool] = slices.DeleteFunc(rules, func(r string) bool { return r == "-N "+args[4] })
		if f.readd[tool] {
			f.readd[tool] = false
			f.rules[tool] = append(f.rules[tool], "-N "+forwardChain, "-A FORWARD -i br0 -p udp -m comment --comment xkp-forward-v1 -j "+forwardChain)
		}
	default:
		return "", errors.New("unexpected action")
	}
	return "", nil
}

func netRules() []string {
	return []string{
		"-P FORWARD DROP",
		"-N " + forwardChain,
		"-N _NDM_SL_FORWARD",
		"-A FORWARD -d 2001:db8::/32 -j DROP",
		"-A FORWARD -i br0 -p udp -m connmark --mark 0xffffaaa -m set ! --match-set xkeen_deny_mac src -m pkttype --pkt-type unicast -m comment --comment xkp-forward-v1 -j " + forwardChain,
		"-A FORWARD -m state --state RELATED,ESTABLISHED -j ACCEPT",
		"-A " + forwardChain + " -d fe80::/10 -m comment --comment xkp-forward-v1 -j RETURN",
		"-A " + forwardChain + " -m comment --comment xkp-forward-v1 -j DROP",
	}
}

func retireFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	hook, script := filepath.Join(dir, "zzz-xkp-forward.sh"), filepath.Join(dir, "xkp-lan-forward.py")
	for _, p := range []string{hook, script} {
		if err := os.WriteFile(p, []byte("fixture"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return hook, script
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// The state found on the router on 2026-12-21: the chain only in IPv6, both
// files present. Everything goes, in order, and nothing else is touched.
func TestRetireForwardRemovesEverything(t *testing.T) {
	hook, script := retireFiles(t)
	v4 := []string{"-P FORWARD DROP", "-A FORWARD -m state --state RELATED,ESTABLISHED -j ACCEPT"}
	f := &fakeTables{rules: map[string][]string{"iptables": slices.Clone(v4), "ip6tables": netRules()}}
	found, err := retireForward(t.Context(), hook, script, f.run, time.Millisecond)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if exists(hook) || exists(script) {
		t.Fatal("a file of the retired net stayed")
	}
	if !slices.Equal(f.rules["iptables"], v4) {
		t.Fatal("IPv4 rules changed", f.rules["iptables"])
	}
	want := []string{"-P FORWARD DROP", "-N _NDM_SL_FORWARD", "-A FORWARD -d 2001:db8::/32 -j DROP", "-A FORWARD -m state --state RELATED,ESTABLISHED -j ACCEPT"}
	if !slices.Equal(f.rules["ip6tables"], want) {
		t.Fatal("IPv6 rules after removal", f.rules["ip6tables"])
	}
	// Only removals: never an insert or an append of a rule.
	for _, call := range f.calls {
		for _, action := range []string{" -A ", " -I ", " -P ", " -N ", " -R "} {
			if strings.Contains(call, action) {
				t.Fatal("the cleanup added or changed a rule:", call)
			}
		}
	}
	// A second start finds nothing.
	found, err = retireForward(t.Context(), hook, script, f.run, time.Millisecond)
	if err != nil || found {
		t.Fatal("a clean router was reported as changed", found, err)
	}
}

// A hook run that had already started puts the chain back once: the cleanup
// looks again and removes it.
func TestRetireForwardRemovesChainPutBack(t *testing.T) {
	hook, script := retireFiles(t)
	f := &fakeTables{rules: map[string][]string{"iptables": netRules(), "ip6tables": netRules()}, readd: map[string]bool{"iptables": true}}
	if _, err := retireForward(t.Context(), hook, script, f.run, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for tool, rules := range f.rules {
		for _, r := range rules {
			if strings.Contains(r, forwardChain) {
				t.Fatal(tool, "kept", r)
			}
		}
	}
}

// When the chain cannot be removed, the script that rebuilds nothing stays,
// the error is reported and the next start tries again. The hook is gone
// already, so a rebuild of the firewall does not put the chain back.
func TestRetireForwardReportsWhatStays(t *testing.T) {
	hook, script := retireFiles(t)
	f := &fakeTables{rules: map[string][]string{"ip6tables": netRules()}, failDel: true}
	if _, err := retireForward(t.Context(), hook, script, f.run, time.Millisecond); err == nil {
		t.Fatal("a chain that stayed was not reported")
	}
	if exists(hook) || !exists(script) {
		t.Fatal("wrong order: the hook must go first, the script last")
	}
}
