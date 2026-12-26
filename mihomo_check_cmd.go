package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"xkeen-panel/internal/api"
	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

// runMihomoCheck prints what this panel would give Mihomo on this router,
// from the router's own data, and changes nothing: no file next to the live
// profile, no reload, no selection. It is run before an update.
func runMihomoCheck(configPath string) int {
	cfg, err := loadConfig(configPath)
	if err != nil {
		fmt.Println("ОШИБКА: конфиг панели:", err)
		return 1
	}
	if err := api.LoadPanelSettings(cfg); err != nil {
		fmt.Println("Предупреждение: настройки панели не загружены:", err)
	}
	sub := xkeen.NewSubscriptionManager(cfg.DataDir)
	if err := sub.Load(); err != nil {
		fmt.Println("ОШИБКА: каталог серверов:", err)
		return 1
	}
	if custom, err := xkeen.LoadCustomServices(cfg.DataDir); err == nil {
		xkeen.SetCustomServices(custom)
	}
	rt := xkeen.NewDetector("", cfg.XKeenPath, cfg.InitScript, cfg.XrayConfigDir, cfg.RoutingFile, cfg.MihomoConfig, cfg.XkeenJSON).Runtime()
	if rt.Core != xkeen.CoreMihomo {
		fmt.Println("ОШИБКА: ядро роутера не Mihomo")
		return 1
	}
	base := filepath.Join(cfg.DataDir, "service-cards")
	helpers := xkeen.Runtime{Core: xkeen.CoreXray, CoreBin: "/opt/sbin/xray", XrayConfDir: filepath.Join(base, "configs")}
	cards := cardcontroller.New(rt.MihomoConf, base, helpers, sub.GetServers)
	cards.SetSourceProviderURLs(sub.SourceProviderURLs)
	cards.SetCountryPolicy(cfg.AvoidCountries, func(s models.Server) bool { return !xkeen.CountryExcluded(s, cfg.AvoidCountries()) })
	cards.SetAutoPoolLimit(cfg.PoolMaxNodes)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	r, err := cards.CheckMihomo(ctx)
	fmt.Printf("Серверов в каталоге: %d; целых профилей Xray (не переносятся): %d\n", r.Servers, r.Profiles)
	for _, k := range sortedKeys(r.ByType) {
		fmt.Printf("  ядро несёт %-12s %d\n", k, r.ByType[k])
	}
	for _, k := range sortedKeys(r.Unsupported) {
		fmt.Printf("  не подходит ядру (%s): %d\n", k, r.Unsupported[k])
	}
	for _, card := range r.Cards {
		members := ""
		if card.Target == "pool" {
			members = fmt.Sprintf(", участников %d", card.Members)
		}
		fmt.Printf("  карточка %-16s %-6s → %s%s\n", card.Service, card.Target, card.Route, members)
	}
	fmt.Printf("Служебных входов панели: %d, не на 127.0.0.1: %d; других входов (не меняются): %d\n", r.Listeners, r.OffLoopback, r.Foreign)
	for _, m := range r.Messages {
		fmt.Println("  журнал:", m)
	}
	switch {
	case err != nil:
		fmt.Println("ОШИБКА:", err)
		return 1
	case r.OffLoopback > 0:
		fmt.Println("ОШИБКА: служебный вход открыт не только на 127.0.0.1")
		return 1
	case r.ForeignMoved:
		fmt.Println("ОШИБКА: новый профиль меняет другие входы")
		return 1
	case !r.Valid:
		fmt.Println("ОШИБКА: профиль не проверен")
		return 1
	}
	fmt.Println("ОК: Mihomo принял новый профиль (проверка во временной папке)")
	return 0
}

// runMainEntrance prints "port user password" of the main route's private
// entrance, for the update script's exit check. Reads only.
func runMainEntrance(configPath string) int {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return 1
	}
	rt := xkeen.NewDetector("", cfg.XKeenPath, cfg.InitScript, cfg.XrayConfigDir, cfg.RoutingFile, cfg.MihomoConfig, cfg.XkeenJSON).Runtime()
	base := filepath.Join(cfg.DataDir, "service-cards")
	cards := cardcontroller.New(rt.MihomoConf, base, xkeen.Runtime{}, func() []models.Server { return nil })
	port, user, password, err := cards.MainEntrance()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(port, user, password)
	return 0
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
