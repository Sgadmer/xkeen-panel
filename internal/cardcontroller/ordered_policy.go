package cardcontroller

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"xkeen-panel/internal/xkeen"
)

// A profile stores Mihomo's ordered rule language. Both writers and readers
// use this representation, including profiles saved before composite rules.
// Never infer an application's future IP, port, or process from a DNS question.
type policyRule struct {
	condition predicate
	target    string
	raw       string
	noResolve bool
	ordinal   int
}
type predicate struct {
	kind, value string
	children    []predicate
}

func allOf(clauses ...string) string { return "AND,((" + strings.Join(clauses, "),(") + "))" }
func parseCondition(text string, depth int) predicate {
	kind, value, _ := strings.Cut(text, ",")
	p := predicate{kind: kind, value: value}
	if kind != "AND" && kind != "OR" && kind != "NOT" {
		return p
	}
	if depth >= 12 || len(value) < 4 || value[0] != '(' || value[len(value)-1] != ')' {
		return predicate{}
	}
	rest := value[1 : len(value)-1]
	for len(rest) > 0 {
		if rest[0] != '(' {
			return predicate{}
		}
		n, cut := 0, 0
		for i, ch := range rest {
			if ch == '(' {
				n++
			}
			if ch == ')' {
				n--
				if n == 0 {
					cut = i
					break
				}
			}
		}
		if cut < 2 {
			return predicate{}
		}
		part := parseCondition(rest[1:cut], depth+1)
		if part.kind == "" {
			return predicate{}
		}
		p.children = append(p.children, part)
		rest = rest[cut+1:]
		if rest == "" {
			break
		}
		if len(rest) < 2 || rest[0] != ',' {
			return predicate{}
		}
		rest = rest[1:]
	}
	if len(p.children) == 0 || kind == "NOT" && len(p.children) != 1 {
		return predicate{}
	}
	return p
}

func orderedPolicy(lines []string) []policyRule {
	rules := make([]policyRule, 0, len(lines))
	for i, line := range lines {
		fields, end := targetPart(line)
		if end < 1 {
			continue
		}
		rules = append(rules, policyRule{condition: parseCondition(strings.Join(fields[:end], ","), 0), target: fields[end], raw: line, noResolve: end+1 < len(fields), ordinal: i + 1})
	}
	return rules
}
func (p predicate) expression() string {
	if len(p.children) > 0 {
		parts := make([]string, 0, len(p.children))
		for _, child := range p.children {
			parts = append(parts, "("+child.expression()+")")
		}
		return p.kind + ",(" + strings.Join(parts, ",") + ")"
	}
	if p.value == "" {
		return p.kind
	}
	return p.kind + "," + p.value
}

func connectionRules(lines []string) ([]string, error) {
	rules := orderedPolicy(lines)
	if len(rules) != len(lines) {
		return nil, fmt.Errorf("неполный маршрут Mihomo")
	}
	out := make([]string, 0, len(lines))
	for _, rule := range rules {
		if rule.condition.kind == "" && strings.HasPrefix(rule.target, cardPrefix) {
			return nil, fmt.Errorf("не удалось разобрать условие маршрута %d", rule.ordinal)
		}
		if !strings.HasPrefix(rule.target, cardPrefix) {
			// Keep opaque provider syntax byte for byte.
			out = append(out, rule.raw)
			continue
		}
		value := rule.condition.expression() + "," + rule.target
		if rule.noResolve {
			value += ",no-resolve"
		}
		if value != rule.raw {
			return nil, fmt.Errorf("изменение условия маршрута %d при сохранении", rule.ordinal)
		}
		out = append(out, value)
	}
	return out, nil
}

type domainIndex struct {
	assets  *lanDNSAssets
	dir     string
	sets    map[string]map[string]bool
	service bool
}

// nil means the atom needs metadata unavailable before name resolution.
// A positive match can only depend on known domain data. Ignore non-domain
// alternatives within OR (e.g. a port exception inside a negated bypass).
func (d domainIndex) matcher(p predicate) func(string) bool {
	value := strings.ToLower(p.value)
	switch p.kind {
	case "AND", "OR", "NOT":
		var fns []func(string) bool
		for _, child := range p.children {
			fn := d.matcher(child)
			if fn == nil {
				if p.kind != "OR" {
					return nil
				}
				continue
			}
			fns = append(fns, fn)
		}
		if len(fns) == 0 {
			// NOT(OR(only ports and networks)) cannot exempt a DNS name.
			if p.kind == "OR" {
				return func(string) bool { return false }
			}
			return nil
		}
		if p.kind == "NOT" {
			return func(h string) bool { return !fns[0](h) }
		}
		all := p.kind == "AND"
		return func(h string) bool {
			for _, fn := range fns {
				if fn(h) != all {
					return !all
				}
			}
			return all
		}
	case "DOMAIN":
		return func(h string) bool { return h == value }
	case "DOMAIN-SUFFIX":
		return func(h string) bool { return h == value || strings.HasSuffix(h, "."+value) }
	case "DOMAIN-KEYWORD":
		return func(h string) bool { return strings.Contains(h, value) }
	case "DOMAIN-REGEX":
		if _, ok := xkeen.PatternFromRegex(p.value); ok {
			if re, e := regexp.Compile(p.value); e == nil {
				return re.MatchString
			}
		}
	case "RULE-SET":
		if set := d.sets[p.value]; set != nil {
			return func(h string) bool { return inDNSSet(h, set) }
		}
	case "GEOSITE":
		if d.assets != nil && (value == "category-ru" || value == "private" || d.service) {
			return d.assets.category(filepath.Join(d.dir, "GeoSite.dat"), value)
		}
	}
	return nil
}

func (p *lanDNSPlan) first(host string) lanDNSRule {
	if localDNSName(host, p.localName) {
		return lanDNSRule{target: dnsLocal, group: dnsLocal, description: "Локальная зона"}
	}
	for _, r := range p.rules {
		if r.match(host) {
			return r
		}
	}
	return lanDNSRule{target: p.fallback, group: cardPrefix + defaultID, description: "Общее правило для неопознанного трафика"}
}

func (d domainIndex) project(lines []string, route func(string) string) []lanDNSRule {
	var out []lanDNSRule
	for _, r := range orderedPolicy(lines) {
		if r.condition.kind == "MATCH" {
			break
		}
		d.service = strings.HasPrefix(r.target, cardPrefix) && r.target != cardPrefix+"direct" && route(r.target) != dnsLocal
		fn := d.matcher(r.condition)
		if fn == nil {
			continue
		}
		// Rendered fallback guards follow their primary. The first matching
		// primary can resolve to a closed route and must still win.
		out = append(out, lanDNSRule{target: route(r.target), match: fn, group: r.target, description: fmt.Sprintf("№ %d · %s", r.ordinal, r.condition.summary())})
	}
	return out
}

func (p predicate) summary() string {
	if len(p.children) > 0 {
		return p.kind + " · " + p.children[0].summary()
	}
	switch p.kind {
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "GEOSITE", "DOMAIN-REGEX":
		if len(p.value) < 160 {
			return p.kind + " " + p.value
		}
	}
	return p.kind
}
