// Package ipv6block installs and removes the router hook behind the
// «Блокировать IPv6 — для всех устройств» setting.
package ipv6block

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed ipv6-block.sh
var script []byte

// HookPath is where ndm runs netfilter hooks after every firewall rewrite.
const HookPath = "/opt/etc/ndm/netfilter.d/zz-xkp-ipv6-block.sh"

var env = []string{"PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}

// Script returns the embedded hook (for tests and audits).
func Script() []byte { return append([]byte(nil), script...) }

// Router acts on the real router. Paths are overridable for tests.
type Router struct {
	Path  string
	Shell string
	run   func(ctx context.Context, shell, path, verb string) error
}

func (r Router) path() string {
	if r.Path != "" {
		return r.Path
	}
	return HookPath
}

func (r Router) exec(ctx context.Context, verb string) error {
	shell := r.Shell
	if shell == "" {
		shell = "/bin/sh"
	}
	if r.run != nil {
		return r.run(ctx, shell, r.path(), verb)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, r.path(), verb)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(out.String()); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

func (r Router) supported() error {
	if r.Path == "" && (runtime.GOOS != "linux" || os.Geteuid() != 0) {
		return errors.New("правило ставится только панелью на роутере")
	}
	return nil
}

// Apply installs and activates the hook (all=true) or removes it (all=false).
// Installing verifies the rules are active before reporting success.
func (r Router) Apply(ctx context.Context, all bool) error {
	path := r.path()
	if !all {
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			return nil
		}
		if err := r.supported(); err != nil {
			return err
		}
		if err := r.exec(ctx, "remove"); err != nil {
			return err
		}
		return os.Remove(path)
	}
	if err := r.supported(); err != nil {
		return err
	}
	if cur, err := os.ReadFile(path); err != nil || !bytes.Equal(cur, script) {
		if err := writeAtomic(path, script); err != nil {
			return err
		}
	}
	if err := r.exec(ctx, "apply"); err != nil {
		return err
	}
	return r.exec(ctx, "check")
}

// Active reports whether the installed hook is the current one and its rules
// are in place.
func (r Router) Active(ctx context.Context) bool {
	cur, err := os.ReadFile(r.path())
	if err != nil || !bytes.Equal(cur, script) {
		return false
	}
	return r.exec(ctx, "check") == nil
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".xkp-ipv6-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(0755)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
