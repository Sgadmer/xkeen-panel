package installer

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Earlier versions could install a UDP safety net: the chain XKP_UDP21 in
// filter FORWARD, kept by the hook zzz-xkp-forward.sh and the script
// /opt/sbin/xkp-lan-forward.py. It is retired. The closed policy XKP-Locked
// gives every device behind the VPN no exit at all, so the firmware itself
// drops whatever XKeen does not intercept, IPv4 and IPv6 alike, from the
// first second of boot. The net only dropped packets, never let any through:
// removing it opens nothing that the closed policy does not already close.
const (
	forwardHook   = "/opt/etc/ndm/netfilter.d/zzz-xkp-forward.sh"
	forwardScript = "/opt/sbin/xkp-lan-forward.py"
	forwardChain  = "XKP_UDP21"
)

// firewallRun runs an iptables tool from the firmware's or Entware's
// directories and returns its standard output.
type firewallRun func(ctx context.Context, tool string, args ...string) (string, error)

func runFirewall(ctx context.Context, tool string, args ...string) (string, error) {
	path := ""
	for _, dir := range []string{"/opt/sbin", "/opt/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if info, err := os.Stat(filepath.Join(dir, tool)); err == nil && info.Mode().IsRegular() {
			path = filepath.Join(dir, tool)
			break
		}
	}
	if path == "" {
		return "", exec.ErrNotFound
	}
	sub, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(sub, path, args...)
	cmd.Env = firewallEnv
	out, err := cmd.Output()
	return string(out), err
}

// ForwardInstalled reports whether a file of the retired net is present.
func ForwardInstalled() bool {
	for _, path := range []string{forwardHook, forwardScript} {
		if _, err := os.Lstat(path); err == nil {
			return true
		}
	}
	return false
}

// RetireForward removes what is left of the retired net, once, when the
// panel starts. It reports whether it found anything; an error means a part
// stayed in place (it only ever drops packets) and the next start tries again.
func RetireForward(ctx context.Context) (bool, error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return false, nil
	}
	return retireForward(ctx, forwardHook, forwardScript, runFirewall, time.Second)
}

func retireForward(ctx context.Context, hook, script string, run firewallRun, settle time.Duration) (bool, error) {
	found := false
	// The hook first: a firewall rebuild must not put the chain back.
	if _, err := os.Lstat(hook); err == nil {
		if err := os.Remove(hook); err != nil {
			return found, err
		}
		found = true
	}
	// Then the chain in both families. A hook run that had already started
	// may still add it once: look again after a moment.
	var left error
	for attempt := 0; attempt < 3 && ctx.Err() == nil; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(settle):
			}
		}
		left = nil
		for _, tool := range []string{"iptables", "ip6tables"} {
			removed, err := dropChain(ctx, tool, run)
			found = found || removed
			if err != nil {
				left = err
			}
		}
		if left == nil {
			break
		}
	}
	if left != nil {
		return found, left
	}
	// The script last, once nothing can call it.
	if _, err := os.Lstat(script); err == nil {
		if err := os.Remove(script); err != nil {
			return found, err
		}
		found = true
	}
	return found, nil
}

// dropChain unlinks and deletes the chain in one family and confirms it is
// gone. A family without the tool or the filter table has nothing to remove.
func dropChain(ctx context.Context, tool string, run firewallRun) (bool, error) {
	rules, err := run(ctx, tool, "-w", "-t", "filter", "-S")
	if err != nil {
		return false, nil
	}
	if !strings.Contains(rules, forwardChain) {
		return false, nil
	}
	exists := false
	for _, line := range strings.Split(rules, "\n") {
		fields := strings.Fields(line)
		exists = exists || len(fields) == 2 && fields[0] == "-N" && fields[1] == forwardChain
		// Every jump into the chain, from whatever chain it was linked.
		if len(fields) > 2 && fields[0] == "-A" && fields[len(fields)-1] == forwardChain && fields[len(fields)-2] == "-j" {
			if _, err := run(ctx, tool, append([]string{"-w", "-t", "filter", "-D"}, fields[1:]...)...); err != nil {
				return true, err
			}
		}
	}
	if exists {
		if _, err := run(ctx, tool, "-w", "-t", "filter", "-F", forwardChain); err != nil {
			return true, err
		}
		if _, err := run(ctx, tool, "-w", "-t", "filter", "-X", forwardChain); err != nil {
			return true, err
		}
	}
	after, err := run(ctx, tool, "-w", "-t", "filter", "-S")
	if err != nil {
		return true, err
	}
	if strings.Contains(after, forwardChain) {
		return true, errors.New(tool + ": цепочка " + forwardChain + " осталась")
	}
	return true, nil
}
