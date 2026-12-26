package cardcontroller

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"xkeen-panel/internal/landns"
	"xkeen-panel/internal/xkeen"
)

// A device can have an exit proxy of its own. Everything this device sends
// through the VPN then leaves through that proxy: device → VPN → its proxy.
// Direct exceptions, direct cards and local addresses stay direct, blocks stay
// blocks. The other devices and the common proxy are not affected.
//
// Safety:
//   - the device's rules are the profile's own rules with every VPN route
//     replaced, so no new direct path can appear;
//   - its proxy is reached only through a VPN server; when the proxy or the
//     VPN fails, or the proxy can not carry UDP, the traffic is refused;
//   - the core knows devices by address only. The panel follows the device's
//     hardware address in the router's neighbour table and answers its DNS
//     question only after the rules carry its current address.
const (
	deviceExitsKey  = "x-xkeen-panel-device-exits"
	deviceNode      = ispNodePrefix + "device-"
	deviceGroup     = cardPrefix + "device-exit-"
	deviceRules     = cardPrefix + "device-rules-"
	deviceBlock     = cardPrefix + "device-block"
	maxDeviceExits  = 64
	deviceSyncEvery = 5 * time.Second
	// A device's proxy has no other check of its live chain, so the server in
	// use is checked more often than a reserve.
	deviceRecheck = 45 * time.Second
)

type deviceExit struct {
	MAC       string   `yaml:"mac"`
	Card      string   `yaml:"proxy"`
	Addresses []string `yaml:"addresses"`
}

type deviceExits struct {
	Devices   []deviceExit                 `yaml:"devices"`
	Endpoints map[string]ExitProxyEndpoint `yaml:"endpoints"`
}

// Tests use loopback addresses instead of a home network.
var deviceNetwork = netip.Addr.IsPrivate

var deviceMAC = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

func validCardID(id string) bool {
	raw, err := hex.DecodeString(id)
	return err == nil && len(raw) == 16
}

func deviceAddress(s string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(s)
	return ip, err == nil && ip.Is4() && deviceNetwork(ip)
}

// readDeviceExits refuses a damaged setting: guessing here could send a
// device through somebody else's exit.
func readDeviceExits(doc map[string]interface{}) (deviceExits, error) {
	out := deviceExits{Endpoints: map[string]ExitProxyEndpoint{}}
	raw, present := doc[deviceExitsKey]
	if !present {
		return out, nil
	}
	bad := errors.New("повреждены настройки прокси для устройств")
	m := object(raw)
	if m == nil {
		return out, bad
	}
	for id, value := range object(m["endpoints"]) {
		e := object(value)
		port, _ := e["port"].(int)
		endpoint := ExitProxyEndpoint{Protocol: str(e["protocol"]), Host: str(e["host"]), Port: port, Username: str(e["username"]), Password: str(e["password"])}
		s := endpoint.on(ISPSettings{}, id)
		if !validCardID(id) || !s.Configured() || s.validate() != nil {
			return out, bad
		}
		out.Endpoints[id] = endpoint
	}
	macs, held := map[string]bool{}, map[string]bool{}
	for _, value := range list(m["devices"]) {
		d := object(value)
		device := deviceExit{MAC: str(d["mac"]), Card: str(d["proxy"]), Addresses: []string{}}
		if _, known := out.Endpoints[device.Card]; !known || !deviceMAC.MatchString(device.MAC) || macs[device.MAC] {
			return out, bad
		}
		macs[device.MAC] = true
		for _, a := range list(d["addresses"]) {
			ip, ok := deviceAddress(str(a))
			if !ok || held[ip.String()] {
				return out, bad
			}
			held[ip.String()] = true
			device.Addresses = append(device.Addresses, ip.String())
		}
		out.Devices = append(out.Devices, device)
	}
	if len(out.Devices) == 0 || len(out.Devices) > maxDeviceExits {
		return out, bad
	}
	return out, nil
}

// write stores the setting without endpoints nobody uses: credentials do not
// outlive the last device.
func (d deviceExits) write(doc map[string]interface{}) deviceExits {
	next := deviceExits{Endpoints: map[string]ExitProxyEndpoint{}}
	devices := []interface{}{}
	for _, device := range d.Devices {
		next.Devices = append(next.Devices, device)
		next.Endpoints[device.Card] = d.Endpoints[device.Card]
		addresses := make([]interface{}, len(device.Addresses))
		for i, a := range device.Addresses {
			addresses[i] = a
		}
		devices = append(devices, map[string]interface{}{"mac": device.MAC, "proxy": device.Card, "addresses": addresses})
	}
	if len(devices) == 0 {
		delete(doc, deviceExitsKey)
		return next
	}
	endpoints := map[string]interface{}{}
	for id, e := range next.Endpoints {
		entry := map[string]interface{}{"protocol": e.Protocol, "host": e.Host, "port": e.Port}
		if e.Username != "" {
			entry["username"], entry["password"] = e.Username, e.Password
		}
		endpoints[id] = entry
	}
	doc[deviceExitsKey] = map[string]interface{}{"devices": devices, "endpoints": endpoints}
	return next
}

func (d deviceExits) clone() deviceExits {
	next := deviceExits{Endpoints: maps.Clone(d.Endpoints)}
	for _, device := range d.Devices {
		device.Addresses = slices.Clone(device.Addresses)
		next.Devices = append(next.Devices, device)
	}
	return next
}

func (d deviceExits) usedBy(card string) bool {
	return slices.ContainsFunc(d.Devices, func(e deviceExit) bool { return e.Card == card })
}

// byAddress maps a device's address to its proxy card.
func (d deviceExits) byAddress() map[string]string {
	out := map[string]string{}
	for _, device := range d.Devices {
		for _, a := range device.Addresses {
			out[a] = device.Card
		}
	}
	return out
}

func (d deviceExits) cards() []string {
	return slices.Sorted(maps.Keys(d.Endpoints))
}

// deviceBase is the VPN route a device's proxy is reached through: the main
// one, or «Все локации» when the main route is not a VPN.
func (p profile) deviceBase() string {
	if key := p.assigned[defaultID]; validHash(key) {
		return key
	}
	return allPoolID
}

type deviceTwin struct{ base, card string }

func deviceTwinID(base, card string) string {
	return scopeHash("proxy-compatible:" + card + ":" + base)
}

// deviceTwins: each device proxy picks its VPN server from a twin of its own,
// as which servers a proxy accepts differs from proxy to proxy.
func (p profile) deviceTwins() map[string]deviceTwin {
	out := map[string]deviceTwin{}
	base := p.deviceBase()
	if len(p.devices.Devices) == 0 || p.ownPool(base) == nil {
		return out
	}
	for _, card := range p.devices.cards() {
		out[deviceTwinID(base, card)] = deviceTwin{base, card}
	}
	return out
}

// deviceHop is the endpoint a device proxy is dialled through.
func (p profile) deviceHop(card string) string {
	base := p.deviceBase()
	if p.ownPool(base) != nil {
		return deviceTwinID(base, card)
	}
	return base
}

func (d deviceExits) node(card, route string) map[string]interface{} {
	node := profile{isp: d.Endpoints[card].on(ISPSettings{}, card)}.ispAdapter(route)
	node["name"] = ispTag(deviceNode, card, route)
	return node
}

func deviceFlow(chains []string) bool {
	return slices.ContainsFunc(chains, func(tag string) bool {
		return strings.HasPrefix(tag, deviceNode) || strings.HasPrefix(tag, deviceGroup)
	})
}

// addDeviceRules puts the devices' rules in front of the compiled ones. Each
// proxy in use gets a copy of the rules where every route that is neither
// direct nor a block leads to the proxy.
func (p *profile) addDeviceRules(compiled []string, groups, nodes *[]interface{}, expected map[string]string, adapter func(string) string) ([]string, error) {
	sub := map[string]interface{}{}
	for name, value := range object(p.doc["sub-rules"]) {
		if !strings.HasPrefix(name, deviceRules) {
			sub[name] = value
		}
	}
	defer func() {
		if len(sub) > 0 {
			p.doc["sub-rules"] = sub
		} else {
			delete(p.doc, "sub-rules")
		}
	}()
	if len(p.devices.Devices) == 0 {
		return compiled, nil
	}
	group := func(name, member string) {
		*groups = append(*groups, map[string]interface{}{"name": name, "type": "select", "proxies": []string{member}})
		expected[name] = member
	}
	group(deviceBlock, "REJECT")
	kinds := map[string]string{}
	for _, raw := range *nodes {
		node := object(raw)
		kinds[str(node["name"])] = strings.ToLower(str(node["type"]))
	}
	stays := func(target string) bool {
		if route, managed := expected[target]; managed {
			target = route
		}
		switch target {
		case "DIRECT", "REJECT", "REJECT-DROP":
			return true
		}
		switch kinds[target] {
		case "direct", "reject", "reject-drop", "rejectdrop", "dns":
			return true
		}
		return false
	}
	for _, card := range p.devices.cards() {
		name := deviceGroup + card
		route := adapter(p.deviceHop(card))
		if route != "REJECT" {
			if !verifiedISPDialer(route, *groups, *nodes, map[string]bool{}) {
				return nil, errors.New("прокси устройства не гарантирует первый переход через VPN")
			}
			node := p.devices.node(card, route)
			*nodes = append(*nodes, node)
			route = str(node["name"])
		}
		group(name, route)
		rules, err := deviceCopy(compiled, name, stays)
		if err != nil {
			return nil, err
		}
		sub[deviceRules+card] = rules
	}
	var front []string
	for _, device := range p.devices.Devices {
		for _, a := range device.Addresses {
			from := "SRC-IP-CIDR," + a + "/32"
			// The second line catches what the first could not carry, such as
			// UDP through an HTTP proxy: it must not reach the common rules.
			front = append(front, "SUB-RULE,("+from+"),"+deviceRules+device.Card, from+","+deviceBlock)
		}
	}
	return append(front, compiled...), nil
}

// deviceCopy rewrites the ordered rules for one proxy.
func deviceCopy(compiled []string, group string, stays func(string) bool) ([]string, error) {
	type copied struct {
		condition string
		own       bool
		line      string
	}
	var out []copied
	for _, line := range compiled {
		fields, end := targetPart(line)
		if end < 1 {
			return nil, errors.New("неполное правило Mihomo")
		}
		if fields[0] == "MATCH" {
			if stays(fields[end]) {
				out = append(out, copied{"MATCH", false, line})
			}
			break
		}
		if fields[0] == "SUB-RULE" {
			// Its nested rules are not the panel's: the condition decides, and
			// the traffic goes to the device's own proxy.
			condition := strings.Join(fields[1:end], ",")
			if len(condition) < 3 || condition[0] != '(' || condition[len(condition)-1] != ')' {
				return nil, errors.New("не удалось разобрать вложенное правило профиля")
			}
			fields, end = targetPart(condition[1:len(condition)-1] + "," + group)
			out = append(out, copied{ruleCondition(fields, end), true, strings.Join(fields, ",")})
			continue
		}
		entry := copied{condition: ruleCondition(fields, end), line: line}
		if !stays(fields[end]) {
			fields[end], entry.own = group, true
			entry.line = strings.Join(fields, ",")
		}
		out = append(out, entry)
	}
	// What follows the last direct rule or block would lead to the same proxy
	// as the final rule: leave it out.
	for len(out) > 0 {
		last := out[len(out)-1]
		guard := !last.own && len(out) > 1 && out[len(out)-2].own && out[len(out)-2].condition == last.condition
		if !last.own && !guard {
			break
		}
		out = out[:len(out)-1]
	}
	rules := make([]string, 0, len(out)+2)
	for _, entry := range out {
		rules = append(rules, entry.line)
	}
	return append(rules, "MATCH,"+group, "MATCH,"+deviceBlock), nil
}

// ---- following the devices' addresses

// readNeighbours maps the addresses the router has confirmed to hardware
// addresses, straight from the kernel.
func readNeighbours() (map[string]string, error) {
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseNeighbours(f)
}

func parseNeighbours(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) < 6 || f[2] == "0x0" {
			continue
		}
		mac := strings.ToLower(f[3])
		if ip, ok := deviceAddress(f[0]); ok && deviceMAC.MatchString(mac) && mac != "00:00:00:00:00:00" {
			out[ip.String()] = mac
		}
	}
	return out, lines.Err()
}

// follow moves the devices to the addresses they hold now. A device that is
// not visible keeps its last addresses, unless another device took them.
func (d deviceExits) follow(neighbours map[string]string) (deviceExits, bool) {
	next := d.clone()
	changed := false
	for i := range next.Devices {
		device := &next.Devices[i]
		var now []string
		for a, mac := range neighbours {
			if mac == device.MAC {
				now = append(now, a)
			}
		}
		if len(now) == 0 {
			for _, a := range device.Addresses {
				if neighbours[a] == "" {
					now = append(now, a)
				}
			}
		}
		slices.SortFunc(now, func(a, b string) int { return netip.MustParseAddr(a).Compare(netip.MustParseAddr(b)) })
		if now == nil {
			now = []string{}
		}
		if !slices.Equal(now, device.Addresses) {
			device.Addresses, changed = now, true
		}
	}
	return next, changed
}

// deviceTracker is the cheap view of the setting that every DNS question and
// the periodic check use, so the profile is parsed only when it changes.
type deviceTracker struct {
	mu    sync.Mutex
	file  os.FileInfo
	exits deviceExits
	drain bool // connections of moved devices still have to be closed
	// A connection being set up during the change shows up a little later.
	drainUntil time.Time
	syncing    sync.Mutex
	published  map[string]poolExitSnapshot
	states     map[string]*poolExitState // owned by MaintainPools
	reported   string
}

func (c *Controller) trackedDevices() (deviceExits, error) {
	t := &c.deviceExits
	t.mu.Lock()
	defer t.mu.Unlock()
	st, err := os.Lstat(c.path)
	if err != nil {
		return deviceExits{}, err
	}
	if sameDNSFile(st, t.file) {
		return t.exits, nil
	}
	reader := &Controller{path: c.path, http: c.http}
	p, err := reader.read()
	if err != nil {
		return deviceExits{}, err
	}
	t.file, t.exits = st, p.devices
	return t.exits, nil
}

// syncDevices brings the rules to the devices' current addresses and closes
// connections that still use an earlier route.
func (c *Controller) syncDevices(ctx context.Context) error {
	t := &c.deviceExits
	t.syncing.Lock()
	defer t.syncing.Unlock()
	exits, err := c.trackedDevices()
	if err != nil {
		return err
	}
	t.mu.Lock()
	drain := t.drain || time.Now().Before(t.drainUntil)
	t.mu.Unlock()
	if len(exits.Devices) == 0 && !drain {
		return nil
	}
	neighbours, err := c.neighbours()
	if err != nil {
		return errors.New("не удалось прочитать таблицу соседей роутера")
	}
	_, moved := exits.follow(neighbours)
	if !moved && !drain {
		return nil
	}
	if c.changes != nil {
		c.changes.Lock()
		defer c.changes.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if moved {
		if c.upgradePending() {
			return errFakeWait
		}
		c.soft = true
		defer func() { c.soft = false }()
		if _, err = c.apply(ctx, "", "", func(p *profile) error {
			next, _ := p.devices.follow(neighbours)
			p.devices = next.write(p.doc)
			return nil
		}); err != nil {
			return err
		}
	}
	if moved {
		c.watchMovedFlows()
	}
	return c.closeMovedFlows(ctx)
}

func (c *Controller) watchMovedFlows() {
	c.deviceExits.mu.Lock()
	c.deviceExits.drainUntil = time.Now().Add(3 * deviceSyncEvery)
	c.deviceExits.mu.Unlock()
}

// closeMovedFlows ends the connections whose route is not the device's
// present one. Called with mu held.
func (c *Controller) closeMovedFlows(ctx context.Context) error {
	set := func(pending bool) {
		c.deviceExits.mu.Lock()
		c.deviceExits.drain = pending
		c.deviceExits.mu.Unlock()
	}
	set(true)
	p, err := c.read()
	if err != nil {
		return err
	}
	var snapshot struct{ Connections []connectionTracker }
	if err = p.api.request(ctx, "GET", "/connections", nil, &snapshot); err != nil {
		return err
	}
	owner := p.devices.byAddress()
	for _, flow := range snapshot.Connections {
		source, err := netip.ParseAddr(flow.Metadata.SourceIP)
		if err != nil || len(flow.Chains) == 0 {
			continue
		}
		card := owner[source.Unmap().String()]
		switch leaf := flow.Chains[0]; {
		case leaf == "DIRECT" || strings.HasPrefix(leaf, "REJECT"):
			continue
		case card == "" && !deviceFlow(flow.Chains), card != "" && slices.Contains(flow.Chains, deviceGroup+card):
			continue
		}
		if err = p.api.request(ctx, "DELETE", "/connections/"+url.PathEscape(flow.ID), nil, nil); err != nil && !errors.Is(err, apiResponseError(404)) {
			return err
		}
	}
	set(false)
	return nil
}

// RunDeviceExits follows the assigned devices until ctx ends.
func (c *Controller) RunDeviceExits(ctx context.Context) {
	tick := time.NewTicker(deviceSyncEvery)
	defer tick.Stop()
	for {
		step, cancel := context.WithTimeout(ctx, 60*time.Second)
		err := c.syncDevices(step)
		cancel()
		text := ""
		if err != nil && !errors.Is(err, errFakeWait) && ctx.Err() == nil {
			text = err.Error()
		}
		if text != "" && text != c.deviceExits.reported {
			c.panelLog("Прокси устройств: не удалось обновить адреса: %v. Повтор через несколько секунд", err)
		}
		c.deviceExits.reported = text
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// deviceCard tells which proxy the asking client must use. ok is false while
// the rules do not carry its address yet: its question is refused, so it can
// not open a site through the common route in the meantime.
func (c *Controller) deviceCard(client netip.Addr) (card string, ok bool) {
	client = client.WithZone("").Unmap()
	exits, err := c.trackedDevices()
	if err != nil || len(exits.Devices) == 0 || !client.Is4() {
		return "", err == nil
	}
	check := func(exits deviceExits) (string, bool) {
		ruled := exits.byAddress()[client.String()]
		neighbours, err := c.neighbours()
		if err != nil {
			return ruled, true
		}
		mac := neighbours[client.String()]
		if mac == "" {
			return ruled, true
		}
		wanted := ""
		for _, device := range exits.Devices {
			if device.MAC == mac {
				wanted = device.Card
			}
		}
		return wanted, wanted == ruled
	}
	if card, ok = check(exits); ok {
		return card, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); defer cancel(); _ = c.syncDevices(ctx) }()
	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		return card, false
	}
	if exits, err = c.trackedDevices(); err != nil {
		return card, false
	}
	return check(exits)
}

// ---- DNS of a device with its own proxy

// deviceDNS is the encrypted DNS through the device's own proxy.
func (p profile) deviceDNS(card string, routes map[string]routeListener) (dnsClient, bool) {
	hop := nodePrefix + p.deviceHop(card)
	settings := p.devices.Endpoints[card].on(ISPSettings{}, card)
	client, err := newLANDoH(routes[hop], &settings)
	if err != nil {
		return dnsClient{}, false
	}
	return dnsClient{client: client, path: dnsPath{ispTag(deviceNode, card, hop), landns.Proxy}}, true
}

// ---- owner's actions

type DeviceExitView struct {
	MAC     string `json:"mac"`
	ProxyID string `json:"proxy_id"`
	Address string `json:"address,omitempty"`
	// Blocked: no VPN server works with this proxy now, the device waits.
	Blocked bool `json:"blocked"`
}

func (c *Controller) DeviceExits(ctx context.Context) ([]DeviceExitView, error) {
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := []DeviceExitView{}
	if len(p.devices.Devices) == 0 {
		return out, nil
	}
	live, _ := p.api.selectors(ctx)
	for _, device := range p.devices.Devices {
		view := DeviceExitView{MAC: device.MAC, ProxyID: device.Card}
		if len(device.Addresses) > 0 {
			view.Address = device.Addresses[0]
		}
		if live != nil {
			view.Blocked = live[deviceGroup+device.Card].Now == "REJECT" || live[nodePrefix+p.deviceHop(device.Card)].Now == "REJECT"
		}
		out = append(out, view)
	}
	return out, nil
}

// SetDeviceExit gives a device its own proxy; an empty card returns it to the
// common settings. Its open connections are closed, so none keeps the
// previous exit.
func (c *Controller) SetDeviceExit(ctx context.Context, mac, card string) error {
	return c.SetDeviceExits(ctx, map[string]string{mac: card})
}

// SetDeviceExits makes all the changes in one reload, or none of them.
func (c *Controller) SetDeviceExits(ctx context.Context, requested map[string]string) error {
	changes := map[string]string{}
	for mac, card := range requested {
		mac = strings.ToLower(mac)
		if !deviceMAC.MatchString(mac) || card != "" && !validCardID(card) {
			return errors.New("неверно указано устройство или прокси")
		}
		changes[mac] = card
	}
	if len(changes) == 0 {
		return errors.New("не выбрано ни одного устройства")
	}
	c.findDeviceServers(ctx, changes)
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return err
	}
	if p.doc[stateKey] == nil {
		return errors.New("сначала включите маршруты карточек")
	}
	next := p.devices.clone()
	next.Devices = slices.DeleteFunc(next.Devices, func(d deviceExit) bool { _, changed := changes[d.MAC]; return changed })
	for _, mac := range slices.Sorted(maps.Keys(changes)) {
		card := changes[mac]
		if card == "" {
			continue
		}
		if readIPv6Block(p.doc) == ipv6BlockOff {
			return errors.New("сначала включите блокировку IPv6 в разделе «Защита»: по IPv6 устройство обошло бы свой прокси")
		}
		if len(next.Devices) >= maxDeviceExits {
			return errors.New("слишком много устройств со своим прокси")
		}
		file, err := c.readExitCards(p.isp)
		if err != nil {
			return err
		}
		saved := file.find(card)
		if saved == nil {
			return errors.New("карточка прокси не найдена")
		}
		// The card of the active proxy may live only in the profile.
		if err = c.saveExitCards(file); err != nil {
			return err
		}
		next.Endpoints[card] = saved.Endpoint
		next.Devices = append(next.Devices, deviceExit{MAC: mac, Card: card, Addresses: []string{}})
		slices.SortFunc(next.Devices, func(a, b deviceExit) int { return strings.Compare(a.MAC, b.MAC) })
	}
	neighbours, err := c.neighbours()
	if err != nil {
		return errors.New("не удалось прочитать таблицу соседей роутера")
	}
	next, _ = next.follow(neighbours)
	if _, err = c.apply(ctx, "", "", func(p *profile) error {
		p.devices = next.write(p.doc)
		return nil
	}); err != nil {
		return err
	}
	select {
	case c.poolWake <- struct{}{}:
	default:
	}
	c.watchMovedFlows()
	if c.closeMovedFlows(ctx) != nil {
		return errors.New("настройка сохранена; панель ещё закрывает прежние соединения устройства")
	}
	return nil
}

// ---- checks of the devices' proxies

// findDeviceServers looks for a VPN server that works with a newly assigned
// proxy before the device is moved to it, through the entrances the core
// already has. Without it the device would wait for the background search.
// Finding none is not an error: the search goes on and the device waits.
func (c *Controller) findDeviceServers(ctx context.Context, changes map[string]string) {
	c.mu.Lock()
	p, err := c.read()
	c.mu.Unlock()
	if err != nil || p.doc[stateKey] == nil || c.catalog == nil {
		return
	}
	file, err := c.readExitCards(p.isp)
	if err != nil {
		return
	}
	base := p.deviceBase()
	if p.ownPool(base) == nil {
		return // a fixed server: there is nothing to choose from
	}
	wanted := map[string]bool{}
	for _, card := range changes {
		if card != "" && !p.devices.usedBy(card) {
			wanted[card] = true
		}
	}
	routes := p.routeListeners()
	var ids []string
	for _, group := range []string{nodePrefix + compatPoolID(base), nodePrefix + base} {
		for _, raw := range list(p.doc["proxy-groups"]) {
			if g := object(raw); str(g["name"]) == group {
				for _, name := range namesOf(g["proxies"]) {
					if id, ok := strings.CutPrefix(name, nodePrefix); ok && validHash(id) && routes[name].valid() && !slices.Contains(ids, id) {
						ids = append(ids, id)
					}
				}
			}
		}
	}
	sortByRoute(ids, nil, c.targetServers().lookup(c.catalog()))
	ctx, cancel := context.WithTimeout(ctx, exitSearchTime)
	defer cancel()
	for _, card := range slices.Sorted(maps.Keys(wanted)) {
		saved := file.find(card)
		if saved == nil {
			continue
		}
		exit := exitEndpoint(saved.Endpoint.on(ISPSettings{}, card))
		found := poolExitSnapshot{endpoint: exit, cache: map[string]exitVerdict{}}
		c.mu.Lock()
		known := c.poolExitPublished
		c.mu.Unlock()
		now := time.Now()
		if known.endpoint == exit && slices.ContainsFunc(slices.Collect(maps.Values(known.cache)), func(v exitVerdict) bool { return v.ok && v.fresh(now) }) {
			continue // the common proxy: its servers are known
		}
		for batch := range slices.Chunk(ids, exitCheckBatch) {
			results, err := c.checkExitBatch(ctx, routes, batch, exit)
			if err != nil {
				break
			}
			for i, id := range batch {
				found.cache[id] = exitVerdict{at: time.Now(), ok: results[i]}
			}
			if slices.Contains(results, true) {
				break
			}
		}
		c.mu.Lock()
		next := maps.Clone(c.deviceExits.published)
		if next == nil {
			next = map[string]poolExitSnapshot{}
		}
		next[card] = found
		c.deviceExits.published = next
		c.mu.Unlock()
	}
}

// exitState is the compatibility record of the proxy a pool worker serves.
// Used by the maintenance goroutine only.
func (c *Controller) exitState(w poolWorker) *poolExitState {
	if w.exitCard == "" {
		return &c.poolExit
	}
	if s := c.deviceExits.states[w.exitCard]; s != nil {
		return s
	}
	if c.deviceExits.states == nil {
		c.deviceExits.states = map[string]*poolExitState{}
	}
	s := &poolExitState{}
	s.begin(xkeen.PoolExit{}, time.Now())
	c.deviceExits.states[w.exitCard] = s
	return s
}

// beginDeviceStates prepares a round and forgets proxies no device uses.
func (c *Controller) beginDeviceStates(exits deviceExits) {
	for card := range c.deviceExits.states {
		if _, used := exits.Endpoints[card]; !used {
			delete(c.deviceExits.states, card)
		}
	}
	for card, endpoint := range exits.Endpoints {
		_, continued := c.deviceExits.states[card]
		s := c.exitState(poolWorker{exitCard: card})
		exit := exitEndpoint(endpoint.on(ISPSettings{}, card))
		s.begin(exit, time.Now())
		if continued {
			continue
		}
		// A new record starts from what is already known about this proxy.
		for _, known := range []poolExitSnapshot{c.poolExitPublished, c.deviceExits.published[card]} {
			if known.endpoint == exit {
				for id, v := range known.cache {
					s.remember(id, v)
				}
			}
		}
	}
}
