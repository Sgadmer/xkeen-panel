package xkeen

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// PoolUDPResult describes a return datagram, not a complete HTTP/3 session.
// Measurements are keyed by ServiceTargetID, never by a mutable list index.
type PoolUDPResult struct {
	QUIC             bool
	STUN             bool
	VisionBlocksQUIC bool
}

const PoolUDPBatch = 16

var errPoolUDP = errors.New("не удалось проверить UDP через участников пула")
var ErrPoolUDPBusy = errors.New("уже выполняется проверка серверов")

type udpDestination struct {
	address string
	port    int
}

var udpTargets = [2]udpDestination{{"1.1.1.1", 443}, {"stun.cloudflare.com", 3478}}

// Read the exact compiled outbounds, including the routing mark, provider
// profile links and certificate pins. No reconstruction from a new catalogue.
func poolUDPOutbounds(root, id string, port int, members []string) ([]map[string]any, error) {
	if !profileHashPattern.MatchString(id) || port <= 0 || port > 65535 || len(members) == 0 || len(members) > PoolUDPBatch {
		return nil, errPoolUDP
	}
	dirs, err := os.ReadDir(filepath.Join(root, id))
	if err != nil {
		return nil, errPoolUDP
	}
	for _, d := range dirs {
		if !d.IsDir() || !profileHashPattern.MatchString(d.Name()) {
			continue
		}
		path := filepath.Join(root, id, d.Name())
		var key serviceWorkerKey
		b, err := os.ReadFile(filepath.Join(path, "identity"))
		if err != nil || json.Unmarshal(b, &key) != nil || key.Port != port || key.APIPort == 0 {
			continue
		}
		file := filepath.Join(path, "config.json")
		st, err := os.Lstat(file)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 32<<20 {
			return nil, errPoolUDP
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, errPoolUDP
		}
		var cfg struct{ Outbounds []map[string]any }
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&cfg) != nil {
			return nil, errPoolUDP
		}
		return pickPoolUDP(cfg.Outbounds, members)
	}
	return nil, errPoolUDP
}

func pickPoolUDP(out []map[string]any, members []string) ([]map[string]any, error) {
	byID := map[string]map[string]any{}
	for _, node := range out {
		tag, _ := node["tag"].(string)
		if !IsProfileInternalTag(tag) {
			continue
		}
		member, ok := strings.CutPrefix(tag[69:], "ob-member-")
		if !ok {
			continue
		}
		if !profileHashPattern.MatchString(member) || byID[member] != nil || !permittedServiceOutbound(node) {
			return nil, errPoolUDP
		}
		byID[member] = node
	}
	selected := make([]map[string]any, 0, len(members))
	for _, member := range members {
		if byID[member] == nil {
			return nil, errPoolUDP
		}
		selected = append(selected, byID[member])
		delete(byID, member)
	}
	return selected, nil
}

// A transient core has fixed UDP-only loopback forwards. Every forward maps
// to one outbound, never to a selector. The default route is a blackhole.
// Send the configuration over stdin to avoid files with subscription data.
func CheckPoolUDP(ctx context.Context, rt Runtime, id string, port int, members []string) ([]PoolUDPResult, error) {
	select {
	case httpsProbeGate <- struct{}{}:
		defer func() { <-httpsProbeGate }()
	default:
		return nil, ErrPoolUDPBusy
	}
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/meminfo")
		if err != nil || !workerMemoryAvailable(data) {
			return nil, errPoolUDP
		}
	}
	worker, err := cardWorkerRuntime(rt)
	if err != nil {
		return nil, errPoolUDP
	}
	root, err := serviceWorkerRoot(worker)
	if err != nil {
		return nil, errPoolUDP
	}
	out, err := poolUDPOutbounds(root, id, port, members)
	if err != nil {
		return nil, err
	}
	bin, err := workerBinary(worker, root)
	if err != nil {
		return nil, errPoolUDP
	}
	return measureUDPBatch(ctx, bin, workerEnv(worker), out, udpTargets)
}

// Plain VLESS Vision rejects UDP/443 in Xray. Distinguish that explicit
// policy from a silent remote endpoint. Do not rewrite the provider's flow.
func visionBlocksQUIC(node map[string]any) bool {
	if node["protocol"] != "vless" || mapOf(node["mux"])["enabled"] == true {
		return false
	}
	settings := mapOf(node["settings"])
	if servers := asSlice(settings["vnext"]); len(servers) == 1 {
		users := asSlice(mapOf(servers[0])["users"])
		if len(users) != 1 {
			return false
		}
		settings = mapOf(users[0])
	}
	return settings["flow"] == "xtls-rprx-vision"
}

func measureUDPBatch(parent context.Context, bin string, env []string, nodes []map[string]any, targets [2]udpDestination) ([]PoolUDPResult, error) {
	if len(nodes) == 0 || len(nodes) > PoolUDPBatch {
		return nil, errPoolUDP
	}
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	var listeners []*net.UDPConn
	defer func() {
		for _, s := range listeners {
			s.Close()
		}
	}()
	var ins, rules []map[string]any
	outs := []map[string]any{{"tag": "reject", "protocol": "blackhole"}}
	addrs := make([][2]*net.UDPAddr, len(nodes))
	for i, n := range nodes {
		if !permittedServiceOutbound(n) {
			return nil, errPoolUDP
		}
		outs = append(outs, n)
		for j, d := range targets {
			s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				return nil, errPoolUDP
			}
			listeners = append(listeners, s)
			addr := s.LocalAddr().(*net.UDPAddr)
			addrs[i][j] = addr
			tag := fmt.Sprintf("test-%d-%d", i, j)
			ins = append(ins, map[string]any{"listen": "127.0.0.1", "port": addr.Port, "tag": tag, "protocol": "dokodemo-door",
				"settings": map[string]any{"network": "udp", "address": d.address, "port": d.port}})
			rules = append(rules, map[string]any{"type": "field", "inboundTag": []string{tag}, "network": "udp", "outboundTag": n["tag"]})
		}
	}
	// A TCP readiness check avoids counting process startup as UDP loss.
	ready, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errPoolUDP
	}
	defer ready.Close()
	ins = append(ins, map[string]any{"listen": "127.0.0.1", "port": ready.Addr().(*net.TCPAddr).Port, "tag": "ready", "protocol": "dokodemo-door",
		"settings": map[string]any{"network": "tcp", "address": "127.0.0.1", "port": 1}})
	config, err := json.Marshal(map[string]any{"log": map[string]any{"loglevel": "none"}, "inbounds": ins, "outbounds": outs, "routing": map[string]any{"domainStrategy": "AsIs", "rules": rules}})
	if err != nil {
		return nil, errPoolUDP
	}
	cmd := exec.CommandContext(ctx, bin, "run", "-format", "json", "-config", "stdin:")
	cmd.Stdin = bytes.NewReader(config)
	cmd.Env = env
	setProbeLifetime(cmd)
	for _, s := range listeners {
		s.Close()
	}
	ready.Close()
	if err = cmd.Start(); err != nil {
		return nil, errPoolUDP
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	if err = preferWorkerOOM(cmd.Process.Pid); err != nil {
		return nil, errPoolUDP
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		select {
		case <-done:
			return nil, errPoolUDP
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(60 * time.Millisecond):
		}
		c, e := net.DialTimeout("tcp4", ready.Addr().String(), 150*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, errPoolUDP
		}
	}
	result := make([]PoolUDPResult, len(nodes))
	type outcome struct {
		ok  bool
		err error
	}
	outcomes := make([][2]outcome, len(nodes))
	jobs := make(chan int, len(nodes)*2)
	for i := range len(nodes) * 2 {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(8, 2*len(nodes)) {
		wg.Go(func() {
			for k := range jobs {
				if ctx.Err() != nil {
					return
				}
				i, j := k/2, k%2
				ok, e := udpExchange(ctx, addrs[i][j], j == 0)
				outcomes[i][j] = outcome{ok, e}
			}
		})
	}
	wg.Wait()
	select {
	case <-done:
		return nil, errPoolUDP
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	for i, pair := range outcomes {
		if pair[0].err != nil || pair[1].err != nil {
			return nil, errPoolUDP
		}
		result[i] = PoolUDPResult{QUIC: pair[0].ok, STUN: pair[1].ok, VisionBlocksQUIC: !pair[0].ok && visionBlocksQUIC(nodes[i])}
	}
	return result, nil
}

func udpExchange(ctx context.Context, addr *net.UDPAddr, quic bool) (bool, error) {
	if !addr.IP.IsLoopback() {
		return false, errPoolUDP
	}
	c, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return false, errPoolUDP
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if err = c.SetDeadline(time.Now().Add(2500 * time.Millisecond)); err != nil {
		return false, errPoolUDP
	}
	packet := udpRequest(quic)
	if _, err = c.Write(packet); err != nil {
		return false, errPoolUDP
	}
	var reply [4096]byte
	for {
		n, err := c.Read(reply[:])
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return false, nil
		}
		if err != nil {
			return false, errPoolUDP
		}
		if udpAnswer(packet, reply[:n], quic) {
			return true, nil
		}
	}
}

func udpRequest(quic bool) []byte {
	if quic {
		// RFC 9000 sections 6.3 and 17.2.1. A reserved version requests
		// version negotiation. Both random connection IDs must be echoed.
		b := make([]byte, 1200)
		rand.Read(b)
		b[0] = 0xc0
		binary.BigEndian.PutUint32(b[1:], 0x1a2a3a4a)
		b[5], b[14] = 8, 8
		return b
	}
	b := make([]byte, 20)
	b[1] = 1
	binary.BigEndian.PutUint32(b[4:], 0x2112a442)
	rand.Read(b[8:])
	return b
}

func udpAnswer(sent, b []byte, quic bool) bool {
	if quic {
		if len(sent) != 1200 || len(b) < 27 || (len(b)-23)%4 != 0 || b[0]&0x80 == 0 || binary.BigEndian.Uint32(b[1:]) != 0 ||
			b[5] != 8 || b[14] != 8 || !bytes.Equal(b[6:14], sent[15:23]) || !bytes.Equal(b[15:23], sent[6:14]) {
			return false
		}
		v1 := false
		for pos := 23; pos < len(b); pos += 4 {
			v := binary.BigEndian.Uint32(b[pos:])
			if v == 0 || v == binary.BigEndian.Uint32(sent[1:]) {
				return false
			}
			v1 = v1 || v == 1
		}
		return v1
	}
	if len(sent) != 20 || len(b) < 20 || binary.BigEndian.Uint16(b) != 0x101 || int(binary.BigEndian.Uint16(b[2:])) != len(b)-20 || !bytes.Equal(b[4:20], sent[4:20]) {
		return false
	}
	mapped := false
	for attrs := b[20:]; len(attrs) > 0; {
		if len(attrs) < 4 {
			return false
		}
		typ, n := binary.BigEndian.Uint16(attrs), int(binary.BigEndian.Uint16(attrs[2:]))
		end := 4 + ((n + 3) &^ 3)
		if end > len(attrs) {
			return false
		}
		if typ == 0x20 && (n == 8 && attrs[5] == 1 || n == 20 && attrs[5] == 2) {
			mapped = true
		}
		attrs = attrs[end:]
	}
	return mapped
}
