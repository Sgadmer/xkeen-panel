package installer

import (
	"bytes"
	"context"
	_ "embed"
	"os"
	"os/exec"
	"runtime"
	"time"
)

//go:embed lan_forward.py
var forwardPolicy []byte

//go:embed lan-forward.sh
var forwardEntry []byte

const forwardHook = "/opt/etc/ndm/netfilter.d/zzz-xkp-forward.sh"

func installedForwardFile(path string, expected []byte) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0100 == 0 || info.Size() != int64(len(expected)) {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && bytes.Equal(data, expected)
}

// Only a reviewed installation opts in. The NDM event hook handles filter
// rebuilds; this loop also notices a stale chain after a manual XKeen change.
func WatchForward(ctx context.Context, iface string, notify func(bool)) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	failed := false
	opted := installedForwardFile(forwardHook, forwardEntry)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !installedForwardFile(forwardHook, forwardEntry) {
			if opted && !failed {
				notify(false)
				failed = true
			}
			continue
		}
		opted = true
		ok := confirmForward(ctx, time.Second, func() bool {
			if !installedForwardFile(forwardHook, forwardEntry) {
				return false
			}
			ok := installedDNSMark(iface) != "" && installedForwardFile("/opt/sbin/xkp-lan-forward.py", forwardPolicy)
			if ok {
				for _, action := range []string{"apply", "check"} {
					sub, cancel := context.WithTimeout(ctx, 8*time.Second)
					cmd := exec.CommandContext(sub, "/opt/bin/python3", "-IB", "-", action)
					cmd.Env = firewallEnv
					cmd.Stdin = bytes.NewReader(forwardPolicy)
					err := cmd.Run()
					cancel()
					if err != nil {
						ok = false
						break
					}
				}
			}
			return ok
		})
		if ctx.Err() == nil && ok == failed {
			notify(ok)
		}
		failed = !ok
	}
}

// NDM may have removed the mangle source rules while the independent
// FORWARD rule continues dropping packets. Confirm the full layout after
// the hook settles. Never remove or disable a rule while waiting.
func confirmForward(ctx context.Context, delay time.Duration, check func() bool) bool {
	if check() {
		return true
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return check()
	}
}
