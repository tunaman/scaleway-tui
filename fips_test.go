package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fipTestModel returns a dashboard model on the IPs & FIPs service with fake
// data loaded, for render/behavior tests.
func fipTestModel() rootModel {
	return rootModel{
		width: 140, height: 40,
		state:         stateDashboard,
		focus:         focusContent,
		activeService: serviceFIPs,
		activeRegion:  "nl-ams",
		servers: []instanceServer{
			{id: "s1", name: "web-1", status: "running", zone: "nl-ams-1", commercialType: "DEV1-S"},
			{id: "s2", name: "db-1", status: "running", zone: "nl-ams-2", commercialType: "PRO2-XS"},
		},
		fips: []fipItem{
			{id: "f1", address: "51.158.179.178", state: "detached", zone: "nl-ams-1", ipamID: "i1"},
			{id: "f2", address: "51.15.78.127", state: "attached", zone: "nl-ams-1", serverID: "s1", serverName: "web-1"},
			{id: "f3", address: "2001:db8::1", isIPv6: true, state: "attached", zone: "nl-ams-2", serverID: "s2", serverName: "db-1"},
		},
	}
}

// TestFIPSortCycle checks T cycles the sort order (address → state → server →
// zone → original) and resets the cursor.
func TestFIPSortCycle(t *testing.T) {
	m := fipTestModel()
	m.fipCursor = 2 // a row below the top must be reset by the cycle

	wantSorts := []int{fipSortAddress, fipSortState, fipSortServer, fipSortZone, fipSortNone}
	for i, want := range wantSorts {
		m, _ = press(m, tea.KeyPressMsg{Text: "t"})
		if m.fipSort != want {
			t.Fatalf("press %d: fipSort = %d, want %d", i, m.fipSort, want)
		}
		if m.fipCursor != 0 || m.fipScrollY != 0 {
			t.Fatalf("press %d: cursor/scroll not reset (%d/%d)", i, m.fipCursor, m.fipScrollY)
		}
	}

	// Address sort orders lexicographically (cmpStr), like the column shows.
	m, _ = press(m, tea.KeyPressMsg{Text: "t"}) // → address
	got := m.filteredFIPs()
	if got[0].address != "2001:db8::1" || got[1].address != "51.15.78.127" || got[2].address != "51.158.179.178" {
		t.Errorf("address sort order = %v, want 2001:db8::1 / 51.15.78.127 / 51.158.179.178",
			[]string{got[0].address, got[1].address, got[2].address})
	}
}

// TestFIPAttachFlow checks A opens the zone's server picker, Enter moves to
// the confirm dialog, and Y fires the attach command.
func TestFIPAttachFlow(t *testing.T) {
	m := fipTestModel()
	m.fipCursor = 0 // f1, detached, nl-ams-1

	m, _ = press(m, tea.KeyPressMsg{Text: "a"})
	if !m.fipAttachOverlay || m.fipAttachIP.id != "f1" {
		t.Fatal("A did not open the attach overlay for the selected IP")
	}
	// Only servers in the IP's zone (nl-ams-1) are offered.
	if got := m.fipAttachServersInZone(); len(got) != 1 || got[0].id != "s1" {
		t.Fatalf("zone server list = %v, want [s1]", got)
	}

	m, _ = press(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.fipAttachOverlay {
		t.Fatal("Enter did not close the picker")
	}
	if m.fipConfirmAction != fipActionAttach || m.fipConfirmServerID != "s1" {
		t.Fatalf("confirm = %d/%q, want attach/s1", m.fipConfirmAction, m.fipConfirmServerID)
	}

	m, cmd := press(m, tea.KeyPressMsg{Text: "y"})
	if cmd == nil {
		t.Error("Y produced no command")
	}
	if m.fipConfirmAction != fipActionNone || !m.loading {
		t.Error("confirm state not cleared / loading not set after Y")
	}
}

// TestFIPDetachAndDeleteConfirm checks X only opens the confirm for an
// attached IP, D opens it for any IP, and N cancels.
func TestFIPDetachAndDeleteConfirm(t *testing.T) {
	m := fipTestModel()
	m.fipCursor = 0 // f1, detached

	m, _ = press(m, tea.KeyPressMsg{Text: "x"})
	if m.fipConfirmAction != fipActionNone {
		t.Error("X on a detached IP should not open the detach confirm")
	}

	m.fipCursor = 1 // f2, attached to s1
	m, _ = press(m, tea.KeyPressMsg{Text: "x"})
	if m.fipConfirmAction != fipActionDetach || m.fipConfirmServerName != "web-1" {
		t.Fatalf("detach confirm = %d/%q, want detach/web-1", m.fipConfirmAction, m.fipConfirmServerName)
	}
	m, _ = press(m, tea.KeyPressMsg{Text: "n"})
	if m.fipConfirmAction != fipActionNone {
		t.Error("N did not cancel the confirm")
	}

	m, _ = press(m, tea.KeyPressMsg{Text: "d"})
	if m.fipConfirmAction != fipActionDelete || m.fipConfirmAddr != "51.15.78.127" {
		t.Fatalf("delete confirm = %d/%q, want delete/51.15.78.127", m.fipConfirmAction, m.fipConfirmAddr)
	}
}

// TestFIPFilter checks / starts filtering and the filter narrows the list.
func TestFIPFilter(t *testing.T) {
	m := fipTestModel()
	m, _ = press(m, tea.KeyPressMsg{Text: "/"})
	if !m.fipFiltering {
		t.Fatal("/ did not start filtering")
	}
	m.fipFilter = "db"
	if got := m.filteredFIPs(); len(got) != 1 || got[0].id != "f3" {
		t.Errorf("filter 'db' = %d items, want f3 only", len(got))
	}
}

// TestFIPReserveInput checks R opens the zone input prefilled, and the submit
// validates the zone against the region.
func TestFIPReserveInput(t *testing.T) {
	m := fipTestModel()
	m, _ = press(m, tea.KeyPressMsg{Text: "r"})
	if !m.input.active || m.input.mode != inputModeFipZone {
		t.Fatal("R did not open the reserve input")
	}
	if m.input.value != "nl-ams-1" {
		t.Errorf("prefill = %q, want nl-ams-1", m.input.value)
	}

	m, cmd := m.fipZoneInputSubmit("fr-par-9")
	if cmd != nil || m.input.errStr == "" {
		t.Error("unknown zone should keep the input open with an error")
	}
	m, cmd = m.fipZoneInputSubmit("nl-ams-2")
	if cmd == nil || m.input.active {
		t.Error("valid zone should submit and close the input")
	}
}

// TestRenderFIPs checks the list + detail panes render with the loaded data,
// and the confirm / attach overlays render on top.
func TestRenderFIPs(t *testing.T) {
	m := fipTestModel()
	out := m.renderFIPs(120, 30, colBorder)
	for _, want := range []string{
		"IPS & FIPS", "IP INFO",
		"51.158.179.178", "51.15.78.127", "2001:db8::1",
		"detached", "attached", "web-1", "nl-ams-1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("renderFIPs output missing %q", want)
		}
	}

	// Confirm dialog.
	m.fipConfirmAction = fipActionDetach
	m.fipConfirmAddr = "51.15.78.127"
	m.fipConfirmServerName = "web-1"
	out = m.renderFIPConfirm("")
	if !strings.Contains(out, "Detach IP?") || !strings.Contains(out, "web-1") {
		t.Error("detach confirm dialog missing title/server")
	}

	// Attach picker overlay.
	m.fipConfirmAction = fipActionNone
	m.fipAttachOverlay = true
	m.fipAttachIP = m.fips[1] // f2, zone nl-ams-1
	out = m.renderFIPAttachOverlay("")
	if !strings.Contains(out, "Attach to which server?") || !strings.Contains(out, "web-1") {
		t.Error("attach overlay missing title/server")
	}
}
