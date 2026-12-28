// Package cardcontroller manages the named service routes in an already
// running Mihomo instance using its authenticated loopback controller.
package cardcontroller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
	"xkeen-panel/installer"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

type View struct {
	xkeen.ServiceRoutesView
	ActiveExit               *ExitProxyLabel `json:"active_exit,omitempty"`
	Scope                    string          `json:"scope"`
	ControllerReady          bool            `json:"controller_ready"`
	ActiveConnectionsPending bool            `json:"active_connections_pending,omitempty"`
	ServiceAutoDefault       bool            `json:"service_auto_default"`
	DefaultServiceTarget     string          `json:"default_service_target"`
}

type Controller struct {
	lanDNS      lanDNSRuntime
	fakeDNS     fakeTable
	deviceExits deviceTracker
	troubles    exitTroubles
	failures    liveFailures
	reachDirect func(ctx context.Context, address string) bool
	neighbours  func() (map[string]string, error) // address -> hardware address
	fakeRoute   func(context.Context) error       // closes the range on the router
	changes     sync.Locker                       // taken before mu by background changes
	poolChanged atomic.Int64
	probeEpoch  atomic.Uint64
	traffic     *trafficRecorder
	mu          sync.Mutex
	path        string
	stateDir    string
	rt          xkeen.Runtime
	catalog     func() []models.Server
	http        *http.Client
	validate    func(context.Context, string) error
	prepare     func(xkeen.Runtime, string, models.Server) (xkeen.CardProxy, error)
	// node turns a single server into the core's own proxy: the core
	// reaches the VPN server directly, without a helper process.
	node                 func(models.Server, string) (map[string]interface{}, error)
	probe                func(xkeen.Runtime, []models.Server, xkeen.ProbeOptions) ([]models.Server, error)
	probeSwitch          func(context.Context, profile, ISPSettings) (ExitProxyObservation, error)
	ipv6Router           ipv6RouterBlock
	pending              map[string]bool
	autoFlowsChecked     bool
	refilterError        string
	serviceListsError    string
	serviceListsAttempt  time.Time
	serviceListsUpdating bool
	avoidCountries       func() []string
	autoAllowed          func(models.Server) bool
	sourceProviderURLs   func() map[string]string
	autoPoolLimit        int
	probeURL             string
	guard                guardJournal
	// «Все локации» servers the router could not reach: see pool_health.go.
	silent            silentMembers
	udp               poolUDP
	poolExit          poolExitState
	poolExitPublished poolExitSnapshot // protected by mu
	directProxy       directCheck
	exitCandidate     poolExitSnapshot // servers proven for a proxy before it is chosen; under mu
	probes            probeCache
	recheck           chan struct{}
	// Where the router's measurements are stored (see SetPingRecorder) and
	// what the pool loop already took and decided: see pool_health.go.
	recordPings  func(samples []models.Server, full bool)
	poolTried    map[string]time.Time
	poolPinned   map[string]poolPin
	poolWake     chan struct{}
	urgent       map[string]uint64
	poolLast     map[string]poolSelection // last confirmed selection by logical pool
	poolRevision uint64                   // invalidates observations made during a reload
	pinUpgrade   bool
	// Tests replace the pool workers' report and API; nil uses the real ones.
	// Pool hooks; nil means the core's API and the members' entrances.
	observePool   func(ctx context.Context, w poolWorker) (string, map[string]xkeen.PoolObservation, error)
	pinMember     func(ctx context.Context, w poolWorker, member string) error
	probePoolExit func(ctx context.Context, routes []routeListener, exit xkeen.PoolExit) ([]bool, error)
	probePoolUDP  func(ctx context.Context, routes []routeListener) ([]xkeen.PoolUDPResult, error)
	poolAPI       coreAPI                  // the core the pools were last read from
	poolRoutes    map[string]routeListener // member node -> its entrance, guarded by mu
	// Automatic refresh only. An explicit policy or route edit stays strict.
	soft        bool
	retired     map[string]retiredWorker
	carryMu     sync.Mutex
	carries     map[string]bool // server identity -> the core carries it exactly
	panelLogger func(string, ...any)
	// dryRun, while set, makes apply report the profile instead of installing it.
	dryRun       *MihomoCheck
	panelVersion string // set by main; the first reload after an update is strict
	retireSweep  bool
}

// SetAutoPoolLimit uses the panel's existing router-wide capacity setting.
// Called once during setup before HTTP and monitoring start.
func (c *Controller) SetAutoPoolLimit(n int) { c.autoPoolLimit = n }

// mihomoBinary is the router's core. The panel validates profiles and checks
// servers with it; rt describes only the older panel's Xray helpers.
var mihomoBinary = "/opt/sbin/mihomo"

// checkWithMihomo checks servers with a temporary Mihomo whatever rt says:
// the cards panel runs only beside Mihomo.
func checkWithMihomo(_ xkeen.Runtime, servers []models.Server, options xkeen.ProbeOptions) ([]models.Server, error) {
	return xkeen.CheckServersMihomo(mihomoBinary, servers, options)
}

func New(configPath, stateDir string, rt xkeen.Runtime, catalog func() []models.Server) *Controller {
	// PrepareCardProxy owns its isolated runtime namespace and still has
	// access to the existing Xray asset directory and sibling executable.
	rt.MihomoConf = configPath
	c := &Controller{recheck: make(chan struct{}, 1), poolWake: make(chan struct{}, 1), path: configPath, stateDir: stateDir, rt: rt, catalog: catalog, prepare: xkeen.PrepareCardProxy, node: xkeen.MihomoProxy, probe: checkWithMihomo, pending: map[string]bool{}}
	c.http = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	c.validate = func(ctx context.Context, path string) error {
		cmd := exec.CommandContext(ctx, mihomoBinary, "-t", "-d", filepath.Dir(configPath), "-f", path)
		if cmd.Run() != nil {
			return errors.New("Mihomo отклонил конфигурацию карточек")
		}
		return nil
	}
	c.fakeDNS.rotate, c.fakeRoute = make(chan struct{}, 1), routerRoute
	c.neighbours, c.reachDirect = readNeighbours, reachDirect
	return c
}

type coreAPI struct {
	base, secret string
	client       *http.Client
}

type apiResponseError int

func (e apiResponseError) Error() string {
	return fmt.Sprintf("локальный API Mihomo ответил HTTP %d", int(e))
}

func (a coreAPI) request(ctx context.Context, method, path string, body, result interface{}) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	if err != nil {
		return errors.New("локальный API Mihomo недоступен")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return apiResponseError(res.StatusCode)
	}
	if result != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 20<<20)).Decode(result)
	}
	return nil
}

type selector struct {
	Type string
	Now  string
	All  []string
}

func (a coreAPI) selectors(ctx context.Context) (map[string]selector, error) {
	var resp struct{ Proxies map[string]selector }
	if err := a.request(ctx, "GET", "/proxies", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Proxies == nil {
		return nil, errors.New("контроллер не вернул маршруты")
	}
	return resp.Proxies, nil
}
func (a coreAPI) ruleMode(ctx context.Context) bool {
	var status struct{ Mode string }
	return a.request(ctx, "GET", "/configs", nil, &status) == nil && strings.EqualFold(status.Mode, "rule")
}
func (a coreAPI) reload(ctx context.Context, path string) error {
	return a.request(ctx, "PUT", "/configs?force=true", map[string]string{"path": path}, nil)
}

const stateKey = "x-xkeen-panel-routes"
const serviceAutoKey = "x-xkeen-panel-service-auto-default"
const cardPrefix = "XKP-card-"
const nodePrefix = "XKP-endpoint-"
const directTarget = "direct"

func defaultServiceTarget(id string) string {
	if id == "steam" {
		return directTarget
	}
	return allPoolID
}

func validAssignment(service, target string) bool {
	return validHash(target) || service != "claude" && target == directTarget
}

type profile struct {
	raw       []byte
	doc       map[string]interface{}
	isp       ISPSettings
	switching *exitTransition
	devices   deviceExits
	assigned  map[string]string
	pools     []MultiPool
	// One built-in pool per subscription, rebuilt from the catalogue on every read.
	sourcePools []MultiPool
	autoLimit   int
	// The members of every pool group in the saved profile, by pool identity.
	groupMembers map[string][]string
	probeURL     string
	api          coreAPI
	carried      map[string]string // old primary per card for this reconciliation only
}

func (c *Controller) read() (profile, error) {
	p := profile{assigned: map[string]string{}, probeURL: c.probeURL}
	st, err := os.Lstat(c.path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32<<20 {
		return p, errors.New("обычный файл конфигурации Mihomo недоступен")
	}
	p.raw, err = os.ReadFile(c.path)
	if err != nil {
		return p, err
	}
	if err = yaml.Unmarshal(p.raw, &p.doc); err != nil || p.doc == nil {
		return p, errors.New("не удалось прочитать YAML Mihomo")
	}
	if _, err = readKillSwitch(p.doc); err != nil {
		return p, err
	}
	if p.isp, err = readISPSettings(p.doc); err != nil {
		return p, err
	}
	if p.switching, err = readExitTransition(p.doc, p.isp); err != nil {
		return p, err
	}
	if p.devices, err = readDeviceExits(p.doc); err != nil {
		return p, err
	}
	if _, err = readServiceLists(p.doc); err != nil {
		return p, err
	}
	if _, err = readDomainPolicy(p.doc); err != nil {
		return p, err
	}
	if value, found := p.doc[serviceAutoKey]; found && value != true {
		return p, errors.New("повреждена настройка автовыбора сервисов")
	}
	p.autoLimit = normalizeAutoLimit(c.autoPoolLimit)
	if value, present := p.doc[autoLimitKey]; present {
		n, ok := value.(int)
		if !ok || !validAutoLimit(n) {
			return p, errors.New("повреждён лимит пула «Все локации»")
		}
		p.autoLimit = n
	}
	addr, _ := p.doc["external-controller"].(string)
	host, port, err := net.SplitHostPort(addr)
	ip, e := netip.ParseAddr(host)
	secret, _ := p.doc["secret"].(string)
	if err != nil || e != nil || !ip.IsLoopback() || port == "" || secret == "" {
		return p, errors.New("нужен защищённый паролем локальный контроллер Mihomo")
	}
	if mode, _ := p.doc["mode"].(string); !strings.EqualFold(mode, "rule") {
		return p, errors.New("Mihomo должен работать в режиме правил")
	}
	p.pools, err = readPools(p.doc)
	if err != nil {
		return p, err
	}
	p.groupMembers = map[string][]string{}
	for _, raw := range list(p.doc["proxy-groups"]) {
		group := object(raw)
		if id, ok := strings.CutPrefix(str(group["name"]), nodePrefix); ok {
			for _, member := range namesOf(group["proxies"]) {
				if key, ok := strings.CutPrefix(member, nodePrefix); ok {
					p.groupMembers[id] = append(p.groupMembers[id], key)
				}
			}
		}
	}
	if c.catalog != nil {
		p.sourcePools = sourcePools(c.catalog())
	}
	// Keep the identity of every subscription pool in use while its subscription
	// is missing from the catalogue: an empty pool blocks, a lost one would be
	// mistaken for a vanished server.
	for id, value := range object(p.doc[sourcePoolsKey]) {
		if source := str(value); source != "" && scopeHash("source:"+source) == id && p.pool(id) == nil {
			p.sourcePools = append(p.sourcePools, sourcePool(source, ""))
		}
	}
	for _, pools := range [][]MultiPool{p.pools, p.sourcePools} {
		for i := range pools {
			pools[i].kept = p.groupMembers[pools[i].ID]
		}
	}
	if raw, ok := p.doc[stateKey]; ok {
		m, ok := raw.(map[string]interface{})
		if !ok {
			return p, errors.New("повреждены назначения карточек")
		}
		for id, v := range m {
			val, ok := v.(string)
			if ok && val == "" && groupNames[id] != "" {
				continue // Old profiles may store an empty selection explicitly.
			}
			if xkeen.CustomServiceID(id) && !xkeen.IsCustomService(id) {
				continue // The owner's card was removed; its choice goes with the next save.
			}
			if !ok || !validAssignment(id, val) || !knownCard(id) && !(id == defaultID && validHash(val)) {
				return p, errors.New("повреждено назначение карточки")
			}
			p.assigned[id] = val
		}
	}
	p.api = coreAPI{"http://" + net.JoinHostPort(host, port), secret, c.http}
	return p, nil
}
func validHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, v := range s {
		if !(v >= 'a' && v <= 'f' || v >= '0' && v <= '9') {
			return false
		}
	}
	return true
}
func list(v interface{}) []interface{}            { a, _ := v.([]interface{}); return a }
func str(v interface{}) string                    { s, _ := v.(string); return s }
func object(v interface{}) map[string]interface{} { m, _ := v.(map[string]interface{}); return m }

func (c *Controller) View(ctx context.Context) (View, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.view(ctx)
}
func (c *Controller) view(ctx context.Context) (View, error) {
	p, err := c.read()
	if err != nil {
		return View{}, err
	}
	servers := c.catalog()
	view, err := xkeen.ReadCardServiceRoutes(c.rt, servers)
	if err != nil {
		return View{}, err
	}
	result := View{ServiceRoutesView: view, Scope: "mihomo", ActiveConnectionsPending: len(c.pending) > 0,
		ServiceAutoDefault: p.doc[serviceAutoKey] == true, DefaultServiceTarget: allPoolID}
	for _, pool := range scopes(p, c.poolNodes(servers)) {
		result.Targets = append(result.Targets, xkeen.ServiceTarget{ID: pool.ID, Name: pool.Name, Kind: "pool", Country: pool.Country})
	}
	result.GuardReady = false // packet-level fail-closed is independently verified.
	live, err := p.api.selectors(ctx)
	result.ControllerReady = err == nil && p.api.ruleMode(ctx)
	var rules []liveRule
	if result.ControllerReady {
		rules, _ = p.api.rules(ctx)
	}
	_, managed := p.doc[stateKey]
	managedRulesLive := managed && result.ControllerReady && activeRulesMatch(rules, p.doc)
	result.Active = managedRulesLive
	groupRoutes := inheritedGroups(rules)
	names := make(map[string]string, len(result.Targets))
	for _, t := range result.Targets {
		names[nodePrefix+t.ID] = t.Name
	}
	for _, value := range list(p.doc["proxy-groups"]) {
		name := str(object(value)["name"])
		if id, ok := strings.CutPrefix(name, nodePrefix); ok {
			if pool := p.pool(id); pool != nil {
				names[name] = pool.Name
			}
		}
	}
	var providerNodes map[string]selector
	providerNode := func(name string) selector {
		if providerNodes == nil {
			providerNodes = p.api.providerNodes(ctx)
		}
		return providerNodes[name]
	}
	workers := newWorkerSnapshot(p, func() []models.Server { return servers })
	currentRoutes := map[string]*xkeen.CurrentServiceRoute{}
	current := func(group string) *xkeen.CurrentServiceRoute {
		if !result.ControllerReady || !groupRoutes[group] || strings.HasPrefix(group, cardPrefix) && !managedRulesLive {
			return nil
		}
		if _, found := currentRoutes[group]; !found {
			currentRoutes[group] = workers.current(group, live, providerNode)
		}
		return currentRoutes[group]
	}
	policy, _ := readKillSwitch(p.doc)
	registry, _ := readRefilter(p.doc)
	hasExit, exitMatches := false, true
	for i := range result.Services {
		s := &result.Services[i]
		s.Target = p.assigned[s.ID]
		s.Blocked = false
		if result.ControllerReady && managedRulesLive && p.ispCovers(s.ID) {
			group := live[cardPrefix+s.ID].Now
			if group == "" {
				group = live[cardPrefix+s.ID+"-inherited"].Now
			}
			if group == "" && registry.Enabled && p.ispCovers("native") {
				group = live[cardPrefix+defaultID].Now
			}
			s.ExitProxyMode = ispLiveMode(group, live)
			if s.ExitProxyMode == "proxy" {
				hasExit = true
				node := fallbackSelection(group, live)
				hop := p.firstHop(node)
				exitMatches = exitMatches && hop != "" && hop != node && node == ispTag(ispNodePrefix, p.isp.Generation, hop)
			}
			if p.isp.Vacant && !p.isp.waiting() && s.ExitProxyMode == "" && group != "" && group != "DIRECT" {
				s.ExitProxyMode = "vpn_fallback"
			}
		}
		if registry.Enabled && s.Target == "" && s.ID != "claude" {
			s.InheritedRoute = &xkeen.InheritedRoute{Kind: "conditional", Via: []string{}}
			branch := cardPrefix + defaultID
			if own := cardPrefix + s.ID + "-inherited"; groupRoutes[own] {
				branch = own
			}
			s.CurrentRoute = current(branch)
			continue
		}
		if !managed || s.ID != "claude" && s.Target == "" {
			group := groupNames[s.ID]
			start := group
			if own := cardPrefix + s.ID + "-inherited"; groupRoutes[own] {
				start = live[own].Now
				s.CurrentRoute = current(own)
			} else if !groupRoutes[group] {
				group = ""
				start = ""
			}
			if s.CurrentRoute == nil {
				s.CurrentRoute = current(start)
			}
			s.InheritedRoute = inheritedRoute(start, live, names, providerNode)
			if start != group {
				s.InheritedRoute.Group = group
				if len(s.InheritedRoute.Via) > 0 && s.InheritedRoute.Via[0] == group {
					s.InheritedRoute.Via = s.InheritedRoute.Via[1:]
				}
			}
			if group != "" {
				current := fallbackSelection(start, live)
				if current == group {
					current = live[group].Now
				}
				s.RouteName = publicRouteName(current, names)
			}
			continue
		}
		s.CurrentRoute = current(cardPrefix + s.ID)
		group := live[cardPrefix+s.ID]
		oneMember := len(group.All) == 1 && group.All[0] == group.Now
		group.Now = fallbackSelection(group.Now, live)
		s.Blocked = result.ControllerReady && len(group.All) == 1 && group.Now == "REJECT"
		target := nodePrefix + s.Target
		if s.Target == directTarget {
			target = "DIRECT"
		}
		firstHop := p.firstHop(group.Now)
		matches := firstHop == target
		if s.Target != directTarget {
			matches = p.endpointName(s.Target, firstHop)
		}
		directFallback := !policy.Protects(s.ID) && group.Now == "DIRECT"
		if p.ispCovers(s.ID) && s.Target != directTarget && !s.Blocked {
			// A live selector accidentally put back on the bare (same) VPN
			// must never look like a verified strict ISP assignment.
			matches = matches && (s.ExitProxyMode == "proxy" || !p.strictExit(s.ID, policy) && s.ExitProxyMode == "vpn_fallback")
			directFallback = false
		}
		if !oneMember || (!matches && !s.Blocked && !directFallback) {
			result.Active = false
		}
		if s.Blocked {
			s.RouteName = "REJECT"
		} else if group.Now == "DIRECT" {
			s.RouteName = "DIRECT"
		} else if matches {
			for _, t := range result.Targets {
				if t.ID == s.Target {
					s.RouteName = t.Name
					break
				}
			}
		}
	}
	if managedRulesLive {
		for i := range result.Services {
			s := &result.Services[i]
			rejected := s.Blocked || s.ExitProxyMode == "blocked" || s.CurrentRoute != nil && s.CurrentRoute.Kind == "reject"
			s.BlockReason, s.BlockDetail = c.blockReason(p, s.ID, rejected)
		}
	}
	if hasExit && exitMatches {
		result.ActiveExit = c.activeExitLabel(p)
	}
	return result, nil
}

// A dispatcher stop (including restart) removes transparent interception.
// Only allow this if the user has released every protected VPN route.
func (c *Controller) CheckCoreInterruption() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return err
	}
	if _, managed := p.doc[stateKey]; managed {
		policy, err := readKillSwitch(p.doc)
		if err != nil {
			return err
		}
		if !policy.hasProtectedRoute(p) {
			return nil
		}
		return errors.New("остановка или перезапуск XKeen снимет защиту с маршрутов через VPN")
	}
	return nil
}

func (c *Controller) Set(ctx context.Context, id, target string) (View, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if target == "" {
		target = defaultServiceTarget(id)
	}
	if !knownCard(id) || !validAssignment(id, target) {
		return View{}, errors.New("недопустимый сервис или сервер")
	}
	return c.apply(ctx, id, target, func(p *profile) error {
		if _, managed := p.doc[stateKey]; !managed {
			p.doc[serviceAutoKey] = true
		}
		return nil
	})
}

// EnableServiceAutoDefault upgrades all unassigned cards in one validated reload.
// Already assigned services and the router's default route keep their identity.
func (c *Controller) EnableServiceAutoDefault(ctx context.Context) (View, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.apply(ctx, "", allPoolID, func(p *profile) error {
		p.doc[serviceAutoKey] = true
		return nil
	})
}
func (c *Controller) Reconcile(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.upgradePending() {
		return c.upgradeRender(ctx)
	}
	return c.refreshPools(ctx)
}

// ReconcilePolicy applies an explicit country restriction immediately.
// An unchanged pool ID does not make an excluded member safe to retain.
func (c *Controller) ReconcilePolicy(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reconcile(ctx, nil)
}

// follow, when set, adjusts the saved selections inside the same reload.
func (c *Controller) reconcile(ctx context.Context, follow func(*profile) error) error {
	p, err := c.read()
	if err != nil {
		return err
	}
	// An existing manual or provider-specific choice stays owned by its
	// selector. Migrate only a positively identified, active automatic group.
	if p.assigned[defaultID] == "" && str(p.doc[autoScopeKey]) == "" && configuredAuto(p) {
		live, err := p.api.selectors(ctx)
		if err != nil {
			return err
		}
		group, auto := nativeDefault(p, live)
		if auto != "" && (group == auto || live[group].Now == auto) && len(p.pool(allPoolID).members(c.poolNodes(c.catalog()))) > 0 {
			if err := c.setScope(ctx, allPoolID); err != nil || follow == nil {
				return err
			}
			_, err = c.apply(ctx, "", "", follow)
			return err
		}
	}
	if _, enabled := p.doc[stateKey]; !enabled {
		return c.reconcileCountryGroups(ctx, p)
	}
	policy, err := readKillSwitch(p.doc)
	if err != nil {
		return err
	}
	if p.protectsClaude(policy) && installer.ClaudeFirewallNeedsSync(true) {
		if err := installer.SetInstalledClaudeFirewall(ctx, true); err != nil {
			return err
		}
	}
	view, err := c.apply(ctx, "", "", follow)
	if err == nil && !p.protectsClaude(policy) && installer.ClaudeFirewallNeedsSync(false) {
		err = installer.SetInstalledClaudeFirewall(ctx, false)
	}
	if err == nil && follow == nil && p.switching != nil {
		if !view.Active || view.ActiveConnectionsPending {
			return errors.New("панель проверяет блокировку маршрутов перед сменой прокси")
		}
		return c.resumeExitSwitch(ctx)
	}
	return err
}

func (c *Controller) apply(ctx context.Context, id, target string, withListener func(*profile) error) (View, error) {
	p, err := c.read()
	if err != nil {
		return View{}, err
	}
	if p.doc[adaptiveQUICKey] == true {
		p.doc[datagramMigration] = time.Now().UTC().Format(time.RFC3339Nano)
	}
	chosen := maps.Clone(p.assigned) // the saved choices before a refresh re-points them
	previousRoutes := profile{isp: p.isp, doc: map[string]interface{}{"proxies": p.doc["proxies"], "proxy-groups": p.doc["proxy-groups"]}}
	if withListener != nil {
		if err = withListener(&p); err != nil {
			return View{}, err
		}
	}
	p.adoptGoogleAI()
	if !p.api.ruleMode(ctx) {
		return View{}, errors.New("локальный контроллер не подтверждает режим правил")
	}
	selections, err := p.api.selectors(ctx)
	if err != nil {
		return View{}, err
	}
	if id != "" {
		if target == "" {
			delete(p.assigned, id)
		} else {
			p.assigned[id] = target
		}
	}
	if p.doc[serviceAutoKey] == true {
		for service := range groupNames {
			if service == googleAICard && p.switching != nil {
				continue // its first route waits for the new proxy
			}
			if p.assigned[service] == "" {
				p.assigned[service] = defaultServiceTarget(service)
			}
		}
	}
	// Every write passes the same check as a single card choice, whatever
	// edit produced it: Claude (Anthropic) never gets a direct route.
	for service, key := range p.assigned {
		if !validAssignment(service, key) {
			return View{}, errors.New("недопустимое назначение карточки: к Anthropic нельзя напрямую")
		}
	}
	p.rememberSourcePools()
	servers := c.catalog()
	catalog := map[string]models.Server{}
	requiredSource := str(p.doc[defaultSourceKey])
	defaultSourceAvailable := requiredSource == ""
	for _, s := range servers {
		if key := xkeen.ServiceTargetID(s); key != "" {
			catalog[key] = s
			if key == p.assigned[defaultID] && s.SourceID == requiredSource {
				defaultSourceAvailable = true
			}
		}
	}
	var nodes []poolNode
	if id != "" && (countryPoolCodes[target] != "" || p.sourcePool(target) != "") {
		nodes = c.poolNodes(servers)
		if len(p.pool(target).members(nodes)) == 0 {
			return View{}, errors.New("в выбранном пуле нет доступных серверов")
		}
	}
	if target != "" && target != directTarget {
		if _, ok := catalog[target]; !ok && p.ownPool(target) == nil {
			return View{}, errors.New("сервер исчез из подписки")
		}
	}
	peers := map[string]cardEndpoint{}
	keys := []string{}
	for service, key := range p.assigned {
		if service == defaultID && !defaultSourceAvailable {
			continue
		}
		if key != directTarget {
			keys = append(keys, key)
		}
	}
	// Cards with the exit proxy reach it through their pool's twin.
	for base := range p.compatNeeded() {
		keys = append(keys, compatPoolID(base))
	}
	// Devices with a proxy of their own reach it through its own twin.
	for _, card := range p.devices.cards() {
		keys = append(keys, p.deviceHop(card))
	}
	sort.Strings(keys)
	for i, key := range keys {
		if i > 0 && key == keys[i-1] {
			continue
		}
		s, ok := catalog[key]
		endpoint := nodePrefix + key
		if pool := p.pool(key); pool != nil {
			if nodes == nil {
				nodes = c.poolNodes(servers)
			}
			members := c.poolMembers(pool.members(nodes))
			if len(members) == 0 {
				continue // an empty pool blocks its cards (REJECT)
			}
			// The core keeps its choice in every pool over a reload and a
			// restart. The same servers are then not worth a reload.
			same := object(p.doc["profile"])["store-selected"] == true && selections[endpoint].Now != "" &&
				slices.EqualFunc(members, p.groupMembers[key], func(m poolMember, id string) bool { return m.key == id })
			if same {
				peers[key] = cardEndpoint{name: endpoint, members: members, compat: pool.compatOf != ""}
				continue
			}
			// The member the core uses now stays first: a reload or a core
			// restart then lands on the panel's choice, not on a new one.
			first := selections[endpoint].Now
			if pool.compatOf != "" && !slices.ContainsFunc(members, func(m poolMember) bool { return m.name == first }) {
				// A new or paused twin starts on a server proven with the
				// proxy, else on the one its pool uses now. Not yet checked is
				// not incompatible; REJECT stays for a confirmed absence, which
				// only the panel's checks select (pool_compat.go). Either way
				// the chain is server → proxy: nothing goes around the VPN.
				if first = c.provenMember(p, pool.exitCard, members); first == "" {
					first = selections[nodePrefix+pool.compatOf].Now
				}
			}
			if i := slices.IndexFunc(members, func(m poolMember) bool { return m.name == first }); i > 0 {
				lead := members[i]
				members = append(members[:i:i], members[i+1:]...)
				members = append([]poolMember{lead}, members...)
			}
			peers[key] = cardEndpoint{name: endpoint, members: members, compat: pool.compatOf != ""}
			continue
		}
		if !ok {
			continue
		}
		node, err := c.convert(s, endpoint)
		if err != nil {
			// Never weaken a server to fit the core: its card stays blocked.
			c.panelLog("Сервер «%s» не подходит ядру: %v. Карточки с ним заблокированы", s.Name, err)
			if target == key {
				return View{}, fmt.Errorf("этот сервер не подходит ядру: %v", err)
			}
			continue
		}
		peers[key] = cardEndpoint{name: endpoint, node: node}
	}
	for key, peer := range peers {
		l, err := assignRouteListener(list(p.doc["listeners"]), key, peer.name)
		if err != nil {
			// Only the panel's own checks and DNS use the entrance; without
			// it they are refused. Device traffic is not affected.
			c.panelLog("Служебный вход маршрута не создан: %v", err)
			continue
		}
		peer.listener = l
		for i, m := range peer.members {
			if ml, err := assignRouteListener(list(p.doc["listeners"]), m.key, m.name); err == nil {
				peer.members[i].listener = ml
			}
		}
		peers[key] = peer
	}
	view, err := xkeen.ReadCardServiceRoutes(c.rt, servers)
	if err != nil {
		return View{}, &poolStepError{err, "не удалось прочитать маршруты сервисов"}
	}
	expected, err := render(&p, view.Services, peers, defaultSourceAvailable)
	if err != nil {
		return View{}, &poolStepError{err, "не удалось сформировать правила для маршрутов сервисов"}
	}
	// A metadata edit with a required target must not drop an unrelated,
	// currently working guarded route if its worker cannot be prepared.
	if id == "" && (target != "" || !reflect.DeepEqual(previousRoutes.isp, p.isp)) {
		for service, key := range p.assigned {
			group := cardPrefix + service
			previous := fallbackSelection(selections[group].Now, selections)
			if key != target && expected[group] == "REJECT" && strings.HasPrefix(previous, nodePrefix) {
				return View{}, errors.New("не удалось сохранить другой действующий маршрут")
			}
		}
	}
	countryGroups, err := c.renderCountryFilter(&p, servers)
	if err != nil {
		return View{}, &poolStepError{err, "не удалось применить ограничения по странам"}
	}
	body, err := yaml.Marshal(p.doc)
	if err != nil {
		return View{}, errors.New("не удалось сериализовать правила")
	}
	if c.dryRun != nil {
		return View{}, c.finishDryRun(ctx, p, body, expected, peers)
	}
	// Compare decoded documents as well: a refresh should not rewrite merely
	// because the owner's indentation or ordering differs from yaml.Marshal.
	var original map[string]interface{}
	_ = yaml.Unmarshal(p.raw, &original)
	var candidate map[string]interface{}
	_ = yaml.Unmarshal(body, &candidate)
	if !reflect.DeepEqual(original, candidate) || !groupsReady(selections, expected) || !countryGroups.ready(selections, nil) || !p.api.rulesReady(ctx, candidate) {
		if err = c.install(ctx, p, body, candidate, selections, expected, countryGroups); err != nil {
			return View{}, &poolStepError{err, "не удалось применить новую конфигурацию Mihomo"}
		}
		// The core remembers what a group of this name used last, even if the
		// group was gone in between. A new group starts on the panel's choice.
		for _, peer := range peers {
			if len(peer.members) == 0 || !used(p.doc, peer.name) || selections[peer.name].Now != "" {
				continue
			}
			if err = p.api.selectPoolMember(ctx, peer.name, peer.members[0].key); err != nil {
				c.panelLog("Не удалось выбрать сервер нового пула: %v. Его выберет следующая проверка", err)
			}
		}
		c.poolRevision++
		clear(c.urgent)
		if !c.soft {
			// A manual edit is not an automatic selection.
			clear(c.poolLast)
		}
	}
	if err = c.finishDatagramTransition(ctx, p); err != nil {
		return View{}, err
	}
	result, err := c.view(ctx)
	if err != nil {
		return View{}, err
	}
	changed := map[string]string{}
	p.carried = make(map[string]string)
	for _, service := range view.Services {
		name := cardPrefix + service.ID
		want := expected[name]
		previous, exists := selections[name]
		if inherited := name + "-inherited"; want == "" && (expected[inherited] != "" || selections[inherited].Now != "") {
			want = expected[inherited]
			previous, exists = selections[inherited]
		}
		// The new defaults can change which card owns a destination even
		// when both cards keep their pinned targets. Resume after a restart.
		recheckAuto := p.doc[serviceAutoKey] == true && !c.autoFlowsChecked
		if c.soft && !c.pending[service.ID] && service.ID != id &&
			c.retainRoute(p, previousRoutes, chosen, service.ID, previous.Now, want) {
			if !recheckAuto {
				continue
			}
			p.carried[service.ID] = previousRoutes.routePrimary(service.ID, previous.Now)
		}
		if recheckAuto || c.pending[service.ID] || (want != "" || exists) && (previous.Now != want || service.ID == id) {
			changed[service.ID] = want
		}
	}
	c.autoFlowsChecked = p.doc[serviceAutoKey] == true
	want := expected[cardPrefix+defaultID]
	before := selections[cardPrefix+defaultID].Now
	reissued := c.soft && !c.pending[defaultID] && id != defaultID &&
		c.retainRoute(p, previousRoutes, chosen, defaultID, before, want)
	if !reissued && (c.pending[defaultID] || before != want || id == defaultID) {
		changed[defaultID] = want
	}
	failed := c.drainChanged(ctx, p, changed, view.Services)
	for service := range changed {
		if failed[service] {
			c.pending[service] = true
		} else {
			delete(c.pending, service)
		}
	}
	// The transparent rule may switch back from a native fallback group
	// without having a service assignment. A live CONNECT keeps its old
	// chain across hot reloads, including an established DIRECT socket.
	const obsolete = "obsolete-fallback"
	if c.drainObsoleteFallback(ctx, p.api, expected, candidate) {
		delete(c.pending, obsolete)
	} else {
		c.pending[obsolete] = true
	}
	result.ActiveConnectionsPending = len(c.pending) > 0
	if result.Active && !result.ActiveConnectionsPending {
		// The core carries every route itself now. Helper processes left by
		// an older panel serve nothing once this profile is live; their
		// files stay for a return to that panel.
		_ = xkeen.StopCardWorkers(c.rt)
		// A route kept for a reissued server ends with its last connection.
		if len(c.retired) > 0 {
			chains, known := c.openChains(ctx, p.api)
			c.stillUsed(chains, known, time.Now())
		}
	}
	return result, nil
}

// used tells whether the rendered profile has a group of this name.
func used(doc map[string]interface{}, name string) bool {
	return slices.ContainsFunc(list(doc["proxy-groups"]), func(g interface{}) bool { return str(object(g)["name"]) == name })
}

func stage(dir string, raw []byte) (string, error) {
	f, err := os.CreateTemp(dir, ".panel-card-*.yaml")
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer f.Close()
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func groupsReady(live map[string]selector, expected map[string]string) bool {
	for name, v := range expected {
		g := live[name]
		// The panel renders no fallback groups: every managed group must be a
		// one-member selector, so a live fallback is never accepted as ready.
		if !strings.EqualFold(g.Type, "selector") || g.Now != v || len(g.All) != 1 || g.All[0] != v {
			return false
		}
	}
	return true
}
func restoreSelectors(ctx context.Context, a coreAPI, before, after map[string]selector) error {
	for name, g := range before {
		if strings.HasPrefix(name, cardPrefix) || !strings.EqualFold(g.Type, "selector") || g.Now == "" {
			continue
		}
		newGroup, exists := after[name]
		// A pool group belongs to the panel: the profile already lists the
		// member to use first. The earlier member is kept only while it is
		// still in the pool, and a pool nobody uses any more may go.
		if strings.HasPrefix(name, nodePrefix) && (!exists || !slices.Contains(newGroup.All, g.Now)) {
			continue
		}
		if !exists {
			return errors.New("исчезла исходная группа Mihomo")
		}
		if newGroup.Now != g.Now {
			if err := a.request(ctx, "PUT", "/proxies/"+url.PathEscape(name), map[string]string{"name": g.Now}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Controller) keepOriginal(raw []byte) error {
	if err := os.MkdirAll(c.stateDir, 0700); err != nil {
		return err
	}
	backup := filepath.Join(c.stateDir, "before-mihomo-service-routes.yaml")
	if info, err := os.Lstat(backup); err == nil {
		if info.Mode().IsRegular() {
			return nil
		}
		return errors.New("путь резервной конфигурации занят")
	} else if !os.IsNotExist(err) {
		return err
	}
	file, err := stage(c.stateDir, raw)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	return os.Rename(file, backup)
}

// The controller's live rule list must start with exactly the managed groups
// compiled into this configuration, before any pre-existing direct rule.
func (a coreAPI) rulesReady(ctx context.Context, doc map[string]interface{}) bool {
	rules, err := a.rules(ctx)
	return err == nil && activeRulesMatch(rules, doc) && a.refilterReady(ctx, doc) && a.serviceListsReady(ctx, doc)
}

type liveRule struct {
	Type    string
	Proxy   string
	Payload string
	Extra   struct{ Disabled bool }
}

func (a coreAPI) rules(ctx context.Context) ([]liveRule, error) {
	var response struct {
		Rules []liveRule
	}
	err := a.request(ctx, "GET", "/rules", nil, &response)
	return response.Rules, err
}

func activeRulesMatch(rules []liveRule, doc map[string]interface{}) bool {
	count := 0
	entries, _, err := managedExclusions(doc)
	if err != nil {
		return false
	}
	manual := map[string]bool{}
	for _, e := range entries.Entries {
		manual[exclusionRule(e)] = true
	}
	// render produces []string, while reading the same profile from YAML yields []any.
	for i, raw := range namesOf(doc["rules"]) {
		parts, end := targetPart(raw)
		if end < 1 || !strings.HasPrefix(parts[end], cardPrefix) && !manual[raw] {
			continue
		}
		if i >= len(rules) {
			return false
		}
		actual := rules[i]
		if actual.Proxy != parts[end] || actual.Extra.Disabled {
			return false
		}
		switch parts[0] {
		case "DOMAIN", "DOMAIN-SUFFIX", "IP-CIDR", "IP-CIDR6", "RULE-SET":
			if !strings.EqualFold(actual.Payload, parts[1]) {
				return false
			}
		}
		count++
	}
	return count > 0
}

func (c *Controller) install(ctx context.Context, p profile, body []byte, candidate map[string]interface{}, selections map[string]selector, expected map[string]string, countryGroups autoCountryGroups) error {
	dir := filepath.Dir(c.path)
	next, err := stage(dir, body)
	if err != nil {
		return err
	}
	defer os.Remove(next)
	if err = c.validate(ctx, next); err != nil {
		return err
	}
	if _, managed := p.doc[stateKey]; managed {
		if err = c.keepOriginal(p.raw); err != nil {
			return errors.New("не удалось сохранить исходную конфигурацию Mihomo")
		}
	}
	prior, err := stage(dir, p.raw)
	if err != nil {
		return err
	}
	defer os.Remove(prior)
	disk, err := os.ReadFile(c.path)
	if err != nil || !bytes.Equal(disk, p.raw) {
		return errors.New("конфигурация изменена параллельно")
	}
	if err = os.Rename(next, c.path); err != nil {
		return err
	}
	fail := func() error {
		recovery, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		if os.Rename(prior, c.path) != nil || p.api.reload(recovery, c.path) != nil {
			return errors.New("исходное состояние Mihomo не восстановлено")
		}
		live, e := p.api.selectors(recovery)
		if e != nil || restoreSelectors(recovery, p.api, selections, live) != nil {
			return errors.New("исходные выборы Mihomo не подтверждены")
		}
		return errors.New("проверка маршрутов не прошла; восстановлен прежний профиль")
	}
	if p.api.reload(ctx, c.path) != nil {
		return fail()
	}
	after, err := p.api.selectors(ctx)
	_, managed := candidate[stateKey]
	if err != nil || !groupsReady(after, expected) || !countryGroups.ready(after, selections) || managed && !p.api.rulesReady(ctx, candidate) || restoreSelectors(ctx, p.api, selections, after) != nil || !p.api.ruleMode(ctx) {
		return fail()
	}
	return nil
}
