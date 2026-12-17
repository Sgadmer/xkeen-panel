package cardcontroller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDeferredUpdateIsNeutralAndCoalesced(t *testing.T) {
	c := &Controller{}
	var logs []string
	c.SetPanelLogger(func(s string, args ...any) { logs = append(logs, fmt.Sprintf(s, args...)) })
	for i := 0; i < 3; i++ {
		if err := c.finishPoolUpdate(&deferredSwap{}); err != nil || !c.PoolUpdatePending() {
			t.Fatal("busy swap was reported as a failure or dropped", err)
		}
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "лимит") {
		t.Fatal("missing or repeated reason", logs)
	}
	if err := c.finishPoolUpdate(nil); err != nil || c.PoolUpdatePending() || len(logs) != 2 {
		t.Fatal("completion did not clear the status", logs)
	}
	c.finishPoolUpdate(nil)
	if len(logs) != 2 {
		t.Fatal("idle tasks must not repeat completion")
	}
	c.finishPoolUpdate(&deferredSwap{})
	err := errors.New("Mihomo отклонил конфигурацию карточек")
	if c.finishPoolUpdate(err) != err || c.PoolUpdatePending() || !strings.Contains(logs[len(logs)-1], err.Error()) {
		t.Fatal("real failure was lost or masked", logs)
	}
}

func TestPoolReasonsDoNotExposeConfiguration(t *testing.T) {
	const private = "https://user:private@example.com/token"
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%s: %w", private, context.DeadlineExceeded), "время"},
		{apiResponseError(503), "503"},
		{&poolStepError{errors.New(private), "не удалось собрать профиль"}, "профиль"},
		{errors.New("ядро пула не сообщило о сервере " + private), "выбранного сервера"},
		{errors.New(private), "маршрутов"},
	} {
		got := poolUpdateReason(tc.err)
		if strings.Contains(got, private) || !strings.Contains(got, tc.want) {
			t.Errorf("unsafe or uninformative reason %q", got)
		}
	}
}

func TestDeferredSwapWaitsOnlyForBusyWorkers(t *testing.T) {
	retired := map[string]retiredWorker{}
	chains := [][]string{{"active"}}
	for i := range maxRetired {
		id := fmt.Sprint(i)
		addEndpoint(retired, id, id)
		chains = append(chains, []string{id})
	}
	w := &deferredSwap{proposed: map[string]retiredWorker{}}
	addEndpoint(w.proposed, "new", "active")
	now := time.Now()
	if w.fits(retired, chains, true, now) || w.fits(retired, nil, false, now) {
		t.Fatal("slot invented during saturation or monitor outage")
	}
	if !w.fits(retired, chains[1:], true, now) || !w.fits(retired, chains[:len(chains)-1], true, now) {
		t.Fatal("a released slot was not detected")
	}
	if len(retired) != maxRetired {
		t.Fatal("waiting probe changed the active set")
	}
}
