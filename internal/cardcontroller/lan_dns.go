package cardcontroller

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xkeen-panel/installer"
	"xkeen-panel/internal/landns"
)

// Opt-in, paired with the LAN-only redirect in installer/lan-dns-redirect.sh.
// The router's resolver and the VPN's own bootstrap lookups stay untouched.
const lanDNSKey = "x-xkeen-panel-lan-dns"
const lanDNSPort = 11553

type lanDNSRuntime struct {
	listening             atomic.Bool
	remote, local, failed atomic.Uint64
	server                atomic.Pointer[landns.Server]
	real                  atomic.Pointer[landns.Server] // the core's own questions

	stats   dnsStats
	journal dnsJournal
}
type lanDNSStatus struct {
	Listening bool        `json:"listening"`
	Encrypted uint64      `json:"encrypted"`
	Local     uint64      `json:"local"`
	Failed    uint64      `json:"failed"`
	Load      landns.Load `json:"load"`
	Counts    dnsCounts   `json:"counts"`
}

func (r *lanDNSRuntime) status(doc map[string]interface{}) *lanDNSStatus {
	if doc[lanDNSKey] == nil && !r.listening.Load() {
		return nil
	}
	v := &lanDNSStatus{Listening: r.listening.Load(), Encrypted: r.remote.Load(), Local: r.local.Load(), Failed: r.failed.Load(), Counts: r.stats.snapshot()}
	if server := r.server.Load(); server != nil {
		v.Load = server.Load()
	}
	return v
}

type lanDNSRule struct {
	group, description string
	target             string
	match              func(string) bool
}
type dnsClient struct {
	client *http.Client
	path   dnsPath
}

type lanDNSPlan struct {
	fallback  string
	cache     landns.Cache
	rules     []lanDNSRule
	clients   map[string]*http.Client
	paths     map[string]dnsPath
	localName string
	devices   map[string]dnsClient // own proxy card -> its encrypted DNS
	fake      int                  // slice of service addresses in use, or -1
}

func (p *lanDNSPlan) close() {
	for _, c := range p.clients {
		c.CloseIdleConnections()
	}
	for _, d := range p.devices {
		d.client.CloseIdleConnections()
	}
}

const dnsLocal = "DIRECT"

var routerServiceName = regexp.MustCompile(`^[0-9a-f]{24}\.(netcraze|keenetic)\.io$`)

// routerName recognizes the names under which the firmware serves its own
// pages: the short one, the certificate name it redirects to, and the address
// the owner registered (the parent of the panel's own name).
func routerName(host, panel string) bool {
	switch host {
	case "my.keenetic.net", "my.netcraze.net":
		return true
	}
	if _, own, found := strings.Cut(panel, "."); found && strings.Count(own, ".") >= 2 && host == own {
		return true
	}
	return routerServiceName.MatchString(host)
}

// lanAddress replaces, in an answer about the router itself, an address of
// another of its interfaces with the one in the home network. The firmware
// answers with a service address outside every private range; connections of
// a device behind the VPN to it are taken by the VPN and never arrive.
func lanAddress(reply []byte, own func() ([]netip.Addr, netip.Addr)) []byte {
	addrs, home := own()
	if !home.Is4() {
		return reply
	}
	return landns.MapAddresses(reply, func(a netip.Addr) netip.Addr {
		if a.Is4() && a != home && slices.Contains(addrs, a) {
			return home
		}
		return a
	})
}

// interfaceAddresses lists the router's own addresses and its IPv4 address on
// the home interface.
func interfaceAddresses(iface string) ([]netip.Addr, netip.Addr) {
	var own []netip.Addr
	var home netip.Addr
	parse := func(list []net.Addr) (out []netip.Addr) {
		for _, a := range list {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, p.Addr().Unmap())
			}
		}
		return
	}
	if list, err := net.InterfaceAddrs(); err == nil {
		own = parse(list)
	}
	if nic, err := net.InterfaceByName(iface); err == nil {
		if list, err := nic.Addrs(); err == nil {
			for _, a := range parse(list) {
				if a.Is4() && a.IsPrivate() {
					home = a
					break
				}
			}
		}
	}
	return own, home
}

func localDNSName(host, panel string) bool {
	if host == "" || !strings.Contains(host, ".") || host == panel {
		return true
	}
	switch host {
	case "my.keenetic.ru", "my.netcraze.ru", "my.netcraze.link":
		return true
	}
	if routerName(host, panel) {
		return true
	}
	for _, zone := range []string{"local", "lan", "home.arpa", "localhost", "10.in-addr.arpa", "168.192.in-addr.arpa", "127.in-addr.arpa", "254.169.in-addr.arpa", "d.f.ip6.arpa", "c.f.ip6.arpa", "8.e.f.ip6.arpa", "9.e.f.ip6.arpa", "a.e.f.ip6.arpa", "b.e.f.ip6.arpa"} {
		if host == zone || strings.HasSuffix(host, "."+zone) {
			return true
		}
	}
	if reverse, ok := strings.CutSuffix(host, ".172.in-addr.arpa"); ok {
		octets := strings.Split(reverse, ".")
		s := octets[len(octets)-1]
		return len(s) == 2 && s >= "16" && s <= "31" && s[1] >= '0' && s[1] <= '9'
	}
	return false
}

func (d *lanDNSPlan) target(host string) string {
	return d.first(host).target
}

// A generated rule can use a service's own worker or inherit the default.
// Never substitute a random reachable worker or a VPN-only reserve on error.
func (p profile) dnsHop(group string) (string, bool) {
	if group == exclusionVPNGroup {
		key := p.assigned[defaultID]
		for _, raw := range list(p.doc["proxy-groups"]) {
			g := object(raw)
			if str(g["name"]) == group && str(g["type"]) == "select" {
				if members := namesOf(g["proxies"]); len(members) == 1 && validHash(key) && p.endpointName(key, members[0]) && !strings.HasPrefix(members[0], ispNodePrefix) {
					return members[0], false
				}
				break
			}
		}
		return "", false
	}
	if group == dnsLocal || group == cardPrefix+"direct" {
		return dnsLocal, false
	}
	id, ok := strings.CutPrefix(group, cardPrefix)
	if !ok {
		return "", false
	}
	id = strings.TrimSuffix(id, "-inherited")
	if !knownCard(id) && id != defaultID {
		return "", false
	}
	var selected string
	for _, raw := range list(p.doc["proxy-groups"]) {
		g := object(raw)
		if str(g["name"]) == group && g["type"] == "select" {
			if members := namesOf(g["proxies"]); len(members) == 1 {
				selected = members[0]
			}
			break
		}
	}
	if selected == "DIRECT" && p.assigned[id] == directTarget {
		return dnsLocal, false
	}
	key := p.assigned[id]
	if key == "" {
		key = p.assigned[defaultID]
	}
	if !validHash(key) || p.switching != nil {
		return "", false
	}
	primary := p.routePrimary(id, selected)
	hop := p.firstHop(primary)
	if !p.endpointName(key, hop) {
		return "", false
	}
	if p.ispCovers(id) {
		if !p.isp.Configured() || p.isp.Generation == "" || primary != ispTag(ispNodePrefix, p.isp.Generation, hop) {
			return "", false
		}
		return hop, true
	}
	if primary != hop {
		return "", false
	}
	return hop, false
}

// Cache domain data separately from transports. Merely changing a pool must
// not reparse GeoSite or keep a connection to a previous exit alive.
type lanDNSAssets struct {
	geoInfo os.FileInfo
	geo     map[string]func(string) bool
	sets    map[string]map[string]bool
}

func (a *lanDNSAssets) category(path, category string) func(string) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	if !sameDNSFile(st, a.geoInfo) {
		a.geoInfo = st
		a.geo = map[string]func(string) bool{}
	}
	if fn, found := a.geo[category]; found {
		return fn
	}
	var fn func(string) bool
	if category == "category-ru" || category == "private" {
		fn, err = loadDirectGeoSite(path, category)
	} else {
		// Other categories are only projected for protected cards. They must
		// never grant an extra DIRECT exception or load arbitrary external files.
		if !validServiceDomain(category) || len(category) > 64 || len(a.geo) >= 32 {
			return nil
		}
		fn, err = readGeoNames(path, category)
	}
	if err != nil {
		return nil
	}
	a.geo[category] = fn
	return fn
}
func (a *lanDNSAssets) serviceDomains(dir string, info serviceListsCache) (map[string]map[string]bool, error) {
	active := map[string]map[string]bool{}
	sets := map[string]map[string]bool{}
	if info.Enabled {
		for id, file := range info.Files {
			if serviceListBehavior(id) != "domain" {
				continue
			}
			name := serviceProviderName(id)
			key := refilterPath(name, file.Hash)
			set := a.sets[key]
			if set == nil {
				path := filepath.Join(dir, key)
				st, err := os.Lstat(path)
				if err != nil || !st.Mode().IsRegular() || st.Size() > serviceListMaxBytes {
					return nil, errLANDoH
				}
				b, err := os.ReadFile(path)
				if err != nil || serviceListDigest(b) != file.Hash {
					return nil, errLANDoH
				}
				set = make(map[string]bool, file.Count)
				for line := range strings.Lines(string(b)) {
					set[strings.TrimSpace(line)] = true
				}
			}
			active[key], sets[name] = set, set
		}
	}
	a.sets = active
	return sets, nil
}
func inDNSSet(host string, set map[string]bool) bool {
	if set[host] {
		return true
	}
	for host != "" {
		if set["+."+host] {
			return true
		}
		_, host, _ = strings.Cut(host, ".")
	}
	return false
}

func (a *lanDNSAssets) compile(dir string, p profile) (*lanDNSPlan, error) {
	info, err := readServiceLists(p.doc)
	if err != nil {
		return nil, err
	}
	sets, err := a.serviceDomains(dir, info)
	if err != nil {
		return nil, err
	}
	plan := &lanDNSPlan{clients: map[string]*http.Client{}, paths: map[string]dnsPath{}, fake: -1}
	if state, usable := readFakeDNS(p.doc); usable && !state.Off && ownFakeSection(p.doc) {
		plan.fake = state.Slice
	}
	cfg := object(p.doc[lanDNSKey])
	if h := str(cfg["panel"]); validServiceDomain(h) && strings.Contains(h, ".") {
		plan.localName = h
	}
	byHop := map[string]*http.Client{}
	targets := map[string]string{}
	routes := p.routeListeners()
	route := func(tag string) string {
		if target, found := targets[tag]; found {
			return target
		}
		hop, proxy := p.dnsHop(tag)
		if hop == dnsLocal {
			targets[tag] = dnsLocal
			return dnsLocal
		}
		if hop == "" {
			targets[tag] = ""
			return ""
		}
		var isp *ISPSettings
		key := hop
		if proxy {
			isp = &p.isp
			key = ispTag(ispNodePrefix, p.isp.Generation, hop)
		}
		client := byHop[key]
		if client == nil {
			client, err = newLANDoH(routes[hop], isp)
			if err != nil {
				targets[tag] = ""
				return ""
			}
			byHop[key] = client
		}
		plan.clients[tag] = client
		kind := landns.VPN
		if proxy {
			kind = landns.Proxy
		}
		plan.paths[tag] = dnsPath{key, kind}
		targets[tag] = tag
		return tag
	}
	plan.devices = map[string]dnsClient{}
	for _, card := range p.devices.cards() {
		if d, ok := p.deviceDNS(card, routes); ok {
			plan.devices[card] = d
		}
	}
	plan.fallback = route(cardPrefix + defaultID)
	plan.rules = (domainIndex{assets: a, dir: dir, sets: sets}).project(namesOf(p.doc["rules"]), route)
	return plan, nil
}

func sameDNSFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.ModTime() == b.ModTime() && a.Size() == b.Size()
}

// This resolver is used only for local zones and explicit direct rules.
// The firewall redirects PREROUTING on the LAN bridge, never local OUTPUT.
// routerFailure tells silence from a refusal, so the log names the cause.
func routerFailure(err error) error {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errLANDoH
}

// The firmware asks its own servers one after another, half a second apart, and
// says «no such name» only after the last of them; it gives up after 7 seconds.
// Leaving earlier took a working router for a silent one and made devices ask
// again. A question is repeated once, because a packet may be lost while the
// firmware reloads its DNS, but not before that «no» normally comes: for the
// firmware a repeated question is one more search.
var (
	routerPatience = 7500 * time.Millisecond
	routerRepeat   = 3500 * time.Millisecond
)

func askRouter(ctx context.Context, request []byte) ([]byte, error) {
	dial, until := net.Dialer{Timeout: time.Second}, time.Now().Add(routerPatience)
	for _, network := range []string{"udp", "tcp"} {
		conn, err := dial.DialContext(ctx, network, routerDNS)
		if err != nil {
			return nil, errLANDoH
		}
		defer conn.Close()
		_ = conn.SetDeadline(until)
		if network == "tcp" {
			msg := binary.BigEndian.AppendUint16(nil, uint16(len(request)))
			if _, err = conn.Write(append(msg, request...)); err != nil {
				return nil, errLANDoH
			}
			if _, err = io.ReadFull(conn, msg); err != nil {
				return nil, routerFailure(err)
			}
			answer := make([]byte, int(binary.BigEndian.Uint16(msg)))
			_, err = io.ReadFull(conn, answer)
			return answer, err
		}
		n, answer := 0, make([]byte, 4096)
		for _, limit := range []time.Time{time.Now().Add(routerRepeat), until} {
			if _, err = conn.Write(request); err != nil {
				return nil, errLANDoH
			}
			_ = conn.SetReadDeadline(limit)
			if n, err = conn.Read(answer); !errors.Is(err, os.ErrDeadlineExceeded) {
				break
			}
		}
		if err != nil || n < 12 {
			return nil, routerFailure(err)
		}
		if answer[2]&2 == 0 {
			return answer[:n], nil
		}
	}
	return nil, errLANDoH
}

type lanDNSResolver struct {
	mu     sync.Mutex
	reader *Controller
	iface  string
	assets lanDNSAssets
	plan   *lanDNSPlan
	file   os.FileInfo
	fake   *fakeTable
	device func(netip.Addr) (card string, ok bool)
	own    func() ([]netip.Addr, netip.Addr) // nil reads the interfaces
}

func (r *lanDNSResolver) addresses() ([]netip.Addr, netip.Addr) {
	if r.own != nil {
		return r.own()
	}
	return interfaceAddresses(r.iface)
}

func (r *lanDNSResolver) current() (*lanDNSPlan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, err := os.Lstat(r.reader.path)
	if err != nil {
		return nil, errLANDoH
	}
	if sameDNSFile(st, r.file) {
		return r.plan, nil
	}
	if r.plan != nil {
		r.plan.close()
		r.plan = nil
		r.file = nil
	}
	p, err := r.reader.read()
	if err != nil || str(object(p.doc[lanDNSKey])["interface"]) != r.iface {
		return nil, errLANDoH
	}
	plan, err := r.assets.compile(filepath.Dir(r.reader.path), p)
	if err != nil {
		return nil, err
	}
	r.plan, r.file = plan, st
	return plan, nil
}

type dnsPath struct {
	key  string
	kind landns.Kind
}

// route answers the devices: names that go through the VPN or the proxy get a
// service address while those can be trusted.
func (r *lanDNSResolver) route(name string) landns.Route { return r.routeFor(name, netip.Addr{}) }

func (r *lanDNSResolver) routeFor(name string, client netip.Addr) landns.Route {
	real, plan := r.plannedRoute(name)
	if r.device != nil && plan != nil && real.Kind != landns.Local {
		card, ruled := r.device(client)
		if !ruled {
			return landns.Route{Label: "Свой прокси устройства"}
		}
		if card != "" {
			// Its own proxy answers whatever state the common route is in.
			real = landns.Route{Label: "Свой прокси устройства"}
			if d, ok := plan.devices[card]; ok {
				real = landns.Route{Cache: &plan.cache, Kind: d.path.kind, Key: d.path.key, Label: real.Label,
					Resolve: func(ctx context.Context, _ string, wire []byte) ([]byte, error) {
						return queryLANDoH(ctx, d.client, wire)
					}}
			}
		}
	}
	if r.fake == nil || plan == nil || plan.fake < 0 || !fakeSuitable(name) || !r.fake.usable(plan.fake) {
		return real
	}
	return withFake(r.fake, plan.fake, real)
}

// withFake tries a service address first and keeps the route's own answer for
// every other case. The accounting and the path stay those of the card.
func withFake(table *fakeTable, slice int, real landns.Route) landns.Route {
	if real.Resolve == nil || real.Kind != landns.VPN && real.Kind != landns.Proxy {
		return real
	}
	// The cache belongs to real addresses; a service address must not outlive
	// the core's table.
	route, resolve := real, real.Resolve
	route.Cache = nil
	route.Resolve = func(ctx context.Context, name string, wire []byte) ([]byte, error) {
		if reply, err := table.answer(ctx, slice, name, wire); err == nil {
			return reply, nil
		}
		if real.Cache == nil {
			return resolve(ctx, name, wire)
		}
		if hit := real.Cache.Get(real.Key, wire, time.Now()); hit != nil {
			return hit, nil
		}
		reply, err := resolve(ctx, name, wire)
		if err == nil && ctx.Err() == nil {
			real.Cache.Put(real.Key, wire, reply, time.Now())
		}
		return reply, err
	}
	return route
}

// realRoute answers the core: always the real address, through the same card.
func (r *lanDNSResolver) realRoute(name string) landns.Route {
	route, _ := r.plannedRoute(name)
	return route
}

// ownServiceRecord recognizes a browser's question for an HTTPS record of the
// panel's or the router's own address, also in its form for another port:
// _8443._https.<name>. There is none, and the firmware would look for it at
// public servers, which refuse after several seconds.
func ownServiceRecord(name, panel string, wire []byte) (end int, ok bool) {
	kind, end, ok := questionType(wire)
	if !ok || kind != 64 && kind != 65 {
		return 0, false
	}
	for strings.HasPrefix(name, "_") {
		_, name, _ = strings.Cut(name, ".")
	}
	return end, name != "" && (name == panel || routerName(name, panel))
}

// localRoute asks the router's own DNS.
func (r *lanDNSResolver) localRoute(plan *lanDNSPlan) landns.Route {
	return landns.Route{Cache: &plan.cache, Kind: landns.Local, Key: dnsLocal, Resolve: func(ctx context.Context, name string, wire []byte) ([]byte, error) {
		if end, ok := ownServiceRecord(name, plan.localName, wire); ok {
			return emptyAnswer(wire, end), nil
		}
		reply, err := askRouter(ctx, wire)
		if err == nil && routerName(name, plan.localName) {
			reply = lanAddress(reply, r.addresses)
		}
		return reply, err
	}}
}

func (r *lanDNSResolver) plannedRoute(name string) (landns.Route, *lanDNSPlan) {
	plan, err := r.current()
	if err != nil {
		return landns.Route{}, nil
	}
	tag := plan.target(name)
	if tag == dnsLocal {
		return r.localRoute(plan), plan
	}
	label := strings.TrimSuffix(strings.TrimPrefix(tag, cardPrefix), "-inherited")
	client, path := plan.clients[tag], plan.paths[tag]
	if client == nil {
		return landns.Route{Label: label}, plan
	}
	return landns.Route{Cache: &plan.cache, Kind: path.kind, Key: path.key, Label: label, Resolve: func(ctx context.Context, _ string, wire []byte) ([]byte, error) {
		return queryLANDoH(ctx, client, wire)
	}}, plan
}

// RunLANDNS is opt-in. Invalid input or a port conflict must not take down
// management. No listening socket is opened by a standard installation.
func (c *Controller) RunLANDNS(ctx context.Context) {
	reader := &Controller{path: c.path, http: c.http}
	p, err := reader.read()
	if err != nil {
		return
	}
	cfg := object(p.doc[lanDNSKey])
	iface := str(cfg["interface"])
	if cfg["version"] != 1 || !regexp.MustCompile("^br[0-9]{1,3}$").MatchString(iface) {
		return
	}
	r := &lanDNSResolver{reader: reader, iface: iface, fake: &c.fakeDNS, device: c.deviceCard}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.plan != nil {
			r.plan.close()
		}
	}()
	// The core asks the panel for real addresses on loopback only. Service
	// addresses are not issued without it: UDP would have no address to use.
	if local, err := landns.ListenLocal(ctx, fakePanelPort, landns.Policy{Plan: r.realRoute}); err == nil {
		defer local.Close()
		c.lanDNS.real.Store(local)
		var moves sync.WaitGroup
		moves.Go(func() { c.runFakeDNS(ctx) })
		defer moves.Wait()
	} else if _, usable := readFakeDNS(p.doc); usable {
		c.panelLog("Служебные адреса DNS не включены: порт %d занят. Сайты открываются по настоящим адресам через тот же маршрут", fakePanelPort)
	}
	for ctx.Err() == nil {
		server, err := landns.Listen(ctx, iface, lanDNSPort, nil, landns.Policy{PlanFor: r.routeFor, Observe: c.lanDNS.observe, Journal: c.lanDNS.journal.add})
		if err == nil {
			c.lanDNS.server.Store(server)

			c.lanDNS.listening.Store(true)
			watch, stop := context.WithCancel(ctx)
			go func() { <-server.Done(); stop() }()
			// The listener answers already: only now may the rules move to it.
			if changed, err := installer.UpgradeLANHook(watch, iface); err != nil {
				c.panelLog("Перехват DNS. Новая версия не установлена, работает прежняя: %v", err)
			} else if changed {
				c.panelLog("Перехват DNS обновлён: вопросы по TCP к адресу роутера тоже идут через панель")
			}
			installer.WatchLANDNS(watch, iface, func(family string, ok bool) {
				if ok {
					c.panelLog("DNS %s. Восстановлено перенаправление UDP/53 после изменения сетевых правил", family)
				} else {
					c.panelLog("DNS %s. Не удалось восстановить UDP/53. Проверьте порядок правил и наличие защитных блокировок", family)
				}
			})
			c.lanDNS.listening.Store(false)
			c.lanDNS.server.Store(nil)

			stop()
			server.Close()
			if ctx.Err() == nil {
				c.panelLog("Служба DNS прервана. Повторный запуск через 5 с")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
