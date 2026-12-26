package cardcontroller

import (
	"errors"
	"maps"

	"xkeen-panel/internal/xkeen"
)

const (
	exitAuto  = "auto"
	exitVPN   = "vpn"
	exitProxy = "proxy"
)

// A per-service exception applies to both legs. An old profile can still have
// a separate proxy flag until the first edit of the common switch.
//
// Strict routing: with a configured proxy the exit is always strict — there is
// no "proxy, then VPN only" reserve group. Only an explicit owner choice made
// when removing the proxy (Vacant, not waiting) sends its cards via VPN only.
func (p profile) strictExit(id string, policy KillSwitch) bool {
	if p.isp.waiting() {
		return true
	}
	return !p.isp.Vacant
}

// Save a single decision for both the core and its exit proxy. Never turn
// an explicit pause into a VPN-only selection as a side effect.
func (p *profile) setGlobalProtection(enabled bool) {
	if _, ok := p.doc[ispKey]; !ok {
		p.isp.KillSwitch = enabled
		return
	}
	if p.isp.Vacant && p.isp.Saved == nil {
		if p.isp.waiting() {
			p.isp.Paused = true
		} else {
			p.isp = p.isp.withoutProxy()
		}
	}
	p.isp = p.isp.individual()
	p.isp.KillSwitch = enabled
	p.doc[ispKey] = p.isp
}

// Only the scope is retained on voluntary removal, never the endpoint or its credentials.
type savedExitScope struct {
	AllTraffic bool            `yaml:"all_traffic"`
	Services   map[string]bool `yaml:"services"`
}

// In v3.0.4 the general toggle forced all cards on and the service toggle
// remained the choice to use once that force was lifted. Preserve both cases.
func (s ISPSettings) mode(id string) string {
	if !knownCard(id) {
		return exitAuto
	}
	if value, explicit := s.Services[id]; explicit {
		if value {
			return exitProxy
		}
		if s.IndividualModes || !s.AllTraffic {
			return exitVPN
		}
	} else if !s.IndividualModes && s.DefaultServices && (s.Configured() || s.Vacant) {
		return exitProxy
	}
	return exitAuto
}

func (s ISPSettings) usesProxy(id string) bool {
	if id == defaultID || id == "native" {
		return s.AllTraffic
	}
	switch s.mode(id) {
	case exitProxy:
		return true
	case exitVPN:
		return false
	default:
		return s.AllTraffic
	}
}

func (s ISPSettings) individual() ISPSettings {
	if !s.IndividualModes {
		overrides := map[string]bool{}
		for _, card := range xkeen.ServiceNames() {
			if mode := s.mode(card.ID); mode != exitAuto {
				overrides[card.ID] = mode == exitProxy
			}
		}
		s.Services = overrides
		s.IndividualModes = true
	} else {
		s.Services = maps.Clone(s.Services)
		if s.Services == nil {
			s.Services = map[string]bool{}
		}
	}
	s.DefaultServices = s.AllTraffic
	return s
}

func (s ISPSettings) waiting() bool {
	return s.Vacant && (s.Paused || (s.Saved == nil && s.KillSwitch))
}

func (s ISPSettings) withoutProxy() ISPSettings {
	s = s.individual()
	s.Saved = &savedExitScope{AllTraffic: s.AllTraffic, Services: maps.Clone(s.Services)}
	s.Paused = false
	s.AllTraffic, s.DefaultServices = false, false
	for id := range s.Services {
		s.Services[id] = false
	}
	return s
}

func (s ISPSettings) changeModes(modes map[string]string) (ISPSettings, error) {
	if s.waiting() || (!s.Configured() && !s.Vacant) {
		return s, errors.New("сначала выберите прокси или возобновите подключения без него")
	}
	return s.withModes(modes)
}

// leavePause sends single cards through the VPN alone while the others keep
// waiting for a proxy. Only the owner's explicit choice in the card asks for
// it; an ordinary change of a mode never ends a pause.
func (s ISPSettings) leavePause(modes map[string]string) (ISPSettings, error) {
	if !s.waiting() || len(modes) == 0 {
		return s, errors.New("нет приостановленных подключений")
	}
	for _, mode := range modes {
		if mode != exitVPN {
			return s, errors.New("пока прокси не выбран, карточку можно перевести только на VPN")
		}
	}
	return s.withModes(modes)
}

func (s ISPSettings) withModes(modes map[string]string) (ISPSettings, error) {
	s = s.individual()
	for id, mode := range modes {
		if !knownCard(id) {
			return s, errors.New("неизвестная карточка сервиса")
		}
		switch mode {
		case exitAuto:
			delete(s.Services, id)
		case exitVPN, exitProxy:
			if mode == exitProxy && !s.Configured() {
				return s, errors.New("сначала выберите выходной прокси")
			}
			s.Services[id] = mode == exitProxy
		default:
			return s, errors.New("неизвестный режим прокси в карточке")
		}
	}
	return s, nil
}

func (s *ISPSettings) readModeFields(m map[string]any) error {
	bad := errors.New("повреждены настройки режимов прокси")
	for key, dest := range map[string]*bool{"individual_modes": &s.IndividualModes, "paused": &s.Paused} {
		if v, exists := m[key]; exists {
			flag, ok := v.(bool)
			if !ok {
				return bad
			}
			*dest = flag
		}
	}
	if s.Paused && !s.Vacant {
		return bad
	}
	if raw, exists := m["saved_scope"]; exists {
		scope := object(raw)
		all, ok := scope["all_traffic"].(bool)
		services := object(scope["services"])
		if !ok || services == nil || !s.Vacant || !s.IndividualModes || s.Paused || s.AllTraffic || len(scope) != 2 {
			return bad
		}
		s.Saved = &savedExitScope{AllTraffic: all, Services: map[string]bool{}}
		for id, v := range services {
			if xkeen.CustomServiceID(id) && !xkeen.IsCustomService(id) {
				continue
			}
			on, ok := v.(bool)
			if !ok || !knownCard(id) {
				return bad
			}
			s.Saved.Services[id] = on
		}
		for _, on := range s.Services {
			if on {
				return bad
			}
		}
	}
	return nil
}
