package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/scaleway/scaleway-sdk-go/scw"
)

const day = 24 * 3600

func pts(vals ...int64) []trendPoint {
	out := make([]trendPoint, len(vals))
	for i, v := range vals {
		out[i] = trendPoint{ts: int64(i) * day, bytes: v}
	}
	return out
}

func TestSparkline(t *testing.T) {
	if got := sparkline(pts(0, 7, 14)); got != "▁▄█" {
		t.Errorf("sparkline = %q, want ▁▄█", got)
	}
	if got := sparkline(pts(5, 5, 5)); got != "▁▁▁" {
		t.Errorf("flat sparkline = %q, want ▁▁▁", got)
	}
	if got := sparkline(nil); got != "" {
		t.Errorf("empty sparkline = %q", got)
	}
}

func TestTrendDelta(t *testing.T) {
	// 31 daily points, growing 10 bytes a day.
	vals := make([]int64, 31)
	for i := range vals {
		vals[i] = int64(i) * 10
	}
	p := pts(vals...)
	if d, covered, ok := trendDelta(p, 7); !ok || d != 70 || covered != 7 {
		t.Errorf("7d delta = %d over %dd (ok %v), want 70 over 7d", d, covered, ok)
	}
	if d, covered, ok := trendDelta(p, 30); !ok || d != 300 || covered != 30 {
		t.Errorf("30d delta = %d over %dd (ok %v), want 300 over 30d", d, covered, ok)
	}
	// A bucket with only 3 days of history reports the span it has.
	if d, covered, ok := trendDelta(pts(100, 50, 20), 30); !ok || d != -80 || covered != 2 {
		t.Errorf("young bucket delta = %d over %dd (ok %v), want -80 over 2d", d, covered, ok)
	}
	if _, _, ok := trendDelta(pts(1), 7); ok {
		t.Error("a single point has no delta")
	}
}

func TestFormatBytesDelta(t *testing.T) {
	for in, want := range map[int64]string{2048: "+2.00 KB", -5: "−5 B", 0: "±0 B"} {
		if got := formatBytesDelta(in); got != want {
			t.Errorf("formatBytesDelta(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFetchBucketTrend(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prometheus/api/v1/query_range" || r.Header.Get("X-Token") != "tok" {
			http.Error(w, "bad request", http.StatusUnauthorized)
			return
		}
		gotQuery = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[
			{"metric":{},"values":[[1000,"10"],[2000,"20"],[3000,"35"]]}]}}`))
	}))
	defer srv.Close()

	m := rootModel{cockpitURL: srv.URL, cockpitToken: "tok", projectID: "proj", activeRegion: "nl-ams"}
	msg := m.fetchBucketTrend("my-bucket")().(bucketTrendMsg)
	if msg.err != nil {
		t.Fatalf("err: %v", msg.err)
	}
	if !strings.Contains(gotQuery, `resource_id="my-bucket"`) || !strings.HasPrefix(gotQuery, "sum(") {
		t.Errorf("query = %q, want a sum over resource_id=\"my-bucket\"", gotQuery)
	}
	if len(msg.points) != 3 || msg.points[2] != (trendPoint{ts: 3000, bytes: 35}) {
		t.Errorf("points = %+v", msg.points)
	}
}

func TestTrendFetchedOnSelection(t *testing.T) {
	m := rootModel{
		activeService: serviceObjectStorage,
		activeRegion:  "nl-ams",
		projectID:     "proj",
		prevBucketSel: -1,
		cockpitState:  cockpitDone,
		cockpitURL:    "http://cockpit.invalid",
		cockpitToken:  "tok",
		buckets:       []bucket{{name: "alpha", sizeReady: true, sizeApprox: true}},
	}
	if cmd := m.maybeCalculateSize(); cmd == nil || m.bucketTrendLoading != "alpha" {
		t.Fatal("selecting a bucket should start its trend fetch")
	}
	if cmd := m.maybeCalculateSize(); cmd != nil {
		t.Error("a trend already loading must not be fetched again")
	}

	m, _ = m.applyBucketTrend(bucketTrendMsg{bucket: "alpha", projectID: "proj", region: scw.RegionNlAms, points: pts(1, 2)})
	if m.bucketTrendLoading != "" || len(m.bucketTrends["alpha"].points) != 2 {
		t.Fatalf("trend not cached: loading=%q trends=%+v", m.bucketTrendLoading, m.bucketTrends)
	}
	m.prevBucketSel = -1
	if cmd := m.maybeCalculateSize(); cmd != nil {
		t.Error("a cached trend must not be fetched again")
	}

	out := m.renderBucketDetail()
	if !strings.Contains(out, "Trend (30d)") || !strings.Contains(out, "▁█") {
		t.Errorf("detail pane lacks the trend:\n%s", out)
	}
}

func TestTrendHiddenWithoutCockpit(t *testing.T) {
	m := rootModel{buckets: []bucket{{name: "alpha"}}}
	if strings.Contains(m.renderBucketDetail(), "Trend") {
		t.Error("no Cockpit: the trend section should not render")
	}
}
