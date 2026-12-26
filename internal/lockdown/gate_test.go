package lockdown

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// scripted answers fixed command lines; anything else fails.
type scripted map[string]string

func (s scripted) Run(_ context.Context, name string, args ...string) (string, error) {
	key := name + " " + strings.Join(args, " ")
	out, ok := s[key]
	if !ok {
		return "", errors.New("unexpected command: " + key)
	}
	if strings.HasPrefix(out, "ERR:") {
		return "", errors.New(out)
	}
	return out, nil
}

// Taken from the owner's router (r14, 2026-12-20) with an empty test policy.
const r14Rules = `0:	from all lookup local
99:	from all fwmark 0x111 lookup 111
100:	from all fwmark 0xffffaaa lookup 4096
101:	from all fwmark 0xffffaaa blackhole
102:	from all fwmark 0xffffaab lookup 4098
103:	from all fwmark 0xffffaab blackhole
1152:	from 192.0.2.85 lookup 16385
32766:	from all lookup main
32767:	from all lookup default
`

const r14Rules6 = `0:	from all lookup local
99:	from all fwmark 0x111 lookup 111
100:	from all fwmark 0xffffaaa lookup 4096
101:	from all fwmark 0xffffaaa blackhole
102:	from all fwmark 0xffffaab lookup 4098
103:	from all fwmark 0xffffaab blackhole
32766:	from all lookup main
`

const r14Table4098 = `100.73.0.0/16 dev eth3  scope link  metric 1000
192.168.1.0/24 dev br0  scope link  metric 1000
`

func baseGate() scripted {
	return scripted{
		"ip -4 rule show":                r14Rules,
		"ip -6 rule show":                r14Rules6,
		"ip -4 route show table 111":     "local default dev lo  scope host \n" + r14Table4098,
		"ip -6 route show table 111":     "local default dev lo  metric 1024\n",
		"ip -4 route show table 4096":    "default via 192.0.2.1 dev eth3  metric 1000 \n" + r14Table4098,
		"ip -6 route show table 4096":    "fdc9:cbe5:97ea::/64 dev br0  metric 256\n",
		"ip -4 route show table 4098":    r14Table4098,
		"ip -6 route show table 4098":    "fdc9:cbe5:97ea::/64 dev br0  metric 256\n",
		"ip -6 route show default":       "",
		"ip -4 route show table default": "",
	}
}

func TestGateAcceptsTheRouterLayout(t *testing.T) {
	if err := CheckBlackhole(context.Background(), baseGate(), "ffffaab", "4098", "4098"); err != nil {
		t.Fatalf("the proven layout must pass: %v", err)
	}
}

func TestGateRejectsEveryEscape(t *testing.T) {
	cases := []struct {
		name  string
		patch func(s scripted)
	}{
		{"no blackhole", func(s scripted) {
			s["ip -4 rule show"] = strings.Replace(r14Rules, "103:	from all fwmark 0xffffaab blackhole\n", "", 1)
		}},
		{"no IPv6 blackhole", func(s scripted) {
			s["ip -6 rule show"] = strings.Replace(r14Rules6, "103:	from all fwmark 0xffffaab blackhole\n", "", 1)
		}},
		{"default route in the policy table", func(s scripted) {
			s["ip -4 route show table 4098"] = "default via 192.0.2.1 dev eth3\n" + r14Table4098
		}},
		{"split default in the policy table", func(s scripted) {
			s["ip -4 route show table 4098"] = "0.0.0.0/1 via 192.0.2.1 dev eth3\n" + r14Table4098
		}},
		{"throw in the policy table", func(s scripted) {
			s["ip -4 route show table 4098"] = "throw 8.8.8.0/24\n" + r14Table4098
		}},
		{"IPv6 default in the policy table", func(s scripted) {
			s["ip -6 route show table 4098"] = "default via fe80::1 dev eth3 metric 1024\n"
		}},
		{"the mark also looks up main", func(s scripted) {
			s["ip -4 rule show"] = strings.Replace(r14Rules, "0xffffaab lookup 4098", "0xffffaab lookup main", 1)
		}},
		{"a catch-all rule before the blackhole leads out", func(s scripted) {
			s["ip -4 rule show"] = strings.Replace(r14Rules, "99:", "50:	from all lookup 16385 \n99:", 1)
			s["ip -4 route show table 16385"] = "default via 192.0.2.1 dev eth3\n"
		}},
		{"a masked mark before the blackhole leads out", func(s scripted) {
			s["ip -4 rule show"] = strings.Replace(r14Rules, "99:", "60:	from all fwmark 0xffff0000/0xffff0000 lookup 16385 \n99:", 1)
			s["ip -4 route show table 16385"] = "default via 192.0.2.1 dev eth3\n"
		}},
		{"unreadable rules", func(s scripted) { s["ip -4 rule show"] = "ERR: no ip" }},
		{"no table for the policy", func(s scripted) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseGate()
			tc.patch(s)
			table := "4098"
			if tc.name == "no table for the policy" {
				table = ""
			}
			if err := CheckBlackhole(context.Background(), s, "ffffaab", table, ""); err == nil {
				t.Fatal("gate passed an escape")
			}
		})
	}
}

func TestGateWithoutIPv6Stack(t *testing.T) {
	s := baseGate()
	s["ip -6 rule show"] = "ERR: no ipv6"
	s["ip -6 route show default"] = "ERR: no ipv6"
	if err := CheckBlackhole(context.Background(), s, "ffffaab", "4098", ""); err != nil {
		t.Fatalf("without IPv6 nothing can leave over IPv6: %v", err)
	}
	// IPv6 rules unreadable while an IPv6 default route exists: fail.
	s["ip -6 route show default"] = "default via fe80::1 dev eth3\n"
	if err := CheckBlackhole(context.Background(), s, "ffffaab", "4098", ""); err == nil {
		t.Fatal("unreadable IPv6 rules with IPv6 internet must fail")
	}
}

func TestPermitLines(t *testing.T) {
	cfg := "ip policy Policy0\n    description XKeen\n    permit global ISP\n    permit auto\n!\nip policy Policy1\n    description XKP-Locked\n    no permit global ISP\n!\n"
	if found, p := permitLines(cfg, "Policy1"); !found || len(p) != 0 {
		t.Fatalf("closed policy: found=%v permits=%v", found, p)
	}
	if found, p := permitLines(cfg, "Policy0"); !found || len(p) != 2 {
		t.Fatalf("xkeen policy: found=%v permits=%v", found, p)
	}
	if found, _ := permitLines(cfg, "Policy2"); found {
		t.Fatal("absent policy found")
	}
}
