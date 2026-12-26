package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"xkeen-panel/installer"
	"xkeen-panel/internal/keenetic"
	"xkeen-panel/internal/lockdown"
	"xkeen-panel/internal/xkeen"
)

// runLockdown is the installer's entry point for the closed policy. inventory,
// plan and verify only read; apply and rollback need -lockdown-confirm.
func runLockdown(cmd string, confirm, restart bool, xkeenJSON string) int {
	env := lockdownEnv(xkeenJSON)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		return 1
	}
	switch cmd {
	case "inventory", "plan":
		inv, err := lockdown.Read(env)
		if err != nil {
			return fail(err)
		}
		fmt.Print(lockdown.Describe(inv, lockdown.MakePlan(inv)))
		return 0
	case "verify":
		rep := lockdown.Verify(ctx, env)
		fmt.Println(rep.String())
		if rep.Failed {
			return 1
		}
		return 0
	case "apply", "rollback":
		if !confirm {
			return fail(fmt.Errorf("%s меняет настройки роутера: сначала посмотрите -lockdown plan, затем добавьте -lockdown-confirm", cmd))
		}
		run := lockdown.Apply
		if cmd == "rollback" {
			run = lockdown.Rollback
		}
		rep, err := run(ctx, env, lockdown.Options{RestartXKeen: restart})
		if len(rep.Lines) > 0 {
			fmt.Println(rep.String())
		}
		if err != nil {
			return fail(err)
		}
		if rep.Failed {
			return 1
		}
		return 0
	default:
		return fail(fmt.Errorf("неизвестная команда %q; доступны: %s", cmd, strings.Join([]string{"inventory", "plan", "apply", "verify", "rollback"}, ", ")))
	}
}

// lockdownEnv is the router as the closed policy's installer sees it.
func lockdownEnv(xkeenJSON string) lockdown.Env {
	token := ""
	if settings, err := xkeen.ReadSettings(xkeenJSON); err == nil {
		token, _ = settings["rci_token"].(string)
	}
	return lockdown.Env{
		Router:    keenetic.NewClient(keenetic.DefaultAddr, token),
		Run:       lockdown.ExecRunner{},
		XKeenJSON: xkeenJSON,
		HookPath:  lockdown.DefaultHookPath,
		StatePath: lockdown.DefaultStatePath,
		XKeenInit: lockdown.DefaultXKeenInit,
		DNSHook:   lockdown.DefaultDNSHook,
		Shell:     "/opt/bin/sh",
	}
}

// retireForwardNet removes the retired UDP safety net (see installer), but
// only on a router whose closed policy XKP-Locked is verified: that policy is
// what makes the net unnecessary. Elsewhere the net stays as it is.
func retireForwardNet(ctx context.Context, xkeenJSON string, log func(string, ...any)) {
	if !installer.ForwardInstalled() {
		return
	}
	check, cancel := context.WithTimeout(ctx, time.Minute)
	rep := lockdown.Verify(check, lockdownEnv(xkeenJSON))
	cancel()
	if rep.Failed {
		log("Прежняя защита UDP оставлена: закрытая политика XKP-Locked не подтверждена")
		return
	}
	removed, err := installer.RetireForward(ctx)
	switch {
	case err != nil:
		log("Не удалось убрать прежнюю защиту UDP: %v. Она только блокирует пакеты; повтор при следующем запуске", err)
	case removed:
		log("Прежняя защита UDP убрана: её работу выполняет закрытая политика XKP-Locked")
	}
}
