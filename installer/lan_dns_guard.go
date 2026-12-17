package installer

import (
	"bytes"
	"context"
	_ "embed"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"syscall"
	"time"
)

//go:embed lan-dns-redirect.sh
var lanDNSTemplate []byte

const lanDNSHook = "/opt/etc/ndm/netfilter.d/zz-xkp-lan-dns.sh"

var dnsMark = regexp.MustCompile(`(?m)^mark=\$\{3:-(0x[0-9a-fA-F]{1,8})\}$`)
var dnsBridge = regexp.MustCompile(`^br[0-9]{1,3}$`)

// Only an exact installed copy for this bridge opts in. Never run commands
// read from the router. The two substitutions are the only variable fields.
func lanDNSMark(raw []byte, iface string) string {
	m := dnsMark.FindSubmatch(raw)
	if len(m) != 2 || !dnsBridge.MatchString(iface) {
		return ""
	}
	expected := bytes.ReplaceAll(lanDNSTemplate, []byte("@BRIDGE@"), []byte(iface))
	expected = bytes.ReplaceAll(expected, []byte("@MARK@"), m[1])
	if !bytes.Equal(expected, raw) {
		return ""
	}
	return string(m[1])
}

func installedDNSMark(iface string) string {
	info, err := os.Lstat(lanDNSHook)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || info.Mode().Perm()&0022 != 0 || info.Size() > 64<<10 {
		return ""
	}
	raw, err := os.ReadFile(lanDNSHook)
	if err != nil {
		return ""
	}
	return lanDNSMark(raw, iface)
}

func dnsReturnCount(lines []byte) int {
	n := 0
	for line := range bytes.Lines(lines) {
		if bytes.HasPrefix(line, []byte("-A PREROUTING ")) && bytes.Contains(line, []byte("xkp-dns-udp-v1")) && bytes.HasSuffix(bytes.TrimSpace(line), []byte("-j RETURN")) {
			n++
		}
	}
	return n
}

// WatchLANDNS is bound to the lifetime of the opt-in listener. A firmware
// reload can rebuild mangle independently of the other tables. Repair only
// the affected family and only behind the existing NAT and DROP guards.
func WatchLANDNS(ctx context.Context, iface string, notify func(string, bool)) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		<-ctx.Done()
		return
	}
	failures := map[string]bool{}
	opted := installedDNSMark(iface) != ""
	missing := false
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		mark := installedDNSMark(iface)
		if mark == "" {
			if opted && !missing {
				notify("IPv4/IPv6", false)
				missing = true
			}
			continue
		}
		opted = true
		if missing {
			failures["iptables"], failures["ip6tables"] = true, true
			missing = false
		}
		for _, family := range []struct {
			tool, label string
			count       int
		}{{"iptables", "IPv4", 1}, {"ip6tables", "IPv6", 2}} {
			// Give an in-progress NDM rebuild a chance to finish before
			// racing its hooks or reporting an unnecessary recovery.
			count, err := dnsReturnStatus(ctx, family.count, func() (int, error) {
				check, done := context.WithTimeout(ctx, 3*time.Second)
				defer done()
				cmd := exec.CommandContext(check, family.tool, "-w", "-t", "mangle", "-S", "PREROUTING")
				cmd.Env = firewallEnv
				rows, err := cmd.Output()
				return dnsReturnCount(rows), err
			})
			if err != nil {
				continue
			}
			if count == family.count {
				if failures[family.tool] {
					notify(family.label, true)
					delete(failures, family.tool)
				}
				continue
			}
			if installedDNSMark(iface) != mark {
				break
			}
			repair, cancel := context.WithTimeout(ctx, 6*time.Second)
			// Use the Entware shell that runs the installed NDM hook.
			// The firmware's /bin/sh can reject stdin scripts and options.
			cmd := exec.CommandContext(repair, "/opt/bin/sh", "-s", "--", "repair", iface, mark)
			// Let the shell release its shared NDM/repair lock on timeout.
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
			cmd.WaitDelay = time.Second
			cmd.Env = append(firewallEnv[:len(firewallEnv):len(firewallEnv)], "type="+family.tool)
			cmd.Stdin = bytes.NewReader(lanDNSTemplate)
			err = cmd.Run()
			cancel()
			if ctx.Err() != nil {
				return
			}
			if err == nil || !failures[family.tool] {
				notify(family.label, err == nil)
			}
			failures[family.tool] = err != nil
		}
	}
}

func dnsReturnStatus(ctx context.Context, expected int, read func() (int, error)) (int, error) {
	count, err := read()
	if err != nil || count == expected {
		return count, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(750 * time.Millisecond):
		return read()
	}
}
