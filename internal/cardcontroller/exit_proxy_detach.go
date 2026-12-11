package cardcontroller

import (
	"context"
	"errors"
	"maps"
)

// Call with c.mu held. Keep the routing policy when its endpoint is removed:
// a strict scope becomes a persistent block; a non-strict scope keeps only its
// verified VPN first hops. The selected endpoint's credentials leave the YAML.
func (c *Controller) detachExitProxyLocked(ctx context.Context, before profile) error {
	if !before.isp.Configured() {
		return errors.New("выбранный прокси уже изменился")
	}
	next := policyAfterExitRemoval(before)
	view, err := c.publishExitSwitch(ctx, before, next, nil)
	if err != nil {
		return err
	}
	if !view.Active || view.ActiveConnectionsPending {
		return errors.New("прокси снят с маршрутов; панель проверяет завершение прежних соединений")
	}
	return before.api.checkExitSocketsClosed(ctx)
}

func policyAfterExitRemoval(before profile) ISPSettings {
	next := before.isp
	next.Protocol, next.Port = "socks5", 10000
	next.Host, next.Username, next.Password, next.Generation = "", "", "", ""
	next.Vacant = true
	// A pending switch can temporarily protect both its old and requested
	// scope. Keep that union when cancelling it so no held route is released.
	if hold := before.switching; hold != nil {
		next.AllTraffic = next.AllTraffic || hold.AllTraffic
		next.Services = maps.Clone(next.Services)
		if next.Services == nil {
			next.Services = make(map[string]bool)
		}
		for _, id := range hold.Services {
			if !knownCard(id) {
				continue
			}
			if next.DefaultServices {
				delete(next.Services, id)
			} else {
				next.Services[id] = true
			}
		}
	}
	return next
}
