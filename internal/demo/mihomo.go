package demo

import (
	"slices"
	"time"

	"xkeen-panel/internal/components"
)

// XKEEN_DEMO_CORE=mihomo shows the pages that exist only with the Mihomo core:
// service cards, the kill switch, protected routing and the address lists.
const mihomoCoreEnv = "XKEEN_DEMO_CORE"

func demoMihomoStatus(status object) object {
	next := object{}
	for key, value := range status {
		next[key] = value
	}
	next["core"] = "mihomo"
	next["mode"] = "Hybrid"
	next["current_server"] = "Стокгольм"
	next["latency_ms"] = 41
	// The panel trusts only fresh checks, so the demo's are always recent.
	next["last_check"] = checkedNow{}
	next["paths"] = []object{{"id": "vpn", "state": "ok", "checked": checkedNow{}, "latency_ms": 41},
		{"id": "proxy", "state": "ok", "checked": checkedNow{}, "latency_ms": 118}}
	return next
}

// checkedNow is the moment the answer is written.
type checkedNow struct{}

func (checkedNow) MarshalJSON() ([]byte, error) {
	return time.Now().UTC().MarshalJSON()
}

// Two made-up subscriptions with servers in several countries.
var demoMihomoServers = []struct {
	target, name, country, source string
	latency                       int
}{
	{"srv-se", "Стокгольм", "SE", "Северный ветер", 41}, {"srv-fi", "Хельсинки", "FI", "Северный ветер", 47}, {"srv-nl", "Амстердам", "NL", "Северный ветер", 52},
	{"srv-de", "Франкфурт", "DE", "Северный ветер", 58}, {"srv-us", "Нью-Йорк", "US", "Северный ветер", 118}, {"srv-nl-2", "Амстердам 2", "NL", "Южный мост", 55},
	{"srv-de-2", "Берлин", "DE", "Южный мост", 63}, {"srv-pl", "Варшава", "PL", "Южный мост", 71}, {"srv-gb", "Лондон", "GB", "Южный мост", 79}, {"srv-jp", "Токио", "JP", "Южный мост", -1},
}

// The eight fastest responding servers, in the same order as the demo pool.
var demoAllMembers = []int{0, 1, 2, 5, 3, 6, 7, 8}

func demoServerRows() []object {
	rows := []object{}
	for i, server := range demoMihomoServers {
		row := object{"id": i, "name": server.name, "address": "server.example.com", "port": 443, "protocol": "vless", "active": i == 0, "latency_ms": server.latency,
			"country": server.country, "probe_kind": "https", "source_name": server.source, "source_id": map[string]string{"Северный ветер": "north", "Южный мост": "south"}[server.source], "target_id": server.target,
			// Measured by the router a minute ago, like a pool member.
			"last_checked": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
			"ping_samples": []object{{"ms": server.latency + 6, "at": time.Now().Add(-3 * time.Minute).UTC().Format(time.RFC3339)}, {"ms": server.latency - 3, "at": time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)}, {"ms": server.latency, "at": time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)}}}
		if slices.Contains(demoAllMembers, i) {
			row["pool_tag"] = "pool-" + string(rune('a'+i))
		}
		rows = append(rows, row)
	}
	return rows
}

func demoDeviceRows() []object {
	rows := []object{}
	add := func(name string, active, vpn bool) {
		n := len(rows) + 1
		rows = append(rows, object{"mac": "02:00:00:00:00:" + string("0123456789abcdef"[n/16]) + string("0123456789abcdef"[n%16]), "name": name,
			"ip": "192.0.2." + string(rune('0'+n/10)) + string(rune('0'+n%10)), "active": active, "registered": true, "vpn": vpn})
	}
	add("Мой компьютер", true, true)
	add("iPhone", true, true)
	add("Ноутбук", true, true)
	add("Телевизор", true, false)
	for _, name := range []string{"Планшет", "Умная колонка", "Приставка", "Рабочий ноутбук", "Часы", "Старый телефон", "Гостевой телефон"} {
		add(name, false, name != "Приставка" && name != "Умная колонка")
	}
	return rows
}

// The XKeen switches as the panel words them with the Mihomo core.
func demoMihomoSettings() []components.Setting {
	return []components.Setting{
		{ID: "autostart", Name: "Запускать XKeen вместе с роутером", Hint: "При включении роутера XKeen сам запустит VPN. Если выключить, после перезагрузки VPN нужно будет запустить вручную.", Enabled: true, Supported: true},
		{ID: "ipv6", Name: "Разрешать IPv6 после перезагрузки роутера", Hint: "Разрешает устройствам дома выходить в интернет по IPv6, если его поддерживает провайдер. Если выключить, после перезагрузки роутера XKeen при запуске отключит IPv6 для всей домашней сети.", Enabled: true, Supported: true},
		{ID: "verbose", Name: "Подробные сообщения запуска", Hint: "При запуске XKeen запишет больше подробностей в журнал. По ним легче понять, почему VPN не запустился.", Enabled: false, Supported: true},
		{ID: "backup", Name: "Резервная копия при обновлении XKeen", Hint: "При обновлении XKeen сохранит копию своих файлов. Она пригодится, если потребуется вернуть прежнюю версию.", Enabled: true, Supported: true},
		{ID: "native_geodata_schedule", Name: "Штатное расписание геобаз XKeen", Hint: "По этому расписанию XKeen сам скачивает свои базы. Список блокировок Re:filter панель обновляет и без него — см. блок выше. Здесь расписание можно только отключить.", Enabled: true, Supported: true},
	}
}

// demoMihomo answers the Mihomo-only requests; ok is false for every other path.
func demoMihomo(path string) (data interface{}, ok bool) {
	now := time.Now().UTC()
	server := object{"kind": "server", "name": "Амстердам", "country": "NL", "source": "Северный ветер"}
	exitLabel := object{"code": "B72D14", "country_code": "FI", "city": "Хельсинки"}
	card := func(id, name, target string, route object, domains ...string) object {
		row := object{"id": id, "name": name, "domains": domains, "target": target, "blocked": false, "current_route": route}
		if target != "direct" {
			row["exit_proxy_mode"] = "proxy"
		}
		return row
	}
	switch path {
	case "/api/exit-proxy":
		routes, _ := demoMihomo("/api/service-routes")
		enabled, modes := object{}, object{}
		for _, service := range routes.(object)["services"].([]object) {
			id := service["id"].(string)
			enabled[id], modes[id] = false, "auto"
			if service["exit_proxy_mode"] == "proxy" {
				enabled[id], modes[id] = true, "proxy"
			}
		}
		return object{"configured": true, "protocol": "socks5", "host": "192.0.2.40", "port": 1080, "has_credentials": true,
			"all_traffic": false, "kill_switch": true, "default_services": true, "services": enabled, "service_modes": modes}, true
	case "/api/exit-proxy/devices":
		return object{"devices": []object{{"mac": "02:00:00:00:00:02", "proxy_id": "demo-spare", "address": "192.168.1.20", "blocked": false}}}, true
	case "/api/exit-proxy/cards":
		return object{"active_id": "demo-exit", "cards": []object{{
			"id": "demo-exit", "label": exitLabel, "protocol": "socks5", "host": "192.0.2.40", "port": 1080, "username": "demo", "has_password": true, "active": true,
			"last_check": object{"ok": true, "checked_at": now.Add(-2 * time.Minute).Format(time.RFC3339), "ip": "198.51.100.24",
				"country_code": "FI", "city": "Хельсинки", "provider": "Example Network", "udp": "verified"},
		}, {
			"id": "demo-spare", "label": object{"code": "B20C4E"}, "protocol": "http", "host": "192.0.2.41", "port": 8080, "username": "demo", "has_password": true, "active": false,
		}, {
			"id": "demo-third", "label": object{"code": "7D11A0"}, "protocol": "socks5", "host": "192.0.2.42", "port": 1080, "username": "", "has_password": false, "active": false,
			"last_check": object{"ok": false, "checked_at": now.Add(-20 * time.Minute).Format(time.RFC3339), "error": "выходной прокси не подтвердил соединение через VPN"},
		}}}, true
	case "/api/servers":
		return object{"servers": demoServerRows()}, true
	case "/api/sources":
		return object{"sources": []object{
			{"id": "north", "name": "Северный ветер", "kind": "subscription", "host": "north.example.com", "server_count": 5},
			{"id": "south", "name": "Южный мост", "kind": "subscription", "host": "south.example.com", "server_count": 5}}}, true
	case "/api/subscription":
		return object{"configured": true, "host": "north.example.com", "source_kind": "subscription", "can_refresh": true, "last_updated": now.Add(-12 * time.Minute).Format(time.RFC3339),
			"server_count": len(demoMihomoServers), "import_report": object{"imported": len(demoMihomoServers), "skipped_composite": 0, "skipped_unsupported": 0}}, true
	case "/api/pool":
		nodes := []object{}
		tags := []string{}
		rows := demoServerRows()
		for _, i := range demoAllMembers {
			row := rows[i]
			tag := row["pool_tag"].(string)
			tags = append(tags, tag)
			nodes = append(nodes, object{"tag": tag, "server_id": i, "name": row["name"], "address": "server.example.com", "port": 443, "country": row["country"], "latency_ms": row["latency_ms"]})
		}
		return object{"mode": "pool", "core": "mihomo", "api_available": true, "selection_kind": "auto", "selection_name": "Все локации", "auto_scope_id": "pool-all",
			"current_tag": "pool-a", "main_tag": "pool-a", "current_name": "Стокгольм", "source_name": "Северный ветер", "pool_tags": tags, "proxy_tags": tags, "nodes": nodes}, true
	case "/api/devices":
		return object{"policy_found": true, "policy": object{"name": "xkeen", "description": "Устройства VPN"}, "new_devices_vpn": true, "devices": demoDeviceRows()}, true
	case "/api/service-routes":
		targets := []object{
			{"id": "country-SE", "name": "Швеция", "kind": "pool", "country": "SE"},
			{"id": "pool-all", "name": "Все локации", "kind": "pool"}, {"id": "country-NL", "name": "Нидерланды", "kind": "pool", "country": "NL"},
			{"id": "country-DE", "name": "Германия", "kind": "pool", "country": "DE"}, {"id": "source-north", "name": "Северный ветер", "kind": "pool"},
			{"id": "source-south", "name": "Южный мост", "kind": "pool"}, {"id": "pool-video", "name": "Видео", "kind": "pool"},
		}
		for _, s := range demoMihomoServers {
			targets = append(targets, object{"id": s.target, "name": s.name, "kind": "server", "country": s.country, "sources": []string{s.source}})
		}
		return object{"active": true, "guard_ready": true, "controller_ready": true, "scope": "mihomo", "default_service_target": "pool-all", "service_auto_default": true,
			"active_exit": exitLabel,
			"targets":     targets,
			"services": []object{
				card("claude", "Claude / Anthropic", "srv-nl", server, "domain:claude.ai", "domain:anthropic.com"),
				card("openai", "ChatGPT / OpenAI", "srv-nl", server, "domain:chatgpt.com", "domain:openai.com"),
				card("ai", "AI", "srv-nl", server, "domain:perplexity.ai", "domain:gemini.google.com"),
				card("googleai", "Google для AI", "srv-nl", server, "domain:accounts.google.com", "domain:recaptcha.net"),
				card("analytics", "Аналитика и диагностика", "srv-nl", server, "full:api3.siftscience.com"),
				card("youtube", "YouTube", "pool-all", server, "domain:youtube.com"),
				card("telegram", "Telegram", "pool-all", server, "domain:telegram.org"),
				card("discord", "Discord", "pool-all", server, "domain:discord.com"),
				card("github", "GitHub", "pool-all", server, "domain:github.com"),
				card("spotify", "Spotify", "pool-all", server, "domain:spotify.com"),
				card("netflix", "Netflix", "pool-all", server, "domain:netflix.com"),
				card("twitch", "Twitch", "pool-all", server, "domain:twitch.tv"),
				card("steam", "Steam", "direct", object{"kind": "direct"}, "domain:steampowered.com"),
				// A card the owner described.
				object{"id": "custom-0a1b2c3d", "name": "Рабочий портал", "custom": true, "domains": []string{"domain:portal.example.com", "full:files.example.net"},
					"networks": []string{"203.0.113.0/24"}, "target": "srv-de", "blocked": false,
					"current_route": object{"kind": "server", "name": "Франкфурт", "country": "DE", "source": "Северный ветер"}},
			}}, true
	case "/api/custom-services":
		return object{"limit": 30, "services": []object{{"id": "custom-0a1b2c3d", "name": "Рабочий портал", "addresses": []string{"portal.example.com", "full:files.example.net", "203.0.113.0/24"}}}}, true
	case "/api/kill-switch":
		return object{"enabled": true, "services": object{}}, true
	case "/api/service-routes/claude-api-firewall":
		return object{"available": true, "installed": true, "ready": true}, true
	case "/api/routing/blocklist":
		return object{"enabled": false, "mode": "protected", "protected_fallback": true, "source": "Re:filter", "domains": 81234, "prefixes": 12345,
			"updated_at": now.Add(-36 * time.Hour).Format(time.RFC3339)}, true
	case "/api/routing/service-lists":
		return object{"enabled": true, "ready": true, "updating": false, "source": "v2fly/domain-list-community", "sources": 14, "domains": 4821, "voice_prefixes": 36,
			"updated_at": now.Add(-5 * time.Hour).Format(time.RFC3339), "checked_at": now.Add(-5 * time.Hour).Format(time.RFC3339),
			"next_check_at": now.Add(19 * time.Hour).Format(time.RFC3339), "shared_dependencies": ""}, true
	case "/api/components":
		return object{"supported": false, "settings_supported": true, "reason": "нужен установленный XKeen с активным Xray", "architecture": "arm64", "xkeen_version": "2.1 Stable",
			"mode": "Hybrid", "core": "mihomo", "router_time": now.Format(time.RFC3339), "geodata": object{"sources": []string{}, "auto": false, "day": -1, "hour": 4, "minute": 0},
			"sources": []object{}, "backups": []object{}, "notes": []string{}, "settings": demoMihomoSettings()}, true
	case "/api/dns":
		return object{"mode": "router", "foreign": false, "fake": object{"available": true, "enabled": true, "active": true}, "presets": []object{
			{"id": "cloudflare", "name": "Cloudflare", "servers": []string{"https://1.1.1.1/dns-query", "https://1.0.0.1/dns-query"}},
			{"id": "google", "name": "Google", "servers": []string{"https://8.8.8.8/dns-query", "https://8.8.4.4/dns-query"}},
			{"id": "quad9", "name": "Quad9", "servers": []string{"https://9.9.9.9/dns-query", "https://149.112.112.112/dns-query"}},
			{"id": "adguard", "name": "AdGuard", "servers": []string{"https://94.140.14.14/dns-query", "https://94.140.15.15/dns-query"}}}}, true
	case "/api/components/refilter":
		// Departs from the recommended setting, to show how that looks.
		return object{"supported": true, "auto": false, "busy": false, "checked_at": now.Add(-3 * time.Hour).Format(time.RFC3339), "updated_at": now.Add(-27 * time.Hour).Format(time.RFC3339),
			"version": "21112026", "files_changed_at": now.Add(-27 * time.Hour).Format(time.RFC3339)}, true
	case "/api/components/mihomo":
		return object{"supported": true, "installed": "v1.19.34", "latest": "v1.19.35", "checked_at": now.Add(-2 * time.Hour).Format(time.RFC3339), "staged": false, "busy": false}, true
	case "/api/components/mihomo/versions":
		return object{"versions": []string{"v1.19.35", "v1.19.34", "v1.19.33", "v1.19.32", "v1.19.31", "v1.19.30"}}, true
	case "/api/multipools":
		return object{"pools": []object{{"id": "pool-video", "name": "Видео", "source_ids": []string{"north"}, "countries": []string{"NL", "SE"}, "member_count": 2}},
			"scopes": []object{
				{"id": "pool-all", "name": "Все локации", "kind": "all", "member_count": len(demoAllMembers), "limit": 8, "eligible_count": 9, "server_ids": demoAllMembers},
				{"id": "country-SE", "name": "Швеция", "kind": "country", "country": "SE", "member_count": 1, "server_ids": []int{0}},
				{"id": "country-NL", "name": "Нидерланды", "kind": "country", "country": "NL", "member_count": 2, "server_ids": []int{2, 5}},
				{"id": "country-DE", "name": "Германия", "kind": "country", "country": "DE", "member_count": 2, "server_ids": []int{3, 6}},
				{"id": "source-north", "name": "Северный ветер", "kind": "source", "member_count": 5, "server_ids": []int{0, 1, 2, 3, 4}},
				{"id": "source-south", "name": "Южный мост", "kind": "source", "member_count": 5, "server_ids": []int{5, 6, 7, 8, 9}},
				{"id": "pool-video", "name": "Видео", "kind": "custom", "member_count": 2, "server_ids": []int{0, 2}}}}, true
	case "/api/account":
		return object{"username": "admin", "recovery_codes_left": 8, "passkeys": 2, "remember": true}, true
	case "/api/overview":
		check := func(ms int) object { return object{"state": "ok", "ms": ms, "checked_at": now.Format(time.RFC3339)} }
		return object{"main": object{"name": "Стокгольм", "country": "SE", "source": "Северный ветер", "pool": "Все локации", "check": check(41)},
			"proxy_server": object{"name": "Амстердам", "country": "NL", "source": "Северный ветер", "pool": "Совместимые с прокси", "check": check(52)},
			"proxy":        object{"label": exitLabel, "via": check(118), "direct": check(37)}}, true
	case "/api/kill-switch/events":
		return object{"events": []object{}}, true
	case "/api/exclusions":
		return object{"entries": []object{{"id": "demo-bank", "type": "domain", "value": "domain:bank.example.com", "comment": "Банк — напрямую"},
			{"id": "demo-pattern", "type": "pattern", "value": "pattern:*.shop.example.com", "comment": "Магазин и его поддомены"},
			{"id": "demo-network", "type": "ip", "value": "192.0.2.0/24", "comment": "Пример подсети", "disabled": true}}, "covered": object{}}, true
	}
	return nil, false
}
