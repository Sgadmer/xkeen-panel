package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"xkeen-panel/internal/cardcontroller"
	"xkeen-panel/internal/models"
	"xkeen-panel/internal/sse"
	"xkeen-panel/internal/xkeen"
)

func TestProbeJobGroups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mihomo.yaml")
	if err := os.WriteFile(path, []byte("mode: rule\nexternal-controller: 127.0.0.1:9090\nsecret: test-only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := xkeen.NewSubscriptionManager(dir)
	data := models.SubscriptionData{CatalogVersion: 1, Servers: []models.Server{
		{ID: 0, SourceID: "a", Country: "NL", RawURI: transactionOldURI, Latency: 20},
		{ID: 5, SourceID: "b", Country: "DE", RawURI: transactionOldURI, Latency: 40},
		{ID: 8, SourceID: "a", Country: "DE", RawURI: transactionNewURI, Latency: 25},
		{ID: 10, SourceID: "a", RawProfile: json.RawMessage(`{"outbounds":[]}`)},
		{ID: 14, SourceID: "legacy", RawURI: "unsupported"},
		{ID: 15, RawURI: "unsupported"},
	}}
	if err := sub.RestoreData(data); err != nil {
		t.Fatal(err)
	}
	cards := cardcontroller.New(path, dir, xkeen.Runtime{}, sub.GetServers)
	cards.SetAutoPoolLimit(1)
	cards.SetCountryPolicy(func() []string { return []string{"DE"} }, func(s models.Server) bool { return s.Country != "DE" })
	_, scopes, err := cards.PoolCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var pool, excluded string
	for _, scope := range scopes {
		if scope.Kind == "all" {
			pool = scope.ID
		}
		if scope.Country == "DE" {
			excluded = scope.ID
		}
	}
	if pool == "" || excluded == "" {
		t.Fatal("missing pool fixture")
	}
	h := Handlers{Cards: cards, Checks: sse.NewProbeJobs(sub, xkeen.ProbeOptions{}, func(servers []models.Server, _ xkeen.ProbeOptions) ([]models.Server, error) {
		return servers, nil
	}, func(context.Context, []models.Server) error { return nil })}
	post := func(body string, status int, ids ...int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.HandleProbeJob(w, httptest.NewRequest(http.MethodPost, "/api/servers/check/job", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s returned %d, want %d: %s", body, w.Code, status, w.Body.String())
		}
		if status == http.StatusAccepted {
			var job sse.ProbeProgress
			if json.Unmarshal(w.Body.Bytes(), &job) != nil || !reflect.DeepEqual(job.IDs, ids) {
				t.Fatalf("%s started %v, want %v", body, job.IDs, ids)
			}
			for deadline := time.Now().Add(2 * time.Second); h.Checks.Running(); {
				if time.Now().After(deadline) {
					t.Fatal("job did not finish")
				}
				time.Sleep(time.Millisecond)
			}
		}
	}
	for _, body := range []string{
		`{"source_id":null}`, `{"source_id":""}`, `{"source_id":" a"}`, `{"source_id":"unknown"}`, `{"source_id":7}`,
		`{"pool_id":null}`, `{"pool_id":""}`, `{"pool_id":false}`, `{"pool_id":"unknown"}`, `{"pool_id":"` + excluded + `"}`,
		`{"pool_id":"` + pool + `","source_id":"a"}`, `{"source_id":"a","server_ids":[0]}`, `{"pool_id":"` + pool + `","server_ids":null}`,
		`{"source_id":"a","source_id":"b"}`, `{"source_id":"a"}{}`, `{"source_id":"a","other":true}`,
	} {
		post(body, http.StatusBadRequest)
	}
	if h.Checks.Snapshot().Run != 0 {
		t.Fatal("invalid group started a job")
	}
	post(`{"pool_id":"`+pool+`"}`, http.StatusAccepted, 0)
	// A changed policy and ranking must take effect without refreshing the browser.
	cards.SetCountryPolicy(nil, nil)
	data.Servers[2].Latency = 5
	if err := sub.RestoreData(data); err != nil {
		t.Fatal(err)
	}
	post(`{"pool_id":"`+pool+`"}`, http.StatusAccepted, 8)
	h.Cards = nil
	post(`{"pool_id":"`+pool+`"}`, http.StatusBadRequest)
	post(`{"source_id":"a"}`, http.StatusAccepted, 0, 8, 10)
	post(`{"source_id":"b"}`, http.StatusAccepted, 5)
	post(`{"source_id":"legacy"}`, http.StatusAccepted, 14, 15)
	post(`{}`, http.StatusAccepted, 0, 5, 8, 10, 14, 15)
}

func TestProbeJobServerIDs(t *testing.T) {
	sub := xkeen.NewSubscriptionManager(t.TempDir())
	data := models.SubscriptionData{CatalogVersion: 1, Servers: []models.Server{
		{ID: 0, RawURI: "fixture-a", Latency: 10},
		{ID: 5, RawURI: "fixture-b", Latency: 20},
		{ID: 8, RawURI: "fixture-c", Latency: 30},
	}}
	if err := sub.RestoreData(data); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	defer close(release)
	h := Handlers{Checks: sse.NewProbeJobs(sub, xkeen.ProbeOptions{}, func(servers []models.Server, options xkeen.ProbeOptions) ([]models.Server, error) {
		select {
		case <-release:
		case <-options.Context.Done():
			return nil, options.Context.Err()
		}
		for i := range servers {
			servers[i].Latency, servers[i].ProbeKind = 37, "https"
		}
		return servers, nil
	}, nil)}
	call := func(method, body string, want int) sse.ProbeProgress {
		t.Helper()
		w := httptest.NewRecorder()
		h.HandleProbeJob(w, httptest.NewRequest(method, "/api/servers/check/job", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %q: got %d, want %d", method, body, w.Code, want)
		}
		var progress sse.ProbeProgress
		if want < 300 {
			if err := json.Unmarshal(w.Body.Bytes(), &progress); err != nil {
				t.Fatal(err)
			}
		}
		return progress
	}
	for _, body := range []string{
		`{"server_ids":[]}`, `{"server_ids":null}`, `{"server_ids":[null]}`,
		`{"server_ids":[-1]}`, `{"server_ids":[0,99]}`, `{"server_ids":["0"]}`,
		`{"server_ids":[1.5]}`, `{"ids":[0]}`, `{}` + " {}", "null", `{"server_ids":`,
	} {
		call(http.MethodPost, body, http.StatusBadRequest)
	}
	if progress := call(http.MethodGet, "", http.StatusOK); progress.Run != 0 {
		t.Fatal("invalid request started a job")
	}
	selected := call(http.MethodPost, `{"server_ids":[8,0,0]}`, http.StatusAccepted)
	if !selected.Running || !reflect.DeepEqual(selected.IDs, []int{0, 8}) {
		t.Fatalf("unexpected selected job %+v", selected)
	}
	call(http.MethodPost, `{"server_ids":[5]}`, http.StatusConflict)
	if p := call(http.MethodPost, "", http.StatusAccepted); p.Run != selected.Run || !reflect.DeepEqual(p.IDs, selected.IDs) {
		t.Fatal("legacy request did not join the active job")
	}
	if p := call(http.MethodGet, "", http.StatusOK); !p.Running || p.Run != selected.Run {
		t.Fatal("detached request lost its job")
	}
	waitDone := func() sse.ProbeProgress {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
			if p := call(http.MethodGet, "", http.StatusOK); !p.Running {
				return p
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("background job did not finish")
		return sse.ProbeProgress{}
	}
	release <- struct{}{}
	if p := waitDone(); p.Error != "" || len(p.Results) != 2 {
		t.Fatalf("unexpected completed job %+v", p)
	}
	saved := sub.GetServers()
	if saved[0].Latency != 37 || saved[2].Latency != 37 || !reflect.DeepEqual(saved[1], data.Servers[1]) {
		t.Fatal("subset results were not merged into the catalog")
	}
	all := call(http.MethodPost, "", http.StatusAccepted)
	if all.Run != selected.Run+1 || !reflect.DeepEqual(all.IDs, []int{0, 5, 8}) {
		t.Fatalf("legacy check-all selected wrong servers %+v", all)
	}
	release <- struct{}{}
	waitDone()
}
