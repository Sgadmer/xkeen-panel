package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"xkeen-panel/internal/api"
	"xkeen-panel/internal/auth"
	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/demo"
	"xkeen-panel/internal/localtz"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/monitor"
	"xkeen-panel/internal/notifications"
	"xkeen-panel/internal/server"
	"xkeen-panel/internal/sse"
	"xkeen-panel/internal/trafficjournal"
	"xkeen-panel/internal/updater"
	"xkeen-panel/internal/version"
	"xkeen-panel/internal/xkeen"

	"gopkg.in/yaml.v3"
)

// Written by install.sh; the update guard restarts the panel through it.
const panelInitScript = "/opt/etc/init.d/S99xkeen-panel"

func main() {
	configPath := flag.String("config", "config.yaml", "путь к конфигурационному файлу")
	showVersion := flag.Bool("version", false, "вывести версию и выйти")
	demoMode := flag.Bool("demo", false, "обезличенная демонстрация интерфейса на 127.0.0.1:3300")
	cardsListen := flag.String("cards-listen", "", "адрес панели сервисов для работающего Mihomo в домашней сети")
	lockdownCmd := flag.String("lockdown", "", "закрытая политика XKP-Locked: inventory | plan | apply | verify | rollback")
	lockdownConfirm := flag.Bool("lockdown-confirm", false, "подтверждение для apply и rollback (они меняют настройки роутера)")
	lockdownRestart := flag.Bool("lockdown-restart", false, "после apply/rollback перезапустить XKeen")
	mihomoCheck := flag.Bool("mihomo-check", false, "только проверка: какой профиль панель отдала бы Mihomo; ничего не меняет")
	mainEntrance := flag.Bool("main-entrance", false, "для скрипта обновления: порт, имя и пароль служебного входа основного маршрута")
	lockdownXKeenJSON := flag.String("lockdown-xkeen-json", "/opt/etc/xkeen/xkeen.json", "путь к xkeen.json")
	flag.Parse()

	// The updater runs the new binary with -version before switching to it
	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if *mainEntrance {
		os.Exit(runMainEntrance(*configPath))
	}
	if *mihomoCheck {
		os.Exit(runMihomoCheck(*configPath))
	}
	if *lockdownCmd != "" {
		os.Exit(runLockdown(*lockdownCmd, *lockdownConfirm, *lockdownRestart, *lockdownXKeenJSON))
	}
	if *demoMode {
		frontend, err := fs.Sub(frontendDist, "frontend/dist")
		if err != nil {
			log.Fatal(err)
		}
		log.Print("Демонстрационные данные: http://127.0.0.1:3300; роутер не используется")
		log.Fatal(http.ListenAndServe("127.0.0.1:3300", demo.Handler(frontend)))
	}

	zone, zoneApplied := localtz.Apply("/etc/localtime")

	// Resolved now: once an update renames the running file, the link points at .prev
	binPath, err := os.Executable()
	if err == nil {
		binPath, err = filepath.EvalSymlinks(binPath)
	}
	if err != nil {
		log.Printf("Путь к бинарю не определён (%v) — самообновление недоступно", err)
		binPath = ""
	}
	takeSupervision()
	if superviseSupported && binPath != "" && !underSupervisor {
		os.Exit(supervise(binPath))
	}
	if zoneApplied {
		log.Printf("Часовой пояс взят из /etc/localtime: %s", zone)
	}

	// Load the configuration
	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("Ошибка загрузки конфига: %v", err)
	}
	if err := api.LoadPanelSettings(cfg); err != nil {
		log.Printf("Предупреждение: настройки из панели не загружены: %v", err)
	}

	// User manager
	userManager := auth.NewUserManager(cfg.DataDir)
	if err := userManager.Load(); err != nil {
		log.Fatalf("Ошибка загрузки пользователя: %v", err)
	}

	if userManager.RestoredFromCopy() {
		log.Print("Файл учётной записи был повреждён; панель восстановила его из копии")
	}

	if *cardsListen != "" && userManager.SetupRequired() {
		log.Fatal("Для запуска панели с -cards-listen требуется сохранённая учётная запись")
	}

	// Subscription manager
	subManager := xkeen.NewSubscriptionManager(cfg.DataDir)
	if err := subManager.Load(); err != nil {
		if *cardsListen != "" {
			log.Fatal("Сохранённая подписка не загружена")
		}
		log.Printf("Предупреждение: ошибка загрузки подписки: %v", err)
	}

	if *cardsListen != "" && len(subManager.GetServers()) == 0 && subManager.GetData().CatalogVersion == 0 {
		log.Fatal("Сохранённая подписка панели пуста")
	}

	// Detect the XKeen layout: generation (S05xkeen/S24xray), core, mode, version
	detector := xkeen.NewDetector("", cfg.XKeenPath, cfg.InitScript,
		cfg.XrayConfigDir, cfg.RoutingFile, cfg.MihomoConfig, cfg.XkeenJSON)
	rt := detector.Runtime()
	listenAddr := fmt.Sprintf(":%d", cfg.Port)
	healthAddr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	initScript := panelInitScript
	var cardsHost, requiredFlag string
	var cards *cardcontroller.Controller
	if *cardsListen != "" {
		cardsHost, err = cardsBindHost(*cardsListen)
		if err != nil {
			log.Fatal(err)
		}
		if rt.Core != xkeen.CoreMihomo {
			log.Fatal("Для запуска с -cards-listen требуется действующее ядро Mihomo")
		}
		// The owner's cards are part of the catalogue the controller renders
		// from, so they are loaded before its first reload. A damaged list
		// leaves the panel running with the built-in cards only.
		if custom, loadErr := xkeen.LoadCustomServices(cfg.DataDir); loadErr != nil {
			log.Printf("Свои сервисы не загружены: %v", loadErr)
		} else {
			xkeen.SetCustomServices(custom)
		}
		cards, err = newCardsController(cfg.DataDir, rt.MihomoConf, subManager)
		if err != nil {
			log.Fatal(err)
		}
		listenAddr, healthAddr = *cardsListen, *cardsListen
		initScript, requiredFlag = "/opt/etc/init.d/S98xkeen-service-cards", "-cards-listen"
	}
	if !rt.Installed {
		log.Printf("XKeen не найден (%s) — управление ядром недоступно", rt.InitScript)
	} else {
		log.Printf("XKeen %s (поколение %d), ядро %s, режим %s", rt.Version, rt.Generation, rt.Core, rt.Mode)
	}

	// Pool state: the tag the routing rules were written against is what makes a
	// correct return to a single outbound possible
	poolStore := xkeen.NewPoolStore(cfg.DataDir)
	if err := poolStore.Load(); err != nil {
		log.Printf("Предупреждение: не удалось загрузить состояние пула: %v", err)
	}

	// Watchdog and SSE
	watchdog := monitor.NewWatchdog(cfg, subManager, detector)
	eventBus := sse.NewEventBus()
	watchdog.SetEventBus(eventBus)
	watchdog.SetPoolStore(poolStore)
	if restartsBefore > 0 {
		watchdog.Log("[PANEL] Панель неожиданно остановилась и сама запустилась снова")
	}
	if cards != nil {
		watchdog.SetMihomoProbe(cards.ProbeDefault)
		watchdog.SetServiceProbe(cards.ProbeServiceRoutes)
	}

	siteStore := xkeen.NewSiteStore(cfg.DataDir)
	if err := siteStore.Load(); err != nil {
		log.Printf("Предупреждение: не удалось загрузить сайты: %v", err)
	}
	sites := xkeen.NewSiteManager(siteStore, detector, subManager, cfg.OutboundsFile, cfg.XrayAPIAddr, 12*time.Second)
	sites.Logf = watchdog.Log
	sites.Notify = func() { eventBus.Publish(sse.Event{Type: "sites", Data: struct{}{}}) }
	sites.Restart = func() { go watchdog.RestartCore() }
	sites.LockConfig, sites.UnlockConfig = watchdog.LockChanges, watchdog.UnlockChanges

	// Package xkeen logs to stdout by default, which the init script discards —
	// send its pool and restart events to the panel log instead
	xkeen.Log = watchdog.Log
	// Every dispatcher entry point, including the watchdog, must verify the
	// independent network policy before a stop, start or restart can run.
	xkeen.BeforeServiceControl = func(verb string) error {
		if cards != nil {
			if verb == "-start" {
				return nil
			}
			return cards.CheckCoreInterruption()
		}
		runtime := detector.Runtime()
		if xkeen.ServiceRoutesArmed(runtime) && !xkeen.ServiceGuardReady(runtime) {
			return fmt.Errorf("защита выбранных сервисов не подтверждена")
		}
		return nil
	}
	// A restart under a kill switch pauses the internet; a hold that a failed
	// restart left behind ends when no kill switch needs it.
	xkeen.HoldReleasable = func() bool { return cards == nil || cards.CheckCoreInterruption() == nil }
	xkeen.ResumeHold()
	if rt.Core == xkeen.CoreXray {
		if err := api.NewHandlers(cfg, subManager, watchdog, detector, poolStore).InitializeServiceRoutes(); err != nil {
			log.Printf("Восстановление маршрутов сервисов не подтверждено: %v", err)
		}

		// Both migrations need a core restart; doing them together keeps it to one
		restartCore := false
		if migrated, err := xkeen.EnsureAPIConfig(poolStore.Get(), cfg.XrayAPIAddr); err != nil {
			log.Printf("Не удалось обновить api-блок Xray: %v", err)
		} else if migrated {
			log.Printf("api-блок Xray приведён к текущей форме")
			restartCore = true
		}
		if changed, err := watchdog.EnsureProbe(); err != nil {
			log.Printf("Не удалось добавить проверочный вход в Xray — статус будет проверяться мимо прокси: %v", err)
		} else if changed {
			log.Printf("В Xray добавлен проверочный вход %s", cfg.ProbeAddr)
			restartCore = true
		}
		if restartCore && rt.Installed {
			log.Printf("Конфиг Xray изменён при запуске — перезапускаю ядро")
			xkeen.Restart(rt.Dispatcher)
		}
	}

	refreshReset := make(chan struct{}, 1)
	panelSettings := api.NewPanelSettingsHandler(cfg, refreshReset)
	if cards != nil {
		cards.SetCountryPolicy(cfg.AvoidCountries, watchdog.AutomaticServerAllowed)
		cards.SetAutoPoolLimit(cfg.PoolMaxNodes)
		panelSettings.BindCountryPolicy(watchdog.LockChanges, watchdog.UnlockChanges, cards.ReconcilePolicy)
	}

	// Autostart the watchdog for unattended operation
	if cfg.WatchdogAutoStart && len(subManager.GetServers()) > 0 {
		watchdog.SetActive(true)
		log.Printf("Watchdog включён автоматически (watchdog_auto_start)")
	}

	// Publish restart events over SSE
	xkeen.OnRestartStateChange = func(restarting bool) {
		eventBus.Publish(sse.Event{
			Type: "restart",
			Data: map[string]bool{"restarting": restarting},
		})
		eventBus.Publish(sse.Event{
			Type: "status",
			Data: watchdog.GetStatus(),
		})
		if !restarting {
			// RestartAndWait may be called while a config transaction holds
			// changeMu. Restore on a separate goroutine and read the preference
			// only after acquiring that same lock.
			go func() {
				if err := watchdog.ReapplySelection(); err != nil {
					watchdog.Log("[PIN] Не удалось восстановить выбор после перезапуска: %v", err)
				}
				watchdog.CheckNow()
			}()
		}
	}

	// Context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// A reload may need to restore a working configuration after cancellation.
	// Wait for all configuration-writing workers before replacing the panel.
	var workers sync.WaitGroup
	if cards != nil {
		cards.SetPanelLogger(watchdog.Log)
		cards.SetPanelVersion(version.Version)
	}
	staleProcesses, staleDirs := xkeen.CleanStaleProbes(cfg.DataDir, filepath.Join(cfg.DataDir, "service-cards"))
	go trimServiceLog(ctx)
	if staleProcesses+staleDirs > 0 {
		watchdog.Log("Убраны прерванные проверки серверов прошлого запуска: процессов %d, папок %d", staleProcesses, staleDirs)
	}
	workers.Add(3)
	go func() { defer workers.Done(); watchdog.Start(ctx) }()
	go func() { defer workers.Done(); sites.Run(ctx) }()
	go func() {
		defer workers.Done()
		runSubscriptionRefresh(ctx, cfg, subManager, watchdog, detector, poolStore, eventBus, refreshReset, cards)
	}()
	// The UDP safety net of earlier versions is retired (see installer).
	go retireForwardNet(ctx, *lockdownXKeenJSON, watchdog.Log)
	if cards != nil {
		cards.SetChangesLock(watchdog.LockChanges, watchdog.UnlockChanges)
		// It also writes the core's profile, so it is waited for as well.
		workers.Add(1)
		go func() { defer workers.Done(); cards.RunLANDNS(ctx) }()
		workers.Add(1)
		go func() { defer workers.Done(); cards.RunDeviceExits(ctx) }()
		go cards.RunPathHealth(ctx, cfg.CheckURL, watchdog.SetPathHealth)
		workers.Add(1)
		go func() { defer workers.Done(); maintainCardRoutes(ctx, cards, watchdog) }()
	}
	workersDone := make(chan struct{})
	go func() {
		workers.Wait()
		close(workersDone)
	}()

	// The process is replaced only after the HTTP server and the watchdog have stopped
	reexec := make(chan struct{}, 1)
	upd := updater.New(updater.Options{
		Locked:       false,
		Repo:         updater.DefaultRepo,
		Current:      version.Version,
		BinPath:      binPath,
		DataDir:      cfg.DataDir,
		InitScript:   initScript,
		RequiredFlag: requiredFlag,
		AutoHour:     cfg.AutoUpdateHour,
		Log:          watchdog.Log,
		Publish: func(state updater.State) {
			eventBus.Publish(sse.Event{Type: "update", Data: state})
		},
		Restart: func() error {
			select {
			case reexec <- struct{}{}:
			default:
			}
			return nil
		},
		Busy: xkeen.IsRestarting,
	})
	upd.Startup(ctx, func() bool { return panelResponds(healthAddr) })
	go upd.Run(ctx)

	// Frontend assets
	var frontendFS fs.FS
	distFS, err := fs.Sub(frontendDist, "frontend/dist")
	if err != nil {
		log.Printf("Предупреждение: встроенный фронтенд недоступен: %v", err)
	} else {
		frontendFS = distFS
	}

	// HTTP server
	srv := server.New(cfg, userManager, subManager, watchdog, detector, poolStore, sites, eventBus, upd, panelSettings, frontendFS)
	if cards != nil {
		srv.History = trafficjournal.New(ctx, cfg.DataDir)
		cards.SetTrafficRecorder(srv.History.Active, srv.History.Record)
		go cards.RunGuardObserver(ctx)
	}
	if push, err := notifications.New(cfg.DataDir); err == nil {
		srv.Notifications = push
		go push.Run(ctx, func(ctx context.Context) notifications.Snapshot {
			status := watchdog.GetStatus()
			s := notifications.Snapshot{Route: status.CurrentServer, Connected: status.Connected,
				Checked: status.ProxyChecked && !status.Restarting && !status.LastCheck.IsZero()}
			if cards != nil {
				s.GuardEventID, s.GuardAt = cards.LatestGuardEvent()
				s.Route = ""
				if route, err := cards.Default(ctx); err == nil {
					s.Route = route.Current
					if route.SelectionKind == "auto" && route.Current == route.ScopeID {
						// Keep the previous baseline until the core identifies a member.
						s.Route = ""
					} else if s.Route == "" {
						s.Route = route.Name
					}
				}
			}
			if u := upd.State(); u.Available && u.Latest != nil {
				s.Latest = u.Latest.Tag
			}
			return s
		})
	} else {
		log.Printf("Уведомления панели недоступны: %v", err)
	}
	srv.Lifetime = ctx
	srv.Cards, srv.CardsHost = cards, cardsHost
	if cards != nil {
		srv.CardsListen = listenAddr
	}
	httpServer := &http.Server{
		Addr:              listenAddr,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
		Handler:           srv.Handler(),
		// SSE streams never go idle, so Shutdown would wait out its timeout unless cancelling ctx ends them
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	// Graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	stopped := make(chan bool, 1)
	go func() {
		restart := false
		select {
		case <-sigChan:
			log.Println("Получен сигнал завершения, останавливаем сервер...")
		case <-reexec:
			restart = true
			log.Println("Перезапуск в новую версию, останавливаем сервер...")
		}
		cancel()

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("Ошибка при остановке сервера: %v", err)
		}

		// A watchdog cut off mid-check could leave a core config half-applied
		select {
		case <-workersDone:
		case <-time.After(60 * time.Second):
			log.Println("Фоновые задачи не остановились за минуту — продолжаю")
		}
		// A check cut off here would leave its temporary core running.
		xkeen.WaitProbes(5 * time.Second)

		stopped <- restart
	}()

	log.Printf("XKeen Panel %s запущена на %s (xkeen=%s, outbounds=%s)", version.Version, listenAddr, cfg.XKeenPath, cfg.OutboundsFile)
	if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("Ошибка сервера: %v", err)
	}

	if <-stopped {
		if underSupervisor {
			// The supervisor replaces itself with the new version
			os.Exit(exitNewVersion)
		}
		// Same PID and name, so the init script keeps recognising the process
		err := syscall.Exec(binPath, os.Args, os.Environ())
		log.Fatalf("Не удалось запустить новую версию: %v", err)
	}

	log.Println("Сервер остановлен")
}

func panelResponds(address string) bool {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := client.Get("http://" + address + "/api/auth/status")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// runSubscriptionRefresh refreshes the subscription on a timer. The core is
// restarted only when the active server was actually replaced (it vanished from
// the subscription) — a refresh must not drop a working connection.
func runSubscriptionRefresh(ctx context.Context, cfg *models.Config, sm *xkeen.SubscriptionManager, wd *monitor.Watchdog, det *xkeen.Detector, pool *xkeen.PoolStore, bus *sse.EventBus, reset <-chan struct{}, cards *cardcontroller.Controller) {
	handler := api.NewHandlers(cfg, sm, wd, det, pool)
	handler.Cards = cards
	for {
		var tick <-chan time.Time
		if interval := cfg.RefreshInterval(); interval > 0 {
			tick = time.After(interval)
		}
		select {
		case <-ctx.Done():
			return
		case <-reset:
			continue
		case <-tick:
			if !sm.CanRefresh() {
				continue
			}
			if err := handler.RefreshManaged(ctx); err != nil {
				wd.Log("[AUTO-UPDATE] Подписка не обновлена: %v", err)
				continue
			}
			bus.Publish(sse.Event{Type: "subscription", Data: map[string]bool{"updated": true}})
			wd.Log("[AUTO-UPDATE] Подписка обновлена: %s", xkeen.ServersCount(len(sm.GetServers())))
		}
	}
}

// liveSuffix says whether the pool update avoided a restart.
func liveSuffix(res xkeen.SyncResult) string {
	if res.Live {
		return " (без перезапуска)"
	}
	if res.Restarted {
		return " (с перезапуском ядра)"
	}
	return ""
}

func loadConfig(path string) (*models.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := &models.Config{
		Port:          3000,
		DataDir:       "data",
		XKeenPath:     "/opt/sbin/xkeen",
		OutboundsFile: "/opt/etc/xray/configs/04_outbounds.json",
		XrayAPIAddr:   "127.0.0.1:10085",
		ProbeAddr:     "127.0.0.1:10086",
		CheckInterval: 120,
		CheckURL:      "https://www.google.com",
		MaxFails:      3,
		LogFile:       "xkeen-panel.log",

		ProbeTimeoutMs:     2000,
		ProbeConcurrency:   20,
		LatencyAutoSwitch:  true,
		LatencyThresholdMs: 1000,
		LatencySwitchCount: 3,
		BlacklistTTLSec:    300,
		WatchdogAutoStart:  true,

		SubscriptionRefreshInterval: 3600,
		AutoUpdateHour:              4,

		PoolMaxNodes:             xkeen.DefaultPoolMaxNodes,
		HealthCheckURLs:          monitor.DefaultHealthURLs,
		HealthCheckEvery:         5,
		HealthFailThreshold:      2,
		HealthQuorum:             2,
		AutoSwitchAvoidCountries: []string{"RU", "BY"},
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
