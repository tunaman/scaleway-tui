package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestCmpStr(t *testing.T) {
	if cmpStr("apple", "banana") >= 0 {
		t.Error("apple should sort before banana")
	}
	if cmpStr("apple", "Banana") >= 0 {
		t.Error("comparison should be case-insensitive: apple should sort before Banana")
	}
	if cmpStr("apple", "Apple") != 0 {
		t.Error("same string different case should compare equal")
	}
	if cmpStr("", "x") <= 0 {
		t.Error("empty string should sort last")
	}
	if cmpStr("x", "") >= 0 {
		t.Error("empty string should sort last (reversed)")
	}
	if cmpStr("", "") != 0 {
		t.Error("two empty strings should compare equal")
	}
}

func TestSortCopyDoesNotMutateInput(t *testing.T) {
	in := []string{"c", "a", "b"}
	out := sortCopy(in, func(a, b string) int { return strings.Compare(a, b) })
	if in[0] != "c" || in[1] != "a" || in[2] != "b" {
		t.Errorf("input was mutated: %v", in)
	}
	if out[0] != "a" || out[1] != "b" || out[2] != "c" {
		t.Errorf("copy not sorted: %v", out)
	}
}

func TestFilteredServersSorts(t *testing.T) {
	servers := []instanceServer{
		{id: "1", name: "zeta", commercialType: "GP-M", status: "running", zone: "fr-par-2"},
		{id: "2", name: "alpha", commercialType: "DEV1-S", status: "stopped", zone: "fr-par-1"},
		{id: "3", name: "Mid", commercialType: "GP-L", status: "running", zone: "fr-par-1"},
	}
	m := rootModel{servers: servers}

	// Unsorted: the underlying slice is returned as-is (no copy).
	if got := m.filteredServers(); len(got) != 3 || got[0].id != "1" {
		t.Fatalf("unsorted order changed: %v", got)
	}

	m.instSort = instSortName
	got := m.filteredServers()
	if got[0].name != "alpha" || got[1].name != "Mid" || got[2].name != "zeta" {
		t.Errorf("name sort = %v, want alpha/Mid/zeta (case-insensitive)", []string{got[0].name, got[1].name, got[2].name})
	}
	if servers[0].id != "1" {
		t.Error("sorted result must not reorder m.servers")
	}

	m.instSort = instSortType
	got = m.filteredServers()
	if got[0].commercialType != "DEV1-S" || got[2].commercialType != "GP-M" {
		t.Errorf("type sort wrong: %v %v %v", got[0].commercialType, got[1].commercialType, got[2].commercialType)
	}

	m.instSort = instSortState
	got = m.filteredServers()
	if got[0].status != "running" || got[2].status != "stopped" {
		t.Error("state sort wrong: running rows should come first")
	}

	m.instSort = instSortAZ
	got = m.filteredServers()
	if got[0].zone != "fr-par-1" || got[2].zone != "fr-par-2" {
		t.Error("AZ sort wrong")
	}

	// Filter + sort compose: filter first, then sort the survivors.
	m.instSort = instSortName
	m.instFilter = "par"
	if got := m.filteredServers(); len(got) != 3 {
		t.Errorf("filter dropped rows it should keep: %d", len(got))
	}
}

func TestFilteredVolumesSorts(t *testing.T) {
	vols := []volumeItem{
		{id: "1", name: "web-data", size: 50 << 30, volType: "b_ssd", state: "available", zone: "nl-ams-1", serverName: "web-1"},
		{id: "2", name: "small", size: 10 << 30, volType: "l_ssd", state: "available", zone: "nl-ams-2"},
		{id: "3", name: "cluster-uuid_pvc-abc123", size: 100 << 30, volType: "b_ssd", state: "in_use", zone: "nl-ams-1", serverID: "srv-9"},
	}
	servers := []instanceServer{{id: "srv-9", name: "zeta-node"}}
	m := rootModel{volumes: vols, servers: servers}

	m.volSort = volSortSize
	got := m.filteredVolumes()
	if got[0].size != 100<<30 || got[1].size != 50<<30 || got[2].size != 10<<30 {
		t.Error("size sort should be largest first")
	}
	if vols[0].id != "1" {
		t.Error("sorted result must not reorder m.volumes")
	}

	// Name sort uses the displayed (CSI-prefix-stripped) name:
	// "cluster-uuid_pvc-abc123" displays as "pvc-abc123" and sorts first.
	m.volSort = volSortName
	got = m.filteredVolumes()
	if got[0].name != "cluster-uuid_pvc-abc123" {
		t.Errorf("name sort = %q first, want the pvc- display name first", got[0].name)
	}

	// Server sort: unattached ("" / unresolved) sorts last; block volumes
	// resolve through the server list like the SERVER column shows.
	m.volSort = volSortServer
	got = m.filteredVolumes()
	if got[0].serverName != "web-1" || got[1].serverID != "srv-9" || got[2].id != "2" {
		t.Errorf("server sort wrong: %v %v %v", got[0].serverName, got[1].serverID, got[2].id)
	}
}

func TestFilteredSnapshotsSorts(t *testing.T) {
	snaps := []snapshotItem{
		{id: "1", name: "snap-b", size: 20 << 30, state: "available", baseVolume: "vol-b"},
		{id: "2", name: "snap-a", size: 80 << 30, state: "snapshotting", baseVolume: ""},
		{id: "3", name: "snap-c", size: 50 << 30, state: "available", baseVolume: "vol-a"},
	}
	m := rootModel{snapshots: snaps}

	m.volSnapSort = volSnapSortSize
	got := m.filteredSnapshots()
	if got[0].size != 80<<30 || got[2].size != 20<<30 {
		t.Error("size sort should be largest first")
	}

	m.volSnapSort = volSnapSortBase
	got = m.filteredSnapshots()
	if got[0].baseVolume != "vol-a" || got[1].baseVolume != "vol-b" || got[2].baseVolume != "" {
		t.Error("base sort wrong: alphabetical with empty last")
	}
}

// TestSortKeyCyclingViaUpdate drives T through Update on both dashboards.
func TestSortKeyCyclingViaUpdate(t *testing.T) {
	press := func(m rootModel) rootModel {
		res, _ := m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
		return res.(rootModel)
	}

	t.Run("instances cycle and wrap", func(t *testing.T) {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent,
			activeService: serviceInstance, instCursor: 4, instScrollY: 2}
		want := []int{instSortName, instSortType, instSortState, instSortAZ, instSortNone}
		for i, w := range want {
			m = press(m)
			if m.instSort != w {
				t.Fatalf("press %d: instSort = %d, want %d", i+1, m.instSort, w)
			}
			if m.instCursor != 0 || m.instScrollY != 0 {
				t.Fatalf("press %d: cursor/scroll not reset (%d/%d)", i+1, m.instCursor, m.instScrollY)
			}
		}
	})

	t.Run("instances blocked by confirm dialog", func(t *testing.T) {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent,
			activeService: serviceInstance, instConfirmAction: instActionPowerOn}
		m = press(m)
		if m.instSort != instSortNone {
			t.Fatal("T cycled the sort while a power-action confirm was open")
		}
	})

	t.Run("volumes sort each tab independently", func(t *testing.T) {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent,
			activeService: serviceVolumes, volFocus: 0, volCursor: 3}
		m = press(m)
		if m.volSort != volSortName || m.volSnapSort != volSnapSortNone {
			t.Fatal("volumes tab T did not cycle volSort only")
		}
		if m.volCursor != 0 {
			t.Fatal("volumes cursor not reset")
		}
		m.volFocus = 1
		m = press(m)
		if m.volSnapSort != volSnapSortName || m.volSort != volSortName {
			t.Fatal("snapshots tab T did not cycle volSnapSort only")
		}
		if m.volSnapCursor != 0 {
			t.Fatal("snapshots cursor not reset")
		}
	})

	t.Run("volumes blocked by confirm dialog", func(t *testing.T) {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent,
			activeService: serviceVolumes, volConfirmAction: volActionDeleteVolume}
		m = press(m)
		if m.volSort != volSortNone {
			t.Fatal("T cycled the sort while a volume confirm was open")
		}
	})

	t.Run("T types into an active filter instead of sorting", func(t *testing.T) {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent,
			activeService: serviceInstance, instFiltering: true}
		m = press(m)
		if m.instFilter != "t" {
			t.Fatalf("filter = %q, want %q (T should type into the filter)", m.instFilter, "t")
		}
		if m.instSort != instSortNone {
			t.Fatal("sort changed while the filter was active")
		}
	})
}

// TestSortHeaderMarkers checks that the active sort column gets a ▼ in the
// rendered header of both lists.
func TestSortHeaderMarkers(t *testing.T) {
	m := rootModel{
		width: 160, height: 45, state: stateDashboard, focus: focusContent,
		activeService: serviceInstance,
		servers: []instanceServer{
			{id: "1", name: "web", commercialType: "GP-M", status: "running", zone: "nl-ams-1", publicIP: "1.2.3.4"},
		},
	}
	m.instSort = instSortType
	out := stripANSI(m.renderServers(m.width-30, 20, colBorder))
	if !strings.Contains(out, "TYPE▼") {
		t.Error("instances header missing TYPE▼ when sorted by type")
	}
	m.instSort = instSortNone
	out = stripANSI(m.renderServers(m.width-30, 20, colBorder))
	if strings.Contains(out, "▼") {
		t.Error("instances header shows ▼ with no sort active")
	}

	vm := rootModel{
		width: 160, height: 45, state: stateDashboard, focus: focusContent,
		activeService: serviceVolumes, volFocus: 0,
		volumes: []volumeItem{{id: "1", name: "data", size: 10 << 30, volType: "b_ssd", state: "available", zone: "nl-ams-1"}},
		snapshots: []snapshotItem{
			{id: "2", name: "snap", size: 5 << 30, volType: "b_ssd", state: "available", zone: "nl-ams-1", baseVolume: "data"},
		},
	}
	vm.volSort = volSortSize
	out = stripANSI(vm.renderVolumes(vm.width-30, 20, colPurple))
	if !strings.Contains(out, "SIZE▼") {
		t.Error("volumes header missing SIZE▼ when sorted by size")
	}
	vm.volFocus = 1
	vm.volSnapSort = volSnapSortBase
	out = stripANSI(vm.renderVolumes(vm.width-30, 20, colPurple))
	if !strings.Contains(out, "BASE▼") {
		t.Error("snapshots header missing BASE▼ when sorted by base volume")
	}
}

// TestSortStatusBarHotkey checks both dashboards advertise the sort key.
func TestSortStatusBarHotkey(t *testing.T) {
	for _, svc := range []int{serviceInstance, serviceVolumes} {
		m := rootModel{width: 160, height: 45, state: stateDashboard, focus: focusContent, activeService: svc}
		out := stripANSI(m.renderStatusBar())
		if !strings.Contains(out, "T  Sort") {
			t.Errorf("service %d status bar missing the T Sort hotkey: %q", svc, out)
		}
	}
}

// TestSortSurvivesRefetch checks a sorted view keeps its order across a list
// refetch (serversMsg), since sorting is applied at render time.
func TestSortSurvivesRefetch(t *testing.T) {
	m := rootModel{instSort: instSortName}
	res, _ := m.Update(serversMsg{servers: []instanceServer{
		{id: "1", name: "zeta", status: "running"},
		{id: "2", name: "alpha", status: "running"},
	}})
	m2 := res.(rootModel)
	got := m2.filteredServers()
	if len(got) != 2 || got[0].name != "alpha" {
		t.Errorf("sorted view lost its order after refetch: %v", got)
	}
}
