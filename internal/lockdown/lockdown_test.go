package lockdown

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/keenetic"
)

// fakeRouter behaves like KeeneticOS + XKeen closely enough to check the
// ordering and the safety invariant: no device may ever sit in a policy that
// has an exit to the provider while XKeen does not intercept that policy, and
// no device may lose its policy unless it had none to begin with.
type fakeRouter struct {
	t          *testing.T
	dir        string
	policies   map[string]*fakePolicy
	hosts      map[string]string // mac -> policy
	conform    map[string]bool
	segments   map[string]string
	original   map[string]string
	intercept  map[string]bool // marks XKeen intercepts right now
	xkeenJSON  string
	log        []string
	nextMark   int
	breakGate  bool // firmware forgets the blackhole for new policies
	addPermit  bool // firmware adds "permit auto" to new policies
	failHost   bool // the firmware refuses to move a device
	violations []string
}

type fakePolicy struct {
	name, desc, mark, table string
	permits                 []string
}

func newFake(t *testing.T) *fakeRouter {
	dir := t.TempDir()
	f := &fakeRouter{
		t: t, dir: dir,
		policies: map[string]*fakePolicy{
			"Policy0": {name: "Policy0", desc: "XKeen", mark: "ffffaaa", table: "4096", permits: []string{"permit global ISP", "permit auto"}},
			"Policy2": {name: "Policy2", desc: "Guests", mark: "ffffaac", table: "4100", permits: []string{"permit global ISP"}},
		},
		hosts: map[string]string{
			"aa:aa:aa:aa:aa:01": "Policy0", // VPN phone
			"aa:aa:aa:aa:aa:02": "Policy0", // VPN laptop
			"aa:aa:aa:aa:aa:03": "",        // direct
			"aa:aa:aa:aa:aa:04": "Policy2", // owner's own policy
		},
		conform:   map[string]bool{"aa:aa:aa:aa:aa:03": false},
		segments:  map[string]string{"Bridge0": "Policy0"},
		intercept: map[string]bool{"0xffffaaa": true},
		xkeenJSON: filepath.Join(dir, "xkeen.json"),
		nextMark:  0xffffaab,
	}
	f.original = map[string]string{}
	for mac, p := range f.hosts {
		f.original[mac] = p
	}
	if err := os.WriteFile(f.xkeenJSON, []byte(`{"xkeen":{"kill":"x"},"rci_token":"t"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dns.sh"), []byte("#!/bin/sh\nset -eu\naction=${1:-hook}\niface=${2:-br0}\nmark=${3:-0xffffaaa}\n"), 0755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeRouter) env() Env {
	return Env{Router: f, Run: f, XKeenJSON: f.xkeenJSON, HookPath: filepath.Join(f.dir, "hook.sh"),
		StatePath: filepath.Join(f.dir, "state.json"), XKeenInit: "/init", DNSHook: filepath.Join(f.dir, "dns.sh"),
		Wait: func(time.Duration) {}}
}

// check enforces the invariant after every change.
func (f *fakeRouter) check(event string) {
	for mac, p := range f.hosts {
		if p == "" && f.original[mac] != "" {
			f.violations = append(f.violations, event+": "+mac+" lost its policy")
		}
		// Only VPN devices are protected here: "Напрямую" and the owner's own
		// policies are the owner's choice and stay as they are.
		if p == "" || f.original[mac] != "Policy0" {
			continue
		}
		pol := f.policies[p]
		if pol == nil {
			f.violations = append(f.violations, event+": "+mac+" in a missing policy "+p)
			continue
		}
		if len(pol.permits) > 0 && !f.intercept["0x"+pol.mark] {
			f.violations = append(f.violations, fmt.Sprintf("%s: %s in %s, which has an exit and is not intercepted", event, mac, p))
		}
		if len(pol.permits) == 0 && f.breakGate {
			f.violations = append(f.violations, event+": "+mac+" moved into a policy without a blackhole")
		}
	}
}

func (f *fakeRouter) Policies() ([]keenetic.Policy, error) {
	var out []keenetic.Policy
	for _, p := range f.policies {
		out = append(out, keenetic.Policy{Name: p.name, Description: p.desc, Mark: p.mark, Table4: keenetic.FlexText(p.table), Table6: keenetic.FlexText(p.table)})
	}
	return out, nil
}

func (f *fakeRouter) Hosts() ([]keenetic.Host, error) {
	var out []keenetic.Host
	for mac := range f.hosts {
		out = append(out, keenetic.Host{MAC: mac, Name: "dev-" + mac[len(mac)-2:]})
	}
	return out, nil
}

func (f *fakeRouter) HotspotConfig() (keenetic.HotspotConfig, error) {
	var cfg keenetic.HotspotConfig
	raw := map[string]interface{}{}
	var hosts []map[string]interface{}
	macs := make([]string, 0, len(f.hosts))
	for mac := range f.hosts {
		macs = append(macs, mac)
	}
	sort.Strings(macs)
	for _, mac := range macs {
		var p interface{} = false
		if f.hosts[mac] != "" {
			p = f.hosts[mac]
		}
		hosts = append(hosts, map[string]interface{}{"mac": mac, "policy": p, "conform": f.conform[mac]})
	}
	var segs []map[string]interface{}
	for iface, p := range f.segments {
		segs = append(segs, map[string]interface{}{"interface": iface, "policy": p})
	}
	raw["host"], raw["policy"] = hosts, segs
	b, _ := json.Marshal(raw)
	err := json.Unmarshal(b, &cfg)
	return cfg, err
}

func (f *fakeRouter) SetHostPolicy(mac, policy string) error {
	if policy != "" && f.policies[policy] == nil {
		return errors.New("no such policy")
	}
	if f.failHost {
		return errors.New("firmware refused")
	}
	f.log = append(f.log, "host "+mac+" -> "+policy)
	f.hosts[mac] = policy
	f.check("host " + mac)
	return nil
}

func (f *fakeRouter) SetSegmentPolicy(iface, policy string) error {
	f.log = append(f.log, "segment "+iface+" -> "+policy)
	if policy == "" {
		delete(f.segments, iface)
	} else {
		f.segments[iface] = policy
	}
	return nil
}

func (f *fakeRouter) SaveConfig() error { f.log = append(f.log, "save"); return nil }

func (f *fakeRouter) runningConfig() string {
	var b strings.Builder
	names := make([]string, 0, len(f.policies))
	for n := range f.policies {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := f.policies[n]
		fmt.Fprintf(&b, "ip policy %s\n", n)
		if p.desc != "" {
			fmt.Fprintf(&b, "    description %s\n", p.desc)
		}
		if len(p.permits) == 0 {
			b.WriteString("    no permit global ISP\n")
		}
		for _, perm := range p.permits {
			fmt.Fprintf(&b, "    %s\n", perm)
		}
		b.WriteString("!\n")
	}
	return "\x1b[K" + b.String()
}

func (f *fakeRouter) rules() string {
	var b strings.Builder
	b.WriteString("0:\tfrom all lookup local \n99:\tfrom all fwmark 0x111 lookup 111 \n")
	names := make([]string, 0, len(f.policies))
	for n := range f.policies {
		names = append(names, n)
	}
	sort.Strings(names)
	prio := 100
	for _, n := range names {
		p := f.policies[n]
		fmt.Fprintf(&b, "%d:\tfrom all fwmark 0x%s lookup %s \n", prio, p.mark, p.table)
		if !(f.breakGate && len(p.permits) == 0) {
			fmt.Fprintf(&b, "%d:\tfrom all fwmark 0x%s blackhole\n", prio+1, p.mark)
		}
		prio += 2
	}
	b.WriteString("32766:\tfrom all lookup main \n")
	return b.String()
}

func (f *fakeRouter) Run(_ context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	switch {
	case name == "ndmc" && args[1] == "show running-config":
		return f.runningConfig(), nil
	case name == "ndmc" && strings.HasPrefix(args[1], "no ip policy "):
		n := strings.TrimPrefix(args[1], "no ip policy ")
		f.log = append(f.log, "delete "+n)
		delete(f.policies, n)
		f.check("delete " + n)
		return "Network::PolicyTable: Removed policy.", nil
	case name == "ndmc" && strings.HasPrefix(args[1], "ip policy "):
		parts := strings.Fields(args[1])
		n := parts[2]
		if len(parts) == 3 {
			mark := fmt.Sprintf("%x", f.nextMark)
			f.nextMark++
			p := &fakePolicy{name: n, mark: mark, table: fmt.Sprint(5000 + f.nextMark%1000)}
			if f.addPermit {
				p.permits = []string{"permit auto"}
			}
			f.policies[n] = p
			f.log = append(f.log, "create "+n)
			return "Network::PolicyTable: Created policy.", nil
		}
		if len(parts) == 5 && parts[3] == "description" {
			f.policies[n].desc = parts[4]
			return "updated description", nil
		}
	case cmd == "ip -4 rule show" || cmd == "ip -6 rule show":
		return f.rules(), nil
	case name == "ip" && len(args) == 5 && args[1] == "route" && args[3] == "table":
		for _, p := range f.policies {
			if p.table == args[4] && len(p.permits) > 0 {
				return "default via 192.0.2.1 dev eth3\n", nil
			}
		}
		return "192.168.1.0/24 dev br0 scope link\n", nil
	case cmd == "ip -6 addr show":
		return "32: br0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP\n    inet6 fdc9:cbe5:97ea:0::1/64 scope global\n", nil
	case name == "sh":
		f.log = append(f.log, "sh "+filepath.Base(args[0])+" "+args[1])
		return "", nil
	case name == "env" && len(args) == 3 && args[2] == "-restart":
		f.log = append(f.log, "restart")
		// During the restart XKeen intercepts nothing.
		f.intercept = map[string]bool{}
		f.check("xkeen stopped")
		f.intercept = map[string]bool{"0xffffaaa": true}
		raw, _ := os.ReadFile(f.xkeenJSON)
		var cfg map[string]interface{}
		_ = json.Unmarshal(raw, &cfg)
		for _, n := range userPolicies(cfg) {
			for _, p := range f.policies {
				if strings.EqualFold(p.desc, n) {
					f.intercept["0x"+p.mark] = true
				}
			}
		}
		f.check("xkeen started")
		return "", nil
	case name == "iptables" && len(args) == 5:
		var b strings.Builder
		for mark := range f.intercept {
			fmt.Fprintf(&b, "-A PREROUTING -m connmark --mark %s -m conntrack ! --ctstate INVALID -m comment --comment xkeen_rule -j xkeen\n", mark)
		}
		return b.String(), nil
	}
	return "", errors.New("unexpected command: " + cmd)
}

func indexOf(log []string, prefix string) int {
	for i, l := range log {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}

func TestApplyMovesVPNDevicesSafely(t *testing.T) {
	f := newFake(t)
	e := f.env()
	inv, err := Read(e)
	if err != nil {
		t.Fatal(err)
	}
	plan := MakePlan(inv)
	if !plan.CreateLocked || !plan.AddUserPolicy || len(plan.MoveHosts) != 2 || len(plan.MoveSegments) != 1 || len(plan.Foreign) != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	text := Describe(inv, plan)
	if strings.Contains(text, "aa:aa:aa:aa:aa:01") {
		t.Fatal("the report must not print full MAC addresses")
	}

	rep, err := Apply(context.Background(), e, Options{RestartXKeen: true})
	if err != nil {
		t.Fatalf("apply: %v\n%s", err, rep)
	}
	if rep.Failed {
		t.Fatalf("apply report failed:\n%s", rep)
	}
	if len(f.violations) > 0 {
		t.Fatalf("safety violations: %v", f.violations)
	}
	locked := ""
	for _, p := range f.policies {
		if p.desc == Description {
			locked = p.name
		}
	}
	if locked != "Policy1" {
		t.Fatalf("closed policy name %q (first free PolicyN expected)", locked)
	}
	if f.hosts["aa:aa:aa:aa:aa:01"] != locked || f.hosts["aa:aa:aa:aa:aa:02"] != locked {
		t.Fatalf("VPN devices not moved: %v", f.hosts)
	}
	if f.hosts["aa:aa:aa:aa:aa:03"] != "" || f.hosts["aa:aa:aa:aa:aa:04"] != "Policy2" {
		t.Fatalf("direct or foreign devices touched: %v", f.hosts)
	}
	if f.segments["Bridge0"] != locked {
		t.Fatalf("segment default not moved: %v", f.segments)
	}
	// Order: closed policy proven and xkeen.json written before any device
	// moves; the restart comes last.
	create, firstHost, restart := indexOf(f.log, "create "), indexOf(f.log, "host "), indexOf(f.log, "restart")
	if !(create >= 0 && create < firstHost && firstHost < restart) {
		t.Fatalf("wrong order: %v", f.log)
	}
	raw, _ := os.ReadFile(f.xkeenJSON)
	var cfg map[string]interface{}
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg["rci_token"] != "t" || !hasUserPolicy(userPolicies(cfg)) {
		t.Fatalf("xkeen.json: %s", raw)
	}
	hook, _ := os.ReadFile(e.HookPath)
	if !strings.Contains(string(hook), "mark=0xffffaab\n") || strings.Contains(string(hook), "@MARK@") {
		t.Fatalf("hook not templated: %s", hook)
	}
	dns, _ := os.ReadFile(e.DNSHook)
	if !strings.Contains(string(dns), "mark=${3:-0xffffaab}") {
		t.Fatalf("DNS hook still on the old mark: %s", dns)
	}

	// A second run changes nothing and still verifies.
	f.log = nil
	rep, err = Apply(context.Background(), e, Options{})
	if err != nil || rep.Failed {
		t.Fatalf("second apply: %v\n%s", err, rep)
	}
	if indexOf(f.log, "host ") >= 0 || indexOf(f.log, "create ") >= 0 {
		t.Fatalf("second apply changed the router: %v", f.log)
	}
}

func TestApplyWithoutRestartLeavesDevicesBlockedNotOpen(t *testing.T) {
	f := newFake(t)
	rep, err := Apply(context.Background(), f.env(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.violations) > 0 {
		t.Fatalf("violations: %v", f.violations)
	}
	if !rep.Failed || !strings.Contains(rep.String(), "ещё не перехватывает") {
		t.Fatalf("verify must say XKeen does not intercept yet:\n%s", rep)
	}
}

func TestGateFailureTouchesNothing(t *testing.T) {
	for _, mode := range []string{"no blackhole", "permit auto"} {
		t.Run(mode, func(t *testing.T) {
			f := newFake(t)
			f.breakGate = mode == "no blackhole"
			f.addPermit = mode == "permit auto"
			before, _ := os.ReadFile(f.xkeenJSON)
			if _, err := Apply(context.Background(), f.env(), Options{RestartXKeen: true}); err == nil {
				t.Fatal("apply must stop when the closed policy does not block")
			}
			for mac, p := range f.hosts {
				if p != f.original[mac] {
					t.Fatalf("device %s moved: %v", mac, f.hosts)
				}
			}
			for _, p := range f.policies {
				if p.desc == Description {
					t.Fatal("the failed closed policy was not removed")
				}
			}
			after, _ := os.ReadFile(f.xkeenJSON)
			if string(before) != string(after) {
				t.Fatal("xkeen.json changed")
			}
			if indexOf(f.log, "restart") >= 0 {
				t.Fatal("XKeen restarted after a failed gate")
			}
		})
	}
}

func TestNoXKeenPolicyIsRefused(t *testing.T) {
	f := newFake(t)
	delete(f.policies, "Policy0")
	f.hosts = map[string]string{"aa:aa:aa:aa:aa:03": ""}
	f.original = map[string]string{"aa:aa:aa:aa:aa:03": ""}
	f.segments = map[string]string{}
	if _, err := Apply(context.Background(), f.env(), Options{}); err == nil || !strings.Contains(err.Error(), "нет политики XKeen") {
		t.Fatalf("expected a refusal, got %v", err)
	}
	if len(f.log) != 0 {
		t.Fatalf("router changed: %v", f.log)
	}
}

func TestRollbackRestoresEverything(t *testing.T) {
	for _, restart := range []bool{true, false} {
		t.Run(fmt.Sprintf("restart=%v", restart), func(t *testing.T) { rollbackCase(t, restart) })
	}
}

func rollbackCase(t *testing.T, restart bool) {
	f := newFake(t)
	e := f.env()
	xkBefore, _ := os.ReadFile(f.xkeenJSON)
	dnsBefore, _ := os.ReadFile(e.DNSHook)
	if _, err := Apply(context.Background(), e, Options{RestartXKeen: true}); err != nil {
		t.Fatal(err)
	}
	f.log = nil
	rep, err := Rollback(context.Background(), e, Options{RestartXKeen: restart})
	if err != nil || rep.Failed {
		t.Fatalf("rollback: %v\n%s", err, rep)
	}
	if len(f.violations) > 0 {
		t.Fatalf("violations: %v", f.violations)
	}
	for mac, p := range f.hosts {
		if p != f.original[mac] {
			t.Fatalf("device %s not restored: %v", mac, f.hosts)
		}
	}
	if f.segments["Bridge0"] != "Policy0" {
		t.Fatalf("segment not restored: %v", f.segments)
	}
	for _, p := range f.policies {
		if p.desc == Description {
			t.Fatal("closed policy left behind")
		}
	}
	if xk, _ := os.ReadFile(f.xkeenJSON); string(xk) != string(xkBefore) {
		t.Fatalf("xkeen.json not restored byte for byte: %s", xk)
	}
	if dns, _ := os.ReadFile(e.DNSHook); string(dns) != string(dnsBefore) {
		t.Fatal("DNS hook not restored")
	}
	if _, err := os.Stat(e.HookPath); !os.IsNotExist(err) {
		t.Fatal("hook left behind")
	}
	if _, err := os.Stat(e.StatePath); !os.IsNotExist(err) {
		t.Fatal("state left behind")
	}
	// Devices return to the XKeen policy before the closed policy goes away.
	if indexOf(f.log, "host ") > indexOf(f.log, "delete ") {
		t.Fatalf("closed policy deleted before devices returned: %v", f.log)
	}
}

func TestRestartRefusedWhileDevicesInXKeenPolicy(t *testing.T) {
	f := newFake(t)
	if err := restartXKeen(context.Background(), f.env()); err == nil {
		t.Fatal("restart must be refused while devices are in the XKeen policy")
	}
	if indexOf(f.log, "restart") >= 0 || len(f.violations) > 0 {
		t.Fatalf("log %v violations %v", f.log, f.violations)
	}
}

func TestRollbackAfterEarlyFailureNeverRestartsOverDevices(t *testing.T) {
	f := newFake(t)
	e := f.env()
	f.failHost = true
	if _, err := Apply(context.Background(), e, Options{RestartXKeen: true}); err == nil {
		t.Fatal("apply must fail when the firmware refuses a move")
	}
	f.failHost = false
	_, _ = Rollback(context.Background(), e, Options{RestartXKeen: true})
	if indexOf(f.log, "restart") >= 0 {
		t.Fatalf("XKeen restarted while devices were in its policy: %v", f.log)
	}
	if len(f.violations) > 0 {
		t.Fatalf("violations: %v", f.violations)
	}
}

func TestRollbackKeepsDevicesLockedWhenXKeenIsDown(t *testing.T) {
	f := newFake(t)
	e := f.env()
	if _, err := Apply(context.Background(), e, Options{RestartXKeen: true}); err != nil {
		t.Fatal(err)
	}
	f.intercept = map[string]bool{} // XKeen died
	if _, err := Rollback(context.Background(), e, Options{}); err == nil {
		t.Fatal("rollback must refuse to return devices into an unintercepted policy")
	}
	if len(f.violations) > 0 {
		t.Fatalf("violations: %v", f.violations)
	}
	if f.hosts["aa:aa:aa:aa:aa:01"] == "Policy0" {
		t.Fatal("device returned into an unintercepted policy")
	}
}
