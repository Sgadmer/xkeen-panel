package lockdown

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type mapRunner map[string]string

func (m mapRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	out, ok := m[name+" "+strings.Join(args, " ")]
	if !ok {
		return "", errors.New("not available")
	}
	return out, nil
}

// Shape of the owner's router on 2026-12-20 (r28): only a ULA on br0 and the
// firmware's ezcfg benchmarking address; no IPv6 default route.
const r28Routes = `2001:2::c633:6425 dev ezcfg0  proto kernel  metric 256 linkdown  pref medium
fdc9:cbe5:97ea::/64 dev br0  proto kernel  metric 256  pref medium
fe80::/64 dev eth3  proto kernel  metric 256  pref medium
`
const r28Addrs = `9: ezcfg0: <NO-CARRIER,POINTOPOINT,MULTICAST,NOARP,UP> mtu 1500 state DOWN qlen 500
    inet6 2001:2::c633:6425/128 scope global
11: eth3: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP qlen 2000
    inet6 fe80::1/64 scope link
32: br0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP
    inet6 fdc9:cbe5:97ea:0:1::1/64 scope global
`

func TestIPv6ExposureOwnerRouterIsClosed(t *testing.T) {
	run := mapRunner{"ip -6 route show table main": r28Routes, "ip -6 addr show": r28Addrs}
	if got := IPv6Exposure(context.Background(), run); len(got) != 0 {
		t.Fatalf("router without IPv6 internet reported exposure: %v", got)
	}
}

func TestIPv6ExposureDetectsProviderIPv6(t *testing.T) {
	for name, run := range map[string]mapRunner{
		"default route":     {"ip -6 route show table main": r28Routes + "default via fe80::1 dev eth3 metric 1024\n", "ip -6 addr show": r28Addrs},
		"global on WAN":     {"ip -6 route show table main": r28Routes, "ip -6 addr show": r28Addrs + "11: eth3: <UP>\n    inet6 2a00:1450:4001::5/64 scope global dynamic\n"},
		"public LAN prefix": {"ip -6 route show table main": r28Routes, "ip -6 addr show": strings.Replace(r28Addrs, "fdc9:cbe5:97ea:0:1::1/64", "2a02:6b8:1:2::1/64", 1)},
		"routes unreadable": {"ip -6 addr show": r28Addrs},
	} {
		if got := IPv6Exposure(context.Background(), run); len(got) == 0 {
			t.Errorf("%s: exposure not detected", name)
		}
	}
	if got := IPv6Exposure(context.Background(), mapRunner{"ip -6 route show table main": r28Routes + "unreachable default dev lo metric 1024\n", "ip -6 addr show": r28Addrs}); len(got) != 0 {
		t.Errorf("unreachable default is not a way out: %v", got)
	}
	if got := IPv6Exposure(context.Background(), mapRunner{}); len(got) != 0 {
		t.Errorf("no IPv6 stack is not exposure: %v", got)
	}
}

// The closed policy hook must not let ICMPv6 out to the internet: only the
// local IPv6 ranges keep the main table. IPv4 ping stays as agreed in 1.3.
func TestLockedHookKeepsIPv6Closed(t *testing.T) {
	hook := hookContent("0xffffaab")
	if strings.Contains(hook, "ipv6-icmp") {
		t.Fatal("hook must not exempt ICMPv6 to every destination")
	}
	icmp := strings.Index(hook, "-p icmp")
	guard := strings.Index(hook, `if [ "$tool" = iptables ]; then`)
	if icmp < 0 || guard < 0 || guard > icmp {
		t.Fatal("IPv4 ping exemption must be limited to iptables")
	}
	for _, net := range []string{"fc00::/7", "fe80::/10", "ff00::/8", "::1/128"} {
		if !strings.Contains(hook, net) {
			t.Fatalf("local IPv6 range %s missing", net)
		}
	}
	for _, internet := range []string{"2002::/16", "2001::/32", "64:ff9b::/96", "::/0"} {
		if strings.Contains(hook, internet) {
			t.Fatalf("internet-reaching range %s must not be exempt", internet)
		}
	}
}
