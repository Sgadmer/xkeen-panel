package cardcontroller

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"

	"xkeen-panel/internal/xkeen"
)

// The marker is committed in the same validated YAML as the REJECT selectors.
// A restart during a check starts the core with the same blocks in place.
const exitTransitionKey = "x-xkeen-panel-exit-transition"
const ispHoldPrefix = cardPrefix + "isp-hold-"
const holdFirstHopKey = "x-xkeen-panel-held-vpn"

var errExitProxyUnreachable = errors.New("выходной прокси не подтвердил соединение через VPN")

type exitTransition struct {
	Target     string   `yaml:"target"`
	AllTraffic bool     `yaml:"all_traffic"`
	Services   []string `yaml:"services"`
	Except     []string `yaml:"except,omitempty"`
}

func holdPreviousScope(p profile, next ISPSettings) *exitTransition {
	hold := &exitTransition{Target: next.Generation, AllTraffic: p.ispCovers("native"), Services: []string{}}
	for _, card := range xkeen.ServiceNames() {
		covered := p.ispCovers(card.ID)
		if hold.AllTraffic && !covered {
			hold.Except = append(hold.Except, card.ID)
		} else if !hold.AllTraffic && covered {
			hold.Services = append(hold.Services, card.ID)
		}
	}
	return hold
}

func readExitTransition(doc map[string]interface{}, isp ISPSettings) (*exitTransition, error) {
	bad := errors.New("повреждена защита переключения выходного прокси")
	raw, found := doc[exitTransitionKey]
	if !found {
		if isp.waiting() {
			return nil, nil // The durable vacant policy owns its own REJECT selectors.
		}
		for _, raw := range list(doc["proxy-groups"]) {
			if strings.HasPrefix(str(object(raw)["name"]), ispHoldPrefix) {
				return nil, bad
			}
		}
		return nil, nil
	}
	m := object(raw)
	target := str(m["target"])
	all, ok := m["all_traffic"].(bool)
	ids, valid := m["services"].([]interface{})
	if !isp.Configured() || target != isp.Generation || target == "" || !ok || !valid {
		return nil, bad
	}
	hold := &exitTransition{Target: target, AllTraffic: all}
	if raw, exists := m["except"]; exists {
		values, ok := raw.([]interface{})
		if !ok || !all {
			return nil, bad
		}
		for _, v := range values {
			id, ok := v.(string)
			if !ok || !knownCard(id) && !xkeen.CustomServiceID(id) {
				return nil, bad
			}
			hold.Except = append(hold.Except, id)
		}
	}
	for _, v := range ids {
		id, ok := v.(string)
		if !ok || !knownCard(id) && !xkeen.CustomServiceID(id) {
			return nil, bad
		}
		hold.Services = append(hold.Services, id)
	}
	return hold, nil
}

// Keep the active secret, the selected policy and its guard in one publication.
// The stale-snapshot check also covers out-of-process owner edits.
func (c *Controller) publishExitSwitch(ctx context.Context, before profile, next ISPSettings, hold *exitTransition) (View, error) {
	policy, err := readKillSwitch(before.doc)
	if err != nil {
		return View{}, err
	}
	after := before
	after.isp, after.switching = next, hold
	view, err := c.withClaudeFirewall(ctx, before.protectsClaude(policy), after.protectsClaude(policy), func() (View, error) {
		return c.apply(ctx, "", "", func(p *profile) error {
			if !bytes.Equal(before.raw, p.raw) {
				return errors.New("конфигурация изменилась во время переключения прокси")
			}
			// Persist the stricter of the old, separate switches on an explicit
			// exit edit, including when the endpoint itself is being removed.
			if global := object(p.doc[killSwitchKey]); global != nil {
				global["enabled"] = policy.Enabled
				next.KillSwitch = policy.Enabled
			}
			p.isp, p.switching = next, hold
			p.doc[ispKey] = next
			if hold == nil {
				delete(p.doc, exitTransitionKey)
			} else {
				p.doc[exitTransitionKey] = hold
			}
			return nil
		})
	})
	if err == nil && hold == nil && next.Configured() {
		select {
		case c.poolWake <- struct{}{}:
		default:
		}
	}
	return view, err
}

func (c *Controller) checkSwitchCandidate(ctx context.Context, p profile, next ISPSettings) (ExitProxyObservation, error) {
	if c.probeSwitch != nil {
		return c.probeSwitch(ctx, p, next)
	}
	return c.probeNeutralExit(ctx, p, next)
}

// Keep the connectivity verdict independent of the routing transaction. A
// failed check through one VPN is not grounds to reject the owner's selection.
type exitSwitchCheck struct {
	observation ExitProxyObservation
	probeErr    error
}

func (c *Controller) switchExitProxyLocked(ctx context.Context, before profile, next ISPSettings) (exitSwitchCheck, error) {
	var empty exitSwitchCheck
	if !before.isp.Configured() {
		obs, probeErr := c.checkSwitchCandidate(ctx, before, next)
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		_, err := c.publishExitSwitch(ctx, before, next, nil)
		return exitSwitchCheck{observation: obs, probeErr: probeErr}, err
	}
	// A repeated selection after an interrupted attempt must also re-verify
	// the actual live reject selectors: saved metadata alone is insufficient.
	view, err := c.publishExitSwitch(ctx, before, next, holdPreviousScope(before, next))
	if err != nil {
		return empty, err
	}
	if !view.Active || view.ActiveConnectionsPending {
		return empty, errors.New("маршруты приостановлены; панель завершает прежние соединения")
	}
	guarded, err := c.read()
	if err != nil {
		return empty, err
	}
	return c.finishExitSwitch(ctx, guarded)
}

func (c *Controller) finishExitSwitch(ctx context.Context, p profile) (exitSwitchCheck, error) {
	var empty exitSwitchCheck
	if p.switching == nil {
		return empty, errors.New("переключение прокси уже завершено")
	}
	// Even stale sessions from an older pool generation can retain its ISP
	// adapter in their live chain after a hot reload. Do not probe/release
	// until the core confirms the old egress sockets are gone.
	if err := p.api.checkExitSocketsClosed(ctx); err != nil {
		return empty, err
	}
	obs, probeErr := c.checkSwitchCandidate(ctx, p, p.isp)
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	// The old sockets are closed. Publish the exact selected exit regardless
	// of the check result: strict routes have only the new proxy adapter,
	// while explicitly non-strict routes retain their selected VPN reserve.
	// Live probes and automatic pools can now recover the actual route.
	_, err := c.publishExitSwitch(ctx, p, p.isp, nil)
	return exitSwitchCheck{observation: obs, probeErr: probeErr}, err
}

func (api coreAPI) checkExitSocketsClosed(ctx context.Context) error {
	var active struct{ Connections []connectionTracker }
	if err := api.request(ctx, "GET", "/connections", nil, &active); err != nil {
		return err
	}
	for _, flow := range active.Connections {
		if !deviceFlow(flow.Chains) && slices.ContainsFunc(flow.Chains, func(s string) bool {
			return strings.HasPrefix(s, ispNodePrefix) || strings.HasPrefix(s, ispFallbackPrefix)
		}) {
			return errors.New("ядро ещё завершает соединения с прежним прокси")
		}
	}
	return nil
}

func (c *Controller) resumeExitSwitch(ctx context.Context) error {
	p, err := c.read()
	if err != nil || p.switching == nil {
		return err
	}
	checked, err := c.finishExitSwitch(ctx, p)
	if err != nil {
		return err
	}
	return c.recordExitCheckLocked(p.isp.Generation, cardCheck(checked.observation, checked.probeErr))
}
