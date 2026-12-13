package main

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestOneServiceFailureDoesNotKillDashboard is the core of this change: with
// the old monolithic dataMsg a cluster or bucket listing failure returned an
// errMsg that replaced the whole dashboard with an error pane. Now a single
// service failing must not stop the others, must not raise the error pane, and
// must still let the load complete (the loading flag clears once every message
// lands, even one that errored).
func TestOneServiceFailureDoesNotKillDashboard(t *testing.T) {
	m := rootModel{loading: true}
	m.pendingLoads = loadServiceCount

	msgs := []tea.Msg{
		projectsMsg{},
		clustersMsg{err: errors.New("k8s api down")},
		loadServersMsg{},
		loadVolumesMsg{},
		loadFIPsMsg{},
		bucketsMsg{},
		registryMsg{},
		secretsMsg{},
	}
	for _, msg := range msgs {
		updated, _ := m.Update(msg)
		m = updated.(rootModel)
	}
	if m.err != nil {
		t.Errorf("a single service failure raised the dashboard error pane: %v", m.err)
	}
	if m.loading {
		t.Error("the load should still complete when one service errors")
	}
	if m.clusterFetchErr == nil {
		t.Error("clusterFetchErr should record the failure")
	}
	// The errored service's card stays on its placeholder; the others flip.
	if m.clustersLoaded {
		t.Error("clustersLoaded should stay false when the cluster fetch errored")
	}
	if !m.serversLoaded || !m.bucketsLoaded {
		t.Error("other services' cards should still load when one errors")
	}
}

// TestClusterFetchErrorKeepsLastGood checks a cluster listing failure keeps the
// last known good clusters and records the error without touching m.err.
func TestClusterFetchErrorKeepsLastGood(t *testing.T) {
	m := rootModel{loading: true, clusters: []cluster{{id: "c1", name: "prod", status: "ready"}}}
	m.pendingLoads = loadServiceCount

	updated, _ := m.Update(clustersMsg{err: errors.New("boom")})
	m2 := updated.(rootModel)
	if m2.err != nil {
		t.Error("cluster fetch error should not raise the dashboard error pane")
	}
	if m2.clusterFetchErr == nil {
		t.Error("clusterFetchErr should be set")
	}
	if len(m2.clusters) != 1 || m2.clusters[0].name != "prod" {
		t.Error("last known good clusters should be kept on error")
	}
}

// TestBucketFetchErrorKeepsLastGood checks the same for buckets.
func TestBucketFetchErrorKeepsLastGood(t *testing.T) {
	m := rootModel{loading: true, buckets: []bucket{{name: "assets"}}}
	m.pendingLoads = loadServiceCount

	updated, _ := m.Update(bucketsMsg{err: errors.New("boom")})
	m2 := updated.(rootModel)
	if m2.err != nil {
		t.Error("bucket fetch error should not raise the dashboard error pane")
	}
	if m2.bucketFetchErr == nil {
		t.Error("bucketFetchErr should be set")
	}
	if len(m2.buckets) != 1 || m2.buckets[0].name != "assets" {
		t.Error("last known good buckets should be kept on error")
	}
}

// TestServerPollFailureKeepsLastGood checks a transient poll failure keeps the
// last known good servers (and does not wipe the list or raise the error pane)
// — the latent bug where fetchServers returned a fatal errMsg.
func TestServerPollFailureKeepsLastGood(t *testing.T) {
	m := rootModel{servers: []instanceServer{{id: "s1", name: "web", status: "running"}}}

	updated, _ := m.Update(serversMsg{err: errors.New("timeout")})
	m2 := updated.(rootModel)
	if m2.err != nil {
		t.Error("server poll failure should not raise the dashboard error pane")
	}
	if m2.serverFetchErr == nil {
		t.Error("serverFetchErr should be set")
	}
	if len(m2.servers) != 1 || m2.servers[0].name != "web" {
		t.Error("last known good servers should be kept on poll failure")
	}
}

// TestFetchErrorClearedOnSuccess checks a later successful fetch clears the
// recorded error.
func TestFetchErrorClearedOnSuccess(t *testing.T) {
	m := rootModel{loading: true, clusterFetchErr: errors.New("old"), serverFetchErr: errors.New("old")}
	m.pendingLoads = loadServiceCount

	updated, _ := m.Update(clustersMsg{clusters: []cluster{{id: "c1", name: "prod"}}})
	m2 := updated.(rootModel)
	if m2.clusterFetchErr != nil {
		t.Error("clusterFetchErr should be cleared on a successful fetch")
	}
	if len(m2.clusters) != 1 || m2.clusters[0].name != "prod" {
		t.Error("clusters should be updated on success")
	}

	// serversMsg is the poll path; a success there clears serverFetchErr too.
	m3 := rootModel{serverFetchErr: errors.New("old")}
	updated, _ = m3.Update(serversMsg{servers: []instanceServer{{id: "s1", name: "web"}}})
	m4 := updated.(rootModel)
	if m4.serverFetchErr != nil {
		t.Error("serverFetchErr should be cleared on a successful fetch")
	}
}

// TestClusterPaneShowsFetchError checks the K8s pane surfaces the error instead
// of claiming the region is empty.
func TestClusterPaneShowsFetchError(t *testing.T) {
	m := rootModel{
		width: 120, height: 40, state: stateDashboard,
		activeService: serviceK8s, loading: false,
		clusterFetchErr: errors.New("k8s api down"),
	}
	out := stripANSI(m.drawDashboard())
	if !strings.Contains(out, "Cluster fetch failed") {
		t.Error("clusters pane should show the fetch error")
	}
	if strings.Contains(out, "No clusters found") {
		t.Error("clusters pane should not claim the region is empty when the fetch failed")
	}
}

// TestServerPaneShowsFetchError checks the Instances pane surfaces the error.
func TestServerPaneShowsFetchError(t *testing.T) {
	m := rootModel{
		width: 120, height: 40, state: stateDashboard,
		activeService: serviceInstance, loading: false,
		serverFetchErr: errors.New("instance api down"),
	}
	out := stripANSI(m.drawDashboard())
	if !strings.Contains(out, "Server fetch failed") {
		t.Error("servers pane should show the fetch error")
	}
}

// TestBucketPaneShowsFetchError checks the Object Storage pane surfaces the error.
func TestBucketPaneShowsFetchError(t *testing.T) {
	m := rootModel{
		width: 120, height: 40, state: stateDashboard,
		activeService: serviceObjectStorage, loading: false,
		bucketFetchErr: errors.New("s3 unreachable"),
	}
	out := stripANSI(m.drawDashboard())
	if !strings.Contains(out, "Bucket fetch failed") {
		t.Error("buckets pane should show the fetch error")
	}
}
