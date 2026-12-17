package installer

import (
	"context"
	"testing"
	"time"
)

func TestConfirmForward(t *testing.T) {
	for _, tc := range []struct {
		first, second, cancel, ok bool
		calls                     int
	}{
		{true, false, false, true, 1}, {false, true, false, true, 2}, {false, false, false, false, 2}, {false, true, true, false, 1},
	} {
		calls := 0
		ctx, cancel := context.WithCancel(t.Context())
		ok := confirmForward(ctx, time.Millisecond, func() bool {
			calls++
			if calls == 1 {
				if tc.cancel {
					cancel()
				}
				return tc.first
			}
			return tc.second
		})
		cancel()
		if ok != tc.ok || calls != tc.calls {
			t.Fatal(tc, ok, calls)
		}
	}
}
