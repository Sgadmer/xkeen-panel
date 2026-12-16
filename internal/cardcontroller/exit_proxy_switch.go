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
	return c.withClaudeFirewall(ctx, before.protectsClaude(policy), after.protectsClaude(policy), func() (View, error) {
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
}

func (c *Controller) checkSwitchCandidate(ctx context.Context, p profile, next ISPSettings) (ExitProxyObservation, error) {
	if c.probeSwitch != nil {
		return c.probeSwitch(ctx, p, next)
	}
	return c.probeNeutralExit(ctx, p, next)
}

// Before the first selection the owner can decline or test a card without
// interrupting an existing VPN route. Replacements deliberately break old flows
// before contacting the new endpoint, including flows on a previous VPN reserve.
func (c *Controller) switchExitProxyLocked(ctx context.Context, before profile, next ISPSettings) (ExitProxyObservation, error) {
	var empty ExitProxyObservation
	if !before.isp.Configured() {
		obs, err := c.checkSwitchCandidate(ctx, before, next)
		if err != nil {
			return obs, err
		}
		_, err = c.publishExitSwitch(ctx, before, next, nil)
		return obs, err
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

func (c *Controller) finishExitSwitch(ctx context.Context, p profile) (ExitProxyObservation, error) {
	var empty ExitProxyObservation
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
	if probeErr != nil {
		if ctx.Err() != nil || p.isp.KillSwitch || !errors.Is(probeErr, errExitProxyUnreachable) {
			return obs, probeErr
		}
		// With a confirmed refusal and an explicit VPN reserve, publish the
		// normal fallback group. The original ISP is never re-selected.
	}
	_, err := c.publishExitSwitch(ctx, p, p.isp, nil)
	return obs, err
}

func (api coreAPI) checkExitSocketsClosed(ctx context.Context) error {
	var active struct{ Connections []connectionTracker }
	if err := api.request(ctx, "GET", "/connections", nil, &active); err != nil {
		return err
	}
	for _, flow := range active.Connections {
		if slices.ContainsFunc(flow.Chains, func(s string) bool {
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
	obs, err := c.finishExitSwitch(ctx, p)
	if err != nil {
		return err
	}
	if obs.IP != "" {
		return c.recordExitObservationLocked(p.isp.Generation, obs)
	}
	return nil
}
