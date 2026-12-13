package main

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// ─────────────────────────────────────────────
// IPs & FIPs view
// ─────────────────────────────────────────────

// fipStateColor maps an IP state to a palette color. "attached" and
// "detached" are the healthy resting states (a reserved-but-unattached IP is
// normal); "pending" is transient; failures are red.
func fipStateColor(state string) color.Color {
	switch state {
	case "attached":
		return colGreen
	case "detached":
		return colBlue
	case "error":
		return colRed
	}
	return colYellow
}

// fipAttachServersInZone returns the servers in the zone of the IP being
// attached, in the order they appear in the server list.
func (m rootModel) fipAttachServersInZone() []instanceServer {
	var out []instanceServer
	for _, s := range m.servers {
		if s.zone == m.fipAttachIP.zone {
			out = append(out, s)
		}
	}
	return out
}

// renderFIPs draws the IPs & FIPs dashboard service: a list pane plus a
// detail pane for the selected IP.
func (m rootModel) renderFIPs(totalW, height int, borderColor color.Color) string {
	listW := totalW - detailPaneWidth - 1
	const scrollW = 1
	const prefixW = 2
	const colGap = 2
	const stateW = 9 + colGap    // "detached" + gap (not the last column)
	const zoneW = 8 + colGap     // "nl-ams-1" + gap (not the last column)
	const minLastW = 10 + colGap // SERVER

	// Size ADDRESS to the widest address of the full list (IPv6 can be long,
	// so the layout doesn't jump while filtering) and hand the rest of the row
	// to the last column (SERVER).
	addrMax := lipgloss.Width("ADDRESS")
	for _, f := range m.fips {
		addrMax = max(addrMax, lipgloss.Width(f.address))
	}
	avail := listW - 2 - prefixW - stateW - zoneW - scrollW
	addrW := max(12, min(addrMax+colGap, avail-minLastW))
	lastW := max(minLastW, avail-addrW)
	// Column text widths keep a trailing gap so a truncated value ("…") never
	// runs into the next column.
	addrTxt, lastTxt := addrW-colGap, lastW-colGap
	col := func(v string, txt, w int) string { return padRight(padRight(v, txt), w) }

	fips := m.filteredFIPs()
	visibleLen := len(fips)
	cursor, scrollY := m.fipCursor, m.fipScrollY

	listH := max(1, height-listRowOverhead)

	// ── Scroll viewport ──
	if cursor >= scrollY+listH {
		scrollY = cursor - listH + 1
	}
	if cursor < scrollY {
		scrollY = cursor
	}
	scrollY = max(0, scrollY)

	// ── Scrollbar column ──
	vScrollBar := renderVScrollBar(visibleLen, scrollY, listH)

	// ── Build visible rows ──
	var rows []string
	if visibleLen == 0 {
		msg := "  No IPs found in this project."
		if m.fipFilter != "" {
			msg = "  No IPs match \"" + m.fipFilter + "\"."
		} else if m.fipFetchErr != nil {
			// The fetch (partially) failed: say so instead of claiming the
			// project is empty.
			msg = "  ✗ IP fetch failed: " + m.fipFetchErr.Error()
		}
		msgStyle := lipgloss.NewStyle().Faint(true)
		if m.fipFetchErr != nil && m.fipFilter == "" {
			msgStyle = lipgloss.NewStyle().Foreground(colRed)
		}
		for si := 0; si < listH; si++ {
			sb := ""
			if si < len(vScrollBar) {
				sb = vScrollBar[si]
			}
			if si == 0 {
				rows = append(rows, msgStyle.Width(listW-2-scrollW).Render(msg)+sb)
			} else {
				rows = append(rows, strings.Repeat(" ", listW-2-scrollW)+sb)
			}
		}
	}

	end := min(scrollY+listH, visibleLen)
	for i := scrollY; i < end; i++ {
		sb := ""
		if i-scrollY < len(vScrollBar) {
			sb = vScrollBar[i-scrollY]
		}

		f := fips[i]
		serverStr := f.serverName
		if serverStr == "" {
			serverStr = "—"
		}

		cols := col(f.address, addrTxt, addrW)
		stateColored := lipgloss.NewStyle().Foreground(fipStateColor(f.state)).Render(padRight(f.state, stateW))
		zoneCol := col(f.zone, zoneW-colGap, zoneW)
		lastCol := col(serverStr, lastTxt, lastW)

		if i == cursor {
			// The scrollbar cell is appended outside the highlight: it carries
			// its own color codes, which would reset the background mid-row,
			// and the plain row must keep the full last-column width so the
			// scrollbar lines up with the other rows.
			plainCols := cols + padRight(f.state, stateW) + zoneCol + lastCol
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(listW-2-scrollW).Render("▌ "+plainCols)+sb)
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(colFg).Width(listW-2).Render(
				"  "+cols+stateColored+zoneCol+lastCol+sb))
		}
	}

	// ── Header / filter bar ──
	var header string
	switch {
	case m.fipFiltering:
		header = lipgloss.NewStyle().Foreground(colComment).Render("/") +
			lipgloss.NewStyle().Foreground(colFg).Render(m.fipFilter) +
			lipgloss.NewStyle().Foreground(colGreen).Render("▌")
	case m.fipFilter != "":
		header = lipgloss.NewStyle().Foreground(colYellow).Render("/ "+m.fipFilter) +
			lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc to clear")
	default:
		addrLabel, stateLabel, zoneLabel, serverLabel := "ADDRESS", "STATE", "ZONE", "SERVER"
		switch m.fipSort {
		case fipSortAddress:
			addrLabel += "▼"
		case fipSortState:
			stateLabel += "▼"
		case fipSortServer:
			serverLabel += "▼"
		case fipSortZone:
			zoneLabel += "▼"
		}
		header = "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
			padRight(addrLabel, addrW)+padRight(stateLabel, stateW)+padRight(zoneLabel, zoneW)+
				padRight(serverLabel, lastW),
		)
	}

	panelTitle := "IPS & FIPS"
	if m.fipFilter != "" {
		panelTitle = fmt.Sprintf("%s  %d/%d", panelTitle, visibleLen, len(m.fips))
	}

	listContent := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", listW-2),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	listPane := panelBox(panelTitle, listW, height, borderColor, listContent)

	detailPane := panelBox("IP INFO", detailPaneWidth, height, colPurple, m.renderFIPDetail())
	return lipgloss.JoinHorizontal(lipgloss.Top, listPane, detailPane)
}

// renderFIPDetail draws the detail pane for the selected IP.
func (m rootModel) renderFIPDetail() string {
	f := m.selectedFIP()
	if f == nil {
		return lipgloss.NewStyle().Faint(true).Render("Select an IP")
	}
	innerW := detailPaneWidth - 4
	trunc := func(s string) string {
		if lipgloss.Width(s) > innerW {
			return string([]rune(s)[:innerW-1]) + "…"
		}
		return s
	}
	server := f.serverName
	if server == "" {
		server = "—"
	}
	reverse := f.reverse
	if reverse == "" {
		reverse = "—"
	}
	tags := strings.Join(f.tags, ", ")
	if tags == "" {
		tags = "—"
	}
	ipType := "IPv4"
	if f.isIPv6 {
		ipType = "IPv6"
	}

	lines := []string{
		lipgloss.NewStyle().Foreground(colBlue).Bold(true).Render(" " + trunc(f.address) + " "),
		"",
		volumeDetailKey("Zone", f.zone, colBlue),
		volumeDetailKey("State", f.state, fipStateColor(f.state)),
		volumeDetailKey("Type", ipType, colFg),
		volumeDetailKey("Server", trunc(server), colFg),
		volumeDetailKey("Reverse", trunc(reverse), colFg),
		volumeDetailKey("Tags", trunc(tags), colFg),
		volumeDetailKey("ID", trunc(f.id), colFg),
		volumeDetailKey("IPAM ID", trunc(f.ipamID), colFg),
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// ─────────────────────────────────────────────
// IP action confirm dialog
// ─────────────────────────────────────────────

func (m rootModel) renderFIPConfirm(base string) string {
	var title, warn string
	var accent color.Color
	switch m.fipConfirmAction {
	case fipActionDelete:
		title = "Delete IP?"
		warn = "This action cannot be undone. The IP returns to the pool."
		accent = colRed
	case fipActionAttach:
		title = "Attach IP?"
		warn = "The IP will be attached to the selected server."
		accent = colGreen
	default: // fipActionDetach
		title = "Detach IP?"
		warn = "The IP will be detached from its server."
		accent = colYellow
	}

	dialogW := min(m.width-8, 60)
	innerW := dialogW - 6
	bg := lipgloss.NewStyle().Background(colBg2)

	addr := m.fipConfirmAddr
	if lipgloss.Width(addr) > innerW-10 {
		addr = string([]rune(addr)[:innerW-11]) + "…"
	}
	heading := bg.Foreground(accent).Bold(true).Width(innerW).Render(title)
	empty := bg.Width(innerW).Render("")
	itemLine := bg.Width(innerW).Render(
		bg.Foreground(colComment).Render("IP:       ") +
			bg.Foreground(colFg).Render(addr),
	)
	var serverLine string
	if m.fipConfirmAction == fipActionAttach || m.fipConfirmAction == fipActionDetach {
		serverLine = bg.Width(innerW).Render(
			bg.Foreground(colComment).Render("Server:   ") +
				bg.Foreground(colFg).Render(m.fipConfirmServerName),
		)
	}
	warnLine := bg.Foreground(colYellow).Width(innerW).Render(warn)

	divider := bg.Foreground(colBg3).Width(innerW).Render(strings.Repeat("─", innerW))
	actions := bg.Width(innerW).Render(
		lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Background(accent).Foreground(colBg).Bold(true).Padding(0, 2).Render("Y  Confirm"),
			lipgloss.NewStyle().Background(colBg3).Foreground(colFg).Padding(0, 2).Render("N  Cancel"),
		),
	)

	var bodyLines []string
	bodyLines = append(bodyLines, heading, empty, itemLine)
	if serverLine != "" {
		bodyLines = append(bodyLines, serverLine)
	}
	bodyLines = append(bodyLines, empty, warnLine, empty, divider, empty, actions)
	body := bg.Width(innerW).Render(lipgloss.JoinVertical(lipgloss.Left, bodyLines...))

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Background(colBg2).
		Padding(1, 2).
		Width(dialogW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}

// ─────────────────────────────────────────────
// Attach server picker overlay
// ─────────────────────────────────────────────

func (m rootModel) renderFIPAttachOverlay(base string) string {
	dialogW := min(m.width-8, 62)
	innerW := dialogW - 6
	bg := lipgloss.NewStyle().Background(colBg2)

	servers := m.fipAttachServersInZone()
	maxRows := 8

	heading := bg.Foreground(colGreen).Bold(true).Width(innerW).Render("Attach to which server?")
	sub := bg.Width(innerW).Render(bg.Foreground(colComment).Render(
		"IP: " + m.fipAttachIP.address + "  ·  Zone: " + m.fipAttachIP.zone))

	var listLines []string
	if len(servers) == 0 {
		listLines = append(listLines, bg.Width(innerW).Render(
			bg.Foreground(colComment).Render("No servers in "+m.fipAttachIP.zone)))
	}
	end := min(len(servers), m.fipAttachCursor+maxRows)
	start := max(0, end-maxRows)
	for i := start; i < end; i++ {
		s := servers[i]
		row := padRight(s.name, innerW-2-8-12) + padRight(s.commercialType, 8) + s.status
		if i == m.fipAttachCursor {
			row = "▌ " + row
			listLines = append(listLines, bg.Foreground(colFg).Bold(true).
				Background(colBg3).Width(innerW).Render(row))
		} else {
			listLines = append(listLines, bg.Width(innerW).Render("  "+row))
		}
	}

	divider := bg.Foreground(colBg3).Width(innerW).Render(strings.Repeat("─", innerW))
	hint := bg.Width(innerW).Render(bg.Foreground(colComment).Faint(true).Render(
		"↑↓  Navigate · Enter  Attach · Esc  Cancel"))

	body := bg.Width(innerW).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			heading, sub, "",
			lipgloss.JoinVertical(lipgloss.Left, listLines...),
			"", divider, "", hint,
		),
	)
	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colGreen).
		Background(colBg2).
		Padding(1, 2).
		Width(dialogW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}
