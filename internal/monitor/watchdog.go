package monitor

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/sse"
	"xkeen-panel/internal/version"
	"xkeen-panel/internal/xkeen"
)

const (
	// A probe travels through the VPN and terminates TLS at the far end, so it
	// needs more room than a plain connectivity check.
	healthProbeTimeout = 15 * time.Second

	// Minimum gap between exit rotations, so a service that blocks the whole
	// pool cannot make the panel cycle through it.
	rotationCooldown = 30 * time.Minute
)

type Watchdog struct {
	paths        []models.PathHealth
	config       *models.Config
	subscription *xkeen.SubscriptionManager
	detector     *xkeen.Detector
	mu           sync.RWMutex
	changeMu     sync.Mutex // serializes config/runtime changes with API refreshes
	active       bool
	failCount    int
	latencyHigh  int
	lastCheck    time.Time
	lastLatency  int
	connected    bool
	internet     bool
	proxyChecked bool
	probeAddr    string
	startTime    time.Time
	logs         []string
	logFile      *os.File
	eventBus     *sse.EventBus
	blacklist    map[string]time.Time // keyed by RawURI, which survives reindexing

	health          *HealthChecker
	ticks           int
	badNodes        map[string]time.Time // pool tags an exit check condemned, by expiry
	lastRotation    time.Time
	poolStore       *xkeen.PoolStore
	trigger         chan struct{}
	probeServers    func(xkeen.Runtime, []models.Server, xkeen.ProbeOptions) ([]models.Server, error)
	mihomoProbe     func(context.Context, string) (models.RouteProbe, error)
	mihomoRecovery  func(context.Context) (string, error)
	mihomoName      string
	mihomoProtocol  string
	mihomoSelective bool
	mihomoPool      bool
	serviceProbe    func(context.Context, string) []models.ServiceRouteHealth
	poolRecheck     func() bool
	lastPoolRecheck time.Time
	searching       bool
	routesDown      []string
	routesFailing   []string // cards whose route failed the last check alone
	defaultMisses   int      // failed checks in a row of the common route

	// When the route was last reported as working. A line for every check
	// would push the events worth reading out of the journal.
	healthyLogged time.Time
}

const healthyLogEvery = time.Hour

// logHealthy records that the route works: at once after a failure or a start,
// and once an hour while nothing changes.
func (w *Watchdog) logHealthy(format string, args ...interface{}) {
	w.mu.Lock()
	quiet := !w.healthyLogged.IsZero() && time.Since(w.healthyLogged) < healthyLogEvery
	if !quiet {
		w.healthyLogged = time.Now()
	}
	w.mu.Unlock()
	if !quiet {
		w.writeLog(format, args...)
	}
}

// logUnhealthy records a failed check; the next success is reported at once.
func (w *Watchdog) logUnhealthy(format string, args ...interface{}) {
	w.mu.Lock()
	w.healthyLogged = time.Time{}
	w.mu.Unlock()
	w.writeLog(format, args...)
}

func NewWatchdog(cfg *models.Config, sub *xkeen.SubscriptionManager, det *xkeen.Detector) *Watchdog {
	return &Watchdog{
		config:       cfg,
		subscription: sub,
		detector:     det,
		active:       false, // off by default, switched on from the UI
		startTime:    time.Now(),
		lastLatency:  -1,
		blacklist:    make(map[string]time.Time),
		badNodes:     make(map[string]time.Time),
		trigger:      make(chan struct{}, 1),
		probeServers: xkeen.CheckServersHTTPS,
		health:       NewHealthChecker(cfg.HealthCheckURLs, cfg.HealthFailThreshold, cfg.HealthQuorum),
	}
}

// SetPoolStore wires the store holding the pinned node, so a pin survives an
// Xray restart — the balancer override lives only in the core's memory.
func (w *Watchdog) SetPoolStore(store *xkeen.PoolStore) {
	w.poolStore = store
}

func (w *Watchdog) SetMihomoProbe(probe func(context.Context, string) (models.RouteProbe, error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.mihomoProbe = probe
}

func (w *Watchdog) SetMihomoRecovery(recover func(context.Context) (string, error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.mihomoRecovery = recover
}

// SetServiceProbe wires the check of the cards' own VPN routes.
func (w *Watchdog) SetServiceProbe(probe func(context.Context, string) []models.ServiceRouteHealth) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.serviceProbe = probe
}

// SetPoolRecheck wires the background re-check of the servers in the pools
// in use; it reports whether a check started.
func (w *Watchdog) SetPoolRecheck(recheck func() bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.poolRecheck = recheck
}

// A failed pool triggers at most one re-check of its servers in this period.
const poolRecheckEvery = 5 * time.Minute

// routeSummary is « · Швеция-1, 43 мс» for an event line, empty without a name.
func routeSummary(name string, latency int) string {
	if name == "" {
		return ""
	}
	if latency > 0 {
		return fmt.Sprintf(" · %s, %d мс", name, latency)
	}
	return " · " + name
}

// confirmedDown keeps the cards whose route failed this check and the one
// before it. A single miss is not an outage: a route that carried Claude
// without a hitch was reported down eight times an evening, each time for one
// check, while the panel reloaded Mihomo or a probe got lost on the way.
func confirmedDown(before, now []string) []string {
	failed := make(map[string]bool, len(before))
	for _, name := range before {
		failed[name] = true
	}
	down := []string{}
	for _, name := range now {
		if failed[name] {
			down = append(down, name)
		}
	}
	return down
}

// logRouteChanges writes one line when cards lose their VPN route and one
// when they get it back, never a line per check.
func logRouteChanges(w *Watchdog, previous, current []string) {
	was := make(map[string]bool, len(previous))
	for _, name := range previous {
		was[name] = true
	}
	now := make(map[string]bool, len(current))
	var lost, back []string
	for _, name := range current {
		now[name] = true
		if !was[name] {
			lost = append(lost, name)
		}
	}
	for _, name := range previous {
		if !now[name] {
			back = append(back, name)
		}
	}
	if len(lost) > 0 {
		w.logUnhealthy("[MIHOMO] VPN не отвечает · %s", strings.Join(lost, ", "))
	}
	if len(back) > 0 {
		w.writeLog("[OK] VPN снова работает · %s", strings.Join(back, ", "))
	}
}

// SetEventBus wires the SSE event bus.
func (w *Watchdog) SetEventBus(bus *sse.EventBus) {
	w.eventBus = bus
}

// publishStatus pushes the current status over SSE.
func (w *Watchdog) publishStatus() {
	if w.eventBus != nil {
		w.eventBus.Publish(sse.Event{Type: "status", Data: w.GetStatus()})
	}
}

// SetPathHealth publishes a separate, observational status. It must never
// advance fail counters or trigger a pool rotation.
func (w *Watchdog) SetPathHealth(next []models.PathHealth) {
	w.mu.Lock()
	w.paths = append([]models.PathHealth(nil), next...)
	w.mu.Unlock()
	w.publishStatus()
}

// Start runs the watchdog loop until ctx is cancelled.
func (w *Watchdog) Start(ctx context.Context) {
	// Open the log file
	if w.config.LogFile != "" {
		rotateLog(w.config.LogFile, 1<<20, 256<<10)
		f, err := os.OpenFile(w.config.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			log.Printf("Не удалось открыть лог-файл: %v", err)
		} else {
			w.mu.Lock()
			w.logFile = f
			w.mu.Unlock()
		}
	}

	interval := time.Duration(w.config.CheckInterval) * time.Second
	if interval < 10*time.Second {
		interval = 120 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Starts and stops are routine: they stay out of the owner's events.
	log.Printf("Watchdog запущен (интервал: %s)", interval)

	// Check once immediately
	w.check(true)

	for {
		select {
		case <-ctx.Done():
			log.Printf("Watchdog остановлен")
			w.mu.Lock()
			if w.logFile != nil {
				w.logFile.Close()
				w.logFile = nil
			}
			w.mu.Unlock()
			return
		case <-ticker.C:
			w.check(false)
		case <-w.trigger:
			w.check(true)
		}
	}
}

func (w *Watchdog) check(restoreSelection bool) {
	w.changeMu.Lock()
	defer w.changeMu.Unlock()
	// Mid-restart the core refuses connections, which says nothing about the node
	if xkeen.IsRestarting() {
		return
	}
	w.mu.RLock()
	probe := w.mihomoProbe
	w.mu.RUnlock()
	if probe != nil && w.detector.Runtime().Core == xkeen.CoreMihomo {
		// Allow two eight-second URL tests and the local route lookup.
		ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
		result, err := probe(ctx, w.config.CheckURL)
		cancel()
		internet := err == nil
		if err != nil {
			// Never retry a user-configured VPN health URL over the uplink.
			conn, directErr := net.DialTimeout("tcp", "1.1.1.1:443", 5*time.Second)
			internet = directErr == nil
			if conn != nil {
				conn.Close()
			}
		}
		// The cards' own routes: a card on a pool used to stay dead while
		// only the default route was watched.
		var routes []models.ServiceRouteHealth
		w.mu.RLock()
		serviceProbe, poolRecheck := w.serviceProbe, w.poolRecheck
		w.mu.RUnlock()
		if serviceProbe != nil && internet {
			ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
			routes = serviceProbe(ctx, w.config.CheckURL)
			cancel()
		}
		failed, onPool := []string{}, map[string]bool{}
		for _, route := range routes {
			if !route.OK {
				failed = append(failed, route.Services...)
				for _, name := range route.Services {
					onPool[name] = route.Pool
				}
			}
		}
		w.mu.Lock()
		// Like a card's route, the common one counts as down only after two
		// failed checks in a row: one miss used to put «VPN не работает» and
		// «интернет приостановлен» on screen while every site opened.
		if err != nil {
			w.defaultMisses++
		} else {
			w.defaultMisses = 0
		}
		confirmed := err == nil || w.defaultMisses >= 2
		defaultPoolDown := err != nil && confirmed && result.Checked && internet && result.Pool
		down := confirmedDown(w.routesFailing, failed)
		w.routesFailing = failed
		poolDown := false
		for _, name := range down {
			poolDown = poolDown || onPool[name]
		}
		w.lastCheck, w.mihomoName, w.mihomoProtocol = time.Now(), result.Name, result.Protocol
		w.mihomoSelective, w.mihomoPool = result.Selective, result.Pool
		if confirmed {
			w.connected, w.lastLatency, w.internet = err == nil, result.Latency, internet
			w.proxyChecked = result.Checked
		}
		recover := w.mihomoRecovery
		if err != nil && result.Checked && internet && w.active && recover != nil {
			w.failCount++
		} else {
			w.failCount = 0
		}
		tryRecovery := w.failCount > 0 && w.failCount >= w.config.MaxFails
		if tryRecovery {
			w.failCount = 0
		}
		// A dead pool server is replaced by the router within one probe
		// round. When the whole pool stopped answering, the panel re-checks
		// its servers, and the pool is rebuilt from those that work.
		recheck := (defaultPoolDown || poolDown) && poolRecheck != nil && time.Since(w.lastPoolRecheck) >= poolRecheckEvery
		if recheck {
			w.lastPoolRecheck = time.Now()
		}
		w.searching = defaultPoolDown && time.Since(w.lastPoolRecheck) < poolRecheckEvery
		previous := w.routesDown
		w.routesDown = down
		w.mu.Unlock()
		switch {
		case err == nil:
			w.logHealthy("[OK] VPN работает · Остальные сайты%s", routeSummary(result.Name, result.Latency))
		case !confirmed:
			// One miss: the next check decides.
		case !internet:
			w.logUnhealthy("[FAIL] Нет интернета у провайдера — VPN тут ни при чём")
		default:
			w.logUnhealthy("[MIHOMO] VPN не отвечает · Остальные сайты%s: %v", routeSummary(result.Name, 0), err)
		}
		logRouteChanges(w, previous, down)
		if recheck && poolRecheck() {
			w.writeLog("[MIHOMO] Сервер автовыбора не отвечает — проверяю остальные серверы пула")
		}
		w.publishStatus()
		if tryRecovery {
			attempt, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			replacement, err := recover(attempt)
			cancel()
			if err != nil {
				w.writeLog("[MIHOMO] Сервер для остальных сайтов не заменён: %v", err)
			} else if replacement != "" {
				w.writeLog("[MIHOMO] Выбран проверенный резерв той же страны: %s", replacement)
				w.CheckNow()
			}
		}
		return
	}
	// A status check while the watchdog is off may restore the owner's stored
	// choice, but must never create an automatic choice of its own.
	if restoreSelection && !w.IsActive() && w.poolStore != nil && w.poolStore.Get().PinManual {
		w.superviseP(w.detector.Runtime(), w.detector.Topology())
	}

	proxy := w.proxyURL()
	latency, err := fetchLatency(w.config.CheckURL, proxy, 10*time.Second)
	if err != nil && proxy != nil {
		latency, err = fetchLatency(w.config.CheckURL, proxy, 10*time.Second)
	}

	// Only a direct request can tell a dead node from a dead uplink, and on a
	// dead uplink switching nodes is pointless churn
	internet := err == nil
	if err != nil && proxy != nil {
		_, directErr := fetchLatency(w.config.CheckURL, nil, 10*time.Second)
		internet = directErr == nil
	}

	w.mu.Lock()
	w.lastCheck = time.Now()
	w.proxyChecked = proxy != nil
	w.internet = internet

	if err != nil {
		w.connected = false
		w.lastLatency = -1
		w.latencyHigh = 0

		if !internet {
			w.failCount = 0
			w.mu.Unlock()
			w.logUnhealthy("[FAIL] У роутера нет интернета (%v) — смена сервера не поможет", err)
			w.publishStatus()
			return
		}

		w.failCount++
		w.mu.Unlock()

		w.logUnhealthy("[FAIL] Прокси не отвечает (%v), попытка %d/%d", err, w.failCount, w.config.MaxFails)
		w.publishStatus()

		if w.IsActive() && w.failCount >= w.config.MaxFails {
			w.handleFailover("прокси не отвечает", true)
		}
		return
	}

	w.connected = true
	w.lastLatency = latency
	w.failCount = 0

	// Proactive switch: the link is up but latency stays high
	proactive := false
	if w.active && w.config.LatencyAutoSwitch && w.config.LatencyThresholdMs > 0 && latency > w.config.LatencyThresholdMs {
		w.latencyHigh++
		if w.latencyHigh >= w.config.LatencySwitchCount {
			w.latencyHigh = 0
			proactive = true
		}
	} else {
		w.latencyHigh = 0
	}
	w.mu.Unlock()

	if proxy == nil {
		w.logHealthy("[OK] Интернет есть (%dms), но прокси не проверен — нет локального входа в ядро", latency)
	} else {
		w.logHealthy("[OK] Прокси работает (%dms)", latency)
	}
	w.publishStatus()
	if !w.IsActive() {
		return
	}

	if proactive {
		w.handleFailover(fmt.Sprintf("высокий пинг %dms подряд", latency), false)
		return
	}

	w.superviseExit(proxy)
}

// superviseExit keeps the pinned node in place and watches whether traffic
// through it actually reaches real services.
//
// Connectivity alone is not enough: an exit whose IP a CDN blocks answers
// generate_204 happily while SoundCloud returns 403 and Telegram never loads.
func (w *Watchdog) superviseExit(proxy *url.URL) {
	if !w.IsActive() {
		return
	}
	top := w.detector.Topology()
	if top.Mode != xkeen.TopologyPool {
		return
	}

	rt := w.detector.Runtime()

	if w.poolStore != nil {
		w.superviseP(rt, top)
	}

	w.ticks++
	every := w.config.HealthCheckEvery
	if every < 1 {
		every = 5
	}
	if w.ticks%every != 0 {
		return
	}

	// Probing services over the direct link would judge the router's ISP, not the exit node
	if proxy == nil {
		return
	}

	for _, verdict := range w.health.Probe(healthProbeTimeout, proxy) {
		if !verdict.OK {
			w.writeLog("[HEALTH] %s", verdict)
		}
	}

	if !w.health.ExitLooksBlocked() {
		return
	}

	// Some services turn away every datacentre IP, so rotating would never fix
	// them and the pool would just spin. One rotation per cooldown at most.
	w.mu.RLock()
	since := time.Since(w.lastRotation)
	w.mu.RUnlock()
	if !w.lastRotation.IsZero() && since < rotationCooldown {
		w.writeLog("[HEALTH] Через ноду не работают %d сервис(а), но смена выхода уже была %s назад — жду",
			len(w.health.Failing()), since.Truncate(time.Minute))
		return
	}

	w.writeLog("[HEALTH] Через текущую ноду не работают: %s — меняю выход",
		strings.Join(w.health.Failing(), ", "))
	w.rotateExit(rt, top)
}

// superviseP.in keeps the pin meaningful. Three things can break it and each
// needs a different answer:
//
//   - the tag left the pool, or a refresh put a different server behind it —
//     the stored pin now means something else, so re-pin from scratch
//   - the core restarted and dropped the override — re-apply it
//   - nothing is pinned yet — pin the best node
func (w *Watchdog) superviseP(rt xkeen.Runtime, top xkeen.Topology) {
	if w.poolStore == nil || top.Mode != xkeen.TopologyPool {
		return
	}
	state := w.poolStore.Get()
	active := w.IsActive()
	if !active && !state.PinManual {
		return
	}

	if state.PinnedTag == "" {
		tag, err := w.pinBest(rt, top)
		if err != nil {
			w.writeLog("[PIN] Не удалось закрепить ноду: %v", err)
			return
		}
		w.writeLog("[PIN] Трафик закреплён за нодой %s", tag)
		return
	}

	if xkeen.PinDrifted(w.config.OutboundsFile, top.Selector(), state.PinnedTag, state.PinnedNode) {
		if !active {
			if server, ok := xkeen.ServerForNode(w.subscription.GetServers(), state.PinnedNode); ok {
				if _, err := w.pinServerLocked(server, true, state.PinNote); err != nil {
					w.writeLog("[PIN] Не удалось восстановить ручной выбор: %v", err)
				}
			}
			return
		}
		w.writeLog("[PIN] %s больше не ведёт на закреплённый сервер — выбираю заново", state.PinnedTag)
		if state.PinManual && w.keepManualPick(state) {
			return
		}
		tag, err := w.pinBest(rt, top)
		if err != nil {
			w.writeLog("[PIN] Не удалось перезакрепить: %v", err)
			return
		}
		w.writeLog("[PIN] Трафик закреплён за нодой %s", tag)
		return
	}

	restored, err := xkeen.EnsurePinned(rt, w.config.XrayAPIAddr, top, state.PinnedTag)
	if err != nil {
		w.writeLog("[PIN] Не удалось проверить закрепление: %v", err)
		return
	}
	if restored {
		w.writeLog("[PIN] Закрепление восстановлено после перезапуска ядра: %s", state.PinnedTag)
		w.publishPool()
	}
}

// keepManualPick follows a hand-picked server out of the pool: a refresh that
// reshuffles the fastest nodes is no reason to drop the owner's choice.
func (w *Watchdog) keepManualPick(state xkeen.PoolState) bool {
	if server, ok := xkeen.ServerForNode(w.subscription.GetServers(), state.PinnedNode); ok {
		_, err := w.pinServerLocked(server, true, state.PinNote)
		if err == nil {
			return true
		}
		w.writeLog("[PIN] Не удалось сохранить ручной выбор %s: %v", server.Name, err)
	} else if w.replaceManualPick(state) {
		return true
	}

	w.dropManual("выбранного вручную сервера больше нет в подписке, а замены в той же стране нет")
	return false
}

// rotateExit condemns the current node and pins the next best one. A manual
// pick is replaced from its own country first; the pool takes over only when
// that country has nothing live left.
func (w *Watchdog) rotateExit(rt xkeen.Runtime, top xkeen.Topology) {
	if w.poolStore == nil || !w.IsActive() {
		return
	}

	state := w.poolStore.Get()
	if state.PinManual {
		if w.replaceManualPick(state) {
			w.mu.Lock()
			w.lastRotation = time.Now()
			w.mu.Unlock()
			return
		}
		w.dropManual(fmt.Sprintf("выбранный вручную сервер (%s) перестал работать, а замены в той же стране нет", state.PinnedTag))
	}

	if current := state.PinnedTag; current != "" {
		ttl := time.Duration(w.config.BlacklistTTLSec) * time.Second
		if ttl <= 0 {
			ttl = 30 * time.Minute
		}
		w.mu.Lock()
		w.badNodes[current] = time.Now().Add(ttl)
		w.mu.Unlock()
	}

	tag, err := w.pinBest(rt, top)
	if err != nil {
		w.writeLog("[HEALTH] Не удалось сменить ноду: %v", err)
		return
	}

	w.mu.Lock()
	w.lastRotation = time.Now()
	w.mu.Unlock()

	w.health.Reset()
	w.writeLog("[HEALTH] Выход переключён на %s", tag)
}

// pinBest picks the fastest node that is not currently condemned and pins it.
func (w *Watchdog) pinBest(rt xkeen.Runtime, top xkeen.Topology) (string, error) {
	if xkeen.HasActiveProfile(w.config.OutboundsFile) {
		eligible := xkeen.SelectPoolServers(w.subscription.GetServers(), xkeen.PoolSelectionFromConfig(w.config))
		if len(eligible) == 0 {
			return "", fmt.Errorf("нет самостоятельных серверов для автовыбора; профиль сохранён")
		}
		return w.pinServerLocked(eligible[0], false, "")
	}
	tag, err := xkeen.PinBestNode(rt, w.config.XrayAPIAddr, w.config.OutboundsFile, top,
		w.subscription.GetServers(), w.excludedNodes(),
		time.Duration(w.config.ProbeTimeoutMs)*time.Millisecond, w.config.ProbeConcurrency)
	if err != nil {
		return "", err
	}

	if w.poolStore != nil {
		node := xkeen.NodeKeyForTag(w.config.OutboundsFile, top.Selector(), tag)
		if err := w.poolStore.SetPinned(tag, node, false); err != nil {
			w.writeLog("[PIN] Не удалось сохранить закрепление: %v", err)
		}
	}
	w.publishPool()

	return tag, nil
}

func (w *Watchdog) PinBest() (string, error) {
	w.changeMu.Lock()
	defer w.changeMu.Unlock()
	top := w.detector.Topology()
	if top.Mode != xkeen.TopologyPool {
		return "", fmt.Errorf("пул не включён")
	}
	return w.pinBest(w.detector.Runtime(), top)
}

func (w *Watchdog) dropManual(reason string) {
	w.writeLog("[PIN] Ручной выбор снят: %s — ноду снова выбирает панель", reason)
	if err := w.poolStore.DropManual(reason); err != nil {
		w.writeLog("[PIN] Не удалось сохранить режим: %v", err)
	}
}

// Verdicts and condemnation earned by the previous exit must not count against a node picked by hand.
func (w *Watchdog) NodePinned(tag string) {
	w.mu.Lock()
	delete(w.badNodes, tag)
	w.mu.Unlock()

	w.health.Reset()
	w.publishPool()
}

func (w *Watchdog) ExcludedNodes() map[string]time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()

	excluded := make(map[string]time.Time, len(w.badNodes))
	for tag, until := range w.badNodes {
		if time.Now().Before(until) {
			excluded[tag] = until
		}
	}
	return excluded
}

func (w *Watchdog) publishPool() {
	if w.eventBus != nil {
		w.eventBus.Publish(sse.Event{Type: "pool", Data: struct{}{}})
	}
}

// excludedNodes lists pool tags still serving their condemnation.
func (w *Watchdog) excludedNodes() map[string]bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	excluded := make(map[string]bool, len(w.badNodes))
	for tag, until := range w.badNodes {
		if time.Now().After(until) {
			delete(w.badNodes, tag)
			continue
		}
		excluded[tag] = true
	}

	return excluded
}

// handleFailover reacts to a failed or slow proxy. dead means checks through the
// proxy fail while the router's own link works — the exit node itself is down.
func (w *Watchdog) handleFailover(reason string, dead bool) {
	if !w.IsActive() {
		return
	}
	// On Mihomo the proxy-group (url-test/fallback) switches inside the core.
	// There is nothing to rewrite here: the proxy list is synced when the
	// subscription updates, and a restart would only drop connections.
	if rt := w.detector.Runtime(); rt.Core == xkeen.CoreMihomo {
		w.writeLog("[MIHOMO] %s — переключение выполняет proxy-group ядра, конфиг не трогаем", reason)
		return
	}

	// In pool mode the core's balancer (leastPing + observatory) picks the node
	// without a restart. The watchdog owns pool membership, not the choice.
	if top := w.detector.Topology(); top.Mode == xkeen.TopologyPool {
		w.handlePoolFailover(reason, top, dead)
		return
	}

	w.writeLog("[FAILOVER] %s — подбор лучшего сервера...", reason)

	// Remember the failed server BEFORE refreshing: if it disappears from the
	// subscription, GetActiveServer returns servers[0] and the wrong one would
	// be blacklisted.
	prevURI := ""
	if prev := w.subscription.GetActiveServer(); prev != nil {
		prevURI = prev.RawURI
	}

	// Refresh the subscription (the active server is matched by RawURI)
	if _, err := w.subscription.Refresh(); err != nil {
		w.writeLog("[WARN] Не удалось обновить подписку: %v", err)
	}

	server, err := w.selectBest()
	if err != nil {
		w.writeLog("[FAILOVER] %v — переключение не выполнено", err)
		return
	}

	// Hold the failed server out for the TTL so failover does not loop
	w.blacklistServer(prevURI)

	w.writeLog("[FAILOVER] Выбран сервер: %s (%s:%d, %dms)", server.Name, server.Address, server.Port, server.Latency)

	rt := w.detector.Runtime()
	if err := xkeen.ApplyServer(rt, w.config.OutboundsFile, server); err != nil {
		w.writeLog("[ERROR] Конфиг не применён: %v", err)
		return
	}

	if output, err := xkeen.Restart(rt.Dispatcher); err != nil {
		w.writeLog("[ERROR] Ошибка перезапуска: %v (%s)", err, output)
		return
	}

	w.mu.Lock()
	w.failCount = 0
	w.latencyHigh = 0
	w.mu.Unlock()

	w.writeLog("[FAILOVER] Перезапуск выполнен, ожидание следующей проверки")
}

// handlePoolFailover refreshes the subscription and brings pool membership in
// line with it, restarting only when the pool actually drifted. A dead exit is
// then replaced: the pin overrides the balancer, so leastPing never leaves a
// pinned node on its own, however dead it is.
func (w *Watchdog) handlePoolFailover(reason string, top xkeen.Topology, dead bool) {
	w.writeLog("[POOL] %s — проверяю состав пула", reason)

	if _, err := w.subscription.Refresh(); err != nil {
		w.writeLog("[WARN] Не удалось обновить подписку: %v", err)
	}

	servers := w.subscription.GetServers()
	checked, probeErr := w.checkCandidates(servers)
	if probeErr != nil {
		w.writeLog("[POOL] Проверка новых серверов не завершена: %v", probeErr)
		return
	}
	w.subscription.UpdateLatencies(checked)
	servers = checked
	state := xkeen.PoolState{}
	if w.poolStore != nil {
		state = w.poolStore.Get()
	}
	state.BalancerTag = top.BalancerTag
	state.Selector = top.Selector()

	result, err := xkeen.RefreshPool(w.detector.Runtime(), w.config.OutboundsFile, w.config.XrayAPIAddr, servers, state,
		xkeen.PoolSelectionFromConfig(w.config))
	switch {
	case err != nil:
		w.writeLog("[ERROR] Пул не синхронизирован: %v", err)
	case result.Changed:
		w.detector.InvalidateTopology()
		how := "с перезапуском ядра"
		if result.Live {
			how = "без перезапуска"
		}
		w.writeLog("[POOL] Пул приведён к подписке: +%d, -%d, заменено %d (%s)", len(result.Added), len(result.Removed), len(result.Replaced), how)
	default:
		w.writeLog("[POOL] Пул совпадает с подпиской — конфиг не трогаем")
	}

	w.mu.Lock()
	w.failCount = 0
	w.latencyHigh = 0
	w.mu.Unlock()

	if dead && w.poolStore != nil {
		w.rotateExit(w.detector.Runtime(), w.detector.Topology())
	}
}

// selectBest picks the lowest-latency live server, skipping the current one,
// blacklisted ones, unsupported entries and servers in avoided countries.
func (w *Watchdog) selectBest() (*models.Server, error) {
	data := w.subscription.GetData()
	if len(data.Servers) == 0 {
		return nil, fmt.Errorf("нет доступных серверов")
	}

	var candidates []models.Server
	skippedGeo := 0
	for i, s := range data.Servers {
		if i == data.ActiveID {
			continue
		}
		if w.isBlacklisted(s.RawURI) {
			continue
		}
		if !xkeen.CanBuildServer(s) {
			continue
		}
		if !w.AutomaticServerAllowed(s) {
			skippedGeo++
			continue
		}
		candidates = append(candidates, s)
	}

	if skippedGeo > 0 {
		w.writeLog("[GEO] Пропущено серверов из исключённых стран: %d", skippedGeo)
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("нет разрешённых серверов для авто-переключения")
	}

	checked, err := w.checkCandidates(candidates)
	if err != nil {
		return nil, err
	}
	w.subscription.UpdateLatencies(checked)

	best := -1
	bestLat := int(^uint(0) >> 1)
	for i := range checked {
		if checked[i].Latency >= 0 && checked[i].Latency < bestLat {
			bestLat = checked[i].Latency
			best = i
		}
	}
	if best < 0 {
		return nil, fmt.Errorf("ни один разрешённый сервер не ответил")
	}

	// By RawURI, not index: a Refresh may have run between snapshot and activation
	return w.subscription.SetActiveByRawURI(checked[best].RawURI)
}

func (w *Watchdog) checkCandidates(servers []models.Server) ([]models.Server, error) {
	probe := w.probeServers
	if probe == nil {
		probe = xkeen.CheckServersHTTPS
	}
	return probe(w.detector.Runtime(), servers, xkeen.ProbeOptions{
		Timeout:     time.Duration(w.config.ProbeTimeoutMs) * time.Millisecond,
		Concurrency: w.config.ProbeConcurrency,
		StateDir:    w.config.DataDir,
	})
}

// LockChanges coordinates API config operations with watchdog selection and
// probing. A caller holding it must not call PinServer, PinBest or RestartCore.
func (w *Watchdog) LockChanges()   { w.changeMu.Lock() }
func (w *Watchdog) UnlockChanges() { w.changeMu.Unlock() }

// AllowedActiveOrBest returns the server whose outbound to apply after an
// automatic subscription refresh. If the active one ended up in an avoided
// country (the refresh may have replaced it with an RU/BY servers[0]), it picks
// an allowed replacement. With no replacement it keeps the current one —
// connectivity wins — and logs that.
func (w *Watchdog) AllowedActiveOrBest() *models.Server {
	active := w.subscription.GetActiveServer()
	if active == nil {
		return nil
	}
	if w.AutomaticServerAllowed(*active) {
		return active
	}

	w.writeLog("[AUTO-UPDATE] активный сервер в избегаемой стране — подбор замены")
	best, err := w.selectBest()
	if err != nil {
		w.writeLog("[AUTO-UPDATE] разрешённой замены нет (%v) — оставляю текущий", err)
		return active
	}
	return best
}

// AutomaticServerAllowed applies the same country policy as the automatic pool.
func (w *Watchdog) AutomaticServerAllowed(s models.Server) bool {
	return !xkeen.CountryExcluded(s, w.config.AvoidCountries())
}

func (w *Watchdog) blacklistServer(uri string) {
	ttl := time.Duration(w.config.BlacklistTTLSec) * time.Second
	if ttl <= 0 || uri == "" {
		return
	}
	w.mu.Lock()
	w.blacklist[uri] = time.Now().Add(ttl)
	w.mu.Unlock()
}

func (w *Watchdog) isBlacklisted(uri string) bool {
	if uri == "" {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	until, ok := w.blacklist[uri]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(w.blacklist, uri)
		return false
	}
	return true
}

// ClearBlacklist drops a server from the blacklist, e.g. on a manual pick.
func (w *Watchdog) ClearBlacklist(uri string) {
	if uri == "" {
		return
	}
	w.mu.Lock()
	delete(w.blacklist, uri)
	w.mu.Unlock()
}

// rotateLog truncates the log on startup once it exceeds maxBytes, keeping the
// last keepBytes from a line boundary — a router log must not grow forever.
func rotateLog(path string, maxBytes, keepBytes int64) {
	st, err := os.Stat(path)
	if err != nil || st.Size() <= maxBytes {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if int64(len(data)) > keepBytes {
		data = data[int64(len(data))-keepBytes:]
		if idx := bytes.IndexByte(data, '\n'); idx >= 0 && idx+1 <= len(data) {
			data = data[idx+1:]
		}
	}
	os.WriteFile(path, data, 0644)
}

func (w *Watchdog) writeLog(format string, args ...interface{}) {
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	msg := fmt.Sprintf("%s %s", timestamp, fmt.Sprintf(format, args...))

	log.Println(msg)

	w.mu.Lock()
	w.logs = append(w.logs, msg)
	// Keep at most 500 lines in memory
	if len(w.logs) > 500 {
		w.logs = w.logs[len(w.logs)-500:]
	}
	file := w.logFile
	w.mu.Unlock()

	if file != nil {
		file.WriteString(msg + "\n")
	}

	if w.eventBus != nil {
		w.eventBus.Publish(sse.Event{Type: "log", Data: msg})
	}
}

// Log writes a line to the panel log and the UI stream. Exported so that pool
// events raised outside the watchdog land in the same place: they used to go to
// stdout, which the init script discards, leaving nothing to debug with.
func (w *Watchdog) Log(format string, args ...interface{}) {
	w.writeLog(format, args...)
}

// GetStatus returns the current status.
func (w *Watchdog) GetStatus() models.Status {
	w.mu.RLock()
	defer w.mu.RUnlock()

	rt := w.detector.Runtime()

	restarting := xkeen.IsRestarting()
	var coreRunning, processKnown bool
	if !restarting {
		coreRunning, processKnown = xkeen.CoreProcessStatus(rt.Core)
	}

	status := models.Status{
		Paths:          w.paths,
		Connected:      w.connected && !restarting,
		Internet:       w.internet,
		ProxyChecked:   w.proxyChecked,
		XrayRunning:    coreRunning,
		ProcessUnknown: !processKnown,
		Restarting:     restarting,
		Held:           xkeen.TrafficHeld(),
		Latency:        w.lastLatency,
		LastCheck:      w.lastCheck,
		WatchdogActive: w.active,
		PanelVersion:   version.Version,
		Core:           rt.Core,
		Mode:           rt.Mode,
		XKeenVersion:   rt.Version,
		Generation:     rt.Generation,
	}

	// Uptime
	if w.connected {
		uptime := time.Since(w.startTime)
		hours := int(uptime.Hours())
		minutes := int(uptime.Minutes()) % 60
		if hours > 0 {
			status.Uptime = fmt.Sprintf("%dh %dm", hours, minutes)
		} else {
			status.Uptime = fmt.Sprintf("%dm", minutes)
		}
	}

	// In pool mode traffic goes through the pinned node, not the subscription's active entry
	if w.mihomoProbe != nil && rt.Core == xkeen.CoreMihomo {
		status.CurrentServer, status.Protocol = w.mihomoName, w.mihomoProtocol
		status.Selective, status.Pool = w.mihomoSelective, w.mihomoPool
		status.Searching = w.searching && !w.connected
		status.RoutesDown = append([]string(nil), w.routesDown...)
	} else if server := w.currentServer(); server != nil {
		status.CurrentServer = server.Name
		status.Protocol = server.Protocol
	}

	return status
}

func (w *Watchdog) currentServer() *models.Server {
	if w.poolStore != nil && w.detector.Topology().Mode == xkeen.TopologyPool {
		state := w.poolStore.Get()
		if server, ok := xkeen.ServerForNode(w.subscription.GetServers(), state.PinnedNode); ok {
			return &server
		}
		if state.PinnedTag != "" {
			return &models.Server{Name: state.PinnedTag, Protocol: "vless"}
		}
	}
	return w.subscription.GetActiveServer()
}

// GetLogs returns the last n log lines.
func (w *Watchdog) GetLogs(n int) []string {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if n <= 0 {
		n = len(w.logs)
	}
	// After a restart the lines in memory start from zero while the file still
	// holds what happened before. Use the file whenever more was asked for.
	if n > len(w.logs) && w.config.LogFile != "" {
		return w.readLogFile(n)
	}
	if n > len(w.logs) {
		n = len(w.logs)
	}

	result := make([]string, n)
	copy(result, w.logs[len(w.logs)-n:])
	return result
}

func (w *Watchdog) readLogFile(n int) []string {
	data, err := os.ReadFile(w.config.LogFile)
	if err != nil {
		return w.logs
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if n > len(lines) {
		n = len(lines)
	}
	return lines[len(lines)-n:]
}

// SetActive turns the watchdog on or off.
func (w *Watchdog) SetActive(active bool) {
	w.mu.Lock()
	w.active = active
	w.mu.Unlock()

	if active {
		w.writeLog("Watchdog включён")
	} else {
		w.writeLog("Watchdog выключен")
	}

	w.publishStatus()
}

// CheckNow asks for a check without waiting for the next tick, on the loop's own goroutine.
func (w *Watchdog) CheckNow() {
	select {
	case w.trigger <- struct{}{}:
	default:
	}
}

// IsActive reports whether the watchdog is running.
func (w *Watchdog) IsActive() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.active
}
