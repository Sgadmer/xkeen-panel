package monitor

import (
	"testing"
	"xkeen-panel/internal/models"
)

func TestServiceVerdictNeedsConfirmedProbe(t *testing.T) {
	label := []string{"Видео"}
	down, unknown := serviceVerdict([]models.ServiceRouteHealth{{Services: label, Unknown: true}}, nil)
	if !unknown || len(down) > 0 {
		t.Fatal("local API error reported as route failure")
	}
	down, unknown = serviceVerdict([]models.ServiceRouteHealth{{Services: label}}, down)
	if unknown || len(down) != 1 {
		t.Fatal("missed confirmed outage")
	}
	down, unknown = serviceVerdict(nil, down)
	if !unknown || len(down) != 1 {
		t.Fatal("missing data reported recovery")
	}
	down, unknown = serviceVerdict([]models.ServiceRouteHealth{{Services: label, OK: true}}, down)
	if unknown || len(down) != 0 {
		t.Fatal("missed recovery")
	}
}
