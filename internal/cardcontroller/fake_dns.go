package cardcontroller

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Service addresses for names that go through the VPN or the proxy.
//
// A device asking for such a name gets an address from 198.18.0.0/15 that the
// core made up. When the device connects to it, the core knows the name and
// hands the name itself to the far side, so no separate DNS question has to
// travel through the proxy first.
//
// Safety:
//   - only names whose card leads through the VPN or the proxy get such an
//     address; local names and direct exceptions get real ones;
//   - whenever anything about these addresses is in doubt, the answer is the
//     real address, asked through the name's own card, as without them;
//   - the core forgets its table when it restarts and may then give an address
//     to a different name. The panel remembers what it issued, notices this
//     and moves the core to another part of the range;
//   - the first rule of the profile refuses every address of the range the
//     core has no name for, so an old address can not lead anywhere.
const (
	fakeDNSKey     = "x-xkeen-panel-fake-dns"
	fakeGuardGroup = cardPrefix + "guard-service-address"
	fakeSlices     = 8
	fakeSliceBits  = 18
	fakeRotateGap  = 20 * time.Second
)

// Both listen on 127.0.0.1 only; tests take free ports instead.
var (
	fakeCorePort  = 11555 // the core's own DNS, asked by the panel only
	fakePanelPort = 11554 // the panel's DNS for the core: real addresses through the right card
)

var (
	fakeRange   = netip.MustParsePrefix("198.18.0.0/15")
	errFakeDNS  = errors.New("служебный адрес не подтверждён")
	routerDNS   = "127.0.0.1:53"
	loopbackDNS = func(port int) string {
		return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), uint16(port)).String()
	}
)

// Names whose real address is itself the answer: systems check these to decide
// whether they are online.
var fakeExempt = []string{"msftncsi.com", "msftconnecttest.com", "use-application-dns.net"}

// Off is the owner's choice, or a pause while the panel checks the DNS
// servers of the core itself.
type fakeDNSState struct {
	Slice int
	Off   bool
}

// readFakeDNS reports the settings and whether the profile can use them: they
// belong to the panel's own LAN DNS and never replace somebody's DNS section.
func readFakeDNS(doc map[string]interface{}) (fakeDNSState, bool) {
	raw := object(doc[fakeDNSKey])
	slice, _ := raw["slice"].(int)
	state := fakeDNSState{Slice: ((slice % fakeSlices) + fakeSlices) % fakeSlices, Off: raw["off"] == true || raw["hold"] == true}
	lan := object(doc[lanDNSKey])
	return state, lan["version"] == 1 && str(lan["interface"]) != "" && !readDNS(doc).Foreign
}

func fakeSlice(n int) netip.Prefix {
	base := binary.BigEndian.Uint32(fakeRange.Addr().AsSlice()) + uint32(n)<<(32-fakeSliceBits)
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], base)
	return netip.PrefixFrom(netip.AddrFrom4(raw), fakeSliceBits)
}

// fakeRules come first: a service address the core can name carries no
// address any more when rules are read, so only stale and unknown ones match.
func fakeRules(doc map[string]interface{}) []string {
	if _, usable := readFakeDNS(doc); !usable {
		return nil
	}
	return []string{"IP-CIDR," + fakeRange.String() + "," + fakeGuardGroup + ",no-resolve"}
}

// applyFakeDNS writes the core's DNS section for the current settings. The
// owner's choice of who the core asks about its servers is kept.
func applyFakeDNS(doc map[string]interface{}) {
	state, usable := readFakeDNS(doc)
	if !usable && !ownFakeSection(doc) {
		return
	}
	settings := readDNS(doc).DNSSettings
	servers := []string{routerDNS}
	if settings.Mode == dnsModeSecure {
		if _, chosen, err := normalizeDNS(settings); err == nil {
			servers = chosen
		}
	}
	if !usable || state.Off {
		if settings.Mode == dnsModeSecure {
			doc["dns"] = dnsSection(servers)
		} else {
			delete(doc, "dns")
		}
		return
	}
	section := dnsSection(servers)
	if settings.Mode != dnsModeSecure {
		section["default-nameserver"] = []string{routerDNS}
	}
	section["listen"] = loopbackDNS(fakeCorePort)
	section["enhanced-mode"] = "fake-ip"
	section["fake-ip-range"] = fakeSlice(state.Slice).Addr().Next().String() + "/18"
	section["fake-ip-ttl"] = 1
	section["use-system-hosts"] = false
	// UDP needs a real address before it leaves. Only the panel's DNS may be
	// asked: it uses the name's own card. The router's DNS would show the name
	// to the provider.
	section["nameserver"] = []string{loopbackDNS(fakePanelPort)}
	section["direct-nameserver"] = slices.Clone(servers)
	doc["dns"] = section
	doc[fakeDNSKey] = map[string]interface{}{"slice": state.Slice}
	// The core loses a stored table on every reload; in memory it is kept.
	profile := map[string]interface{}{}
	maps.Copy(profile, object(doc["profile"]))
	profile["store-fake-ip"] = false
	doc["profile"] = profile
}

// setFakeDNS changes one field of the settings and keeps the others.
func setFakeDNS(doc map[string]interface{}, key string, value interface{}) {
	next := map[string]interface{}{}
	maps.Copy(next, object(doc[fakeDNSKey]))
	if next[key] = value; value == false {
		delete(next, key)
	}
	doc[fakeDNSKey] = next
}

var errFakeWait = errors.New("профиль новой версии ещё не применён")

// moveFakeDNS gives the core an unused part of the range and an empty table.
// Without the flush the core carries its old table over the reload and keeps
// giving addresses the first rule refuses.
func (c *Controller) moveFakeDNS(ctx context.Context) error {
	if c.changes != nil {
		c.changes.Lock()
		defer c.changes.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fakeDNS.stop()
	// The first reload after an update is strict and belongs to Reconcile.
	if c.upgradePending() {
		return errFakeWait
	}
	p, err := c.read()
	if err != nil {
		return err
	}
	state, usable := readFakeDNS(p.doc)
	if !usable || object(p.doc[fakeDNSKey])["off"] == true {
		return nil
	}
	if err = c.fakeRoute(ctx); err != nil {
		return err
	}
	next := (state.Slice + 1) % fakeSlices
	c.soft = true
	defer func() { c.soft = false }()
	if _, err = c.apply(ctx, "", "", func(p *profile) error {
		setFakeDNS(p.doc, "slice", next)
		// A pause left by an interrupted check of the core's DNS servers.
		setFakeDNS(p.doc, "hold", false)
		return nil
	}); err != nil {
		return err
	}
	if err = p.api.request(ctx, "POST", "/cache/fakeip/flush", nil, nil); err != nil {
		return err
	}
	c.fakeDNS.start(next)
	return nil
}

// runFakeDNS moves the core once when the panel starts (it can not know what
// an earlier run issued) and again whenever the core turns out to have been
// restarted. Until a move succeeds devices get real addresses.
func (c *Controller) runFakeDNS(ctx context.Context) {
	defer c.fakeDNS.stop()
	reported := ""
	report := func(err error) {
		if err == nil || errors.Is(err, errFakeWait) || ctx.Err() != nil || err.Error() == reported {
			return
		}
		reported = err.Error()
		c.panelLog("Служебные адреса DNS не включены: %v. Сайты открываются по настоящим адресам через тот же маршрут", err)
	}
	pause := func(d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}
	for ctx.Err() == nil {
		step, cancel := context.WithTimeout(ctx, 90*time.Second)
		err := c.moveFakeDNS(step)
		cancel()
		report(err)
		// Moves reload the core, so they never follow each other closely.
		pause(fakeRotateGap)
		if err != nil {
			continue
		}
		reported = ""
		for again := false; !again && ctx.Err() == nil; {
			select {
			case <-ctx.Done():
			case <-c.fakeDNS.rotate:
				again = true
			case <-time.After(time.Minute):
				// The firmware may rebuild its routes.
				if c.fakeDNS.live() {
					if err := c.fakeRoute(ctx); err != nil && ctx.Err() == nil {
						c.fakeDNS.stop()
						report(err)
						again = true
					}
				}
			}
		}
	}
}

// FakeDNSView is what the settings screen shows.
type FakeDNSView struct {
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
	Active    bool `json:"active"`
}

func (c *Controller) fakeDNSView(doc map[string]interface{}) *FakeDNSView {
	state, usable := readFakeDNS(doc)
	if !usable {
		return nil
	}
	return &FakeDNSView{Available: true, Enabled: object(doc[fakeDNSKey])["off"] != true, Active: !state.Off && c.fakeDNS.usable(state.Slice)}
}

// SetFakeDNS is the owner's switch. Off: devices get real addresses again and
// the core drops the table; addresses already issued are refused.
func (c *Controller) SetFakeDNS(ctx context.Context, enabled bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.read()
	if err != nil {
		return err
	}
	if _, usable := readFakeDNS(p.doc); !usable {
		return errors.New("служебные адреса работают вместе с DNS домашней сети, а он здесь не настроен")
	}
	if (object(p.doc[fakeDNSKey])["off"] != true) == enabled {
		return nil
	}
	c.fakeDNS.stop()
	_, err = c.apply(ctx, "", "", func(p *profile) error {
		setFakeDNS(p.doc, "off", !enabled)
		return nil
	})
	// On, or unchanged after a failure: start from a fresh part of the range.
	c.fakeDNS.renew()
	return err
}

// ownFakeSection recognises the section applyFakeDNS wrote, which must not be
// taken for DNS settings of the profile's author.
func ownFakeSection(doc map[string]interface{}) bool {
	section := object(doc["dns"])
	return object(doc[fakeDNSKey]) != nil && str(section["listen"]) == loopbackDNS(fakeCorePort) && str(section["enhanced-mode"]) == "fake-ip"
}

func fakeSuitable(name string) bool {
	for _, zone := range fakeExempt {
		if name == zone || strings.HasSuffix(name, "."+zone) {
			return false
		}
	}
	return true
}

// fakeTable remembers which name holds which service address.
type fakeTable struct {
	mu     sync.Mutex
	ready  bool
	slice  int
	addrs  map[netip.Addr]string
	rotate chan struct{}                                 // holds one pending request to move
	ask    func(context.Context, []byte) ([]byte, error) // tests replace the core
}

// start accepts addresses of a slice the core has just been moved to.
func (t *fakeTable) start(slice int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ready, t.slice, t.addrs = true, slice, map[netip.Addr]string{}
}

func (t *fakeTable) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ready = false
}

// renew stops the addresses and asks for a move to a fresh slice.
func (t *fakeTable) renew() {
	t.stop()
	select {
	case t.rotate <- struct{}{}:
	default:
	}
}

func (t *fakeTable) live() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ready
}

func (t *fakeTable) usable(slice int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ready && t.slice == slice
}

// accept checks an address the core gave for a name. An address that was
// issued to another name means the core started anew (or used up the slice):
// stop using the addresses until it is moved to another one. A new address for
// a known name is normal: the core keeps about a thousand names and drops the
// oldest. The dropped address stays taken here, as a device may still hold it.
func (t *fakeTable) accept(slice int, name string, addr netip.Addr) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.ready || t.slice != slice {
		return false
	}
	holder, taken := t.addrs[addr]
	if !fakeSlice(slice).Contains(addr) || taken && holder != name {
		t.ready = false
		select {
		case t.rotate <- struct{}{}:
		default:
		}
		return false
	}
	t.addrs[addr] = name
	return true
}

// answer gives the reply for a name that goes through the VPN or the proxy,
// or an error when the real address has to be asked instead.
func (t *fakeTable) answer(ctx context.Context, slice int, name string, wire []byte) ([]byte, error) {
	kind, end, ok := questionType(wire)
	if !ok || !t.usable(slice) || !fakeSuitable(name) {
		return nil, errFakeDNS
	}
	switch kind {
	case 1:
	case 28, 64, 65:
		// The service address is IPv4. An IPv6 address or an HTTPS record
		// would point the device past it.
		return emptyAnswer(wire, end), nil
	default:
		return nil, errFakeDNS
	}
	ask := t.ask
	if ask == nil {
		ask = askCoreDNS
	}
	// Some devices mix letter case at random; to the core these would be
	// different names. The device gets its own spelling back.
	name = strings.ToLower(name)
	plain := slices.Clone(wire)
	copy(plain[12:end-4], bytes.ToLower(plain[12:end-4]))
	reply, err := ask(ctx, plain)
	if err != nil || len(reply) < end || !bytes.Equal(reply[12:end], plain[12:end]) {
		return nil, errFakeDNS
	}
	copy(reply[12:end], wire[12:end])
	addr, ok := singleA(reply, end)
	if !ok || !t.accept(slice, name, addr) {
		return nil, errFakeDNS
	}
	return reply, nil
}

func questionType(wire []byte) (kind uint16, end int, ok bool) {
	i := 12
	for i < len(wire) && wire[i] != 0 {
		if wire[i] > 63 {
			return 0, 0, false
		}
		i += int(wire[i]) + 1
	}
	if i+5 > len(wire) {
		return 0, 0, false
	}
	return binary.BigEndian.Uint16(wire[i+1:]), i + 5, true
}

func emptyAnswer(wire []byte, end int) []byte {
	b := slices.Clone(wire[:end])
	binary.BigEndian.PutUint16(b[2:], 0x8080|binary.BigEndian.Uint16(wire[2:])&0x0110)
	clear(b[6:12])
	return b
}

// singleA reads the only shape the core uses: one A record for the question.
func singleA(b []byte, end int) (netip.Addr, bool) {
	if len(b) < end+16 || b[2]&0x80 == 0 || b[3]&15 != 0 || binary.BigEndian.Uint16(b[6:]) != 1 {
		return netip.Addr{}, false
	}
	i := end
	if b[i]&0xc0 == 0xc0 {
		i += 2
	} else {
		for i < len(b) && b[i] != 0 {
			i += int(b[i]) + 1
		}
		i++
	}
	if i+14 > len(b) || binary.BigEndian.Uint16(b[i:]) != 1 || binary.BigEndian.Uint16(b[i+8:]) != 4 {
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte(b[i+10 : i+14])), true
}

func askCoreDNS(ctx context.Context, wire []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp4", loopbackDNS(fakeCorePort))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	if _, err = conn.Write(wire); err != nil {
		return nil, err
	}
	b := make([]byte, 4096)
	n, err := conn.Read(b)
	if err != nil || n < 12 || b[0] != wire[0] || b[1] != wire[1] {
		return nil, errFakeDNS
	}
	return b[:n], nil
}

type lockPair struct{ lock, unlock func() }

func (l lockPair) Lock()   { l.lock() }
func (l lockPair) Unlock() { l.unlock() }

// SetChangesLock names the lock that keeps background changes out of the
// middle of the owner's. Called once before the background workers start.
func (c *Controller) SetChangesLock(lock, unlock func()) { c.changes = lockPair{lock, unlock} }
