package cardcontroller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"xkeen-panel/internal/ipv6block"
)

// The owner's IPv6 setting. Whatever it says, devices behind the VPN never
// reach the internet over IPv6 past the tunnel: the closed router policy
// blackholes anything XKeen does not intercept. The setting only decides
// whether IPv6 to the internet is refused outright:
//   - ipv6BlockPolicy (default): for devices behind the VPN and proxy, in the
//     core, so even IPv6 through the tunnel is refused and sites fall back to
//     IPv4 at once;
//   - ipv6BlockAll: also for devices outside every policy («Напрямую»), by a
//     router firewall hook;
//   - ipv6BlockOff: nothing extra.
//
// Local IPv6 (loopback, fc00::/7, fe80::/10, multicast) keeps working always.
const (
	ipv6BlockKey    = "x-xkeen-panel-ipv6-block"
	ipv6BlockOff    = "off"
	ipv6BlockPolicy = "policy"
	ipv6BlockAll    = "all"
	ipv6GuardGroup  = cardPrefix + "guard-ipv6"
)

// Internet IPv6: all global unicast, and the well-known NAT64 prefix. Every
// other IPv6 range is local or never routed on the internet. IPv4 addresses
// can not fall into these prefixes.
var ipv6InternetPrefixes = []string{"2000::/3", "64:ff9b::/96"}

type ipv6RouterBlock interface {
	Apply(ctx context.Context, all bool) error
	Active(ctx context.Context) bool
}

type IPv6BlockView struct {
	Mode string `json:"mode"`
	// For «all»: whether the router hook is installed and active.
	RouterActive bool   `json:"router_active"`
	RouterError  string `json:"router_error,omitempty"`
}

func readIPv6Block(doc map[string]interface{}) string {
	switch mode, _ := doc[ipv6BlockKey].(string); mode {
	case ipv6BlockOff, ipv6BlockAll:
		return mode
	default:
		return ipv6BlockPolicy
	}
}

func validIPv6Block(mode string) bool {
	return mode == ipv6BlockOff || mode == ipv6BlockPolicy || mode == ipv6BlockAll
}

// ipv6BlockRules are placed first in the rendered rules.
func ipv6BlockRules(doc map[string]interface{}) []string {
	if readIPv6Block(doc) == ipv6BlockOff {
		return nil
	}
	rules := make([]string, 0, len(ipv6InternetPrefixes))
	for _, prefix := range ipv6InternetPrefixes {
		rules = append(rules, "IP-CIDR6,"+prefix+","+ipv6GuardGroup+",no-resolve")
	}
	return rules
}

func (c *Controller) routerIPv6() ipv6RouterBlock {
	if c.ipv6Router != nil {
		return c.ipv6Router
	}
	return ipv6block.Router{}
}

func (c *Controller) IPv6Block(ctx context.Context) (IPv6BlockView, error) {
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	if err != nil {
		return IPv6BlockView{}, err
	}
	view := IPv6BlockView{Mode: readIPv6Block(p.doc)}
	if view.Mode == ipv6BlockAll {
		view.RouterActive = c.routerIPv6().Active(ctx)
		if !view.RouterActive {
			view.RouterError = "правило роутера для устройств «Напрямую» не активно"
		}
	}
	return view, nil
}

// SetIPv6Block changes the setting. Moving to «all» installs the router hook
// before anything else; leaving «all» removes it only after the new core
// configuration is applied, so the stricter state always comes first.
func (c *Controller) SetIPv6Block(ctx context.Context, mode string) (IPv6BlockView, error) {
	if !validIPv6Block(mode) {
		return IPv6BlockView{}, errors.New("недопустимый режим IPv6")
	}
	c.mu.Lock()
	p, err := c.read()
	if err != nil {
		c.mu.Unlock()
		return IPv6BlockView{}, err
	}
	if mode == ipv6BlockOff && len(p.devices.Devices) > 0 {
		c.mu.Unlock()
		return IPv6BlockView{Mode: readIPv6Block(p.doc)}, errors.New("сначала снимите с устройств их прокси: по IPv6 они обошли бы его")
	}
	before := readIPv6Block(p.doc)
	router := c.routerIPv6()
	if mode == ipv6BlockAll {
		if err := router.Apply(ctx, true); err != nil {
			c.mu.Unlock()
			return IPv6BlockView{Mode: before}, errors.New("не удалось включить правило IPv6 на роутере: " + err.Error())
		}
	}
	_, err = c.apply(ctx, "", "", func(next *profile) error {
		next.doc[ipv6BlockKey] = mode
		return nil
	})
	if err != nil {
		if mode == ipv6BlockAll && before != ipv6BlockAll {
			_ = router.Apply(context.Background(), false)
		}
		c.mu.Unlock()
		return IPv6BlockView{Mode: before}, err
	}
	var routerErr error
	if mode != ipv6BlockAll && before == ipv6BlockAll {
		routerErr = router.Apply(ctx, false)
	}
	c.mu.Unlock()
	view, err := c.IPv6Block(ctx)
	if err == nil && routerErr != nil {
		view.RouterError = "настройка сохранена, но правило роутера не снято: " + routerErr.Error()
	}
	return view, err
}

func (c *Controller) MountIPv6Block(r chi.Router) {
	answer := func(w http.ResponseWriter, status int, body interface{}) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	r.Get("/ipv6-block", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		view, err := c.IPv6Block(ctx)
		if err != nil {
			answer(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		answer(w, http.StatusOK, view)
	})
	r.Put("/ipv6-block", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Mode string `json:"mode"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		dec.DisallowUnknownFields()
		if dec.Decode(&body) != nil || dec.Decode(&struct{}{}) != io.EOF || !validIPv6Block(body.Mode) {
			answer(w, http.StatusBadRequest, map[string]string{"error": "Недопустимый режим IPv6"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		view, err := c.SetIPv6Block(ctx, body.Mode)
		if err != nil {
			answer(w, http.StatusBadRequest, map[string]interface{}{"error": err.Error(), "ipv6": view})
			return
		}
		answer(w, http.StatusOK, view)
	})
}
