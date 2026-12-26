package cardcontroller

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// A service address means something only to the core. A device that was moved
// out of the VPN may still hold one for a moment, and its packets would go to
// the provider's default route. A blackhole route drops them in the router;
// it does not touch intercepted traffic, which the firewall hands to the core
// before routes are read, and it only ever refuses packets.
func fakeRouteReady(ctx context.Context, run func(context.Context, ...string) (string, error)) error {
	present := func() (bool, error) {
		out, err := run(ctx, "-4", "route", "show", "table", "main", "root", fakeRange.String())
		if err != nil {
			return false, errors.New("не удалось прочитать таблицу маршрутов роутера")
		}
		found := false
		for line := range strings.SplitSeq(out, "\n") {
			f := strings.Fields(line)
			switch {
			case len(f) == 0:
			case len(f) >= 2 && f[0] == "blackhole" && f[1] == fakeRange.String():
				found = true
			default:
				return false, errors.New("диапазон " + fakeRange.String() + " уже используется в вашей сети")
			}
		}
		return found, nil
	}
	found, err := present()
	if err != nil || found {
		return err
	}
	// add, not replace: somebody else's route is never overwritten.
	_, addErr := run(ctx, "-4", "route", "add", "blackhole", fakeRange.String())
	if found, err = present(); err != nil {
		return err
	}
	if !found || addErr != nil {
		return errors.New("не удалось закрыть диапазон " + fakeRange.String() + " на роутере")
	}
	return nil
}

func routerRoute(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return errors.New("служебные адреса работают только на роутере")
	}
	return fakeRouteReady(ctx, func(ctx context.Context, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ip", args...)
		cmd.Env = []string{"PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
		out, err := cmd.Output()
		return string(out), err
	})
}
