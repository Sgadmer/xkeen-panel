package lockdown

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
)

// Plan 1.8, first layer: the router itself has no IPv6 way to the internet
// and hands out no public IPv6 prefix, so devices do not even try IPv6. The
// closed policy is the second layer (checkLocked proves its IPv6 blackhole).
// IPv6Exposure lists what breaks the first layer; empty means it holds.

// Ranges that never reach the internet, or are firmware-internal (the
// 2001:2::/48 benchmarking range is used by Keenetic's ezcfg interface).
var ipv6Internal = []netip.Prefix{
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("::/128"),
}

func ipv6Public(a netip.Addr) bool {
	if !a.Is6() || a.Is4In6() {
		return false
	}
	for _, p := range ipv6Internal {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// IPv6Exposure reads the main routing table and interface addresses. A
// missing IPv6 stack is not exposure. Read errors are reported as exposure
// (unknown is not "safe").
func IPv6Exposure(ctx context.Context, run Runner) []string {
	var found []string
	routes, err := run.Run(ctx, "ip", "-6", "route", "show", "table", "main")
	if err != nil {
		if addrs, aerr := run.Run(ctx, "ip", "-6", "addr", "show"); aerr != nil || strings.TrimSpace(addrs) == "" {
			return nil // no IPv6 stack
		}
		return []string{fmt.Sprintf("не удалось прочитать маршруты IPv6: %v", err)}
	}
	for _, line := range strings.Split(routes, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "unreachable", "blackhole", "prohibit":
			continue
		}
		if f[0] == "default" || f[0] == "::/0" || strings.HasPrefix(f[0], "2000::/") {
			found = append(found, "у роутера есть маршрут IPv6 в интернет: "+strings.TrimSpace(line))
			continue
		}
		if p, err := netip.ParsePrefix(f[0]); err == nil && p.Bits() < 8 {
			found = append(found, "у роутера есть широкий маршрут IPv6: "+strings.TrimSpace(line))
		}
	}
	addrs, err := run.Run(ctx, "ip", "-6", "addr", "show")
	if err != nil {
		return append(found, fmt.Sprintf("не удалось прочитать адреса IPv6: %v", err))
	}
	iface := ""
	for _, line := range strings.Split(addrs, "\n") {
		trimmed := strings.TrimSpace(line)
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			if f := strings.Fields(trimmed); len(f) > 1 {
				iface = strings.TrimSuffix(strings.SplitN(f[1], "@", 2)[0], ":")
			}
			continue
		}
		f := strings.Fields(trimmed)
		if len(f) < 2 || f[0] != "inet6" {
			continue
		}
		p, err := netip.ParsePrefix(f[1])
		if err != nil {
			continue
		}
		if ipv6Public(p.Addr()) {
			found = append(found, fmt.Sprintf("на интерфейсе %s публичный адрес IPv6 %s", iface, p.Masked()))
		}
	}
	return found
}
