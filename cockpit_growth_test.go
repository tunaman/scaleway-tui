package main

import (
	"strings"
	"testing"
)

func TestQueryBucketUsageGrowth(t *testing.T) {
	srv := fakePrometheus(t, "tok", map[string]string{
		cockpitMetricBytes: `{"status":"success","data":{"resultType":"vector","result":[
			{"metric":{"resource_id":"grows"},"value":[1,"300"]},
			{"metric":{"resource_id":"young"},"value":[1,"10"]}]}}`,
		cockpitGrowthQuery: `{"status":"success","data":{"resultType":"vector","result":[
			{"metric":{"resource_id":"grows"},"value":[1,"200"]}]}}`,
	})
	defer srv.Close()

	got, err := queryBucketUsage(srv.URL, "tok", "nl-ams")
	if err != nil {
		t.Fatal(err)
	}
	if u := got["grows"]; !u.hasGrowth || u.growth30d != 200 {
		t.Errorf("grows = %+v, want growth 200", u)
	}
	if u := got["young"]; u.hasGrowth {
		t.Errorf("young = %+v: no sample 30d back means unknown growth", u)
	}
}

func TestApplyCockpitSizesKeepsExactButSetsGrowth(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := cockpitTestModel() // bucket "exact" has an exact count of 5 bytes
	m, _ = m.applyCockpitSizes(cockpitSizesMsg{projectID: "proj", region: "nl-ams",
		sizes: map[string]bucketUsage{"exact": {sizeBytes: 999, growth30d: 7, hasGrowth: true}}})
	if b := m.buckets[1]; b.sizeBytes != 5 || !b.hasGrowth || b.growth30d != 7 {
		t.Errorf("exact = %+v, want exact size kept and growth 7", b)
	}
}

func TestFormatGrowth(t *testing.T) {
	cases := []struct {
		b    bucket
		want string
	}{
		{bucket{}, "—"},
		{bucket{hasGrowth: true}, "0 B"},
		{bucket{hasGrowth: true, growth30d: 1536 << 20}, "+1.5 GB"},
		{bucket{hasGrowth: true, growth30d: -(340 << 20)}, "−340.0 MB"},
		{bucket{hasGrowth: true, growth30d: 1243 << 30}, "+1.2 TB"},
	}
	for _, c := range cases {
		if got := formatGrowth(c.b); got != c.want {
			t.Errorf("formatGrowth(%+v) = %q, want %q", c.b, got, c.want)
		}
	}
}

func TestBucketSortByGrowth(t *testing.T) {
	m := rootModel{buckets: []bucket{
		{name: "unknown"},
		{name: "shrinks", hasGrowth: true, growth30d: -5},
		{name: "fast", hasGrowth: true, growth30d: 900},
		{name: "slow", hasGrowth: true, growth30d: 10},
	}}
	m.bucketSortGrowth = true
	var names []string
	for _, b := range m.filteredBuckets() {
		names = append(names, b.name)
	}
	if got := strings.Join(names, ","); got != "fast,slow,shrinks,unknown" {
		t.Errorf("sorted = %s, want fast,slow,shrinks,unknown", got)
	}
	if m.buckets[0].name != "unknown" {
		t.Error("sorting must not reorder m.buckets itself")
	}

	m.bucketFilter = "s"
	names = nil
	for _, b := range m.filteredBuckets() {
		names = append(names, b.name)
	}
	if got := strings.Join(names, ","); got != "fast,slow,shrinks" {
		t.Errorf("filtered+sorted = %s", got)
	}
}

func TestBucketListGrowthColumn(t *testing.T) {
	m := rootModel{
		activeService: serviceObjectStorage,
		cockpitState:  cockpitDone,
		buckets: []bucket{
			{name: "fast", hasGrowth: true, growth30d: 2 << 30},
			{name: "young"},
		},
	}
	out := stripANSI(m.renderBuckets(120, 12, colBorder))
	for _, want := range []string{"GROWTH 30D", "+2.0 GB", "—"} {
		if !strings.Contains(out, want) {
			t.Errorf("bucket list lacks %q:\n%s", want, out)
		}
	}

	m.bucketSortGrowth = true
	if out := stripANSI(m.renderBuckets(120, 12, colBorder)); !strings.Contains(out, "GROWTH 30D▼") {
		t.Error("header should mark the growth sort")
	}

	m.cockpitState = cockpitIdle
	if out := stripANSI(m.renderBuckets(120, 12, colBorder)); strings.Contains(out, "GROWTH") {
		t.Error("no Cockpit: the growth column should be hidden")
	}
}

func TestBucketSelectedRowPlainWithGrowth(t *testing.T) {
	m := rootModel{
		activeService: serviceObjectStorage,
		cockpitState:  cockpitDone,
		buckets:       []bucket{{name: "fast", hasGrowth: true, growth30d: 2 << 30}},
	}
	out := m.renderBuckets(120, 12, colBorder)
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(stripANSI(line), "▌ fast") {
			// The selected row's content must carry no inner color reset
			// before the growth value, or the highlight stops short.
			inner := line[strings.Index(line, "▌ fast"):]
			if i := strings.Index(inner, "+2.0 GB"); i < 0 || strings.Contains(inner[:i], "\x1b[0m") {
				t.Errorf("selected row has an inner reset: %q", inner)
			}
		}
	}
}

func TestBucketGrowthColumnRightPadding(t *testing.T) {
	m := rootModel{
		activeService: serviceObjectStorage,
		cockpitState:  cockpitDone,
		buckets: []bucket{
			{name: "sel", hasGrowth: true, growth30d: 1 << 30},
			{name: "other", hasGrowth: true, growth30d: 2 << 30},
		},
	}
	out := stripANSI(m.renderBuckets(120, 12, colBorder))
	for _, want := range []string{"+1.0 GB  ", "+2.0 GB  ", "GROWTH 30D  "} {
		if !strings.Contains(out, want) {
			t.Errorf("growth column lacks right padding (%q):\n%s", want, out)
		}
	}
}
