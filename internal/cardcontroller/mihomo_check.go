package cardcontroller

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// MihomoCheck is what the panel would put into the core, worked out from the
// router's own data without changing anything (plan 2.8: converter dry run).
// It holds counts and route names only, never server addresses or keys.
type MihomoCheck struct {
	Servers      int
	Profiles     int            // whole Xray configs: never carried (owner's choice)
	ByType       map[string]int // servers the core carries, by protocol
	Unsupported  map[string]int // servers it cannot carry, by reason
	Cards        []CardCheck
	Listeners    int // the panel's own entrances
	OffLoopback  int // of them not on 127.0.0.1: must be 0
	Foreign      int // the owner's other listeners, kept exactly as they are
	ForeignMoved bool
	Valid        bool
	Messages     []string
}

type CardCheck struct {
	Service string
	Target  string // "server", "pool" or "direct"
	Route   string // what the card's group points at: a panel route, REJECT or DIRECT
	Members int    // a pool's members
}

// CheckMihomo renders the profile the panel would install and validates it
// with Mihomo in a temporary folder. Nothing is written next to the live
// profile and nothing is sent to the core except read-only API requests.
func (c *Controller) CheckMihomo(ctx context.Context) (MihomoCheck, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	report := MihomoCheck{ByType: map[string]int{}, Unsupported: map[string]int{}}
	for _, s := range c.catalog() {
		report.Servers++
		if len(s.RawProfile) > 0 {
			report.Profiles++
			continue
		}
		node, err := c.convert(s, "check")
		if err != nil {
			report.Unsupported[err.Error()]++
			continue
		}
		report.ByType[str(node["type"])]++
	}
	logger := c.panelLogger
	c.panelLogger = func(format string, args ...any) {
		report.Messages = append(report.Messages, fmt.Sprintf(format, args...))
	}
	c.dryRun = &report
	defer func() { c.dryRun, c.panelLogger = nil, logger }()
	_, err := c.apply(ctx, "", "", nil)
	return report, err
}

// finishDryRun stands in for install during CheckMihomo.
func (c *Controller) finishDryRun(ctx context.Context, p profile, body []byte, expected map[string]string, peers map[string]cardEndpoint) error {
	r := c.dryRun
	var before map[string]interface{}
	_ = yaml.Unmarshal(p.raw, &before)
	foreign := func(doc map[string]interface{}) []interface{} {
		var out []interface{}
		for _, raw := range list(doc["listeners"]) {
			if !strings.HasPrefix(str(object(raw)["name"]), serviceListenerPrefix) {
				out = append(out, raw)
			}
		}
		return out
	}
	for _, raw := range list(p.doc["listeners"]) {
		l := object(raw)
		if !strings.HasPrefix(str(l["name"]), serviceListenerPrefix) {
			continue
		}
		r.Listeners++
		if str(l["listen"]) != serviceListenerHost {
			r.OffLoopback++
		}
	}
	kept, now := foreign(before), foreign(p.doc)
	r.Foreign = len(now)
	r.ForeignMoved = !reflect.DeepEqual(kept, now)
	for service, key := range p.assigned {
		card := CardCheck{Service: service, Route: expected[cardPrefix+service], Target: "server"}
		if card.Route == "" {
			card.Route = expected[cardPrefix+service+"-inherited"]
		}
		switch {
		case key == directTarget:
			card.Target = "direct"
		case p.pool(key) != nil:
			card.Target = "pool"
			card.Members = len(peers[key].members)
		}
		if strings.HasPrefix(card.Route, nodePrefix) {
			card.Route = "panel route"
		}
		r.Cards = append(r.Cards, card)
	}
	sort.Slice(r.Cards, func(i, j int) bool { return r.Cards[i].Service < r.Cards[j].Service })
	dir, err := os.MkdirTemp("", "xkp-mihomo-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "candidate.yaml")
	if err := os.WriteFile(path, body, 0600); err != nil {
		return err
	}
	if err := c.validate(ctx, path); err != nil {
		return errors.New("Mihomo отклонил новый профиль")
	}
	r.Valid = true
	return nil
}

// MainEntrance returns the panel's private entrance to the main route as it
// stands in the live profile: port, user and password. The update script
// sends one neutral request through it to see where the route exits.
func (c *Controller) MainEntrance() (port int, user, password string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return 0, "", "", err
	}
	key := p.assigned[defaultID]
	if key == "" || key == directTarget {
		return 0, "", "", errors.New("основной маршрут не идёт через VPN-сервер")
	}
	for _, raw := range list(p.doc["listeners"]) {
		if l, ok := parseRouteListener(object(raw)); ok && l.Name == serviceListenerName(key) {
			return l.Port, serviceListenerUser, l.Password, nil
		}
	}
	return 0, "", "", errors.New("служебного входа основного маршрута нет")
}
