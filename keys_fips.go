package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// ─────────────────────────────────────────────
// Key handling — IPs & FIPs (dashboard service)
// ─────────────────────────────────────────────

// resetFIPFilterCursors zeroes the list cursor/scroll for the shared filter
// handler (handleFilterKey).
func (m *rootModel) resetFIPFilterCursors() {
	m.fipCursor = 0
	m.fipScrollY = 0
}

// fipsStartFilterKey begins inline filtering of the IP list.
func (m rootModel) fipsStartFilterKey() (rootModel, tea.Cmd) {
	m.fipFiltering = true
	m.fipFilter = ""
	m.fipCursor = 0
	m.fipScrollY = 0
	return m, nil
}

// IP list sort orders, cycled by T (fipSortKey).
const (
	fipSortNone = iota
	fipSortAddress
	fipSortState
	fipSortServer
	fipSortZone
	fipSortCount
)

// fipSortKey (T on the IPs & FIPs dashboard) cycles the list order:
// original → address → state → server → zone → original. The cursor returns
// to the top since the row under it changes.
func (m rootModel) fipSortKey() (rootModel, tea.Cmd) {
	if m.fipConfirmAction != fipActionNone {
		return m, nil
	}
	m.fipSort = (m.fipSort + 1) % fipSortCount
	m.fipCursor = 0
	m.fipScrollY = 0
	return m, nil
}

// fipsAttachKey opens the attach/move server picker for the selected IP. An
// attached IP is moved to the newly picked server; a detached one is attached.
func (m rootModel) fipsAttachKey() (rootModel, tea.Cmd) {
	if f := m.selectedFIP(); f != nil {
		m.fipAttachIP = *f
		m.fipAttachCursor = 0
		m.fipAttachOverlay = true
	}
	return m, nil
}

// handleFIPAttachOverlayKey handles the attach server picker overlay.
func (m rootModel) handleFIPAttachOverlayKey(msg tea.KeyPressMsg) (rootModel, tea.Cmd) {
	total := len(m.fipAttachServersInZone())
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.fipAttachOverlay = false
	case "up", "k":
		if m.fipAttachCursor > 0 {
			m.fipAttachCursor--
		}
	case "down", "j":
		if m.fipAttachCursor < total-1 {
			m.fipAttachCursor++
		}
	case "enter":
		servers := m.fipAttachServersInZone()
		if len(servers) > 0 && m.fipAttachCursor < len(servers) {
			fip := m.fipAttachIP
			m.fipAttachOverlay = false
			// Confirm before the mutating call.
			m.fipConfirmAction = fipActionAttach
			m.fipConfirmID = fip.id
			m.fipConfirmAddr = fip.address
			m.fipConfirmServerID = servers[m.fipAttachCursor].id
			m.fipConfirmServerName = servers[m.fipAttachCursor].name
		}
	}
	return m, nil
}

// fipsDetachKey opens the detach confirmation for the selected (attached) IP.
func (m rootModel) fipsDetachKey() (rootModel, tea.Cmd) {
	if f := m.selectedFIP(); f != nil && f.serverID != "" {
		m.fipConfirmAction = fipActionDetach
		m.fipConfirmID = f.id
		m.fipConfirmAddr = f.address
		m.fipConfirmServerName = f.serverName
	}
	return m, nil
}

// fipsDeleteKey opens the delete confirmation for the selected IP.
func (m rootModel) fipsDeleteKey() (rootModel, tea.Cmd) {
	if f := m.selectedFIP(); f != nil {
		m.fipConfirmAction = fipActionDelete
		m.fipConfirmID = f.id
		m.fipConfirmAddr = f.address
	}
	return m, nil
}

// fipsReserveKey opens the reserve dialog: a zone input (prefilled with the
// selected IP's zone, or the region's first zone) that reserves a new routed
// IPv4 flexible IP, detached — attach it with A afterwards.
func (m rootModel) fipsReserveKey() (rootModel, tea.Cmd) {
	zones := regionZones(string(m.region()))
	if len(zones) == 0 {
		return m, nil
	}
	prefill := zones[0]
	if f := m.selectedFIP(); f != nil {
		prefill = f.zone
	}
	m.input.active = true
	m.input.mode = inputModeFipZone
	m.input.value = prefill
	m.input.cursor = len([]rune(prefill))
	m.input.errStr = ""
	return m, nil
}

// fipZoneInputSubmit validates the reserve dialog's zone and reserves the IP.
func (m rootModel) fipZoneInputSubmit(val string) (rootModel, tea.Cmd) {
	zones := regionZones(string(m.region()))
	for _, z := range zones {
		if z == val {
			m.input.active = false
			m.loading = true
			return m, tea.Batch(m.spin.Tick, m.createFIP(val))
		}
	}
	m.input.errStr = "Unknown zone — use one of " + strings.Join(zones, ", ") + "."
	return m, nil
}

// fipsCopyKey copies the selected IP's address to the clipboard.
func (m rootModel) fipsCopyKey() (rootModel, tea.Cmd) {
	if f := m.selectedFIP(); f != nil && f.address != "" {
		return m.copyToClipboard(f.address)
	}
	return m, nil
}

// fipConfirmYes / fipConfirmNo handle the IP action confirmation dialog.
func (m rootModel) fipConfirmYes() (rootModel, tea.Cmd) {
	action := m.fipConfirmAction
	id := m.fipConfirmID
	serverID := m.fipConfirmServerID
	// Resolve the target item (its zone rides along; the API calls are
	// zonal).
	var fip fipItem
	for _, f := range m.fips {
		if f.id == id {
			fip = f
			break
		}
	}
	m.fipConfirmAction = fipActionNone
	m.fipConfirmID = ""
	m.fipConfirmAddr = ""
	m.fipConfirmServerID = ""
	m.fipConfirmServerName = ""
	m.loading = true
	var cmd tea.Cmd
	switch action {
	case fipActionDelete:
		cmd = m.deleteFIP(fip)
	case fipActionAttach:
		cmd = m.attachFIP(fip, serverID)
	case fipActionDetach:
		cmd = m.detachFIP(fip)
	}
	return m, tea.Batch(m.spin.Tick, cmd)
}

func (m rootModel) fipConfirmNo() (rootModel, tea.Cmd) {
	m.fipConfirmAction = fipActionNone
	m.fipConfirmID = ""
	m.fipConfirmAddr = ""
	m.fipConfirmServerID = ""
	m.fipConfirmServerName = ""
	return m, nil
}

// fipsListUp / fipsListDown move the IP list cursor.
func (m rootModel) fipsListUp() (rootModel, tea.Cmd) {
	ff := m.filteredFIPs()
	if len(ff) > 0 && m.fipCursor > 0 {
		m.fipCursor--
		if m.fipCursor < m.fipScrollY {
			m.fipScrollY = m.fipCursor
		}
	}
	return m, nil
}

func (m rootModel) fipsListDown() (rootModel, tea.Cmd) {
	ff := m.filteredFIPs()
	if len(ff) > 0 && m.fipCursor < len(ff)-1 {
		m.fipCursor++
	}
	return m, nil
}
