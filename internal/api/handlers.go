package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/mihomo"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/monitor"
	"xkeen-panel/internal/sse"
	"xkeen-panel/internal/trafficjournal"
	"xkeen-panel/internal/xkeen"

	"github.com/go-chi/chi/v5"
)

type Handlers struct {
	History      *trafficjournal.Manager
	Cards        *cardcontroller.Controller
	FaceID       *PanelFaceID
	Checks       *sse.ProbeJobs
	config       *models.Config
	subscription *xkeen.SubscriptionManager
	watchdog     *monitor.Watchdog
	detector     *xkeen.Detector
	pool         *xkeen.PoolStore
	restartCore  func(string) (string, error) // optional deterministic test runner
	// reissueNotes holds the last journal note per source, so a provider that
	// reissues its servers on every download is reported once, not hourly.
	// Written only while the watchdog's change lock is held.
	reissueNotes map[string]string
	// reissueLogged is when that note was last written: a provider that
	// rotates keys every hour gets one line in six hours, not six.
	reissueLogged map[string]time.Time
	// One store of journal presets for the journal page and for the export.
	journalPresets *trafficjournal.Presets
}

func NewHandlers(cfg *models.Config, sub *xkeen.SubscriptionManager, wd *monitor.Watchdog, det *xkeen.Detector, pool *xkeen.PoolStore) *Handlers {
	return &Handlers{config: cfg, subscription: sub, watchdog: wd, detector: det, pool: pool}
}

// HandleStatus — GET /api/status
func (h *Handlers) HandleStatus(w http.ResponseWriter, r *http.Request) {
	status := h.watchdog.GetStatus()
	writeJSON(w, http.StatusOK, status)
}

// HandleGetSubscription — GET /api/subscription
func (h *Handlers) HandleGetSubscription(w http.ResponseWriter, r *http.Request) {
	data := h.subscription.GetData()
	writeJSON(w, http.StatusOK, subscriptionView(data, h.subscription.GetImportReport()))
}

// HandleUpdateSubscription — POST /api/subscription
func (h *Handlers) HandleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}

	if req.URL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL обязателен"})
		return
	}

	resp, err := h.importSubscription(r.Context(), req.URL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// HandleRefreshSubscription — POST /api/subscription/refresh
func (h *Handlers) HandleRefreshSubscription(w http.ResponseWriter, r *http.Request) {
	if !h.subscription.CanRefresh() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "этот источник добавлен вручную; импортируйте новую ссылку сервера или файл"})
		return
	}
	resp, err := h.refreshSources(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// applySubscription puts a fresh subscription to work: a config with no proxy
// outbound at all (a fresh XKeen install) is built from scratch, an existing
// pool is synced.
func (h *Handlers) applySubscription(servers []models.Server, resp map[string]interface{}, transaction *subscriptionApplySnapshot) error {
	preferred, err := transaction.manualPreference(servers)
	currentSource := h.subscription.GetData()
	newSource := !transaction.sourceScoped && (transaction.data.URL != currentSource.URL || currentSource.URL == "" && !sameSourceServers(transaction.data.Servers, currentSource.Servers))
	if newSource {
		preferred = nil
		err = nil
		resetState := h.pool.Get()
		resetState.PinnedTag = ""
		resetState.PinnedNode = ""
		resetState.PinManual = false
		resetState.PinCountry = ""
		resetState.PinNote = ""
		if resetErr := h.pool.Set(resetState); resetErr != nil {
			return resetErr
		}
	}
	if err != nil {
		return err
	}
	rt := h.detector.Runtime()
	needsRestart := false
	if xkeen.ServiceRoutesArmed(rt) {
		followed, followErr := xkeen.FollowServiceTargets(rt, servers, transaction.moves)
		if followErr != nil {
			return followErr
		}
		transaction.rebound += followed
		needsRestart, err = xkeen.ReconcileServiceRoutes(rt, h.config.OutboundsFile, servers, "", "")
		if err != nil {
			return err
		}
	}
	bootstrapped, err := h.bootstrapIfEmpty(servers)
	switch {
	case err != nil:
		return err
	case bootstrapped:
		resp["bootstrapped"] = true
		needsRestart = true
	}

	if !bootstrapped && h.detector.Topology().Mode == xkeen.TopologyPool {
		sync, err := h.refreshPool(servers)
		transaction.runtimeTouched = sync.Changed
		if err != nil {
			return err
		} else if sync.Changed {
			resp["pool"] = sync
		}
	} else if !bootstrapped && rt.Core == xkeen.CoreXray {
		state, err := xkeen.EnablePool(rt, h.config.OutboundsFile, servers, xkeen.PoolOptions{APIAddr: h.config.XrayAPIAddr, Selection: xkeen.PoolSelectionFromConfig(h.config)})
		if err != nil {
			return err
		}
		if err = h.pool.Set(state); err != nil {
			return fmt.Errorf("не удалось сохранить состояние автопула")
		}
		h.detector.InvalidateTopology()
		if _, err = h.watchdog.EnsureProbe(); err != nil {
			return err
		}
		needsRestart = true
	}
	if rt.Core != xkeen.CoreXray {
		return nil
	}
	if needsRestart {
		transaction.runtimeTouched = true
		if err := h.restartManaged(rt.Dispatcher); err != nil {
			return err
		}
		resp["restarted"] = true
	}
	if h.detector.Topology().Mode == xkeen.TopologyPool {
		transaction.runtimeTouched = true
		if err := h.waitForBalancer(rt); err != nil {
			return err
		}
		if preferred == nil && len(xkeen.SelectPoolServers(servers, xkeen.PoolSelectionFromConfig(h.config))) == 0 {
			for i := range servers {
				if servers[i].ProbeKind == "https" && servers[i].Latency >= 0 && xkeen.CanBuildServer(servers[i]) {
					selected := servers[i]
					preferred = &selected
					break
				}
			}
		}
		if preferred != nil {
			if err := h.watchdog.ReapplyPreferredLocked(*preferred, transaction.pool.PinNote); err != nil {
				return err
			}
		} else if err := h.watchdog.ReapplySelectionLocked(); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handlers) bootstrapIfEmpty(servers []models.Server) (bool, error) {
	h.detector.InvalidateTopology()
	rt := h.detector.Runtime()
	if !xkeen.NeedsBootstrap(rt, h.detector.Topology()) {
		return false, nil
	}

	state, err := xkeen.Bootstrap(rt, h.config.OutboundsFile, servers, xkeen.PoolOptions{
		APIAddr:   h.config.XrayAPIAddr,
		Selection: xkeen.PoolSelectionFromConfig(h.config),
	})
	if err != nil {
		log.Printf("[BOOTSTRAP] Не удалось собрать конфиг: %v", err)
		return false, fmt.Errorf("не удалось собрать конфиг Xray с нуля: %w", err)
	}

	if err := h.pool.Set(state); err != nil {
		return false, fmt.Errorf("не удалось сохранить состояние автопула")
	}
	h.detector.InvalidateTopology()

	if _, err := h.watchdog.EnsureProbe(); err != nil {
		return false, err
	}
	h.watchdog.Log("[BOOTSTRAP] Конфиг Xray собран с нуля: пул из %d нод, российский трафик напрямую", len(h.detector.Topology().PoolTags))

	return true, nil
}

// refreshPool brings the pool in line with the refreshed subscription. The pool
// is generated from subscription URIs, so a provider rotating a server leaves a
// dead address in it — and once every node goes stale, the balancer has nothing
// left to choose from.
func (h *Handlers) refreshPool(servers []models.Server) (xkeen.SyncResult, error) {
	top := h.detector.Topology()
	if top.Mode != xkeen.TopologyPool {
		return xkeen.SyncResult{}, nil
	}

	state := h.pool.Get()
	state.BalancerTag = top.BalancerTag
	if len(top.Selectors) > 0 {
		state.Selector = top.Selectors[0]
	}

	result, err := xkeen.RefreshPool(h.detector.Runtime(), h.config.OutboundsFile, h.config.XrayAPIAddr, servers, state,
		xkeen.PoolSelectionFromConfig(h.config))
	if err != nil {
		log.Printf("[POOL] Синхронизация с подпиской не выполнена: %v", err)
		return result, err
	}
	if result.Changed {
		h.detector.InvalidateTopology()
		h.watchdog.Log("[POOL] Пул синхронизирован: +%d, -%d, заменено %d, без перезапуска=%v", len(result.Added), len(result.Removed), len(result.Replaced), result.Live)
	}

	return result, nil
}

// HandleGetServers — GET /api/servers
type serverView struct {
	UDP *cardcontroller.UDPStatus `json:"udp,omitempty"`
	models.Server
	PoolTag  string `json:"pool_tag,omitempty"`
	TargetID string `json:"target_id,omitempty"`
}

func (h *Handlers) HandleGetServers(w http.ResponseWriter, r *http.Request) {
	servers := h.subscription.GetServers()
	views := make([]serverView, len(servers))
	for i, server := range servers {
		views[i] = serverView{Server: publicServer(server), TargetID: xkeen.ServiceTargetID(server)}
	}

	// In pool mode the active entry is the pinned node, not the server the pool was built from
	if h.Cards != nil {
		state, _ := h.Cards.Default(r.Context())
		udp := h.Cards.PoolUDPStatus()
		for i := range views {
			views[i].UDP = udp[views[i].TargetID]
			key := views[i].TargetID
			views[i].Active = key != "" && state.Current == key && (state.CurrentSource == "" || state.CurrentSource == servers[i].SourceID)
		}
		tags := map[int]string{}
		for _, node := range state.Nodes {
			tags[node.ServerID] = node.Tag
		}
		for i := range views {
			views[i].PoolTag = tags[views[i].ID]
		}
	} else if top := h.detector.Topology(); top.Mode == xkeen.TopologyPool {
		pinned := h.pool.Get().PinnedNode

		var tags map[string]string
		if nodes, err := xkeen.PoolNodes(h.config.OutboundsFile, top.Selector(), servers); err == nil {
			tags = xkeen.PoolTagsByNode(nodes)
		}

		// Duplicate entries of one node would all show as pooled and active otherwise
		reps := xkeen.NodeRepresentatives(servers)
		for i := range views {
			key := xkeen.NodeKeyOfServer(servers[i])
			if key == "" || reps[key] != views[i].ID {
				views[i].Active = false
				continue
			}
			views[i].PoolTag = tags[key]
			views[i].Active = key == pinned
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"servers": views,
	})
}

// HandleSelectServer — POST /api/servers/select
func (h *Handlers) HandleSelectServer(w http.ResponseWriter, r *http.Request) {
	var req models.SelectServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}

	log.Printf("[SELECT] Запрос выбора сервера ID=%d", req.ID)

	var server *models.Server
	for _, candidate := range h.subscription.GetServers() {
		if candidate.ID == req.ID {
			value := candidate
			server = &value
			break
		}
	}
	if server == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "сервер больше недоступен в каталоге; обновите список"})
		return
	}

	log.Printf("[SELECT] Сервер: %s (%s:%d), RawURI len=%d", server.Name, server.Address, server.Port, len(server.RawURI))
	if h.Cards != nil {
		key := xkeen.ServiceTargetID(*server)
		if key == "" {
			writeJSON(w, 400, map[string]string{"error": "тип сервера не поддерживается"})
			return
		}
		h.setMihomoDefaultSource(w, r, key, server.SourceID)
		return
	}

	// A manual pick clears the server from the failover blacklist
	h.watchdog.ClearBlacklist(server.RawURI)

	rt := h.detector.Runtime()

	// Mihomo has no Xray outbounds: the panel brings the proxy list in line with
	// the subscription, and the core's own proxy-group picks the node
	if rt.Core == xkeen.CoreMihomo {
		if err := h.syncMihomo(rt); err != nil {
			log.Printf("[SELECT] Ошибка конфига Mihomo: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		go func() {
			if _, err := xkeen.Restart(rt.Dispatcher); err != nil {
				log.Printf("[SELECT] Ошибка рестарта: %v", err)
			}
		}()

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success":    true,
			"server":     publicServer(*server),
			"restarting": true,
			"core":       rt.Core,
			"note":       "конфигурация Mihomo синхронизирована с подпиской; активную ноду выбирает proxy-group",
		})
		return
	}

	// In pool mode a manual choice is a balancer override through the core API,
	// even for a server outside the pool: it goes into the manual slot first
	if top := h.detector.Topology(); top.Mode == xkeen.TopologyPool {
		if _, err := h.watchdog.PinServer(*server, true, ""); err != nil {
			log.Printf("[SELECT] Ошибка закрепления ноды: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success":    true,
			"server":     publicServer(*server),
			"restarting": false,
			"pinned":     true,
		})
		return
	}

	// Write the core config and validate it before restarting — a broken config
	// would otherwise leave XKeen unable to start
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	if err := xkeen.ApplyServer(rt, h.config.OutboundsFile, server); err != nil {
		log.Printf("[SELECT] Ошибка применения конфига: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, err := h.subscription.SetActive(server.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "не удалось сохранить выбранный сервер"})
		return
	}

	log.Printf("[SELECT] Конфиг обновлён и проверен, запускаем рестарт...")

	// Restart the core without blocking the response
	go func() {
		if _, err := xkeen.Restart(rt.Dispatcher); err != nil {
			log.Printf("[SELECT] Ошибка рестарта: %v", err)
		}
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"server":     publicServer(*server),
		"restarting": true,
	})
}

func (h *Handlers) pinTag(rt xkeen.Runtime, top xkeen.Topology, tag string) error {
	node := xkeen.NodeKeyForTag(h.config.OutboundsFile, top.Selector(), tag)
	if node == "" {
		return fmt.Errorf("ноды %q нет в пуле", tag)
	}

	if err := xkeen.OverrideBalancerTarget(rt, h.config.XrayAPIAddr, top.BalancerTag, tag); err != nil {
		return fmt.Errorf("%w. Закрепление ноды требует блок api в конфиге Xray — его добавляет `xkeen -sb on`", err)
	}

	// The override lives only in the core's memory — store it to reapply after a
	// restart, together with the node it means so a moved tag is detectable
	if err := h.pool.SetPinned(tag, node, true); err != nil {
		log.Printf("[SELECT] Не удалось сохранить закреплённую ноду: %v", err)
	}
	h.watchdog.NodePinned(tag)
	h.watchdog.Log("[PIN] Нода %s закреплена вручную", tag)

	return nil
}

// syncMihomo brings the proxies in config.yaml in line with the subscription and
// validates the result with the core's own parser (`xkeen -mtest`), rolling the
// file back on failure.
func (h *Handlers) syncMihomo(rt xkeen.Runtime) error {
	cfg, err := mihomo.Read(rt.MihomoConf)
	if err != nil {
		return err
	}

	if _, err := cfg.SyncProxies(h.subscription.GetServers()); err != nil {
		return err
	}
	if err := cfg.Write(); err != nil {
		return err
	}

	if !rt.Installed || rt.Dispatcher == "" {
		return nil
	}

	output, err := xkeen.TestConfig(rt.Dispatcher, rt.Core)
	if err == nil {
		return nil
	}

	if rbErr := mihomo.RestoreBackup(rt.MihomoConf); rbErr != nil {
		return fmt.Errorf("конфигурация mihomo не прошла проверку, откат не удался: %v (%s)", rbErr, output)
	}

	return fmt.Errorf("конфигурация mihomo не прошла проверку, изменения отменены: %s", xkeen.TailLines(output, 4))
}

// HandleMihomoSync — POST /api/mihomo/sync
func (h *Handlers) HandleMihomoSync(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		h.reconcileCards(w, r)
		return
	}
	rt := h.detector.Runtime()
	if rt.Core != xkeen.CoreMihomo {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "активное ядро — " + rt.Core + "; переключите ядро командой `xkeen -mihomo`",
		})
		return
	}

	if err := h.syncMihomo(rt); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	go func() {
		if _, err := xkeen.Restart(rt.Dispatcher); err != nil {
			log.Printf("[MIHOMO] Ошибка рестарта: %v", err)
		}
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "restarting": true})
}

func (h *Handlers) setMihomoDefault(w http.ResponseWriter, r *http.Request, key string) {
	h.setMihomoDefaultSource(w, r, key, "")
}

func (h *Handlers) setMihomoDefaultSource(w http.ResponseWriter, r *http.Request, key, source string) {
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	if err := h.Cards.SetDefaultSource(r.Context(), key, source); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.watchdog.CheckNow()
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "restarting": false, "pinned": key != "", "pinned_tag": key, "core": xkeen.CoreMihomo})
}

func (h *Handlers) reconcileCards(w http.ResponseWriter, r *http.Request) {
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	urls := make([]string, 0)
	for _, source := range h.subscription.GetData().Sources {
		if source.URL != "" {
			urls = append(urls, source.URL)
		}
	}
	err := h.Cards.RefreshMatchingProviders(r.Context(), urls)
	if err == nil {
		err = h.Cards.Reconcile(r.Context())
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "live": true, "restarting": false})
}

// HandleCheckServers — POST /api/servers/check
func (h *Handlers) HandleCheckServers(w http.ResponseWriter, r *http.Request) {
	checked, message := h.Checks.Wait(r.Context())
	if message != "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": message})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"servers": publicServers(checked),
	})
}

func (h *Handlers) HandleProbeJob(w http.ResponseWriter, r *http.Request) {
	respond := func(status int, job sse.ProbeProgress) {
		// A pool may be waiting after the job has finished, or even when
		// there is no job at all (automatic replacement of silent servers).
		job.PoolUpdatePending = h.Cards != nil && h.Cards.PoolUpdatePending()
		writeJSON(w, status, job)
	}
	if r.Method == http.MethodPost {
		job, err := h.startProbeJob(w, r)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, sse.ErrProbeBusy) {
				status = http.StatusConflict
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		respond(http.StatusAccepted, job)
		return
	}
	if r.Method == http.MethodDelete {
		// A second press of the check button stops the run; what was
		// measured before the stop is kept.
		respond(http.StatusOK, h.Checks.Cancel())
		return
	}
	respond(http.StatusOK, h.Checks.Snapshot())
}

// Only the original empty body and {} mean "all". Accept exactly one selector
// otherwise, rejecting even duplicate keys before starting or stopping a job.
func (h *Handlers) startProbeJob(w http.ResponseWriter, r *http.Request) (sse.ProbeProgress, error) {
	var empty sse.ProbeProgress
	invalid := errors.New("укажите один список серверов, один пул или одну подписку")
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	begin, err := dec.Token()
	if err == io.EOF {
		return h.Checks.Start(), nil
	}
	if err != nil || begin != json.Delim('{') {
		return empty, invalid
	}
	var field json.Token
	var value json.RawMessage
	if dec.More() {
		field, err = dec.Token()
		if err != nil || dec.Decode(&value) != nil {
			return empty, invalid
		}
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') || dec.Decode(new(json.RawMessage)) != io.EOF {
		return empty, invalid
	}
	switch field {
	case nil:
		return h.Checks.Start(), nil
	case "pool_id", "source_id":
		var id string
		if json.Unmarshal(value, &id) != nil || id == "" || strings.TrimSpace(id) != id {
			return empty, invalid
		}
		if field == "pool_id" && h.Cards == nil {
			return empty, errors.New("проверка пула недоступна")
		}
		return h.Checks.StartGroup(func(servers []models.Server) ([]int, error) {
			if field == "pool_id" {
				return h.Cards.ProbePoolIDs(id, servers)
			}
			// A source check also includes profiles, aliases and excluded locations.
			var ids []int
			for _, server := range servers {
				if server.SourceID == id || (server.SourceID == "" && id == "legacy") {
					ids = append(ids, server.ID)
				}
			}
			return ids, nil
		})
	case "server_ids":
	default:
		return empty, invalid
	}
	var values []*int
	if json.Unmarshal(value, &values) != nil || len(values) == 0 {
		return empty, sse.ErrProbeIDs
	}
	ids := make([]int, len(values))
	for i, value := range values {
		if value == nil || *value < 0 {
			return empty, sse.ErrProbeIDs
		}
		ids[i] = *value
	}
	return h.Checks.StartSelected(ids)
}

// HandleSetCountry — POST /api/servers/country (manual country override)
func (h *Handlers) HandleSetCountry(w http.ResponseWriter, r *http.Request) {
	var req models.SetCountryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}

	var err error
	if h.Cards != nil {
		_, err = h.withSubscriptionTransaction(func(_ *subscriptionApplySnapshot) (map[string]interface{}, error) {
			if err := h.subscription.SetCountryOverride(req.ID, req.Country); err != nil {
				return nil, err
			}
			return nil, h.Cards.ReconcilePolicy(r.Context())
		})
	} else {
		err = h.subscription.SetCountryOverride(req.ID, req.Country)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// HandleRestart — POST /api/xkeen/restart
func (h *Handlers) HandleRestart(w http.ResponseWriter, r *http.Request) {
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	rt := h.detector.Runtime()
	log.Printf("[RESTART-API] Кнопка рестарта нажата, xkeen=%s", rt.Dispatcher)

	// A kill switch forbids leaving its routes without interception: the
	// restart then runs with the internet paused for every device.
	held := h.Cards != nil && h.Cards.CheckCoreInterruption() != nil
	var output string
	var err error
	if held {
		output, err = xkeen.RestartHeld(rt.Dispatcher, rt.Core)
	} else {
		output, err = xkeen.RestartAndWait(rt.Dispatcher)
	}
	if err != nil {
		log.Printf("[RESTART-API] Ошибка: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  err.Error(),
			"output": output,
		})
		return
	}

	log.Printf("[RESTART-API] Успешно: %s", output)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "restarted",
		"held":    held,
		"output":  output,
	})
}

// HandleStart — POST /api/xkeen/start
func (h *Handlers) HandleStart(w http.ResponseWriter, r *http.Request) {
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	output, err := xkeen.Start(h.detector.Runtime().Dispatcher)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "не удалось запустить: " + err.Error(),
			"output": output,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "output": output})
}

// HandleStop — POST /api/xkeen/stop
func (h *Handlers) HandleStop(w http.ResponseWriter, r *http.Request) {
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	output, err := xkeen.Stop(h.detector.Runtime().Dispatcher)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "не удалось остановить: " + err.Error(),
			"output": output,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "output": output})
}

// HandleSelfTest — POST /api/xkeen/selftest. Replaces the old CLI update: XKeen
// 2.0 has no `-u` flag, and `-uk`/`-ux` are interactive, so validating the core
// config is both more useful and safer for a web button.
func (h *Handlers) HandleSelfTest(w http.ResponseWriter, r *http.Request) {
	rt := h.detector.Runtime()

	// The core's validator logs a line per config file it reads and prints the
	// verdict last, so the UI gets the tail rather than the whole log
	output, err := xkeen.TestConfig(rt.Dispatcher, rt.Core)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": false,
			"core":    rt.Core,
			"output":  xkeen.TailLines(output, 4),
			"error":   err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"core":    rt.Core,
		"output":  xkeen.TailLines(output, 1),
	})
}

// HandlePoolStatus — GET /api/pool
func (h *Handlers) HandlePoolStatus(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		state, err := h.Cards.Default(r.Context())
		if err != nil {
			writeJSON(w, 503, map[string]string{"error": err.Error()})
			return
		}
		tags := make([]string, 0, len(state.Nodes))
		for _, n := range state.Nodes {
			tags = append(tags, n.Tag)
		}
		mode := "single"
		if state.Auto != "" {
			mode = "pool"
		}
		current := state.Current
		if current == state.ScopeID {
			current = ""
		}
		writeJSON(w, 200, map[string]interface{}{"mode": mode, "balancer_tag": state.Auto, "pool_tags": tags, "nodes": state.Nodes, "pinned_tag": state.Pinned, "pin_manual": state.Pinned != "", "current_tag": current, "api_available": true, "core": xkeen.CoreMihomo,
			"auto_scope_id": state.ScopeID, "selection_kind": state.SelectionKind, "selection_name": state.SelectionName, "source_name": state.SourceName,
			"selective": state.Selective, "current_name": state.Name, "pool_exit": state.PoolExit})
		return
	}
	rt := h.detector.Runtime()
	top := h.detector.Topology()
	state := h.pool.Get()

	resp := map[string]interface{}{
		"mode":         top.Mode,
		"balancer_tag": top.BalancerTag,
		"pool_tags":    top.PoolTags,
		"proxy_tags":   top.ProxyTags,
		"pinned_tag":   state.PinnedTag,
		"pin_manual":   state.PinManual,
		"pin_note":     state.PinNote,
		"core":         rt.Core,
	}

	// The current node is only knowable through the core API, which may be absent
	if top.Mode == xkeen.TopologyPool {
		if nodes, err := xkeen.PoolNodes(h.config.OutboundsFile, top.Selector(), h.subscription.GetServers()); err == nil {
			resp["nodes"] = xkeen.DescribePool(nodes, h.watchdog.ExcludedNodes())
		} else {
			log.Printf("[POOL] Не удалось прочитать ноды пула: %v", err)
		}

		if target, err := xkeen.CurrentBalancerTarget(rt, h.config.XrayAPIAddr, top.BalancerTag); err == nil {
			resp["current_tag"] = target
			resp["api_available"] = true
		} else {
			resp["api_available"] = false
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// HandlePoolEnable — POST /api/pool/enable. Builds a pool from the subscription
// and moves the routing rules onto the balancer.
func (h *Handlers) HandlePoolEnable(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		h.setMihomoDefault(w, r, "")
		return
	}
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	servers := h.subscription.GetServers()
	if len(servers) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "подписка пуста — нечего добавлять в пул"})
		return
	}

	rt := h.detector.Runtime()
	state, err := xkeen.EnablePool(rt, h.config.OutboundsFile, servers, xkeen.PoolOptions{
		APIAddr:   h.config.XrayAPIAddr,
		Selection: xkeen.PoolSelectionFromConfig(h.config),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := h.pool.Set(state); err != nil {
		log.Printf("[POOL] Не удалось сохранить состояние пула: %v", err)
	}
	h.detector.InvalidateTopology()

	go func() {
		if _, err := xkeen.Restart(rt.Dispatcher); err != nil {
			log.Printf("[POOL] Ошибка рестарта: %v", err)
			return
		}
		h.pinAfterRestart(rt)
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":      true,
		"balancer_tag": state.BalancerTag,
		"restarting":   true,
	})
}

// pinAfterRestart waits for the core to come back and pins one node.
//
// A fresh pool selects an outbound per connection, so the outgoing IP moves
// between nodes and anything IP-bound — Telegram sessions, CDN anti-abuse —
// breaks. Pinning right after the restart avoids a window of that behaviour
// before the watchdog's next tick.
func (h *Handlers) pinAfterRestart(rt xkeen.Runtime) {
	deadline := time.Now().Add(90 * time.Second)
	for xkeen.IsRestarting() && time.Now().Before(deadline) {
		time.Sleep(time.Second)
	}
	// The core needs a moment past process start before its API answers
	time.Sleep(3 * time.Second)

	h.detector.InvalidateTopology()
	if err := h.watchdog.ReapplySelection(); err != nil {
		h.watchdog.Log("[PIN] Не удалось закрепить ноду: %v", err)
	}
}

func (h *Handlers) HandlePoolPin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tag string `json:"tag"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Tag == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}

	if h.Cards != nil {
		h.setMihomoDefault(w, r, req.Tag)
		return
	}
	top := h.detector.Topology()
	if top.Mode != xkeen.TopologyPool {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "пул не включён"})
		return
	}

	var target *models.Server
	if nodes, err := xkeen.PoolNodes(h.config.OutboundsFile, top.Selector(), h.subscription.GetServers()); err == nil {
		for _, node := range nodes {
			if node.Tag == req.Tag && node.Server != nil {
				value := *node.Server
				target = &value
				break
			}
		}
	}
	if target == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "узел больше не доступен в пуле"})
		return
	}
	if _, err := h.watchdog.PinServer(*target, true, ""); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "pinned_tag": req.Tag})
}

func (h *Handlers) HandlePoolAuto(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		h.setMihomoDefault(w, r, "")
		return
	}
	tag, err := h.watchdog.PinBest()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	h.watchdog.Log("[PIN] Автовыбор ноды включён, закреплена %s", tag)

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "pinned_tag": tag})
}

// HandlePoolDisable — POST /api/pool/disable. Returns the config to a single
// outbound carrying the active server.
func (h *Handlers) HandlePoolDisable(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		state, err := h.Cards.Default(r.Context())
		if err != nil || state.Current == "" || state.Current == state.ScopeID {
			writeJSON(w, 409, map[string]string{"error": "текущий узел отсутствует в подписке"})
			return
		}
		h.setMihomoDefault(w, r, state.Current)
		return
	}
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	server := h.subscription.GetActiveServer()
	if server == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "нет активного сервера, к которому можно вернуться"})
		return
	}

	rt := h.detector.Runtime()
	if err := xkeen.DisablePool(rt, h.config.OutboundsFile, server, h.pool.Get()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := h.pool.Set(xkeen.PoolState{}); err != nil {
		log.Printf("[POOL] Не удалось очистить состояние пула: %v", err)
	}
	h.detector.InvalidateTopology()

	go func() {
		if _, err := xkeen.Restart(rt.Dispatcher); err != nil {
			log.Printf("[POOL] Ошибка рестарта: %v", err)
		}
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "restarting": true})
}

// HandlePoolSync — POST /api/pool/sync. Brings pool membership in line with the subscription.
func (h *Handlers) HandlePoolSync(w http.ResponseWriter, r *http.Request) {
	if h.Cards != nil {
		h.reconcileCards(w, r)
		return
	}
	h.watchdog.LockChanges()
	defer h.watchdog.UnlockChanges()
	rt := h.detector.Runtime()
	state := h.pool.Get()
	if state.Selector == "" {
		state.Selector = xkeen.DefaultPoolSelector
	}

	result, err := xkeen.RefreshPool(rt, h.config.OutboundsFile, h.config.XrayAPIAddr, h.subscription.GetServers(), state,
		xkeen.PoolSelectionFromConfig(h.config))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if result.Changed {
		h.detector.InvalidateTopology()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"changed":    result.Changed,
		"added":      result.Added,
		"removed":    result.Removed,
		"replaced":   result.Replaced,
		"live":       result.Live,
		"restarting": result.Restarted,
	})
}

// HandleGetSettings — GET /api/xkeen/settings (contents of xkeen.json)
func (h *Handlers) HandleGetSettings(w http.ResponseWriter, r *http.Request) {
	rt := h.detector.Runtime()

	cfg, err := xkeen.ReadSettings(rt.XkeenJSON)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"path":     rt.XkeenJSON,
		"settings": cfg,
	})
}

// HandleUpdateSettings — PUT /api/xkeen/settings
func (h *Handlers) HandleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings map[string]interface{} `json:"settings"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}
	if req.Settings == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "поле settings обязательно"})
		return
	}

	if err := xkeen.WriteSettings(h.detector.Runtime().XkeenJSON, req.Settings); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// HandleGetList — GET /api/xkeen/lists/{name} (ports and IP exclusions)
func (h *Handlers) HandleGetList(w http.ResponseWriter, r *http.Request) {
	path, kind, err := xkeen.ListPath(h.detector.Runtime(), chi.URLParam(r, "name"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"path":    path,
		"kind":    kind,
		"content": string(content),
	})
}

// HandleUpdateList — PUT /api/xkeen/lists/{name}
func (h *Handlers) HandleUpdateList(w http.ResponseWriter, r *http.Request) {
	path, kind, err := xkeen.ListPath(h.detector.Runtime(), chi.URLParam(r, "name"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	var req struct {
		Content string `json:"content"`
		// Only run the checks: the page asks before it shows its own warning,
		// so a refusal does not come after the wait.
		Check bool `json:"check"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неверный формат запроса"})
		return
	}

	if err := xkeen.ValidateList(req.Content, kind); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// These lists act before the core: what they let through no card and no
	// kill switch sees.
	name := chi.URLParam(r, "name")
	if err := xkeen.CheckListPolicy(name, req.Content); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if h.Cards != nil {
		if err := h.Cards.CheckBypassList(name, req.Content); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
	}
	if req.Check {
		writeJSON(w, http.StatusOK, map[string]bool{"success": true})
		return
	}

	if err := xkeen.WriteList(path, req.Content); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// The init script reads these lists on start — without a restart nothing changes
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":        true,
		"restart_needed": true,
	})
}

// HandleLogs — GET /api/logs
func (h *Handlers) HandleLogs(w http.ResponseWriter, r *http.Request) {
	linesStr := r.URL.Query().Get("lines")
	lines := 50
	if linesStr != "" {
		if n, err := strconv.Atoi(linesStr); err == nil && n > 0 {
			lines = n
		}
	}

	logLines := h.watchdog.GetLogs(lines)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"lines": logLines,
	})
}
