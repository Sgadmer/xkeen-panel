package cardcontroller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestPoolReasonsDoNotExposeConfiguration(t *testing.T) {
	const private = "https://user:private@example.com/token"
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%s: %w", private, context.DeadlineExceeded), "время"},
		{apiResponseError(503), "503"},
		{&poolStepError{errors.New(private), "не удалось собрать профиль"}, "профиль"},
		{fmt.Errorf("%s: %w", private, errPoolGroup), "группа пула"},
		{errors.New(private), "маршрутов"},
	} {
		got := poolUpdateReason(tc.err)
		if strings.Contains(got, private) || !strings.Contains(got, tc.want) {
			t.Errorf("unsafe or uninformative reason %q", got)
		}
	}
}
