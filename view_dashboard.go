package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// ─────────────────────────────────────────────
// Dashboard view
// ─────────────────────────────────────────────

func (m rootModel) drawDashboard() string {
	topBar := m.renderTopBar()
	statusBar := m.renderStatusBar()

	if m.err != nil {
		errPane := panelBox("ERROR", m.width-4, m.height-topBarHeight-statusBarHeight-4, colRed,
			lipgloss.NewStyle().Foreground(colRed).Render("✗ "+m.err.Error()),
		)
		return lipgloss.NewStyle().Margin(1, 2).Render(
			lipgloss.JoinVertical(lipgloss.Left, topBar, errPane, statusBar),
		)
	}

	// Only show full-screen loading for services without their own placeholder
	// UI; billing shows its own spinner and home shows placeholder cards, so
	// both keep the nav visible while syncing.
	if m.loading && m.activeService != serviceBilling && m.activeService != serviceHome {
		inner := lipgloss.Place(
			m.width-4, m.height-topBarHeight-statusBarHeight-4,
			lipgloss.Center, lipgloss.Center,
			m.spin.View()+" Syncing Scaleway...",
		)
		return lipgloss.NewStyle().Margin(1, 2).Render(
			lipgloss.JoinVertical(lipgloss.Left, topBar, inner, statusBar),
		)
	}

	contentH := m.height - topBarHeight - statusBarHeight - 6
	nav := m.renderNav(contentH)
	content := m.renderContent(contentH)

	base := lipgloss.NewStyle().Margin(1, 2).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			topBar,
			lipgloss.JoinHorizontal(lipgloss.Top, nav, content),
			statusBar,
		),
	)

	if m.input.active {
		return m.renderInputOverlay(base)
	}
	if m.instConfirmAction != instActionNone {
		return m.renderServerActionConfirm(base)
	}
	if m.secConfirmDelete {
		return m.renderSecretDeleteConfirm(base)
	}
	if m.volConfirmAction != volActionNone {
		return m.renderVolumeConfirm(base)
	}
	if m.volAttachOverlay {
		return m.renderVolumeAttachOverlay(base)
	}
	if m.fipConfirmAction != fipActionNone {
		return m.renderFIPConfirm(base)
	}
	if m.fipAttachOverlay {
		return m.renderFIPAttachOverlay(base)
	}
	if m.billingProjectOverlay {
		return m.renderBillingProjectOverlay()
	}
	if m.billingCategoryOverlay {
		return m.renderBillingCategoryOverlay()
	}
	if m.billingExportOverlay {
		return m.renderBillingExportOverlay()
	}
	if m.regionPickerOverlay {
		return m.renderRegionPicker()
	}
	return base
}

// ─────────────────────────────────────────────
// Top bar
// ─────────────────────────────────────────────

func (m rootModel) renderTopBar() string {
	pill := func(text string, color color.Color) string {
		return lipgloss.NewStyle().
			Foreground(color).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(color).
			Padding(0, 1).
			Render(" " + text + " ")
	}
	sep := lipgloss.NewStyle().Foreground(colComment).Render(" › ")
	comment := func(s string) string { return lipgloss.NewStyle().Foreground(colComment).Render(s) }

	// ── Left: breadcrumb ──
	crumbs := []string{pill(m.project, colGreen)}

	serviceNames := []string{"Home", "Instances", "Object Storage", "K8s Clusters", "Billing", "Container Registry", "Secrets Manager", "IAM", "Volumes & Snapshots", "IPs & FIPs"}
	switch m.state {
	case stateObjectBrowser:
		crumbs = append(crumbs, sep, pill("Object Storage", colBlue))
		crumbs = append(crumbs, sep, pill(m.browserBucket, colPurple))
		if m.browserPrefix != "" {
			for _, part := range strings.Split(strings.TrimSuffix(m.browserPrefix, "/"), "/") {
				crumbs = append(crumbs, sep, pill(part, colPurple))
			}
		}
	case stateK8sBrowser:
		crumbs = append(crumbs, sep, pill("K8s Clusters", colBlue))
		crumbs = append(crumbs, sep, pill(m.k8sBrowserCluster.name, colPurple))
	case stateRegistryBrowser:
		crumbs = append(crumbs, sep, pill("Container Registry", colBlue))
		crumbs = append(crumbs, sep, pill(m.regBrowserNamespace.name, colPurple))
	case stateSecretsBrowser:
		crumbs = append(crumbs, sep, pill("Secrets Manager", colBlue))
		crumbs = append(crumbs, sep, pill(m.secBrowserSecret.name, colPurple))
	case stateIAMBrowser:
		crumbs = append(crumbs, sep, pill("IAM", colBlue))
		crumbs = append(crumbs, sep, pill(iamTabNames[m.iamTab], colPurple))
	default:
		if m.activeService < len(serviceNames) {
			crumbs = append(crumbs, sep, pill(serviceNames[m.activeService], colBlue))
		}
		if m.activeService == serviceBilling && m.billingPeriod != "" {
			crumbs = append(crumbs, sep, pill(m.billingPeriod, colPurple))
			billingProjectName := "all"
			if m.billingProjectIdx > 0 && m.billingProjectIdx <= len(m.projects) {
				billingProjectName = m.projects[m.billingProjectIdx-1].name
			}
			crumbs = append(crumbs, sep, pill(billingProjectName, colPurple))
		}
	}
	crumbs = append(crumbs, sep, pill(m.activeRegion, colComment))

	if m.activeService == serviceBilling && m.billingExportMsg != "" {
		crumbs = append(crumbs, "  "+lipgloss.NewStyle().Foreground(colGreen).Render("✓ "+m.billingExportMsg))
	}

	leftPart := lipgloss.JoinHorizontal(lipgloss.Center, crumbs...)

	// ── Right: context info + clock ──
	var rightInfo string
	switch m.state {
	case stateObjectBrowser:
		if len(m.browserSelected) > 0 {
			rightInfo = lipgloss.NewStyle().Foreground(colGreen).Render(fmt.Sprintf("%d selected", len(m.browserSelected))) +
				comment(fmt.Sprintf(" / %d items  ", len(m.browserEntries)))
		} else {
			rightInfo = comment(fmt.Sprintf("%d items  ", len(m.browserEntries)))
		}
	case stateK8sBrowser:
		rightInfo = comment("v" + m.k8sBrowserCluster.version + "  ")
	case stateRegistryBrowser:
		rightInfo = comment(fmt.Sprintf("%d images  ", len(m.regBrowserImages)))
	case stateSecretsBrowser:
		rightInfo = comment(fmt.Sprintf("%d versions  ", len(m.secBrowserVersions)))
	case stateIAMBrowser:
		rightInfo = comment(fmt.Sprintf("%d items  ", m.iamVisibleCount()))
	}
	if m.state == stateDashboard && m.activeService == serviceInstance {
		rightInfo = comment(fmt.Sprintf("%d servers  ", len(m.servers)))
	}
	if m.state == stateDashboard && m.activeService == serviceVolumes {
		rightInfo = comment(fmt.Sprintf("%d volumes / %d snapshots  ", len(m.volumes), len(m.snapshots)))
	}
	if m.state == stateDashboard && m.activeService == serviceVolumes && m.volFetchErr != nil {
		rightInfo = lipgloss.NewStyle().Foreground(colRed).Render("✗ volume fetch failed  ") + rightInfo
	}
	// Per-service fetch failures surface in the top bar too, so a stale list
	// (kept from the last good fetch) is still flagged while you browse it.
	if m.state == stateDashboard && m.activeService == serviceInstance && m.serverFetchErr != nil {
		rightInfo = lipgloss.NewStyle().Foreground(colRed).Render("✗ server fetch failed  ") + rightInfo
	}
	if m.state == stateDashboard && m.activeService == serviceObjectStorage && m.bucketFetchErr != nil {
		rightInfo = lipgloss.NewStyle().Foreground(colRed).Render("✗ bucket fetch failed  ") + rightInfo
	}
	if m.state == stateDashboard && m.activeService == serviceK8s && m.clusterFetchErr != nil {
		rightInfo = lipgloss.NewStyle().Foreground(colRed).Render("✗ cluster fetch failed  ") + rightInfo
	}
	if m.clipboardNote != "" {
		rightInfo = lipgloss.NewStyle().Foreground(colGreen).Bold(true).Render("✓ "+m.clipboardNote) + rightInfo
	}
	clock := lipgloss.NewStyle().Foreground(colComment).Render(" " + time.Now().Format("15:04") + " ")
	rightPart := rightInfo + clock

	spacer := strings.Repeat(" ", max(0, m.width-lipgloss.Width(leftPart)-lipgloss.Width(rightPart)-8))

	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(colBorder).
		Width(m.width-4).
		Padding(0, 1).
		Render(leftPart + spacer + rightPart)
}

// ─────────────────────────────────────────────
// Status bar
// ─────────────────────────────────────────────

func (m rootModel) renderStatusBar() string {
	hotkey := func(key, desc string) string {
		k := lipgloss.NewStyle().Background(colBg3).Foreground(colYellow).Bold(true).Render(" " + key + " ")
		d := lipgloss.NewStyle().Foreground(colComment).Background(colBg2).Render(" " + desc + " ")
		return k + d
	}
	var keys string
	switch {
	case m.activeService == serviceHome && m.state == stateDashboard:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("↑↓←→", "Cards"),
			hotkey("Enter", "Open service"),
			hotkey("Tab", "Focus"),
			hotkey("F5", "Refresh"),
			hotkey("Q", "Quit"),
		)
	case m.activeService == serviceInstance && m.state == stateDashboard:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("↑↓", "Navigate"),
			hotkey("Tab", "Focus"),
			hotkey("/", "Filter"),
			hotkey("O", "Power on"),
			hotkey("S", "Power off"),
			hotkey("R", "Reboot"),
			hotkey("C", "Copy IP"),
			hotkey("T", "Sort"),
			hotkey("F5", "Refresh"),
			hotkey("Q", "Quit"),
		)
	case m.activeService == serviceBilling:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("←→", "Month"),
			hotkey("↑↓", "Navigate"),
			hotkey("Tab", "Focus"),
			hotkey("B", "Breakdown"),
			hotkey("P", "Project"),
			hotkey("C", "Category"),
			hotkey("E", "Export CSV"),
			hotkey("F5", "Refresh"),
			hotkey("Q", "Quit"),
		)
	case m.activeService == serviceSecrets && m.state == stateDashboard:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("F5", "Refresh"),
			hotkey("Tab", "Focus"),
			hotkey("↑↓", "Navigate"),
			hotkey("Enter", "Open"),
			hotkey("/", "Filter"),
			hotkey("C", "New secret"),
			hotkey("D", "Delete"),
			hotkey("Esc", "Back"),
			hotkey("Q", "Quit"),
		)
	case m.activeService == serviceVolumes && m.state == stateDashboard:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("↑↓", "Navigate"),
			hotkey("←→", "Vols/Snaps"),
			hotkey("Tab", "Focus"),
			hotkey("/", "Filter"),
			hotkey("A", "Attach"),
			hotkey("X", "Detach"),
			hotkey("D", "Delete"),
			hotkey("T", "Sort"),
			hotkey("F5", "Refresh"),
			hotkey("Q", "Quit"),
		)
	case m.activeService == serviceObjectStorage && m.state == stateDashboard:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("F5", "Refresh"),
			hotkey("Tab", "Focus"),
			hotkey("↑↓", "Navigate"),
			hotkey("Enter", "Open"),
			hotkey("/", "Filter"),
			hotkey("C", "New bucket"),
			hotkey("S", "Exact size"),
			hotkey("O", "Sort"),
			hotkey("Esc", "Back"),
			hotkey("Q", "Quit"),
		)
	default:
		keys = lipgloss.JoinHorizontal(lipgloss.Top,
			hotkey("F5", "Refresh"),
			hotkey("Tab", "Focus"),
			hotkey("↑↓", "Navigate"),
			hotkey("Enter", "Open"),
			hotkey("/", "Filter"),
			hotkey("Esc", "Back"),
			hotkey("Q", "Quit"),
		)
	}
	// The region switcher is available on the dashboard everywhere.
	keys = lipgloss.JoinHorizontal(lipgloss.Top, keys, hotkey("g", "Region"))
	// barW matches the Width passed to the outer style — no extra Padding() so
	// there is no off-by-two and no background-colour rectangle at the right edge.
	barW := m.width - 4
	spacer := lipgloss.NewStyle().Background(colBg2).Width(max(0, barW-lipgloss.Width(keys))).Render("")
	return lipgloss.NewStyle().
		Background(colBg2).
		Width(barW).
		Render(lipgloss.JoinHorizontal(lipgloss.Top, keys, spacer))
}

// ─────────────────────────────────────────────
// Nav panel
// ─────────────────────────────────────────────

func (m rootModel) renderNav(height int) string {
	services := []struct{ label string }{
		{"Home"},
		{"Instances"},
		{"Object Storage"},
		{"K8s Clusters"},
		{"Billing"},
		{"Container Registry"},
		{"Secrets Manager"},
		{"IAM"},
		{"Volumes & Snaps"},
		{"IPs & FIPs"},
	}

	sectionHeader := lipgloss.NewStyle().Foreground(colComment).PaddingLeft(1).PaddingBottom(1).Render("SERVICES")

	var rows []string
	rows = append(rows, sectionHeader)
	for i, svc := range services {
		if i == m.activeService {
			label := lipgloss.NewStyle().Foreground(colFg).Bold(true).Render(svc.label)
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).PaddingLeft(1).Width(navWidth-2).
				Render(label))
		} else {
			label := lipgloss.NewStyle().Foreground(colComment).Render(svc.label)
			rows = append(rows, lipgloss.NewStyle().PaddingLeft(1).Width(navWidth-2).Render(label))
		}
	}

	focusColor := colBorder
	if m.focus == focusNav {
		focusColor = colRed
	}
	return panelBox("NAV", navWidth, height, focusColor,
		lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// ─────────────────────────────────────────────
// Content panel
// ─────────────────────────────────────────────

func (m rootModel) renderContent(height int) string {
	contentW := m.width - navWidth - 8
	focusColor := colBorder
	if m.focus == focusContent {
		focusColor = colBlue
	}
	switch m.activeService {
	case serviceHome:
		return m.renderHome(contentW, height, focusColor)
	case serviceInstance:
		return m.renderServers(contentW, height, focusColor)
	case serviceObjectStorage:
		return m.renderBuckets(contentW, height, focusColor)
	case serviceK8s:
		return m.renderClusters(contentW, height, focusColor)
	case serviceBilling:
		return m.renderBillingContent(contentW, height, focusColor)
	case serviceRegistry:
		return m.renderRegistry(contentW, height, focusColor)
	case serviceSecrets:
		return m.renderSecrets(contentW, height, focusColor)
	case serviceIAM:
		return m.renderIAMPreview(contentW, height, focusColor)
	case serviceVolumes:
		return m.renderVolumes(contentW, height, focusColor)
	case serviceFIPs:
		return m.renderFIPs(contentW, height, focusColor)
	}
	return ""
}

// ─────────────────────────────────────────────
// Object Storage view
// ─────────────────────────────────────────────

func (m rootModel) renderBuckets(totalW, height int, borderColor color.Color) string {
	listW := totalW - detailPaneWidth - 1
	// scrollW=1 col reserved inside content for the vertical scrollbar.
	// Row layout: prefix(2) + name(nameW) + scrollbar(1) = innerW = listW-2
	scrollW := 1
	nameW := listW - 2 - 2 - scrollW // innerW(listW-2) - prefix(2) - scrollbar(1)

	// SIZE and GROWTH 30D columns (Cockpit), carved out of the name column's
	// right edge; only shown when Cockpit sizes loaded, and dropped on
	// terminals too narrow to keep a usable name column.
	const (
		sizeColW   = 11 // "1023.9 GB" plus a gap
		growthColW = 12 // "+1023.9 GB" plus a gap
		colsPad    = 2  // keeps the values off the scrollbar
	)
	colsW := 0
	if m.cockpitState == cockpitDone && m.cockpitErr == nil && nameW-sizeColW-growthColW-colsPad >= 16 {
		colsW = sizeColW + growthColW + colsPad
	}
	nameColW := nameW - colsW
	sizeCell := func(b bucket) string { return fmt.Sprintf("%*s", sizeColW, formatSize(b)) }
	growthCell := func(b bucket) string {
		return fmt.Sprintf("%*s", growthColW, formatGrowth(b)) + strings.Repeat(" ", colsPad)
	}

	visible := m.filteredBuckets()
	listH := max(1, height-listRowOverhead)

	// ── Scroll viewport ──
	scrollY := m.bucketScrollY
	if m.bucketCursor >= scrollY+listH {
		scrollY = m.bucketCursor - listH + 1
	}
	if m.bucketCursor < scrollY {
		scrollY = m.bucketCursor
	}
	scrollY = max(0, scrollY)

	// ── Scrollbar column ──
	vScrollBar := renderVScrollBar(len(visible), scrollY, listH)

	// ── Build visible rows ──
	var rows []string
	if len(visible) == 0 {
		msg := "  No buckets found in this project."
		msgStyle := lipgloss.NewStyle().Faint(true)
		if m.bucketFilter != "" {
			msg = "  No buckets match \"" + m.bucketFilter + "\"."
		} else if m.bucketFetchErr != nil {
			// The listing failed: say so instead of claiming the project is empty.
			msg = "  ✗ Bucket fetch failed: " + m.bucketFetchErr.Error()
			msgStyle = lipgloss.NewStyle().Foreground(colRed)
		}
		// Pad with scrollbar chars on the right.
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

	end := min(scrollY+listH, len(visible))
	for i := scrollY; i < end; i++ {
		b := visible[i]
		var name string
		if m.bucketFilter != "" {
			if i == m.bucketCursor {
				name = b.name // plain: ANSI codes from highlightMatch break the row background
			} else {
				name = highlightMatch(b.name, m.bucketFilter)
			}
		} else {
			name = b.name
			runes := []rune(name)
			if m.bucketScrollX > 0 {
				if m.bucketScrollX >= len(runes) {
					name = ""
				} else {
					name = string(runes[m.bucketScrollX:])
				}
			}
		}
		sb := ""
		if i-scrollY < len(vScrollBar) {
			sb = vScrollBar[i-scrollY]
		}
		var rowStr string
		if i == m.bucketCursor {
			// Plain text only: the background must span the whole row.
			plain := padRight(name, nameColW)
			if colsW > 0 {
				plain += sizeCell(b) + growthCell(b)
			}
			rowStr = lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(listW - 2).Render("▌ " + plain + sb)
		} else {
			cells := padRight(name, nameColW)
			if colsW > 0 {
				sc := colFg
				if !b.sizeReady {
					sc = colComment
				}
				cells += lipgloss.NewStyle().Foreground(sc).Render(sizeCell(b))
				gc := colComment
				switch {
				case b.hasGrowth && b.growth30d > 0:
					gc = colYellow
				case b.hasGrowth && b.growth30d < 0:
					gc = colGreen
				}
				cells += lipgloss.NewStyle().Foreground(gc).Render(growthCell(b))
			}
			rowStr = lipgloss.NewStyle().Foreground(colFg).Width(listW - 2).Render("  " + cells + sb)
		}
		rows = append(rows, rowStr)
	}

	// ── Header / filter bar ──
	var header string
	switch {
	case m.bucketFiltering:
		header = lipgloss.NewStyle().Foreground(colComment).Render("/") +
			lipgloss.NewStyle().Foreground(colFg).Render(m.bucketFilter) +
			lipgloss.NewStyle().Foreground(colGreen).Render("▌")
	case m.bucketFilter != "":
		header = lipgloss.NewStyle().Foreground(colYellow).Render("/ "+m.bucketFilter) +
			lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc to clear")
	default:
		hint := ""
		if m.bucketScrollX > 0 {
			hint = fmt.Sprintf(" ◀+%d", m.bucketScrollX)
		}
		hintW := lipgloss.Width(hint)
		header = "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(padRight("NAME", nameColW-hintW))
		if hint != "" {
			header += lipgloss.NewStyle().Foreground(colComment).Faint(true).Render(hint)
		}
		if colsW > 0 {
			sizeLabel, growthLabel := "SIZE", "GROWTH 30D"
			switch m.bucketSort {
			case bucketSortSize:
				sizeLabel += "▼"
			case bucketSortGrowth:
				growthLabel += "▼"
			}
			header += lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
				fmt.Sprintf("%*s%*s", sizeColW, sizeLabel, growthColW, growthLabel) + strings.Repeat(" ", colsPad))
		}
	}

	panelTitle := "OBJECT STORAGE"
	if m.bucketFilter != "" {
		panelTitle = fmt.Sprintf("OBJECT STORAGE  %d/%d", len(visible), len(m.buckets))
	}

	listContent := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", listW-2),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	// No gutter — right border is always the plain panel border.
	listPane := panelBox(panelTitle, listW, height, borderColor, listContent)
	detailPane := panelBox("BUCKET INFO", detailPaneWidth, height, colPurple, m.renderBucketDetail())
	return lipgloss.JoinHorizontal(lipgloss.Top, listPane, detailPane)
}

func (m rootModel) renderBucketDetail() string {
	fb := m.filteredBuckets()
	if len(fb) == 0 || m.bucketCursor >= len(fb) {
		return lipgloss.NewStyle().Faint(true).Render("Select a bucket")
	}
	b := fb[m.bucketCursor]

	// Inner width: subtract borders (2) and padding (2).
	innerW := detailPaneWidth - 4
	nameDisplay := b.name
	if lipgloss.Width(nameDisplay) > innerW {
		nameDisplay = string([]rune(nameDisplay)[:innerW-1]) + "…"
	}

	// Align values in the Usage block by padding keys to the same width.
	usageKey := func(key, val string, valColor color.Color) string {
		k := lipgloss.NewStyle().Foreground(colComment).Render(" " + padRight(key, 9))
		v := lipgloss.NewStyle().Foreground(valColor).Render(" " + val + " ")
		return k + v
	}

	lines := []string{
		lipgloss.NewStyle().Foreground(colBlue).Bold(true).Render(" " + nameDisplay + " "),
		"",
		lipgloss.NewStyle().Foreground(colComment).Render(" Created: ") +
			lipgloss.NewStyle().Foreground(colFg).Render(" "+b.created+" "),
		lipgloss.NewStyle().Foreground(colComment).Render(" Region:  ") +
			lipgloss.NewStyle().Foreground(colBlue).Render(" "+m.activeRegion+" "),
		"",
		lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(" Usage:"),
	}

	faint := lipgloss.NewStyle().Foreground(colComment).Faint(true)
	if b.sizeReady {
		lines = append(lines,
			usageKey("Objects:", fmt.Sprintf("%d", b.objCount), colGreen),
			usageKey("Size:", formatBytes(b.sizeBytes), colBlue),
		)
		switch {
		case m.bucketExactLoading == b.name:
			lines = append(lines, faint.Render("  Counting exactly…"))
		case b.sizeApprox:
			lines = append(lines, faint.Render("  Cockpit, updated hourly"), faint.Render("  S: exact count"))
		}
	} else {
		lines = append(lines,
			lipgloss.NewStyle().Faint(true).Render("  Calculating…"),
		)
		if m.cockpitErr != nil && m.cockpitState == cockpitDone {
			lines = append(lines, faint.Render("  (Cockpit sizes unavailable)"))
		}
	}

	lines = append(lines, m.renderBucketTrend(b.name)...)

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// renderBucketTrend renders the 30-day size sparkline and 7d/30d change for
// the bucket info pane. Nothing is shown when Cockpit isn't in use.
func (m rootModel) renderBucketTrend(name string) []string {
	if m.cockpitURL == "" {
		return nil
	}
	faint := lipgloss.NewStyle().Foreground(colComment).Faint(true)
	lines := []string{"", lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(" Trend (30d):")}
	t, ok := m.bucketTrends[name]
	switch {
	case !ok:
		return append(lines, faint.Render("  Loading…"))
	case t.err != nil:
		return append(lines, faint.Render("  Unavailable"))
	case len(t.points) < 2:
		return append(lines, faint.Render("  No history yet"))
	}
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(colBlue).Render(sparkline(t.points)))
	for _, days := range []int{7, trendDays} {
		d, covered, ok := trendDelta(t.points, days)
		if !ok {
			continue
		}
		valColor := colFg
		switch {
		case d > 0:
			valColor = colYellow
		case d < 0:
			valColor = colGreen
		}
		label := fmt.Sprintf("%dd:", days)
		if covered < days-1 {
			label = fmt.Sprintf("%dd*:", covered) // bucket younger than the window
		}
		lines = append(lines,
			lipgloss.NewStyle().Foreground(colComment).Render(" "+padRight(label, 9))+
				lipgloss.NewStyle().Foreground(valColor).Render(" "+formatBytesDelta(d)+" "))
	}
	return lines
}

// ─────────────────────────────────────────────
// Instances view
// ─────────────────────────────────────────────

// serverStatusColor maps a server state to a palette color.
func serverStatusColor(status string) color.Color {
	switch status {
	case "running":
		return colGreen
	case "starting", "stopping", "stopped", "stopped in place":
		return colYellow
	case "locked":
		return colRed
	}
	return colComment
}

// serverStatusShort shortens a state for the list column; the detail pane
// shows the exact state.
func serverStatusShort(status string) string {
	if status == "stopped in place" {
		return "stopped"
	}
	return status
}

func (m rootModel) renderServers(totalW, height int, borderColor color.Color) string {
	listW := totalW - detailPaneWidth - 1
	const scrollW = 1
	const prefixW = 2
	const colGap = 2
	const stateW = 10
	// Size AZ, TYPE and IP to their widest value (over all servers, so the
	// layout doesn't jump while filtering), plus a gap so columns never touch.
	azW := lipgloss.Width("AZ")
	typeW := lipgloss.Width("TYPE")
	ipW := lipgloss.Width("IP")
	for _, s := range m.servers {
		azW = max(azW, lipgloss.Width(s.zone))
		typeW = max(typeW, lipgloss.Width(s.commercialType))
		ipW = max(ipW, lipgloss.Width(s.publicIP))
	}
	azW += colGap
	typeW += colGap
	ipW += colGap
	nameW := listW - 2 - prefixW - azW - typeW - ipW - stateW - scrollW
	if nameW < 10 {
		nameW = 10
	}
	// Column text widths keep a trailing gap so a truncated value ("…") never
	// runs into the next column.
	nameTxt, azTxt, typeTxt, ipTxt := nameW-colGap, azW-colGap, typeW-colGap, ipW-colGap
	col := func(v string, txt, w int) string { return padRight(padRight(v, txt), w) }

	visible := m.filteredServers()
	listH := max(1, height-listRowOverhead)

	// ── Scroll viewport ──
	scrollY := m.instScrollY
	if m.instCursor >= scrollY+listH {
		scrollY = m.instCursor - listH + 1
	}
	if m.instCursor < scrollY {
		scrollY = m.instCursor
	}
	scrollY = max(0, scrollY)

	// ── Scrollbar column ──
	vScrollBar := renderVScrollBar(len(visible), scrollY, listH)

	// ── Build visible rows ──
	var rows []string
	if len(visible) == 0 {
		msg := "  No servers found in this project."
		msgStyle := lipgloss.NewStyle().Faint(true)
		if m.instFilter != "" {
			msg = "  No servers match \"" + m.instFilter + "\"."
		} else if m.serverFetchErr != nil {
			// The listing failed: say so instead of claiming the project is empty.
			msg = "  ✗ Server fetch failed: " + m.serverFetchErr.Error()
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

	end := min(scrollY+listH, len(visible))
	for i := scrollY; i < end; i++ {
		s := visible[i]
		sb := ""
		if i-scrollY < len(vScrollBar) {
			sb = vScrollBar[i-scrollY]
		}

		ipStr := s.publicIP
		if ipStr == "" {
			ipStr = "—"
		}
		stateStr := serverStatusShort(s.status)
		stateColored := lipgloss.NewStyle().Foreground(serverStatusColor(s.status)).Render(padRight(stateStr, stateW))

		cols := col(s.name, nameTxt, nameW) +
			col(s.zone, azTxt, azW) +
			col(s.commercialType, typeTxt, typeW) +
			col(ipStr, ipTxt, ipW)
		if i == m.instCursor {
			plainCols := cols +
				padRight(stateStr, stateW)
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(listW-2).Render("▌ "+plainCols+sb))
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(colFg).Width(listW-2).Render("  "+cols+stateColored+sb))
		}
	}

	// ── Header / filter bar ──
	var header string
	switch {
	case m.instFiltering:
		header = lipgloss.NewStyle().Foreground(colComment).Render("/") +
			lipgloss.NewStyle().Foreground(colFg).Render(m.instFilter) +
			lipgloss.NewStyle().Foreground(colGreen).Render("▌")
	case m.instFilter != "":
		header = lipgloss.NewStyle().Foreground(colYellow).Render("/ "+m.instFilter) +
			lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc to clear")
	default:
		nameLabel, azLabel, typeLabel, stateLabel := "NAME", "AZ", "TYPE", "STATE"
		switch m.instSort {
		case instSortName:
			nameLabel += "▼"
		case instSortType:
			typeLabel += "▼"
		case instSortState:
			stateLabel += "▼"
		case instSortAZ:
			azLabel += "▼"
		}
		header = "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
			padRight(nameLabel, nameW)+padRight(azLabel, azW)+padRight(typeLabel, typeW)+padRight("IP", ipW)+padRight(stateLabel, stateW),
		)
	}

	panelTitle := "INSTANCES"
	if m.instFilter != "" {
		panelTitle = fmt.Sprintf("INSTANCES  %d/%d", len(visible), len(m.servers))
	}

	listContent := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", listW-2),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	listPane := panelBox(panelTitle, listW, height, borderColor, listContent)
	detailPane := panelBox("SERVER INFO", detailPaneWidth, height, colPurple, m.renderServerDetail())
	return lipgloss.JoinHorizontal(lipgloss.Top, listPane, detailPane)
}

func (m rootModel) renderServerDetail() string {
	fb := m.filteredServers()
	if len(fb) == 0 || m.instCursor >= len(fb) {
		return lipgloss.NewStyle().Faint(true).Render("Select a server")
	}
	s := fb[m.instCursor]

	innerW := detailPaneWidth - 4
	nameDisplay := s.name
	if lipgloss.Width(nameDisplay) > innerW {
		nameDisplay = string([]rune(nameDisplay)[:innerW-1]) + "…"
	}

	key := func(key, val string, valColor color.Color) string {
		k := lipgloss.NewStyle().Foreground(colComment).Render(" " + padRight(key, 10))
		v := lipgloss.NewStyle().Foreground(valColor).Render(" " + val)
		return k + v
	}
	dash := lipgloss.NewStyle().Faint(true).Render(" —")

	lines := []string{
		lipgloss.NewStyle().Foreground(colBlue).Bold(true).Render(" " + nameDisplay + " "),
		"",
		key("Zone", s.zone, colBlue),
		key("Type", s.commercialType, colFg),
		key("State", s.status, serverStatusColor(s.status)),
	}
	if s.publicIP != "" {
		lines = append(lines, key("Public IP", s.publicIP, colGreen))
	} else {
		lines = append(lines, " "+lipgloss.NewStyle().Foreground(colComment).Render(padRight("Public IP", 10))+dash)
	}
	// Private IP: the deprecated field for pre-routed-IP servers, else the
	// IPAM-resolved address for routed-IP servers (fetched lazily).
	privIP := s.privateIP
	if privIP == "" {
		privIP = m.privateIPs[s.id]
	}
	switch {
	case privIP != "":
		lines = append(lines, key("Private IP", privIP, colFg))
	case m.privateIPLoadingID == s.id:
		lines = append(lines, " "+lipgloss.NewStyle().Foreground(colComment).Render(padRight("Private IP", 10))+
			lipgloss.NewStyle().Faint(true).Render(" Resolving…"))
	default:
		lines = append(lines, " "+lipgloss.NewStyle().Foreground(colComment).Render(padRight("Private IP", 10))+dash)
	}
	lines = append(lines,
		key("Created", fmtDate(s.created), colFg),
	)
	if s.protected {
		lines = append(lines, key("Protected", "yes", colYellow))
	}
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(" Volumes:"))
	if len(s.volumes) == 0 {
		lines = append(lines, lipgloss.NewStyle().Faint(true).Render("  —"))
	}
	for _, v := range s.volumes {
		boot := ""
		if v.boot {
			boot = "  (boot)"
		}
		lines = append(lines, "  "+
			lipgloss.NewStyle().Foreground(colComment).Render(padRight(v.name, 2))+
			lipgloss.NewStyle().Foreground(colFg).Render(poolVolumeStr(v.volType, v.size))+boot)
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// renderServerActionConfirm shows a centered confirmation dialog for a server
// power action (power on / power off / reboot).
func (m rootModel) renderServerActionConfirm(base string) string {
	var title, warn string
	var accent color.Color
	switch m.instConfirmAction {
	case instActionPowerOn:
		title, warn, accent = "Power On?", "The server will be started.", colGreen
	case instActionPowerOff:
		title, warn, accent = "Power Off?", "The server will be shut down. Running processes will be terminated.", colRed
	default:
		title, warn, accent = "Reboot?", "The server will be restarted.", colYellow
	}

	dialogW := min(m.width-8, 60)
	innerW := dialogW - 6
	bg := lipgloss.NewStyle().Background(colBg2)

	heading := bg.Foreground(accent).Bold(true).Width(innerW).Render(title)
	empty := bg.Width(innerW).Render("")
	serverLine := bg.Width(innerW).Render(
		bg.Foreground(colComment).Render("Server:  ") +
			bg.Foreground(colFg).Render(m.instConfirmServerName),
	)
	warnLine := bg.Foreground(colYellow).Width(innerW).Render(warn)

	divider := bg.Foreground(colBg3).Width(innerW).Render(strings.Repeat("─", innerW))
	actions := bg.Width(innerW).Render(
		lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Background(accent).Foreground(colBg).Bold(true).Padding(0, 2).Render("Y  Confirm"),
			lipgloss.NewStyle().Background(colBg3).Foreground(colFg).Padding(0, 2).Render("Esc  Cancel"),
		),
	)

	body := bg.Width(innerW).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			heading, empty, serverLine, empty, warnLine, empty, divider, empty, actions,
		),
	)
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
// K8s Clusters view
// ─────────────────────────────────────────────

func (m rootModel) renderClusters(totalW, height int, borderColor color.Color) string {
	nameW := totalW - 30
	statusW := 12
	versionW := 10

	header := "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
		padRight("CLUSTER", nameW)+padRight("VERSION", versionW)+padRight("STATUS", statusW),
	)

	var rows []string
	if len(m.clusters) == 0 {
		if m.clusterFetchErr != nil {
			// The listing failed: say so instead of claiming the region is empty.
			rows = append(rows, lipgloss.NewStyle().Foreground(colRed).Render("✗ Cluster fetch failed: "+m.clusterFetchErr.Error()))
		} else {
			rows = append(rows, lipgloss.NewStyle().Faint(true).Render("No clusters found in this region."))
		}
	}
	for i, cl := range m.clusters {
		statusColor := colGreen
		switch strings.ToLower(cl.status) {
		case "warning", "upgrading", "scaling":
			statusColor = colYellow
		case "error", "locked", "unknown":
			statusColor = colRed
		}
		status := lipgloss.NewStyle().Foreground(statusColor).Render(cl.status)
		rowStr := padRight(cl.name, nameW) + padRight(cl.version, versionW) + status
		if i == m.clusterCursor {
			plainRowStr := padRight(cl.name, nameW) + padRight(cl.version, versionW) + padRight(cl.status, statusW)
			rowStr = lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(totalW - 2).Render("▌ " + plainRowStr)
		} else {
			rowStr = lipgloss.NewStyle().Foreground(colFg).Width(totalW - 2).Render("  " + rowStr)
		}
		rows = append(rows, rowStr)
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", totalW-4),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	return panelBox("K8S CLUSTERS", totalW, height, borderColor, content)
}

// ─────────────────────────────────────────────
// Container Registry view
// ─────────────────────────────────────────────

func (m rootModel) renderRegistry(totalW, height int, borderColor color.Color) string {
	nameW := totalW - 32
	imagesW := 8
	sizeW := 10
	visW := 8

	visible := m.filteredRegistryNamespaces()
	listH := max(1, height-listRowOverhead)
	scrollY := m.registryScrollY
	if m.registryCursor >= scrollY+listH {
		scrollY = m.registryCursor - listH + 1
	}
	if m.registryCursor < scrollY {
		scrollY = m.registryCursor
	}

	var rows []string
	if len(visible) == 0 {
		msg := "  No container registry namespaces found."
		if m.registryFilter != "" {
			msg = "  No namespaces match \"" + m.registryFilter + "\"."
		}
		rows = append(rows, lipgloss.NewStyle().Faint(true).Render(msg))
	}
	end := min(scrollY+listH, len(visible))
	for i := scrollY; i < end; i++ {
		ns := visible[i]

		statusColor := colGreen
		switch ns.status {
		case "error", "locked":
			statusColor = colRed
		case "deleting":
			statusColor = colYellow
		}
		vis := "private"
		if ns.isPublic {
			vis = "public"
		}
		sizeStr := formatBytes(int64(ns.sizeBytes)) // #nosec G115 -- namespace sizes are far below MaxInt64
		imagesStr := fmt.Sprintf("%d", ns.imageCount)

		var nameStr string
		if m.registryFilter != "" {
			nameStr = highlightMatch(ns.name, m.registryFilter)
		} else {
			nameStr = lipgloss.NewStyle().Foreground(statusColor).Render(ns.name)
		}
		rowStr := padRight(nameStr, nameW) + padRight(imagesStr, imagesW) + padRight(sizeStr, sizeW) + padRight(vis, visW)

		if i == m.registryCursor {
			plainRowStr := padRight(ns.name, nameW) + padRight(imagesStr, imagesW) + padRight(sizeStr, sizeW) + padRight(vis, visW)
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(totalW-2).Render("▌ "+plainRowStr))
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(colFg).Width(totalW-2).Render("  "+rowStr))
		}
	}

	// ── Header / filter bar ──
	var header string
	switch {
	case m.registryFiltering:
		header = lipgloss.NewStyle().Foreground(colComment).Render("/") +
			lipgloss.NewStyle().Foreground(colFg).Render(m.registryFilter) +
			lipgloss.NewStyle().Foreground(colGreen).Render("▌")
	case m.registryFilter != "":
		header = lipgloss.NewStyle().Foreground(colYellow).Render("/ "+m.registryFilter) +
			lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc to clear")
	default:
		header = "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
			padRight("NAMESPACE", nameW)+padRight("IMAGES", imagesW)+padRight("SIZE", sizeW)+padRight("VIS", visW),
		)
	}

	panelTitle := "CONTAINER REGISTRY"
	if m.registryFilter != "" {
		panelTitle = fmt.Sprintf("CONTAINER REGISTRY  %d/%d", len(visible), len(m.registryNamespaces))
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", totalW-4),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	return panelBox(panelTitle, totalW, height, borderColor, content)
}

// ─────────────────────────────────────────────
// Secrets Manager view
// ─────────────────────────────────────────────

func (m rootModel) renderSecrets(totalW, height int, borderColor color.Color) string {
	// scrollW=1 col reserved for the vertical scrollbar.
	// Row layout: prefix(2) + nameW + versionsW + statusW + scrollbar(1) = innerW = totalW-2
	const scrollW = 1
	const versionsW = 8
	const statusW = 12
	innerW := totalW - 2
	nameW := innerW - 2 - versionsW - statusW - scrollW
	if nameW < 8 {
		nameW = 8
	}

	visible := m.filteredSecrets()
	listH := max(1, height-listRowOverhead)
	scrollY := m.secretScrollY
	if m.secretCursor >= scrollY+listH {
		scrollY = m.secretCursor - listH + 1
	}
	if m.secretCursor < scrollY {
		scrollY = m.secretCursor
	}

	vScrollBar := renderVScrollBar(len(visible), scrollY, listH)

	var rows []string
	if len(visible) == 0 {
		msg := "  No secrets found in this project."
		if m.secretFilter != "" {
			msg = "  No secrets match \"" + m.secretFilter + "\"."
		}
		for si := 0; si < listH; si++ {
			sb := ""
			if si < len(vScrollBar) {
				sb = vScrollBar[si]
			}
			if si == 0 {
				rows = append(rows, lipgloss.NewStyle().Faint(true).Width(innerW-scrollW).Render(msg)+sb)
			} else {
				rows = append(rows, strings.Repeat(" ", innerW-scrollW)+sb)
			}
		}
	}

	end := min(scrollY+listH, len(visible))
	for i := scrollY; i < end; i++ {
		s := visible[i]
		sb := ""
		if i-scrollY < len(vScrollBar) {
			sb = vScrollBar[i-scrollY]
		}

		statusColor := colGreen
		if s.status == "locked" {
			statusColor = colRed
		}

		versionsStr := fmt.Sprintf("%d", s.versionCount)
		var nameCol string
		if i == m.secretCursor {
			nameCol = padRight(s.name, nameW) // plain — keeps Background(colBg3) unbroken across the full row
		} else if m.secretFilter != "" {
			nameCol = padRight(highlightMatch(s.name, m.secretFilter), nameW)
		} else {
			nameCol = lipgloss.NewStyle().Foreground(statusColor).Render(padRight(s.name, nameW))
		}
		rowStr := nameCol + padRight(versionsStr, versionsW) + padRight(s.status, statusW) + sb

		if i == m.secretCursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(innerW).Render("▌ "+rowStr))
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(colFg).Width(innerW).Render("  "+rowStr))
		}
	}

	// Fill any remaining rows up to listH with blank lines + scrollbar chars.
	for si := len(rows); si < listH; si++ {
		sb := ""
		if si < len(vScrollBar) {
			sb = vScrollBar[si]
		}
		rows = append(rows, strings.Repeat(" ", innerW-scrollW)+sb)
	}

	var header string
	switch {
	case m.secretFiltering:
		header = lipgloss.NewStyle().Foreground(colComment).Render("/") +
			lipgloss.NewStyle().Foreground(colFg).Render(m.secretFilter) +
			lipgloss.NewStyle().Foreground(colGreen).Render("▌")
	case m.secretFilter != "":
		header = lipgloss.NewStyle().Foreground(colYellow).Render("/ "+m.secretFilter) +
			lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc to clear")
	default:
		header = "  " + lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
			padRight("NAME", nameW)+padRight("VERS", versionsW)+padRight("STATUS", statusW),
		)
	}

	panelTitle := "SECRETS MANAGER"
	if m.secretFilter != "" {
		panelTitle = fmt.Sprintf("SECRETS MANAGER  %d/%d", len(visible), len(m.secrets))
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", totalW-4),
		lipgloss.JoinVertical(lipgloss.Left, rows...),
	)
	return panelBox(panelTitle, totalW, height, borderColor, content)
}

// ─────────────────────────────────────────────
// Secret delete confirm overlay
// ─────────────────────────────────────────────

func (m rootModel) renderSecretDeleteConfirm(base string) string {
	const dialogW = 54
	const innerW = dialogW - 6

	bg := lipgloss.NewStyle().Background(colBg2)

	name := m.secConfirmDeleteName
	if lipgloss.Width(name) > innerW-4 {
		rr := []rune(name)
		name = string(rr[:innerW-5]) + "…"
	}

	heading := bg.Foreground(colRed).Bold(true).Width(innerW).Render("Delete secret?")
	warn := bg.Foreground(colComment).Width(innerW).Render("This action cannot be undone.")
	item := bg.Width(innerW).Render("  " +
		lipgloss.NewStyle().Background(colBg2).Foreground(colFg).Render(name))
	empty := bg.Width(innerW).Render("")
	divider := bg.Foreground(colBg3).Width(innerW).Render(strings.Repeat("─", innerW))

	btnW := (innerW - 1) / 2
	leftW := btnW + ((innerW - 1) % 2)
	yesBtn := lipgloss.NewStyle().
		Background(colRed).Foreground(lipgloss.Color("#ffffff")).
		Bold(true).Width(leftW).Align(lipgloss.Center).
		Render("Y  Yes, delete")
	noBtn := lipgloss.NewStyle().
		Background(colBg3).Foreground(colFg).
		Width(btnW).Align(lipgloss.Center).
		Render("N  Cancel")
	buttons := lipgloss.JoinHorizontal(lipgloss.Top,
		yesBtn,
		lipgloss.NewStyle().Background(colBg2).Width(1).Render(""),
		noBtn,
	)

	body := bg.Width(innerW).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			heading, warn, empty, item,
			empty, divider, empty,
			buttons,
		),
	)

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colRed).
		Background(colBg2).
		Padding(1, 2).
		Width(dialogW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}
