package cardcontroller

import (
	"context"
	"errors"
	"strings"
	"time"

	"xkeen-panel/installer"
	"xkeen-panel/internal/xkeen"
)

const killSwitchKey = "x-xkeen-panel-kill-switch"
const failoverPrefix = cardPrefix + "failover-"

func fallbackSelection(name string, live map[string]selector) string {
	if strings.HasPrefix(name, failoverPrefix) || strings.HasPrefix(name, ispFallbackPrefix) || strings.HasPrefix(name, ispHoldPrefix) {
		return live[name].Now
	}
	return name
}

type KillSwitch struct {
	Enabled  bool              `json:"enabled" yaml:"enabled"`
	Services map[string]string `json:"services" yaml:"services"`
}

func readKillSwitch(doc map[string]interface{}) (KillSwitch, error) {
	policy := KillSwitch{Enabled: true, Services: map[string]string{}}
	raw, ok := doc[killSwitchKey]
	if !ok {
		return policy, nil
	}
	config := object(raw)
	enabled, ok := config["enabled"].(bool)
	services, valid := config["services"].(map[string]interface{})
	if !ok || !valid {
		return policy, errors.New("повреждены настройки Kill switch")
	}
	policy.Enabled = enabled
	// If the two legacy switches disagree, keep the stricter protection until
	// the owner explicitly changes the unified setting.
	if exit := object(doc[ispKey]); exit["kill_switch"] == true && str(exit["host"]) != "" {
		policy.Enabled = true
	}
	for id, value := range services {
		mode := str(value)
		if xkeen.CustomServiceID(id) && !xkeen.IsCustomService(id) {
			continue // The owner's card was removed; its setting goes with the next save.
		}
		if !knownCard(id) || (mode != "on" && mode != "off" && mode != "inherit") {
			return policy, errors.New("повреждена настройка Kill switch сервиса")
		}
		policy.Services[id] = mode
	}
	return policy, nil
}

// A service follows the router setting only when the user chooses inherit.
func (p KillSwitch) Protects(id string) bool {
	if !knownCard(id) || p.Services[id] == "inherit" {
		return p.Enabled
	}
	return p.Services[id] != "off"
}

func (p KillSwitch) hasProtectedRoute(config profile) bool {
	if config.isp.Configured() || config.isp.Vacant {
		if config.ispCovers("native") {
			return true
		}
		for _, card := range xkeen.ServiceNames() {
			if config.ispCovers(card.ID) && config.assigned[card.ID] != directTarget {
				return true
			}
		}
	}
	// An unassigned Claude card blocks its traffic until a VPN is selected.
	// Removing interception would release those blocked connections.
	if p.Enabled || p.Protects("claude") {
		return true
	}
	inherited := false
	for _, card := range xkeen.ServiceNames() {
		id := card.ID
		if !p.Protects(id) || config.assigned[id] == directTarget {
			continue
		}
		if config.assigned[id] != "" {
			return true
		}
		inherited = true
	}
	if !inherited {
		return false
	}
	registry, err := readRefilter(config.doc)
	if err != nil || registry.Enabled || config.assigned[defaultID] != "" {
		return true
	}
	// Generated rules have an owner rule or card assignment as their source.
	// A profile whose owner rules all lead directly to MATCH,DIRECT offers no
	// VPN route to its unassigned cards. Treat ambiguous profiles conservatively.
	hasDirectDefault := false
	for _, rule := range namesOf(config.doc["rules"]) {
		fields, end := targetPart(rule)
		switch {
		case end < 1:
			return true
		case strings.HasPrefix(fields[end], cardPrefix):
			continue
		case fields[end] != "DIRECT":
			return true
		case end == 1 && fields[0] == "MATCH":
			hasDirectDefault = true
		}
	}
	return !hasDirectDefault
}

func (c *Controller) KillSwitch() (KillSwitch, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return KillSwitch{}, err
	}
	return readKillSwitch(p.doc)
}

// Both policies require a VPN first hop. The optional packet filter therefore
// stays active for Claude when the ISP permits its VPN-only reserve, too.
func (p profile) protectsClaude(policy KillSwitch) bool {
	return policy.Protects("claude") || p.ispCovers("claude")
}

// Called with c.mu held. Arm before changing routes. Release only after a
// verified apply or after confirming a failed apply kept the old disk policy.
func (c *Controller) withClaudeFirewall(ctx context.Context, before, after bool, apply func() (View, error)) (View, error) {
	if after && !before {
		if err := installer.SetInstalledClaudeFirewall(ctx, true); err != nil {
			return View{}, err
		}
	}
	view, err := apply()
	if err != nil {
		if after && !before {
			if disk, readErr := c.read(); readErr == nil {
				policy, parseErr := readKillSwitch(disk.doc)
				if parseErr == nil && !disk.protectsClaude(policy) {
					recovery, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					if rollbackErr := installer.SetInstalledClaudeFirewall(recovery, false); rollbackErr != nil {
						return View{}, rollbackErr
					}
				}
			}
		}
		return View{}, err
	}
	if !after && (before || installer.ClaudeFirewallNeedsSync(false)) {
		err = installer.SetInstalledClaudeFirewall(ctx, false)
	}
	return view, err
}

// Only the requested field is edited while holding the same lock as route
// assignments, subscription updates and health-driven reconfiguration.
func (c *Controller) SetKillSwitch(ctx context.Context, enabled *bool, id, mode string) (KillSwitch, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if enabled != nil && (id != "" || mode != "") || enabled == nil && (!knownCard(id) || mode != "on" && mode != "off" && mode != "inherit") {
		return KillSwitch{}, errors.New("неверная настройка Kill switch")
	}
	p, err := c.read()
	if err != nil {
		return KillSwitch{}, err
	}
	policy, err := readKillSwitch(p.doc)
	if err != nil {
		return KillSwitch{}, err
	}
	before := p.protectsClaude(policy)
	if enabled != nil {
		if p.switching != nil {
			return KillSwitch{}, errors.New("дождитесь завершения смены прокси")
		}
		policy.Enabled = *enabled
	} else {
		policy.Services[id] = mode
	}
	values := map[string]interface{}{}
	for service, setting := range policy.Services {
		values[service] = setting
	}
	after := p.protectsClaude(policy)
	if id != "" && policy.Protects(id) {
		c.pending[id] = true
	}
	view, err := c.withClaudeFirewall(ctx, before, after, func() (View, error) {
		return c.apply(ctx, "", "", func(p *profile) error {
			p.doc[killSwitchKey] = map[string]interface{}{"enabled": policy.Enabled, "services": values}
			if enabled != nil {
				p.setGlobalProtection(*enabled)
			}
			return nil
		})
	})
	if err != nil {
		return KillSwitch{}, err
	}
	if err == nil && view.ActiveConnectionsPending {
		err = errors.New("правила обновлены, завершение прежних соединений пока не подтверждено")
	}
	return policy, err
}
