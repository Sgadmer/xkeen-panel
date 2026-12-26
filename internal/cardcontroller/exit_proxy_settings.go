package cardcontroller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"net/netip"
	"reflect"
	"strings"
	"unicode"

	"xkeen-panel/internal/xkeen"
)

const ispKey = "x-xkeen-panel-exit-proxy"

// Private profile data. Only ExitProxyView crosses the HTTP read boundary.
type ISPSettings struct {
	// Vacant retains the scope of a deliberately removed exit across restarts.
	// A fresh installation with no proxy has never claimed these routes.
	Vacant          bool            `yaml:"vacant,omitempty" json:"-"`
	Protocol        string          `yaml:"protocol" json:"-"`
	Host            string          `yaml:"host" json:"-"`
	Port            int             `yaml:"port" json:"-"`
	Username        string          `yaml:"username,omitempty" json:"-"`
	Password        string          `yaml:"password,omitempty" json:"-"`
	Generation      string          `yaml:"generation,omitempty" json:"-"`
	AllTraffic      bool            `yaml:"all_traffic" json:"-"`
	KillSwitch      bool            `yaml:"kill_switch" json:"-"`
	DefaultServices bool            `yaml:"default_services" json:"-"`
	Services        map[string]bool `yaml:"services" json:"-"`
	IndividualModes bool            `yaml:"individual_modes,omitempty" json:"-"`
	Paused          bool            `yaml:"paused,omitempty" json:"-"`
	Saved           *savedExitScope `yaml:"saved_scope,omitempty" json:"-"`
}

func (s ISPSettings) Configured() bool { return s.Host != "" }

func (s ISPSettings) ServiceEnabled(id string) bool {
	if s.IndividualModes {
		return s.usesProxy(id)
	}
	if v, exists := s.Services[id]; exists {
		return v
	}
	return knownCard(id) && s.DefaultServices
}

type ExitProxyView struct {
	Configured         bool              `json:"configured"`
	Vacant             bool              `json:"vacant"`
	WaitingForProxy    bool              `json:"waiting_for_proxy"`
	PendingID          string            `json:"pending_id,omitempty"`
	Protocol           string            `json:"protocol"`
	Host               string            `json:"host"`
	Port               int               `json:"port"`
	HasCredentials     bool              `json:"has_credentials"`
	AllTraffic         bool              `json:"all_traffic"`
	KillSwitch         bool              `json:"kill_switch"`
	DefaultServices    bool              `json:"default_services"`
	Services           map[string]bool   `json:"services"`
	ServiceModes       map[string]string `json:"service_modes"`
	CanRestore         bool              `json:"can_restore"`
	SavedServiceModes  map[string]string `json:"saved_service_modes,omitempty"`
	ConnectionsPending bool              `json:"active_connections_pending,omitempty"`
}

func (s ISPSettings) public() ExitProxyView {
	cards := map[string]bool{}
	modes := map[string]string{}
	saved := map[string]string{}
	for _, card := range xkeen.ServiceNames() {
		cards[card.ID] = s.usesProxy(card.ID)
		modes[card.ID] = s.mode(card.ID)
		if s.Saved != nil {
			previous := ISPSettings{IndividualModes: true, Services: s.Saved.Services}
			saved[card.ID] = previous.mode(card.ID)
		}
	}
	return ExitProxyView{Configured: s.Configured(), Vacant: s.Vacant, WaitingForProxy: s.waiting(), Protocol: s.Protocol, Host: s.Host, Port: s.Port,
		ServiceModes: modes, CanRestore: s.Saved != nil, SavedServiceModes: saved,
		HasCredentials: s.Password != "", AllTraffic: s.AllTraffic, KillSwitch: s.KillSwitch, DefaultServices: s.DefaultServices, Services: cards}
}

type ExitProxyPatch struct {
	Protocol   *string `json:"protocol"`
	Host       *string `json:"host"`
	Port       *int    `json:"port"`
	Username   *string `json:"username"`
	Password   *string `json:"password"`
	AllTraffic *bool   `json:"all_traffic"`
	KillSwitch *bool   `json:"kill_switch"`
	// LeavePause: the owner asked to move these cards to the VPN alone while
	// the others wait for a proxy.
	LeavePause         bool              `json:"leave_pause"`
	ServiceScope       string            `json:"service_scope"`
	Services           map[string]bool   `json:"services"`
	ServiceModes       map[string]string `json:"service_modes"`
	ResumeWithoutProxy bool              `json:"resume_without_proxy"`
}

func (s ISPSettings) validate() error {
	if s.Vacant && (s.Configured() || s.Username != "" || s.Password != "" || s.Generation != "") {
		return errors.New("удалённый прокси не должен содержать адрес или учётные данные")
	}
	if s.Protocol != "socks5" && s.Protocol != "http" || s.Port < 1 || s.Port > 65535 {
		return errors.New("выберите SOCKS5 или HTTP и порт от 1 до 65535")
	}
	if s.Host != "" {
		ip, err := netip.ParseAddr(s.Host)
		if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Unmap().IsPrivate() || ip.Is4In6() {
			return errors.New("укажите публичный IP-адрес выходного прокси")
		}
	}
	if (s.Username == "") != (s.Password == "") || len(s.Username) > 255 || len(s.Password) > 255 ||
		strings.IndexFunc(s.Username, unicode.IsControl) >= 0 || strings.IndexFunc(s.Password, unicode.IsControl) >= 0 ||
		s.Protocol == "http" && strings.Contains(s.Username, ":") || !s.Configured() && s.Username != "" {
		return errors.New("проверьте пару логин и пароль для выбранного протокола")
	}
	return nil
}

func readISPSettings(doc map[string]interface{}) (ISPSettings, error) {
	s := ISPSettings{Protocol: "socks5", Port: 10000, DefaultServices: true, KillSwitch: true, Services: map[string]bool{}}
	raw, exists := doc[ispKey]
	if !exists {
		for _, item := range list(doc["proxies"]) {
			if name := str(object(item)["name"]); strings.HasPrefix(name, ispNodePrefix) && !strings.HasPrefix(name, deviceNode) {
				return s, errors.New("отсутствуют настройки действующего выходного прокси")
			}
		}
		return s, nil
	}
	// Refuse to silently interpret malformed policy as disabled after a restart.
	m := object(raw)
	damaged := errors.New("повреждены настройки выходного прокси")
	if v, exists := m["vacant"]; exists {
		var ok bool
		if s.Vacant, ok = v.(bool); !ok {
			return s, damaged
		}
	}
	var hasHost, hasType, hasPort, hasAll, hasDefault, hasKill bool
	s.Host, hasHost = m["host"].(string)
	s.Protocol, hasType = m["protocol"].(string)
	s.Port, hasPort = m["port"].(int)
	s.AllTraffic, hasAll = m["all_traffic"].(bool)
	s.DefaultServices, hasDefault = m["default_services"].(bool)
	s.KillSwitch, hasKill = m["kill_switch"].(bool)
	for k, field := range map[string]*string{"username": &s.Username, "password": &s.Password, "generation": &s.Generation} {
		if v, exists := m[k]; exists {
			var ok bool
			if *field, ok = v.(string); !ok {
				return s, damaged
			}
		}
	}
	generation, err := hex.DecodeString(s.Generation)
	services := object(m["services"])
	if !hasHost || !hasType || !hasPort || !hasAll || !hasDefault || !hasKill || services == nil || s.validate() != nil || err != nil || s.Configured() != (len(generation) == 16) || !s.Configured() && s.Generation != "" {
		return s, damaged
	}
	for id, raw := range services {
		if xkeen.CustomServiceID(id) && !xkeen.IsCustomService(id) {
			continue
		}
		on, ok := raw.(bool)
		if !ok || !knownCard(id) {
			return s, damaged
		}
		s.Services[id] = on
	}
	if err := s.readModeFields(m); err != nil {
		return s, err
	}
	// Strict routing: a VPN + proxy card never falls back to VPN only, and a
	// proxy that disappeared without the owner's choice holds its cards.
	s.KillSwitch = true
	return s, nil
}

func (s ISPSettings) patched(u ExitProxyPatch) (ISPSettings, error) {
	if u.ResumeWithoutProxy {
		if !s.waiting() || !reflect.DeepEqual(u, ExitProxyPatch{ResumeWithoutProxy: true}) {
			return s, errors.New("нет приостановленных подключений или одновременно изменены другие настройки")
		}
		return s.withoutProxy(), nil
	}
	if u.LeavePause {
		if !reflect.DeepEqual(u, ExitProxyPatch{ServiceModes: u.ServiceModes, LeavePause: true}) {
			return s, errors.New("выберите только карточки, которые перейдут на VPN")
		}
		return s.leavePause(u.ServiceModes)
	}
	if u.ServiceModes != nil {
		if len(u.ServiceModes) == 0 || !reflect.DeepEqual(u, ExitProxyPatch{ServiceModes: u.ServiceModes}) {
			return s, errors.New("выберите только режимы сервисов")
		}
		return s.changeModes(u.ServiceModes)
	}
	if u.AllTraffic != nil && s.Configured() {
		s = s.individual()
	}
	s.Services = maps.Clone(s.Services)
	if s.Services == nil {
		s.Services = map[string]bool{}
	}
	before := s
	if u.Protocol != nil {
		s.Protocol = *u.Protocol
	}
	if u.Host != nil {
		s.Host = strings.TrimSpace(*u.Host)
		if s.Host != "" {
			s.Vacant = false
		}
	}
	if u.Port != nil {
		s.Port = *u.Port
	}
	moved := s.Protocol != before.Protocol || s.Host != before.Host || s.Port != before.Port
	if u.Host != nil && s.Host == "" || (u.Username == nil) != (u.Password == nil) ||
		moved && before.Password != "" && u.Password == nil {
		return s, errors.New("при изменении адреса прокси укажите его логин и пароль заново")
	}
	if u.Username != nil {
		s.Username, s.Password = *u.Username, *u.Password
	}
	if u.AllTraffic != nil {
		s.AllTraffic = *u.AllTraffic
		if s.IndividualModes {
			s.DefaultServices = s.AllTraffic
		}
	}
	if u.KillSwitch != nil {
		s.KillSwitch = *u.KillSwitch
	}
	if u.ServiceScope != "" && len(u.Services) > 0 {
		return s, errors.New("выберите одну операцию с карточками")
	}
	switch u.ServiceScope {
	case "":
	case "all", "none":
		s.DefaultServices = u.ServiceScope == "all"
		clear(s.Services)
	case "except_ai":
		keep := map[string]bool{}
		for _, id := range aiGroupServices {
			if before.ServiceEnabled(id) {
				keep[id] = true
			}
		}
		s.DefaultServices, s.Services = false, keep
	case "disable_ai":
		for _, id := range aiGroupServices {
			s.Services[id] = false
		}
	default:
		return s, errors.New("неизвестное действие для карточек")
	}
	for id, on := range u.Services {
		if !knownCard(id) {
			return s, errors.New("неизвестная карточка сервиса")
		}
		s.Services[id] = on
	}
	for id, on := range s.Services {
		if !s.IndividualModes && on == s.DefaultServices {
			delete(s.Services, id)
		}
	}
	if err := s.validate(); err != nil {
		return s, err
	}
	if s.Configured() && (moved || before.Username != s.Username || before.Password != s.Password || s.Generation == "") {
		var fresh [16]byte
		if _, err := rand.Read(fresh[:]); err != nil {
			return s, errors.New("не удалось создать версию настроек прокси")
		}
		s.Generation = hex.EncodeToString(fresh[:])
	}
	return s, nil
}

func (c *Controller) ExitProxy() (ExitProxyView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return ExitProxyView{}, err
	}
	v := p.isp.public()
	v.ConnectionsPending = len(c.pending) > 0
	if p.switching != nil {
		v.PendingID = p.isp.Generation
	}
	return v, nil
}

// ClaudeFirewallRequired reflects both the VPN policy and the ISP route.
func (c *Controller) ClaudeFirewallRequired() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return false, err
	}
	policy, err := readKillSwitch(p.doc)
	return p.protectsClaude(policy), err
}

func (c *Controller) SetExitProxy(ctx context.Context, u ExitProxyPatch) (ExitProxyView, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if reflect.DeepEqual(u, ExitProxyPatch{}) {
		return ExitProxyView{}, errors.New("не переданы изменения прокси")
	}
	before, err := c.read()
	if err != nil {
		return ExitProxyView{}, err
	}
	if u.KillSwitch != nil {
		return ExitProxyView{}, errors.New("измените общий Kill Switch в разделе «Защита»")
	}
	if before.isp.Vacant && !u.ResumeWithoutProxy && u.ServiceModes == nil {
		return ExitProxyView{}, errors.New("выберите сохранённый прокси или возобновите подключения через VPN")
	}
	if before.isp.IndividualModes && (u.Services != nil || u.ServiceScope != "") {
		return ExitProxyView{}, errors.New("обновите страницу и выберите режим сервиса")
	}
	saved, err := before.isp.patched(u)
	if err != nil {
		return ExitProxyView{}, err
	}
	if before.isp.Generation != saved.Generation {
		file, err := c.readExitCards(before.isp)
		if err != nil {
			return ExitProxyView{}, err
		}
		endpoint := endpointOf(saved)
		if existing := file.byEndpoint(endpoint); existing != nil {
			saved.Generation = existing.ID
		} else {
			file.Cards = append(file.Cards, savedExitCard{ID: saved.Generation, Endpoint: endpoint})
		}
		if err := c.switchSavedExitLocked(ctx, before, file, saved); err != nil {
			return ExitProxyView{}, err
		}
		return saved.public(), nil
	}
	if before.switching != nil {
		return ExitProxyView{}, errors.New("идёт смена выходного прокси; выберите рабочую карточку или дождитесь окончания проверки")
	}
	return c.applyExitProxyPolicyLocked(ctx, before, saved)
}

func (c *Controller) applyExitProxyPolicyLocked(ctx context.Context, before profile, saved ISPSettings) (ExitProxyView, error) {
	view, err := c.publishExitSwitch(ctx, before, saved, nil)
	if err != nil {
		return ExitProxyView{}, err
	}
	v := saved.public()
	v.ConnectionsPending = view.ActiveConnectionsPending
	return v, nil
}

func (p ExitProxyPatch) onlyEndpoint() bool {
	return p.AllTraffic == nil && p.KillSwitch == nil && p.ServiceScope == "" && len(p.Services) == 0 && p.ServiceModes == nil && !p.ResumeWithoutProxy
}
