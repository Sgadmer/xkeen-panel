package cardcontroller

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/xkeen"
)

// The request is a name, never a URL to fetch. Only return a coarse exit
// and start time from a live flow. Do not include client or endpoint data.
type RouteInspection struct {
	Domain     string     `json:"domain"`
	Service    string     `json:"service"`
	Rule       string     `json:"rule"`
	Route      string     `json:"route"`
	DNS        string     `json:"dns"`
	Protection string     `json:"protection"`
	UDP        string     `json:"udp"`
	Observed   string     `json:"observed,omitempty"`
	Started    *time.Time `json:"started,omitempty"`
}

func inspectName(host string) string {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if _, err := netip.ParseAddr(h); err == nil || !validServiceDomain(h) || !strings.Contains(h, ".") {
		return ""
	}
	return h
}

func (c *Controller) InspectRoute(ctx context.Context, host string) (RouteInspection, error) {
	h := inspectName(host)
	if h == "" {
		return RouteInspection{}, errors.New("укажите доменное имя без протокола, пути или порта")
	}
	st, err := os.Lstat(c.path)
	if err != nil {
		return RouteInspection{}, err
	}
	p, err := c.read()
	if err != nil {
		return RouteInspection{}, err
	}
	policy, err := readKillSwitch(p.doc)
	if err != nil {
		return RouteInspection{}, err
	}
	plan, err := (&lanDNSAssets{}).compile(filepath.Dir(c.path), p)
	if err != nil {
		return RouteInspection{}, err
	}
	defer plan.close()
	r := plan.first(h)
	id := strings.TrimSuffix(strings.TrimPrefix(r.group, cardPrefix), "-inherited")
	data := RouteInspection{Domain: h, Rule: r.description, Service: "Неопознанный трафик", Route: "Нет подтверждённого маршрута", DNS: "Нет защищённого обработчика", UDP: "Ограничение не подтверждено", Protection: "Не применяется"}
	if knownCard(id) {
		data.Service = serviceTitle(id)
	}
	rules := namesOf(p.doc["rules"])
	if slices.Contains(rules, datagramGuards()[0]) && slices.Contains(rules, datagramGuards()[1]) {
		data.UDP = "Запрет в правилах Mihomo"
	}
	if r.target == dnsLocal {
		if r.group == dnsLocal || r.group == cardPrefix+"direct" {
			data.Service = "Прямое исключение"
		}
		if localDNSName(h, plan.localName) {
			data.Service = "Локальная сеть"
			data.UDP = "Локальное назначение"
		}
		data.Route = "Напрямую"
		data.DNS = "DNS роутера"
	} else if id == defaultID || knownCard(id) {
		data.Protection = "Выключен"
		if policy.Protects(id) {
			data.Protection = "Включён"
		}
		key := p.assigned[id]
		if key == "" {
			key = p.assigned[defaultID]
		}
		label := ""
		if pool := p.pool(key); pool != nil {
			label = journalLabel(pool.Name)
		} else if c.catalog != nil {
			for _, s := range c.catalog() {
				if xkeen.ServiceTargetID(s) == key {
					label = journalLabel(s.Name)
					break
				}
			}
		}
		data.Route = "VPN"
		if label != "" {
			data.Route += " (" + label + ")"
		}
		if p.ispCovers(id) {
			data.Route += " → прокси"
		}
		if plan.paths[r.target].kind == landns.Proxy {
			data.DNS = "DoH через VPN и прокси"
		} else if plan.paths[r.target].kind == landns.VPN {
			data.DNS = "DoH через VPN"
		}
		if r.target == "" {
			data.Route += " · путь не подтверждён"
			data.DNS = "Запрос заблокирован"
		}
	} else if strings.Contains(strings.ToLower(r.group), "reject") {
		data.Route = "Блокировка"
		data.DNS = "Запрос заблокирован"
	}
	if p.doc[lanDNSKey] == nil {
		data.DNS = "Перехват DNS панели не настроен"
	}
	var active struct{ Connections []connectionTracker }
	if p.api.request(ctx, "GET", "/connections", nil, &active) == nil {
		for _, flow := range active.Connections {
			source, e := netip.ParseAddr(flow.Metadata.SourceIP)
			if e != nil || !source.IsPrivate() || source.IsLoopback() || flow.Start.IsZero() || len(flow.Chains) == 0 {
				continue
			}
			name := flow.Metadata.SniffHost
			if name == "" {
				name = flow.Metadata.Host
			}
			if inspectName(name) != h || data.Started != nil && !flow.Start.After(*data.Started) {
				continue
			}
			leaf := flow.Chains[0]
			var actual string
			switch {
			case leaf == "DIRECT":
				actual = "Напрямую"
			case strings.HasPrefix(leaf, ispNodePrefix):
				actual = "VPN + Proxy"
			case strings.HasPrefix(leaf, nodePrefix):
				actual = "VPN"
			default:
				continue
			}
			data.Observed = actual
			data.Started = &flow.Start
		}
	}
	after, _ := os.Lstat(c.path)
	if !sameDNSFile(st, after) {
		return RouteInspection{}, errors.New("правила изменились во время проверки")
	}
	return data, nil
}
