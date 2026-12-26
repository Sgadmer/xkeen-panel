package lockdown

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The gate proves, from the kernel's own routing state, that a packet carrying
// the closed policy's mark has no way out: every rule for the mark either
// looks up the policy table or is a dead end, the policy table has no default
// (or split default) route, and no earlier catch-all rule can route it
// elsewhere. Anything unexpected fails the gate. Failing closed is the point.

type ipRule struct {
	prio   int
	mark   string // normalised "0x…", empty when the rule has no fwmark
	action string // lookup, blackhole, unreachable, prohibit, other
	table  string
	raw    string
}

var ruleLine = regexp.MustCompile(`^(\d+):\s+(.*)$`)

func parseRules(out string) ([]ipRule, error) {
	var rules []ipRule
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := ruleLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("непонятная строка ip rule: %q", line)
		}
		prio, _ := strconv.Atoi(m[1])
		r := ipRule{prio: prio, raw: line, action: "other"}
		f := strings.Fields(m[2])
		for i := 0; i < len(f); i++ {
			switch f[i] {
			case "fwmark":
				if i+1 < len(f) {
					r.mark = normMark(strings.SplitN(f[i+1], "/", 2)[0])
					if strings.Contains(f[i+1], "/") {
						// A masked mark could match ours by accident: never trust it.
						r.mark = "masked:" + f[i+1]
					}
				}
			case "lookup", "table":
				r.action = "lookup"
				if i+1 < len(f) {
					r.table = f[i+1]
				}
			case "blackhole", "unreachable", "prohibit":
				r.action = f[i]
			}
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// normMark turns "ffffaab", "0xFFFFAAB" or "0x0ffffaab" into "0xffffaab".
func normMark(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimLeft(s, "0")
	if s == "" {
		s = "0"
	}
	return "0x" + s
}

func deadEnd(action string) bool {
	return action == "blackhole" || action == "unreachable" || action == "prohibit"
}

// routeEscapes reports the first route line that could carry traffic out of
// the table: a default route, a split default (prefix shorter than /8) or a
// throw that resumes the rule walk.
func routeEscapes(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		dst := f[0]
		switch dst {
		case "unreachable", "blackhole", "prohibit":
			continue
		case "default", "throw":
			return line
		case "local", "broadcast", "anycast", "multicast", "unicast":
			if len(f) < 2 {
				continue
			}
			dst = f[1]
		}
		if dst == "default" {
			return line
		}
		if i := strings.IndexByte(dst, '/'); i >= 0 {
			if n, err := strconv.Atoi(dst[i+1:]); err == nil && n < 8 {
				return line
			}
		}
	}
	return ""
}

// checkFamily runs the gate for one address family ("4" or "6").
func checkFamily(ctx context.Context, run Runner, family, mark, table string) error {
	out, err := run.Run(ctx, "ip", "-"+family, "rule", "show")
	if err != nil {
		if family == "6" {
			// No IPv6 stack at all: then nothing can leave over IPv6 either.
			if def, derr := run.Run(ctx, "ip", "-6", "route", "show", "default"); derr != nil || strings.TrimSpace(def) == "" {
				return nil
			}
		}
		return fmt.Errorf("IPv%s: не удалось прочитать ip rule: %v", family, err)
	}
	rules, err := parseRules(out)
	if err != nil {
		return fmt.Errorf("IPv%s: %v", family, err)
	}
	firstDead := -1
	for _, r := range rules {
		if strings.HasPrefix(r.mark, "masked:") {
			continue
		}
		if r.mark != mark {
			continue
		}
		switch {
		case deadEnd(r.action):
			if firstDead < 0 || r.prio < firstDead {
				firstDead = r.prio
			}
		case r.action == "lookup" && r.table == table:
		default:
			return fmt.Errorf("IPv%s: для метки %s есть посторонний путь: %s", family, mark, r.raw)
		}
	}
	if firstDead < 0 {
		return fmt.Errorf("IPv%s: для метки %s нет правила blackhole", family, mark)
	}
	// Every rule that is walked before the dead end must lead nowhere either.
	for _, r := range rules {
		if r.prio >= firstDead || r.action != "lookup" {
			continue
		}
		if r.mark != "" && r.mark != mark && !strings.HasPrefix(r.mark, "masked:") {
			continue // another exact mark never matches our packets
		}
		if r.table == "local" || r.table == "255" {
			continue // only the router's own addresses
		}
		routes, err := run.Run(ctx, "ip", "-"+family, "route", "show", "table", r.table)
		if err != nil {
			return fmt.Errorf("IPv%s: не удалось прочитать таблицу %s: %v", family, r.table, err)
		}
		if line := routeEscapes(routes); line != "" {
			return fmt.Errorf("IPv%s: правило «%s» раньше blackhole ведёт в таблицу %s с выходом: %s", family, r.raw, r.table, line)
		}
	}
	return nil
}

// CheckBlackhole is the safety gate for the closed policy. table6 may be empty
// when the firmware reports none; the IPv4 table is then expected for IPv6 too.
func CheckBlackhole(ctx context.Context, run Runner, mark, table4, table6 string) error {
	if mark == "" || table4 == "" {
		return fmt.Errorf("у закрытой политики нет метки или таблицы")
	}
	if table6 == "" {
		table6 = table4
	}
	mark = normMark(mark)
	if err := checkFamily(ctx, run, "4", mark, table4); err != nil {
		return err
	}
	return checkFamily(ctx, run, "6", mark, table6)
}

// permitLines returns the permit lines of a policy in the running config.
// "no permit …" lines are not permits.
func permitLines(runningConfig, policy string) (found bool, permits []string) {
	in := false
	for _, line := range strings.Split(runningConfig, "\n") {
		trimmed := strings.TrimSpace(line)
		if !in {
			if trimmed == "ip policy "+policy {
				in, found = true, true
			}
			continue
		}
		if trimmed == "!" || (line != "" && line[0] != ' ' && line[0] != '\t') {
			break
		}
		if strings.HasPrefix(trimmed, "permit") {
			permits = append(permits, trimmed)
		}
	}
	return found, permits
}
