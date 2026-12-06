package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	cockpit "github.com/scaleway/scaleway-sdk-go/api/cockpit/v1"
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

func TestApplyCockpitSizesPersistsTokenWhenStale(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// The region switched while the fetch was in flight: the sizes must be
	// dropped, but the one-time token secret still has to be stored (under
	// the message's own project/region), or the token is orphaned forever.
	m := cockpitTestModel()
	m, cmd := m.applyCockpitSizes(cockpitSizesMsg{
		projectID: "proj",
		region:    scw.RegionFrPar,
		newToken:  "tok-fr",
	})
	if cmd != nil {
		t.Error("a stale result must not start any command")
	}
	if m.cockpitState != cockpitPending {
		t.Error("a stale result must not change the model state")
	}
	cfg := loadTUIConfig()
	if got := cfg.CockpitTokens[cockpitTokenKey("proj", scw.RegionFrPar)]; got != "tok-fr" {
		t.Errorf("stored token = %q, want tok-fr under the message's project/region", got)
	}
}

// fakeCockpitAPI serves the Cockpit token endpoints. The first CreateToken
// call answers with the given status; later ones succeed. It records which
// token IDs were deleted.
func fakeCockpitAPI(t *testing.T, firstCreateStatus int) (*httptest.Server, *[]string) {
	t.Helper()
	var creates int
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The SDK only decodes application/json responses (and errors on
		// anything else), so set the header like the real API does.
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost: // CreateToken
			creates++
			if creates == 1 {
				w.WriteHeader(firstCreateStatus)
				_, _ = w.Write([]byte(`{"message":"resource token: resource already exists"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"tok-new","secret_key":"fresh-secret"}`))
		case http.MethodGet: // ListTokens
			_, _ = w.Write([]byte(`{"total_count":2,"tokens":[
				{"id":"tok-unrelated","name":"my-own-token"},
				{"id":"tok-stale","name":"` + cockpitTokenName + `"}]}`))
		case http.MethodDelete: // DeleteToken
			deleted = append(deleted, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &deleted
}

func cockpitTestAPI(t *testing.T, srvURL string) *cockpit.RegionalAPI {
	t.Helper()
	client, err := scw.NewClient(scw.WithAPIURL(srvURL), scw.WithAuth("SCW1234567890ABCDEFG", "12345678-1234-1234-1234-123456789abc"))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return cockpit.NewRegionalAPI(client)
}

func TestCreateCockpitTokenRecoversFromConflict(t *testing.T) {
	// An orphaned token with the same name makes CreateToken fail with 409;
	// the stale token must be deleted and creation retried once.
	srv, deleted := fakeCockpitAPI(t, http.StatusConflict)

	secret, err := createCockpitToken(cockpitTestAPI(t, srv.URL), "proj", scw.RegionNlAms)
	if err != nil {
		t.Fatalf("createCockpitToken: %v", err)
	}
	if secret != "fresh-secret" {
		t.Errorf("secret = %q, want fresh-secret", secret)
	}
	if len(*deleted) != 1 || (*deleted)[0] != "tok-stale" {
		t.Errorf("deleted = %v, want [tok-stale] (the scw-tui token only)", *deleted)
	}
}

func TestCreateCockpitTokenNonConflictError(t *testing.T) {
	// A non-409 failure must pass through untouched — no list/delete retry.
	srv, deleted := fakeCockpitAPI(t, http.StatusForbidden)

	_, err := createCockpitToken(cockpitTestAPI(t, srv.URL), "proj", scw.RegionNlAms)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want the 403 error", err)
	}
	if len(*deleted) != 0 {
		t.Errorf("deleted = %v, want nothing on a non-conflict error", *deleted)
	}
}
