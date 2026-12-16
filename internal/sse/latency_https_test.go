package sse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/models"
	"xkeen-panel/internal/xkeen"
)

func newHTTPSLatencyHandler(sub *xkeen.SubscriptionManager, runtime func() xkeen.Runtime, stateDir string, concurrency int, timeout time.Duration, probe func(xkeen.Runtime, []models.Server, xkeen.ProbeOptions) ([]models.Server, error)) http.HandlerFunc {
	jobs := NewProbeJobs(sub, xkeen.ProbeOptions{StateDir: stateDir, Concurrency: concurrency, Timeout: timeout}, func(s []models.Server, o xkeen.ProbeOptions) ([]models.Server, error) { return probe(runtime(), s, o) }, nil)
	return jobs.Stream
}

func httpsTestSubscription(t *testing.T) *xkeen.SubscriptionManager {
	t.Helper()
	dir := t.TempDir()
	data := models.SubscriptionData{Servers: []models.Server{{ID: 7, Name: "Synthetic", Protocol: "hysteria2",
		Address: "private-endpoint.invalid", Port: 443, RawURI: "hy2://PRIVATE_FAKE_VALUE@private-endpoint.invalid",
		RawOutbound: json.RawMessage(`{"password":"PRIVATE_FAKE_VALUE"}`), Latency: -1}}}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "subscription.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	sub := xkeen.NewSubscriptionManager(dir)
	if err := sub.Load(); err != nil {
		t.Fatal(err)
	}
	return sub
}

func TestProbeGroupResolvesAfterBackgroundSave(t *testing.T) {
	sub := xkeen.NewSubscriptionManager(t.TempDir())
	data := models.SubscriptionData{CatalogVersion: 1, Servers: []models.Server{{ID: 0}, {ID: 5}}}
	if err := sub.RestoreData(data); err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	jobs := NewProbeJobs(sub, xkeen.ProbeOptions{}, func(servers []models.Server, options xkeen.ProbeOptions) ([]models.Server, error) {
		if servers[0].ID == 0 {
			options.OnResult(servers[0])
			close(ready)
		}
		<-options.Context.Done()
		return nil, options.Context.Err()
	}, func(context.Context, []models.Server) error {
		// Completing the background job changes the best member.
		data.Servers[1].Latency = 10
		return sub.RestoreData(data)
	})
	defer jobs.Cancel()
	if !jobs.StartBackground([]int{0}) {
		t.Fatal("background job did not start")
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("background job did not report")
	}
	if _, err := jobs.StartGroup(func([]models.Server) ([]int, error) { return nil, nil }); !errors.Is(err, ErrProbeIDs) || !jobs.Running() {
		t.Fatal("empty group interrupted background check")
	}
	selectBest := func(servers []models.Server) ([]int, error) {
		if servers[1].Latency == 10 {
			return []int{5}, nil
		}
		return []int{0}, nil
	}
	job, err := jobs.StartGroup(selectBest)
	if err != nil || len(job.IDs) != 1 || job.IDs[0] != 5 || job.Background {
		t.Fatal("stale pool after background save", job, err)
	}
	if _, err := jobs.StartGroup(selectBest); !errors.Is(err, ErrProbeBusy) || jobs.Snapshot().Stopped {
		t.Fatal("second group interrupted a manual check")
	}
}

func TestHTTPSLatencyStreamUsesNativeBatchAndNeverSendsCredentials(t *testing.T) {
	sub := httpsTestSubscription(t)
	called := false
	probe := func(rt xkeen.Runtime, servers []models.Server, options xkeen.ProbeOptions) ([]models.Server, error) {
		called = true
		if rt.Core != xkeen.CoreXray || options.Context == nil || options.Concurrency != 3 || options.Timeout != 8*time.Second || options.StateDir != "private-state" {
			t.Error("incorrect native probe options")
		}
		servers[0].Latency = 34
		servers[0].ProbeKind = "https"
		servers[0].LastChecked = time.Now()
		return servers, nil
	}
	handler := newHTTPSLatencyHandler(sub, func() xkeen.Runtime { return xkeen.Runtime{Core: xkeen.CoreXray} }, "private-state", 3, 8*time.Second, probe)
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/servers/check", nil))
	body := response.Body.String()
	if !called || !strings.Contains(body, "event: latency") || !strings.Contains(body, `"latency_ms":34`) || !strings.Contains(body, "event: done") || !strings.Contains(body, "event: progress") {
		t.Fatal("native HTTPS results were not streamed")
	}
	for _, private := range []string{"PRIVATE_FAKE_VALUE", "private-endpoint.invalid", "raw_uri", "raw_outbound", "hy2://"} {
		if strings.Contains(body, private) {
			t.Fatal("private endpoint data appeared in SSE")
		}
	}
	if saved := sub.GetServers()[0]; saved.Latency != 34 || saved.ProbeKind != "https" {
		t.Fatal("HTTPS result was not saved")
	}
}

func TestHTTPSLatencyStreamSanitizesProbeErrors(t *testing.T) {
	sub := httpsTestSubscription(t)
	handler := newHTTPSLatencyHandler(sub, func() xkeen.Runtime { return xkeen.Runtime{} }, "", 3, 8*time.Second,
		func(xkeen.Runtime, []models.Server, xkeen.ProbeOptions) ([]models.Server, error) {
			return nil, errors.New("PRIVATE_FAKE_VALUE https://private-endpoint.invalid/token")
		})
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest("GET", "/api/servers/check", nil))
	body := response.Body.String()
	if !strings.Contains(body, "event: failure") || strings.Contains(body, "PRIVATE_FAKE_VALUE") || strings.Contains(body, "private-endpoint.invalid") || strings.Contains(body, "event: done") {
		t.Fatal("error was not safely reported")
	}
}

func TestHTTPSLatencyJobSurvivesDisconnectAndJoinsConcurrentClients(t *testing.T) {
	sub := httpsTestSubscription(t)
	started, release := make(chan struct{}), make(chan struct{})
	jobs := NewProbeJobs(sub, xkeen.ProbeOptions{},
		func(servers []models.Server, options xkeen.ProbeOptions) ([]models.Server, error) {
			servers[0].Latency, servers[0].ProbeKind = 27, "https"
			options.OnResult(servers[0])
			close(started)
			<-release
			return servers, options.Context.Err()
		}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		jobs.Stream(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/servers/check", nil).WithContext(ctx))
		close(finished)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("background probe was not started")
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("client did not detach")
	}
	run := jobs.start()
	if s := jobs.Snapshot(); !s.Running || s.Run != 1 || len(s.Results) != 1 || s.Results[0].Latency != 27 {
		t.Fatalf("lost progress %+v", s)
	}
	close(release)
	select {
	case <-run.done:
	case <-time.After(time.Second):
		t.Fatal("did not finish")
	}
	if jobs.Snapshot().Running || sub.GetServers()[0].Latency != 27 {
		t.Fatal("detached job did not commit its result")
	}
}
