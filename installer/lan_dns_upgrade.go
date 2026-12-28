package installer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

// Fingerprints of earlier templates of the DNS hook. Only an untouched copy of
// one of them is replaced; an edited hook stays the operator's.
var previousLANHooks = map[string]bool{
	// DNS over TCP to the router's own address passed by the redirect.
	"ef2111c6895fd1dd366f726608a20b49b65f7bfc9c028786798f2ed880682b08": true,
	// v4.1.0: with no space left in /var/run the lock stayed behind for good.
	"01ee33bc8d805a174b35a37adfcd1f005ca1ea4e8dc0c5d2af6a37c3d89b205e": true,
}

var hookBridge = regexp.MustCompile(`(?m)^iface=\$\{2:-(br[0-9]{1,3})\}$`)

func renderLANHook(iface, mark string) []byte {
	out := bytes.ReplaceAll(lanDNSTemplate, []byte("@BRIDGE@"), []byte(iface))
	return bytes.ReplaceAll(out, []byte("@MARK@"), []byte(mark))
}

// previousLANMark returns the policy mark of an untouched earlier hook for
// this bridge, "" for anything else.
func previousLANMark(raw []byte, iface string) string {
	mark, bridge := dnsMark.FindSubmatch(raw), hookBridge.FindSubmatch(raw)
	if len(mark) != 2 || len(bridge) != 2 || string(bridge[1]) != iface {
		return ""
	}
	template := bytes.Replace(raw, mark[0], []byte("mark=${3:-@MARK@}"), 1)
	template = bytes.Replace(template, bridge[0], []byte("iface=${2:-@BRIDGE@}"), 1)
	sum := sha256.Sum256(template)
	if !previousLANHooks[hex.EncodeToString(sum[:])] {
		return ""
	}
	return string(mark[1])
}

type hookRunner func(ctx context.Context, path, action string) error

func runLANHook(ctx context.Context, path, action string) error {
	sub, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// The Entware shell runs the hook for the firmware as well.
	args := []string{path, action}
	if action == "" {
		args = []string{"-n", path}
	}
	cmd := exec.CommandContext(sub, "/opt/bin/sh", args...)
	cmd.Env = firewallEnv
	return cmd.Run()
}

// UpgradeLANHook replaces an untouched hook of an earlier version, once, when
// the DNS listener starts. The rules in force stay until the new ones are in
// place: at no moment is the devices' DNS without a redirect. If the new hook
// does not confirm its rules, the earlier one comes back.
func UpgradeLANHook(ctx context.Context, iface string) (bool, error) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 || !dnsBridge.MatchString(iface) {
		return false, nil
	}
	info, err := os.Lstat(lanDNSHook)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 64<<10 {
		return false, nil
	}
	return upgradeLANHook(ctx, lanDNSHook, iface, runLANHook, 2*time.Second)
}

func upgradeLANHook(ctx context.Context, path, iface string, run hookRunner, pause time.Duration) (bool, error) {
	before, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	mark := previousLANMark(before, iface)
	if mark == "" {
		return false, nil
	}
	next := renderLANHook(iface, mark)
	if lanDNSMark(next, iface) != mark {
		return false, errors.New("новый обработчик DNS не прошёл сверку")
	}
	if err := writeHook(path, next, func(staged string) error { return run(ctx, staged, "") }); err != nil {
		return false, err
	}
	// The firmware may be rebuilding the firewall this very second.
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
		if err = run(ctx, path, "apply"); err == nil {
			if err = run(ctx, path, "check"); err == nil {
				return true, nil
			}
		}
	}
	// A panel that is stopping must still leave a working hook behind.
	recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if back := writeHook(path, before, nil); back != nil {
		return false, errors.Join(err, back)
	}
	return false, errors.Join(errors.New("новый обработчик DNS не подтвердил правила, возвращён прежний"), err, run(recovery, path, "apply"))
}

// writeHook replaces the file in one step. The copy is prepared in the parent
// directory: the firmware runs everything it finds next to the hook itself.
func writeHook(path string, content []byte, verify func(staged string) error) error {
	f, err := os.CreateTemp(filepath.Dir(filepath.Dir(path)), ".xkp-lan-dns-*")
	if err != nil {
		return err
	}
	staged := f.Name()
	defer os.Remove(staged)
	_, err = f.Write(content)
	err = errors.Join(err, f.Chmod(0755), f.Sync(), f.Close())
	if err == nil && verify != nil {
		err = verify(staged)
	}
	if err != nil {
		return err
	}
	return os.Rename(staged, path)
}
