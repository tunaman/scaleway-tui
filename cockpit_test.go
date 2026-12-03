package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/scaleway/scaleway-sdk-go/scw"
)

// fakePrometheus serves /prometheus/api/v1/query with canned vectors per
// metric and records the X-Token header it saw.
func fakePrometheus(t *testing.T, wantToken string, bodies map[string]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prometheus/api/v1/query" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Token") != wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := bodies[r.URL.Query().Get("query")]
		if !ok {
			body = `{"status":"success","data":{"resultType":"vector","result":[]}}`
		}
		_, _ = w.Write([]byte(body))
	}))
}

func TestQueryBucketUsage(t *testing.T) {
	srv := fakePrometheus(t, "secret", map[string]string{
		cockpitMetricBytes: `{"status":"success","data":{"resultType":"vector","result":[
			{"metric":{"resource_id":"alpha","region":"nl-ams"},"value":[1733212800,"1048576"]},
			{"metric":{"resource_name":"beta","resource_id":"ignored-id","region":"nl-ams"},"value":[1733212800,"42"]},
			{"metric":{"resource_id":"gamma","region":"fr-par"},"value":[1733212800,"999"]},
			{"metric":{"region":"nl-ams"},"value":[1733212800,"7"]}
		]}}`,
		cockpitMetricObjects: `{"status":"success","data":{"resultType":"vector","result":[
			{"metric":{"resource_id":"alpha"},"value":[1733212800,"12"]}
		]}}`,
	})
	defer srv.Close()

	got, err := queryBucketUsage(srv.URL+"/", "secret", "nl-ams")
	if err != nil {
		t.Fatalf("queryBucketUsage: %v", err)
	}
	if u := got["alpha"]; u.sizeBytes != 1048576 || u.objCount != 12 {
		t.Errorf("alpha = %+v, want 1048576 bytes / 12 objects", u)
	}
	if u, ok := got["beta"]; !ok || u.sizeBytes != 42 {
		t.Errorf("beta = %+v (present %v): resource_name should win over resource_id", u, ok)
	}
	if _, ok := got["gamma"]; ok {
		t.Error("gamma is labelled fr-par and must be skipped for nl-ams")
	}
	if len(got) != 2 {
		t.Errorf("got %d buckets, want 2: %+v", len(got), got)
	}
}

func TestQueryBucketUsageUnauthorized(t *testing.T) {
	srv := fakePrometheus(t, "right", nil)
	defer srv.Close()

	_, err := queryBucketUsage(srv.URL, "wrong", "nl-ams")
	if !errors.Is(err, errCockpitUnauthorized) {
		t.Fatalf("err = %v, want errCockpitUnauthorized", err)
	}
}

func TestQueryBucketUsageQueryError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error"}`))
	}))
	defer srv.Close()

	_, err := queryBucketUsage(srv.URL, "t", "nl-ams")
	if err == nil || !strings.Contains(err.Error(), "parse error") {
		t.Fatalf("err = %v, want the Prometheus error text", err)
	}
}

func cockpitTestModel() rootModel {
	return rootModel{
		activeService: serviceObjectStorage,
		activeRegion:  "nl-ams",
		projectID:     "proj",
		prevBucketSel: -1,
		cockpitState:  cockpitPending,
		buckets: []bucket{
			{name: "alpha"},
			{name: "exact", sizeReady: true, sizeBytes: 5, objCount: 1},
		},
	}
}

func TestApplyCockpitSizes(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // applyCockpitSizes may write the config

	m := cockpitTestModel()
	if cmd := m.maybeCalculateSize(); cmd != nil {
		t.Fatal("exact size must wait while the Cockpit fetch is pending")
	}

	m, cmd := m.applyCockpitSizes(cockpitSizesMsg{
		projectID: "proj",
		region:    scw.RegionNlAms,
		sizes: map[string]bucketUsage{
			"alpha": {sizeBytes: 2048, objCount: 3},
			"exact": {sizeBytes: 9999, objCount: 9},
		},
	})
	if cmd != nil {
		t.Error("selected bucket has a Cockpit size; no exact count should start")
	}
	if b := m.buckets[0]; !b.sizeReady || !b.sizeApprox || b.sizeBytes != 2048 || b.objCount != 3 {
		t.Errorf("alpha = %+v, want approximate 2048 bytes / 3 objects", b)
	}
	if b := m.buckets[1]; b.sizeApprox || b.sizeBytes != 5 {
		t.Errorf("exact = %+v: a Cockpit value must not overwrite an exact count", b)
	}
	if m.cockpitState != cockpitDone {
		t.Errorf("cockpitState = %d, want cockpitDone", m.cockpitState)
	}
}

func TestApplyCockpitSizesFallsBackToExact(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	m := cockpitTestModel()
	m, cmd := m.applyCockpitSizes(cockpitSizesMsg{
		projectID: "proj",
		region:    scw.RegionNlAms,
		err:       errors.New("no Scaleway metrics data source in Cockpit"),
	})
	if cmd == nil {
		t.Fatal("Cockpit failed: the selected bucket should get an exact count")
	}
	if m.cockpitErr == nil {
		t.Error("cockpitErr should record the failure")
	}
}

func TestApplyCockpitSizesIgnoresStale(t *testing.T) {
	m := cockpitTestModel()
	m, cmd := m.applyCockpitSizes(cockpitSizesMsg{
		projectID: "proj",
		region:    scw.RegionFrPar, // region switched meanwhile
		sizes:     map[string]bucketUsage{"alpha": {sizeBytes: 1}},
	})
	if cmd != nil || m.buckets[0].sizeReady || m.cockpitState != cockpitPending {
		t.Error("a result for another region must be ignored")
	}
}

func TestApplyCockpitSizesPersistsToken(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	saveTUIConfig(tuiConfig{ActiveProfile: "p", ActiveRegion: "nl-ams"})

	m := cockpitTestModel()
	m.applyCockpitSizes(cockpitSizesMsg{projectID: "proj", region: scw.RegionNlAms, newToken: "tok"})

	cfg := loadTUIConfig()
	if got := cfg.CockpitTokens[cockpitTokenKey("proj", scw.RegionNlAms)]; got != "tok" {
		t.Errorf("stored token = %q, want tok", got)
	}
	if cfg.ActiveProfile != "p" || cfg.ActiveRegion != "nl-ams" {
		t.Errorf("saving the token clobbered other settings: %+v", cfg)
	}
}
