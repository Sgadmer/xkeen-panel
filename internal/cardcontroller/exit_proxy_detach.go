package cardcontroller

import (
	"context"
	"errors"
	"strings"
	"time"

	"xkeen-panel/internal/xkeen"
)

// Call with c.mu held. Keep the routing policy when its endpoint is removed:
// a strict scope becomes a persistent block; a non-strict scope keeps only its
// verified VPN first hops. The selected endpoint's credentials leave the YAML.
func (c *Controller) detachExitProxyLocked(ctx context.Context, before profile, action string) error {
	if !before.isp.Configured() {
		return errors.New("выбранный прокси уже изменился")
	}
	next := policyAfterExitRemoval(before)
	switch action {
	case "vpn":
		next = next.withoutProxy()
	case "wait":
		next.Paused = true
	}
	view, err := c.publishExitSwitch(ctx, before, next, nil)
	if err != nil {
		return err
	}
	if !view.Active || view.ActiveConnectionsPending {
		return errors.New("прокси снят с маршрутов; панель проверяет завершение прежних соединений")
	}
	return before.api.checkExitSocketsClosed(ctx)
}

// replaceAndRemove runs under c.mu. Until both the candidate probe and the
// selector checks succeed the original card stays in the private library.
// The intermediate hold names the old selection, so a restart while draining
// cannot silently promote the candidate.
func (c *Controller) replaceAndRemove(ctx context.Context, before profile, file exitCardsFile, replacementID string) (ExitProxyCards, error) {
	card := file.find(replacementID)
	if card == nil || !before.isp.Configured() || card.ID == before.isp.Generation {
		return ExitProxyCards{}, errors.New("выберите другой сохранённый прокси")
	}
	next := card.Endpoint.on(before.isp, card.ID)
	observation, err := c.checkSwitchCandidate(ctx, before, next)
	if err == nil && observation.IP == "" {
		err = errExitProxyUnreachable
	}
	// The probe goes through one VPN server. If that one does not suit the
	// new proxy, a server found for it is enough: the pool starts on it.
	checked := err == nil
	if !checked && !c.provenCandidate(exitEndpoint(next)) {
		return ExitProxyCards{}, err
	}
	if err = ctx.Err(); err != nil {
		return ExitProxyCards{}, err
	}
	if err = c.saveExitCards(file); err != nil {
		return ExitProxyCards{}, err
	}

	rollback := func(reason error) (ExitProxyCards, error) {
		recovery, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		live, e := c.read()
		if e != nil || (live.isp.Generation != before.isp.Generation && live.isp.Generation != next.Generation) {
			return ExitProxyCards{}, errors.Join(reason, errors.New("не удалось подтвердить выбранный прокси"))
		}
		if live.switching == nil && live.isp.Generation == before.isp.Generation && before.switching == nil {
			return ExitProxyCards{}, reason
		}
		view, e := c.publishExitSwitch(recovery, live, before.isp, before.switching)
		if e != nil || !view.Active || view.ActiveConnectionsPending {
			return ExitProxyCards{}, errors.Join(reason, errors.New("возврат прежних маршрутов не подтверждён"), e)
		}
		return ExitProxyCards{}, reason
	}
	hold := holdPreviousScope(before, before.isp)
	view, err := c.publishExitSwitch(ctx, before, before.isp, hold)
	if err != nil {
		return rollback(err)
	}
	if !view.Active || view.ActiveConnectionsPending {
		return rollback(errors.New("прежние подключения ещё не закрыты"))
	}
	guarded, err := c.read()
	if err != nil {
		return rollback(err)
	}
	if err = guarded.api.checkExitSocketsClosed(ctx); err != nil {
		return rollback(err)
	}
	view, err = c.publishExitSwitch(ctx, guarded, next, nil)
	if err != nil {
		return rollback(err)
	}
	if !view.Active || !view.ControllerReady || view.ActiveConnectionsPending {
		return rollback(errors.New("не удалось подтвердить новые маршруты прокси"))
	}
	for _, service := range view.Services {
		if service.Target != "" && service.Target != directTarget && next.usesProxy(service.ID) && (service.Blocked || service.ExitProxyMode != "proxy") {
			return rollback(errors.New("не все сервисы перешли на новый прокси"))
		}
	}
	after, err := c.read()
	if err != nil || after.activeExitCardID() != replacementID {
		return rollback(errors.New("новый прокси не подтверждён"))
	}
	if err = confirmSelectedExit(ctx, after); err != nil {
		return rollback(err)
	}
	if checked {
		card.Check = cardCheck(observation, nil)
	}
	remaining := exitCardsFile{Cards: make([]savedExitCard, 0, len(file.Cards)-1)}
	for _, entry := range file.Cards {
		if entry.ID != before.isp.Generation {
			remaining.Cards = append(remaining.Cards, entry)
		}
	}
	if err = c.saveExitCards(remaining); err != nil {
		return ExitProxyCards{}, errors.New("новый прокси подключён, проверьте сохранённые карточки перед повторным удалением")
	}
	return remaining.public(after), nil
}

// groupsReady allows a VPN reserve during normal operation. This cannot
// confirm replacement. Verify inherited groups and the main exit as well.
func confirmSelectedExit(ctx context.Context, p profile) error {
	live, err := p.api.selectors(ctx)
	if err != nil {
		return err
	}
	proxies := map[string]bool{}
	for _, raw := range list(p.doc["proxies"]) {
		node := object(raw)
		name, first := str(node["name"]), str(node["dialer-proxy"])
		if first != "" && str(node["server"]) == p.isp.Host && name == ispTag(ispNodePrefix, p.isp.Generation, first) {
			proxies[name] = true
		}
	}
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := object(raw)
		name := str(group["name"])
		if !strings.HasPrefix(name, cardPrefix) || strings.HasPrefix(name, deviceGroup) {
			continue
		}
		members := namesOf(group["proxies"])
		if len(members) == 0 {
			continue
		}
		first := members[0]
		if strings.HasPrefix(first, ispNodePrefix) || strings.HasPrefix(first, ispFallbackPrefix) {
			if live[name].Now != first || !proxies[fallbackSelection(first, live)] {
				return errors.New("группа маршрутов не подтвердила выход через новый прокси")
			}
		}
	}
	if p.isp.AllTraffic && p.assigned[defaultID] != "" && !proxies[fallbackSelection(live[cardPrefix+defaultID].Now, live)] {
		return errors.New("основной маршрут не перешёл на новый прокси")
	}
	return nil
}

func policyAfterExitRemoval(before profile) ISPSettings {
	next := before.isp
	next.Protocol, next.Port = "socks5", 10000
	next.Host, next.Username, next.Password, next.Generation = "", "", "", ""
	next.Vacant = true
	// A pending switch can temporarily protect both its old and requested
	// scope. Keep that union when cancelling it so no held route is released.
	if before.switching != nil {
		next = next.individual()
		next.AllTraffic = before.ispCovers("native")
		next.DefaultServices = next.AllTraffic
		for _, card := range xkeen.ServiceNames() {
			if covered := before.ispCovers(card.ID); covered != next.usesProxy(card.ID) {
				next.Services[card.ID] = covered
			}
		}
	}
	return next
}
