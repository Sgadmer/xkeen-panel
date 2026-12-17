package cardcontroller

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xkeen-panel/installer"
	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/xkeen"
)

// Opt-in, paired with the LAN-only redirect in installer/lan-dns-redirect.sh.
// The router's resolver and the VPN's own bootstrap lookups stay untouched.
const lanDNSKey = "x-xkeen-panel-lan-dns"
const lanDNSPort = 11553

type lanDNSRuntime struct {
	listening             atomic.Bool
	remote, local, failed atomic.Uint64
	server                atomic.Pointer[landns.Server]

	stats dnsStats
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
	target string
	match  func(string) bool
}
type lanDNSPlan struct {
	cache     landns.Cache
	rules     []lanDNSRule
	clients   map[string]*http.Client
	paths     map[string]dnsPath
	localName string
}

func (p *lanDNSPlan) close() {
	for _, c := range p.clients {
		c.CloseIdleConnections()
	}
}

const dnsLocal = "DIRECT"

func localDNSName(host, panel string) bool {
	if host == "" || !strings.Contains(host, ".") || host == panel {
		return true
	}
	switch host {
	case "my.keenetic.net", "my.keenetic.ru", "my.netcraze.ru", "my.netcraze.link":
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
	if localDNSName(host, d.localName) {
		return dnsLocal
	}
	for _, r := range d.rules {
		if r.match(host) {
			return r.target
		}
	}
	return cardPrefix + defaultID
}

// A generated rule can use a service's own worker or inherit the default.
// Never substitute a random reachable worker or a VPN-only reserve on error.
func (p profile) dnsHop(group string) (string, bool) {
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
	fn, err := loadDirectGeoSite(path, category)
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
	plan := &lanDNSPlan{clients: map[string]*http.Client{}, paths: map[string]dnsPath{}}
	cfg := object(p.doc[lanDNSKey])
	if h := str(cfg["panel"]); validServiceDomain(h) && strings.Contains(h, ".") {
		plan.localName = h
	}
	byHop := map[string]*http.Client{}
	targets := map[string]string{}
	proxies := map[string]map[string]interface{}{}
	for _, v := range list(p.doc["proxies"]) {
		node := object(v)
		proxies[str(node["name"])] = node
	}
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
			client, err = newLANDoH(proxies[hop], isp)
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
	route(cardPrefix + defaultID)
	for _, rule := range namesOf(p.doc["rules"]) {
		fields, end := targetPart(rule)
		if fields[0] == "MATCH" {
			break
		}
		if end != 2 {
			continue
		}
		tag, value := fields[end], strings.ToLower(fields[1])
		if strings.HasPrefix(tag, cardPrefix+"guard-") || tag == cardPrefix+"reject" {
			continue
		}
		var fn func(string) bool
		switch fields[0] {
		case "DOMAIN":
			fn = func(h string) bool { return h == value }
		case "DOMAIN-SUFFIX":
			fn = func(h string) bool { return h == value || strings.HasSuffix(h, "."+value) }
		case "DOMAIN-REGEX":
			if _, ok := xkeen.PatternFromRegex(fields[1]); ok {
				if re, e := regexp.Compile(fields[1]); e == nil {
					fn = re.MatchString
				}
			}
		case "RULE-SET":
			if set := sets[fields[1]]; set != nil {
				fn = func(h string) bool { return inDNSSet(h, set) }
			}
		case "GEOSITE":
			if (tag == dnsLocal || tag == cardPrefix+"direct") && (value == "category-ru" || value == "private") {
				fn = a.category(filepath.Join(dir, "GeoSite.dat"), value)
			}
		}
		if fn != nil {
			plan.rules = append(plan.rules, lanDNSRule{route(tag), fn})
		}
	}
	return plan, nil
}

func sameDNSFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.ModTime() == b.ModTime() && a.Size() == b.Size()
}

// This resolver is used only for local zones and explicit direct rules.
// The firewall redirects PREROUTING on the LAN bridge, never local OUTPUT.
func askRouter(ctx context.Context, request []byte) ([]byte, error) {
	dial := net.Dialer{Timeout: time.Second}
	for _, network := range []string{"udp", "tcp"} {
		conn, err := dial.DialContext(ctx, network, "127.0.0.1:53")
		if err != nil {
			return nil, errLANDoH
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2500 * time.Millisecond))
		if network == "tcp" {
			msg := binary.BigEndian.AppendUint16(nil, uint16(len(request)))
			if _, err = conn.Write(append(msg, request...)); err != nil {
				return nil, errLANDoH
			}
			if _, err = io.ReadFull(conn, msg); err != nil {
				return nil, errLANDoH
			}
			answer := make([]byte, int(binary.BigEndian.Uint16(msg)))
			_, err = io.ReadFull(conn, answer)
			return answer, err
		}
		if _, err = conn.Write(request); err != nil {
			return nil, errLANDoH
		}
		answer := make([]byte, 4096)
		n, err := conn.Read(answer)
		if err != nil || n < 12 {
			return nil, errLANDoH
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

func (r *lanDNSResolver) route(name string) landns.Route {
	plan, err := r.current()
	if err != nil {
		return landns.Route{}
	}
	tag := plan.target(name)
	if tag == dnsLocal {
		return landns.Route{Kind: landns.Local, Key: dnsLocal, Resolve: func(ctx context.Context, _ string, wire []byte) ([]byte, error) {
			return askRouter(ctx, wire)
		}}
	}
	client, path := plan.clients[tag], plan.paths[tag]
	if client == nil {
		return landns.Route{}
	}
	return landns.Route{Cache: &plan.cache, Kind: path.kind, Key: path.key, Resolve: func(ctx context.Context, _ string, wire []byte) ([]byte, error) {
		return queryLANDoH(ctx, client, wire)
	}}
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
	r := &lanDNSResolver{reader: reader, iface: iface}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.plan != nil {
			r.plan.close()
		}
	}()
	for ctx.Err() == nil {
		server, err := landns.Listen(ctx, iface, lanDNSPort, nil, landns.Policy{Plan: r.route, Observe: c.lanDNS.observe})
		if err == nil {
			c.lanDNS.server.Store(server)

			c.lanDNS.listening.Store(true)
			watch, stop := context.WithCancel(ctx)
			go func() { <-server.Done(); stop() }()
			go installer.WatchForward(watch, iface, func(ok bool) {
				if ok {
					c.panelLog("Защита UDP при обновлении сетевых правил восстановлена")
				} else {
					c.panelLog("Не удалось подтвердить защиту UDP. Проверьте правила XKeen и ограничения по портам")
				}
			})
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
