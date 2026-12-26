package cardcontroller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
)

// Every saved endpoint is immutable. Changing credentials creates a new card,
// so an in-flight test cannot publish a result for different credentials.
type ExitProxyEndpoint struct {
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type exitCardCheck struct {
	ExitProxyObservation
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type savedExitCard struct {
	ID       string            `json:"id"`
	Endpoint ExitProxyEndpoint `json:"endpoint"`
	Check    *exitCardCheck    `json:"last_check,omitempty"`
}

// A service route can identify the saved card without publishing the endpoint,
// the observed IP, or the credentials. The code is for display only.
type ExitProxyLabel struct {
	Code        string `json:"code"`
	CountryCode string `json:"country_code,omitempty"`
	City        string `json:"city,omitempty"`
}

func (c savedExitCard) label() ExitProxyLabel {
	label := ExitProxyLabel{Code: strings.ToUpper(c.ID[:min(6, len(c.ID))])}
	if check := c.Check; check != nil && check.OK {
		label.CountryCode = exitCountryCode(check.CountryCode)
		label.City = exitNetworkLabel(check.City)
	}
	return label
}

type ExitProxyCard struct {
	ID          string         `json:"id"`
	Label       ExitProxyLabel `json:"label"`
	Protocol    string         `json:"protocol"`
	Host        string         `json:"host"`
	Port        int            `json:"port"`
	Username    string         `json:"username"`
	HasPassword bool           `json:"has_password"`
	Active      bool           `json:"active"`
	LastCheck   *exitCardCheck `json:"last_check,omitempty"`
	Trouble     *ExitTrouble   `json:"trouble,omitempty"`
}

type ExitProxyCards struct {
	Cards           []ExitProxyCard `json:"cards"`
	ActiveID        string          `json:"active_id"`
	PendingID       string          `json:"pending_id,omitempty"`
	Vacant          bool            `json:"vacant"`
	WaitingForProxy bool            `json:"waiting_for_proxy"`
}

type exitCardsFile struct {
	Cards []savedExitCard `json:"cards"`
}

const exitCardsFilename = "exit-proxy-cards.json"
const maxExitCardsBytes = 2 << 20

func endpointOf(s ISPSettings) ExitProxyEndpoint {
	return ExitProxyEndpoint{Protocol: s.Protocol, Host: s.Host, Port: s.Port, Username: s.Username, Password: s.Password}
}
func (e ExitProxyEndpoint) on(s ISPSettings, id string) ISPSettings {
	s.Protocol, s.Host, s.Port = e.Protocol, e.Host, e.Port
	s.Username, s.Password = e.Username, e.Password
	s.Generation = id
	s.Vacant = false
	return s
}
func (c savedExitCard) public(activeID string) ExitProxyCard {
	e := c.Endpoint
	return ExitProxyCard{ID: c.ID, Label: c.label(), Protocol: e.Protocol, Host: e.Host, Port: e.Port, Username: e.Username, HasPassword: e.Password != "", Active: c.ID == activeID, LastCheck: c.Check}
}

// Read the location from the same selection as the live route. A missing
// measurement must never trigger an external probe while rendering cards.
func (c *Controller) activeExitLabel(p profile) *ExitProxyLabel {
	id := p.activeExitCardID()
	if id == "" || !p.isp.Configured() || p.isp.Vacant {
		return nil
	}
	file, err := c.readExitCards(p.isp)
	if err != nil {
		return nil
	}
	card := file.find(id)
	if card == nil {
		return nil
	}
	label := card.label()
	return &label
}

func (file exitCardsFile) find(id string) *savedExitCard {
	for i := range file.Cards {
		if file.Cards[i].ID == id {
			return &file.Cards[i]
		}
	}
	return nil
}
func (file *exitCardsFile) byEndpoint(e ExitProxyEndpoint) *savedExitCard {
	for i := range file.Cards {
		if file.Cards[i].Endpoint == e {
			return &file.Cards[i]
		}
	}
	return nil
}
func (p profile) activeExitCardID() string {
	if p.switching != nil {
		return ""
	}
	return p.isp.Generation
}
func (file exitCardsFile) public(p profile) ExitProxyCards {
	view := ExitProxyCards{
		Cards:           make([]ExitProxyCard, 0, len(file.Cards)),
		ActiveID:        p.activeExitCardID(),
		Vacant:          p.isp.Vacant,
		WaitingForProxy: p.isp.waiting(),
	}
	if p.switching != nil {
		view.PendingID = p.isp.Generation
	}
	for _, raw := range file.Cards {
		view.Cards = append(view.Cards, raw.public(view.ActiveID))
	}
	return view
}

// The previous version already stores the active endpoint and its random ID
// in the private Mihomo YAML. Derive active_id directly from that authoritative
// file, including after a crash, rollback or a change using the old API.
func (c *Controller) readExitCards(current ISPSettings) (exitCardsFile, error) {
	var file exitCardsFile
	path := filepath.Join(c.stateDir, exitCardsFilename)
	stat, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return file, errors.New("не удалось открыть карточки прокси")
	}
	if err == nil {
		if !stat.Mode().IsRegular() || stat.Size() > maxExitCardsBytes {
			return file, errors.New("повреждён файл карточек прокси")
		}
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &file) != nil || file.Cards == nil {
			return file, errors.New("не удалось прочитать карточки прокси")
		}
		ids := map[string]bool{}
		for _, card := range file.Cards {
			raw, err := hex.DecodeString(card.ID)
			s := card.Endpoint.on(ISPSettings{}, card.ID)
			if err != nil || len(raw) != 16 || ids[card.ID] || !s.Configured() || s.validate() != nil {
				return file, errors.New("повреждена сохранённая карточка прокси")
			}
			ids[card.ID] = true
		}
	}
	if current.Configured() {
		e := endpointOf(current)
		card := file.find(current.Generation)
		if card == nil {
			file.Cards = append(file.Cards, savedExitCard{ID: current.Generation, Endpoint: e})
		} else if card.Endpoint != e {
			return file, errors.New("параметры действующего прокси расходятся с сохранённой карточкой")
		}
	}
	return file, nil
}

func (c *Controller) saveExitCards(file exitCardsFile) error {
	data, err := json.Marshal(file)
	if err != nil || len(data) > maxExitCardsBytes {
		return errors.New("список карточек прокси слишком большой")
	}
	if os.MkdirAll(c.stateDir, 0700) != nil {
		return errors.New("не удалось открыть приватный каталог карточек прокси")
	}
	tmp, err := stage(c.stateDir, data)
	if err != nil {
		return errors.New("не удалось записать карточки прокси")
	}
	defer os.Remove(tmp)
	if os.Rename(tmp, filepath.Join(c.stateDir, exitCardsFilename)) != nil {
		return errors.New("не удалось сохранить карточки прокси")
	}
	// On the router the profiles and the library live in different files.
	// Commit this directory entry before a new selection goes into Mihomo.
	if runtime.GOOS == "linux" {
		dir, err := os.Open(c.stateDir)
		if err != nil {
			return errors.New("не удалось открыть каталог сохранённых прокси")
		}
		defer dir.Close()
		if dir.Sync() != nil {
			return errors.New("не удалось подтвердить сохранение карточек прокси")
		}
	}
	return nil
}

func (c *Controller) ExitProxyCards() (ExitProxyCards, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.exitProxyCardsLocked()
}
func (c *Controller) exitProxyCardsLocked() (ExitProxyCards, error) {
	p, err := c.read()
	if err != nil {
		return ExitProxyCards{}, err
	}
	f, err := c.readExitCards(p.isp)
	if err != nil {
		return ExitProxyCards{}, err
	}
	view := f.public(p)
	for i := range view.Cards {
		view.Cards[i].Trouble = c.troubles.get(view.Cards[i].ID)
	}
	return view, nil
}

// Creation never reloads the core, even for the first card. The owner chooses
// a scope in the activation dialog or keeps the saved card for later.
func (c *Controller) AddExitProxyCard(e ExitProxyEndpoint) (ExitProxyCard, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e.Host = strings.TrimSpace(e.Host)
	s := e.on(ISPSettings{}, "")
	if !s.Configured() {
		return ExitProxyCard{}, errors.New("укажите IP-адрес прокси")
	}
	if err := s.validate(); err != nil {
		return ExitProxyCard{}, err
	}
	p, err := c.read()
	if err != nil {
		return ExitProxyCard{}, err
	}
	file, err := c.readExitCards(p.isp)
	if err != nil {
		return ExitProxyCard{}, err
	}
	card := file.byEndpoint(e)
	if card == nil {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return ExitProxyCard{}, errors.New("не удалось создать карточку")
		}
		file.Cards = append(file.Cards, savedExitCard{ID: hex.EncodeToString(random[:]), Endpoint: e})
		card = &file.Cards[len(file.Cards)-1]
		if err := c.saveExitCards(file); err != nil {
			return ExitProxyCard{}, err
		}
	}
	return card.public(p.activeExitCardID()), nil
}

func (c *Controller) savedExitCard(id string) (profile, exitCardsFile, *savedExitCard, error) {
	p, err := c.read()
	if err != nil {
		return p, exitCardsFile{}, nil, err
	}
	file, err := c.readExitCards(p.isp)
	if err != nil {
		return p, file, nil, err
	}
	card := file.find(id)
	if card == nil {
		return p, file, nil, errors.New("карточка прокси не найдена")
	}
	return p, file, card, nil
}

func (c *Controller) ExitProxyCardPassword(id string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _, card, err := c.savedExitCard(id)
	if err != nil {
		return "", err
	}
	return card.Endpoint.Password, nil
}

// DeleteExitProxyCard compares the owner's confirmation with the current
// selection under the same lock as apply, test results and background recovery.
func (c *Controller) DeleteExitProxyCard(ctx context.Context, id, expectedState string, expectedKillSwitch, expectedAllTraffic bool) (ExitProxyCards, error) {
	return c.DeleteExitProxyCardWithAction(ctx, id, expectedState, expectedKillSwitch, expectedAllTraffic, "", "")
}

func (c *Controller) DeleteExitProxyCardWithAction(ctx context.Context, id, expectedState string, expectedKillSwitch, expectedAllTraffic bool, action, replacementID string) (ExitProxyCards, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if (expectedState == "saved" && action != "") || (action != "swap" && replacementID != "") ||
		(action == "swap" && (replacementID == "" || replacementID == id)) ||
		(action != "" && action != "vpn" && action != "wait" && action != "swap") {
		return ExitProxyCards{}, errors.New("выберите допустимое действие при удалении прокси")
	}
	rawID, err := hex.DecodeString(id)
	if err != nil || len(rawID) != 16 || (expectedState != "saved" && expectedState != "active" && expectedState != "pending") {
		return ExitProxyCards{}, errors.New("некорректное подтверждение удаления прокси")
	}
	p, err := c.read()
	if err != nil {
		return ExitProxyCards{}, err
	}
	file, err := c.readExitCards(p.isp)
	if err != nil {
		return ExitProxyCards{}, err
	}
	if p.devices.usedBy(id) {
		return ExitProxyCards{}, errors.New("этот прокси назначен устройствам: сначала снимите его с них")
	}
	if file.find(id) == nil {
		if action == "swap" && (p.activeExitCardID() != replacementID || file.find(replacementID) == nil) {
			return ExitProxyCards{}, errors.New("выбранный прокси изменился, обновите список")
		}
		// A first request can commit the removal before it finishes verifying
		// the old sockets. A retry must not acknowledge a still-live ISP exit.
		if expectedState != "saved" && p.isp.Vacant {
			if err := p.api.checkExitSocketsClosed(ctx); err != nil {
				return ExitProxyCards{}, err
			}
		}
		return file.public(p), nil
	}
	state := "saved"
	if p.isp.Generation == id {
		state = "active"
		if p.switching != nil {
			state = "pending"
		}
	}
	if state != expectedState || p.isp.KillSwitch != expectedKillSwitch || state != "saved" && p.isp.AllTraffic != expectedAllTraffic {
		return ExitProxyCards{}, errors.New("выбор прокси или область действия изменились; проверьте условия удаления ещё раз")
	}

	if action == "swap" {
		return c.replaceAndRemove(ctx, p, file, replacementID)
	}
	remaining := exitCardsFile{Cards: make([]savedExitCard, 0, len(file.Cards)-1)}
	for _, card := range file.Cards {
		if card.ID != id {
			remaining.Cards = append(remaining.Cards, card)
		}
	}
	// Remove the private copy first. Until detachment commits, the active
	// YAML still owns the complete endpoint and the legacy read path restores
	// its card. After the commit neither file can resurrect the old selection.
	if err := c.saveExitCards(remaining); err != nil {
		return ExitProxyCards{}, err
	}
	if state == "saved" {
		return remaining.public(p), nil
	}
	if err := c.detachExitProxyLocked(ctx, p, action); err != nil {
		// A reload can report an error after publishing. Restore the sidecar
		// (including its last check) only if the old endpoint is still selected.
		live, readErr := c.read()
		if readErr != nil {
			return ExitProxyCards{}, errors.Join(err, readErr)
		}
		if live.isp.Generation == id {
			return ExitProxyCards{}, errors.Join(err, c.saveExitCards(file))
		}
		return ExitProxyCards{}, err
	}
	return c.exitProxyCardsLocked()
}

func cardCheck(obs ExitProxyObservation, probeErr error) *exitCardCheck {
	if obs.CheckedAt == "" {
		obs.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	}
	result := &exitCardCheck{ExitProxyObservation: obs, OK: obs.IP != ""}
	if !result.OK {
		result.Error = "Прокси не подтвердил выходной IP."
		if probeErr != nil {
			result.Error = probeErr.Error()
		}
	}
	return result
}

// Called with c.mu held, after committing a previously saved selection.
func (c *Controller) recordExitObservationLocked(id string, obs ExitProxyObservation) error {
	return c.recordExitCheckLocked(id, cardCheck(obs, nil))
}

func (c *Controller) recordExitCheckLocked(id string, check *exitCardCheck) error {
	file, err := c.readExitCards(ISPSettings{})
	if err != nil {
		return err
	}
	card := file.find(id)
	if card == nil {
		return errors.New("карточка проверки прокси не найдена")
	}
	card.Check = check
	return c.saveExitCards(file)
}

func (c *Controller) TestExitProxyCard(ctx context.Context, id string) (ExitProxyCard, error) {
	c.mu.Lock()
	p, _, card, err := c.savedExitCard(id)
	c.mu.Unlock()
	if err != nil {
		return ExitProxyCard{}, err
	}
	atStart := card.Check
	obs, probeErr := c.probeNeutralExit(ctx, p, card.Endpoint.on(p.isp, id))
	if ctx.Err() != nil {
		return ExitProxyCard{}, ctx.Err()
	}
	if errors.Is(probeErr, errExitProxyUnreachable) {
		if hop, err := neutralRoute(p); err == nil {
			exit := exitEndpoint(card.Endpoint.on(ISPSettings{}, id))
			if reason := c.exitReason(ctx, exit, []routeListener{hop}); reason != "" {
				probeErr = errors.New(troubleTexts[reason])
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Another check, add or activation may have finished while the request
	// was in flight. Merge just this card's result into current state.
	p, file, card, err := c.savedExitCard(id)
	if err != nil {
		return ExitProxyCard{}, err
	}
	if !reflect.DeepEqual(atStart, card.Check) {
		return card.public(p.activeExitCardID()), nil
	}
	card.Check = cardCheck(obs, probeErr)
	if err = c.saveExitCards(file); err != nil {
		return ExitProxyCard{}, err
	}
	return card.public(p.activeExitCardID()), nil
}

func scopedISP(before ISPSettings, card *savedExitCard, scope string) (ISPSettings, error) {
	next := card.Endpoint.on(before, card.ID)
	next.Paused = false
	next.Saved = nil
	switch scope {
	case "restore":
		if !before.Vacant || before.Saved == nil {
			return ISPSettings{}, errors.New("нет сохранённых настроек для восстановления")
		}
		next.IndividualModes = true
		next.AllTraffic = before.Saved.AllTraffic
		next.DefaultServices = next.AllTraffic
		next.Services = maps.Clone(before.Saved.Services)
	case "fresh":
		next.AllTraffic, next.DefaultServices, next.IndividualModes = true, true, true
		next.Services = map[string]bool{}
	case "all":
		next.AllTraffic = true
	case "services":
		next.AllTraffic = false
		next.DefaultServices = true
		next.IndividualModes = false
		next.Services = map[string]bool{}
	case "keep":
		if before.Saved != nil {
			return ISPSettings{}, errors.New("выберите восстановление настроек или настройку заново")
		}
		if !before.Configured() && !before.Vacant {
			next.AllTraffic, next.DefaultServices, next.IndividualModes = true, true, true
			next.Services = map[string]bool{}
		}
	default:
		return next, errors.New("выберите область применения прокси")
	}
	return next, nil
}

func (c *Controller) ApplyExitProxyCard(ctx context.Context, id, scope string) (ExitProxyCards, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, file, card, err := c.savedExitCard(id)
	if err != nil {
		return ExitProxyCards{}, err
	}
	next, err := scopedISP(p.isp, card, scope)
	if err != nil {
		return ExitProxyCards{}, err
	}
	if scope == "fresh" || scope == "restore" || !p.isp.Configured() && !p.isp.Vacant {
		policy, err := readKillSwitch(p.doc)
		if err != nil {
			return ExitProxyCards{}, err
		}
		next.KillSwitch = policy.Enabled
	}
	if p.switching == nil && p.isp.Generation == id {
		if !reflect.DeepEqual(p.isp, next) {
			if _, err := c.applyExitProxyPolicyLocked(ctx, p, next); err != nil {
				return ExitProxyCards{}, err
			}
		}
	} else if err := c.switchSavedExitLocked(ctx, p, file, next); err != nil {
		return ExitProxyCards{}, err
	}
	return c.exitProxyCardsLocked()
}

func (c *Controller) switchSavedExitLocked(ctx context.Context, p profile, file exitCardsFile, next ISPSettings) error {
	if !p.isp.Configured() && p.doc[stateKey] == nil {
		return errors.New("сначала активируйте маршруты карточек на этом профиле")
	}
	// The private library must retain both endpoints before the first change
	// to live routing. Migration never makes a previously working path vanish.
	if err := c.saveExitCards(file); err != nil {
		return err
	}
	checked, switchErr := c.switchExitProxyLocked(ctx, p, next)
	card := file.find(next.Generation)
	if card == nil {
		return errors.New("выбранная карточка не сохранена")
	}
	if switchErr != nil {
		return switchErr
	}
	card.Check = cardCheck(checked.observation, checked.probeErr)
	return c.saveExitCards(file)
}
