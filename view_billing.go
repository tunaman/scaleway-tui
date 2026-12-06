package main

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// ─────────────────────────────────────────────
// Billing — views
// ─────────────────────────────────────────────

// renderBillingContent renders the billing chart and detail table inside the
// dashboard content panel (nav remains visible).
func (m rootModel) renderBillingContent(totalW, height int, borderColor color.Color) string {
	if m.loading {
		inner := lipgloss.Place(
			totalW-4, height-listRowOverhead,
			lipgloss.Center, lipgloss.Center,
			m.spin.View()+" Loading billing data…",
		)
		return panelBox("BILLING", totalW, height, borderColor, inner)
	}

	// Split: chart on left (60%), detail table on right (40%).
	chartW := (totalW * 6) / 10
	tableW := totalW - chartW

	left := m.renderBillingChart(chartW, height)
	if m.billingChartView == billingChartBreakdown {
		left = m.renderBillingCategoryBreakdown(chartW, height)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top,
		left,
		m.renderBillingDetail(tableW, height),
	)
}

// renderBillingProjectOverlay shows a centered project picker.
func (m rootModel) renderBillingProjectOverlay() string {
	// Build entry list: "All projects" first, then each project.
	type entry struct {
		label string
		id    string
	}
	entries := make([]entry, 0, len(m.projects)+1)
	entries = append(entries, entry{label: "All projects", id: ""})
	for _, p := range m.projects {
		entries = append(entries, entry{label: p.name, id: p.id})
	}

	hint := "  ↑↓ navigate · Enter select · Esc cancel"

	// Overlay wide enough for the hint line and all project names.
	overlayW := lipgloss.Width(hint) + 8 // border(2) + padding(4) + breathing room(2)
	for _, e := range entries {
		if n := lipgloss.Width(e.label) + 12; n > overlayW {
			overlayW = n
		}
	}

	rowW := overlayW - 6 // inside border(2) + padding(4)
	var rows []string
	for i, e := range entries {
		active := i == m.billingProjectIdx
		cursor := i == m.billingProjectCursor

		checkmark := "  "
		if active {
			checkmark = lipgloss.NewStyle().Foreground(colGreen).Render("✓ ")
		}

		rowContent := checkmark + e.label
		if cursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(rowW).Render("▌ "+rowContent))
		} else {
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg2).Foreground(colFg).Width(rowW).Render("  "+rowContent))
		}
	}

	hintRendered := lipgloss.NewStyle().Foreground(colComment).Background(colBg2).Faint(true).Width(rowW).Render(hint)

	body := lipgloss.JoinVertical(lipgloss.Left,
		append(rows, "", hintRendered)...,
	)

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colPurple).
		Background(colBg2).
		Padding(1, 2).
		Width(overlayW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}

// renderBillingCategoryOverlay shows a centered category picker that filters
// the detail table by category. "All categories" is entry 0.
func (m rootModel) renderBillingCategoryOverlay() string {
	cats := m.billingCategories()
	entries := make([]string, 0, len(cats)+1)
	entries = append(entries, "All categories")
	entries = append(entries, cats...)

	hint := "  ↑↓ navigate · Enter select · Esc cancel"

	// Overlay wide enough for the hint line and all category names.
	overlayW := lipgloss.Width(hint) + 8 // border(2) + padding(4) + breathing room(2)
	for _, label := range entries {
		if n := lipgloss.Width(label) + 12; n > overlayW {
			overlayW = n
		}
	}

	rowW := overlayW - 6 // inside border(2) + padding(4)
	var rows []string
	for i, label := range entries {
		// Entry 0 is "All categories" (active when no filter); entry i>0 is
		// cats[i-1], active when it is the selected filter.
		active := m.billingCategoryFilter == ""
		if i > 0 {
			active = m.billingCategoryFilter == cats[i-1]
		}
		cursor := i == m.billingCategoryCursor

		checkmark := "  "
		if active {
			checkmark = lipgloss.NewStyle().Foreground(colGreen).Render("✓ ")
		}

		rowContent := checkmark + label
		if cursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(rowW).Render("▌ "+rowContent))
		} else {
			rows = append(rows, lipgloss.NewStyle().
				Background(colBg2).Foreground(colFg).Width(rowW).Render("  "+rowContent))
		}
	}

	hintRendered := lipgloss.NewStyle().Foreground(colComment).Background(colBg2).Faint(true).Width(rowW).Render(hint)

	body := lipgloss.JoinVertical(lipgloss.Left,
		append(rows, "", hintRendered)...,
	)

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colPurple).
		Background(colBg2).
		Padding(1, 2).
		Width(overlayW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}

// renderBillingExportOverlay shows a date-range picker before exporting CSV.
func (m rootModel) renderBillingExportOverlay() string {
	fmtPeriod := func(p string) string {
		t, err := time.Parse("2006-01", p)
		if err != nil {
			return p
		}
		return t.Format("Jan 2006")
	}

	hintText := "Tab switch · ←→ adjust · Enter export · Esc cancel"
	// overlayW: border(2) + padding(4) + content
	overlayW := lipgloss.Width(hintText) + 6
	rowW := overlayW - 4 // inside border(2) + padding(2 each side)

	renderField := func(label, value string, focused bool) string {
		var box string
		if focused {
			box = lipgloss.NewStyle().Foreground(colGreen).Border(lipgloss.RoundedBorder()).
				BorderForeground(colGreen).Padding(0, 1).Bold(true).Render(" " + fmtPeriod(value) + " ")
		} else {
			box = lipgloss.NewStyle().Foreground(colPurple).Border(lipgloss.RoundedBorder()).
				BorderForeground(colPurple).Padding(0, 1).Render(" " + fmtPeriod(value) + " ")
		}
		labelStr := lipgloss.NewStyle().Foreground(colComment).Render(label + ": ")
		row := lipgloss.JoinHorizontal(lipgloss.Center, labelStr, box)
		return lipgloss.NewStyle().Background(colBg2).Width(rowW).Render(row)
	}

	fromField := renderField("From", m.billingExportFrom, m.billingExportField == 0)
	toField := renderField("To  ", m.billingExportTo, m.billingExportField == 1)

	hint := lipgloss.NewStyle().Foreground(colComment).Faint(true).Width(rowW).
		Background(colBg2).Render(hintText)

	blank := lipgloss.NewStyle().Background(colBg2).Width(rowW).Render("")

	body := lipgloss.JoinVertical(lipgloss.Left,
		fromField,
		blank,
		toField,
		blank,
		hint,
	)

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colPurple).
		Background(colBg2).
		Padding(1, 2).
		Width(overlayW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}

// renderBillingChart draws an ASCII bar chart of the last N months.
func (m rootModel) renderBillingChart(w, h int) string {
	innerW := w - 2 // inside panel borders

	if len(m.billingMonths) == 0 {
		return panelBox("6-MONTH OVERVIEW", w, h, colPurple,
			lipgloss.NewStyle().Faint(true).Render("No data"))
	}

	// Find max for scaling — use post-discount net values
	netVal := func(bm billingMonth) float64 { return bm.totalExTax - bm.discount }
	maxVal := 0.0
	for _, bm := range m.billingMonths {
		if v := netVal(bm); v > maxVal {
			maxVal = v
		}
	}
	if maxVal == 0 {
		maxVal = 1
	}

	// Chart area height: innerH - header(1) - divider(1) - x-axis(1) - labels(1)
	chartH := max(4, h-listRowOverhead-2)
	n := len(m.billingMonths)
	barAreaW := innerW - 8 // leave 8 cols for Y-axis labels
	// Reserve 1-col gap between each bar; at least 1 col wide per bar.
	barW := max(1, (barAreaW-(n-1))/n)

	// Build chart lines top→bottom
	lines := make([]string, chartH)
	for row := 0; row < chartH; row++ {
		threshold := maxVal * float64(chartH-row) / float64(chartH)
		line := lipgloss.NewStyle().Foreground(colComment).Render(
			fmt.Sprintf("%6s ", formatEuroShort(threshold)),
		)
		for bi, bm := range m.billingMonths {
			filled := netVal(bm) >= threshold
			barColor := colPurple
			if bm.period == m.billingPeriod {
				barColor = colGreen
			}
			cell := strings.Repeat(" ", barW)
			if filled {
				cell = lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", barW))
			}
			line += cell
			if bi < n-1 {
				line += " " // gap between bars
			}
		}
		lines[row] = line
	}

	// X-axis labels
	xAxis := strings.Repeat(" ", 7)
	for bi, bm := range m.billingMonths {
		label := bm.period
		t, err := time.Parse("2006-01", bm.period)
		if err == nil {
			label = t.Format("Jan")
		}
		xAxis += padRight(label, barW)
		if bi < n-1 {
			xAxis += " " // gap between labels
		}
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		append(lines, strings.Repeat("─", innerW), xAxis)...,
	)
	return panelBox("6-MONTH OVERVIEW", w, h, colPurple, content)
}

// renderBillingCategoryBreakdown draws the left panel in "category breakdown"
// mode: one row per category for the selected period with a share bar (scaled
// to the largest category), the amount, its percentage of the period total,
// and the month-over-month change vs the previous period. Data comes from
// billingMonths[].byCategory, which the overview fetch already populates.
func (m rootModel) renderBillingCategoryBreakdown(w, h int) string {
	innerW := w - 2 // inside panel borders

	// Collect the selected period's and the previous period's category totals.
	var cur, prev map[string]float64
	prevPeriod := prevMonth(m.billingPeriod)
	for _, bm := range m.billingMonths {
		switch bm.period {
		case m.billingPeriod:
			cur = bm.byCategory
		case prevPeriod:
			prev = bm.byCategory
		}
	}
	if len(cur) == 0 {
		return panelBox("CATEGORY BREAKDOWN", w, h, colPurple,
			lipgloss.NewStyle().Faint(true).Render("No data"))
	}

	// Period total (for the share %) and the largest category (bar scale).
	total, maxAmt := 0.0, 0.0
	for _, v := range cur {
		total += v
		if v > maxAmt {
			maxAmt = v
		}
	}

	// Categories sorted by amount, largest first.
	cats := make([]string, 0, len(cur))
	for c := range cur {
		cats = append(cats, c)
	}
	sort.Slice(cats, func(i, j int) bool { return cur[cats[i]] > cur[cats[j]] })

	const nameW, amtW, shareW, deltaW = 13, 9, 5, 8
	barAreaW := max(1, innerW-nameW-amtW-shareW-deltaW-4) // 4 = the column gaps
	maxRows := max(1, h-listRowOverhead)

	var rows []string
	for i, c := range cats {
		if i >= maxRows {
			break
		}
		amt := cur[c]
		share := 0.0
		if total > 0 {
			share = amt / total * 100
		}
		// Bar length clamped to [1, barAreaW] for positive amounts. Negative
		// consumption (credits/refunds) must not feed a negative count to
		// strings.Repeat (which panics); those get an empty bar.
		barLen := 0
		if maxAmt > 0 && amt > 0 {
			barLen = int(amt / maxAmt * float64(barAreaW))
			if barLen < 1 {
				barLen = 1
			}
			if barLen > barAreaW {
				barLen = barAreaW
			}
		}
		bar := lipgloss.NewStyle().Foreground(colPurple).Render(strings.Repeat("█", barLen)) +
			strings.Repeat(" ", barAreaW-barLen)

		deltaStr, deltaCol := billingMoMDelta(cur, prev, c)

		rows = append(rows,
			padRight(truncateToWidth(c, nameW), nameW)+" "+
				bar+" "+
				padRight(fmt.Sprintf("€%.2f", amt), amtW)+" "+
				padRight(fmt.Sprintf("%.0f%%", share), shareW)+" "+
				padRight(lipgloss.NewStyle().Foreground(deltaCol).Render(deltaStr), deltaW),
		)
	}

	return panelBox("CATEGORY BREAKDOWN", w, h, colPurple,
		lipgloss.JoinVertical(lipgloss.Left, rows...))
}

// billingMoMDelta returns the month-over-month change for cat as a display
// string and colour: ▲ (red) when spend rose, ▼ (green) when it fell, "—"
// when unchanged, and "new" for a category that was absent last period.
func billingMoMDelta(cur, prev map[string]float64, cat string) (string, color.Color) {
	c, okC := cur[cat]
	p, okP := prev[cat]
	if !okP || p == 0 {
		if okC && c > 0 {
			return "new", colComment
		}
		return "—", colComment
	}
	pct := (c - p) / p * 100
	switch {
	case pct > 0.5:
		return fmt.Sprintf("▲ +%.0f%%", pct), colRed
	case pct < -0.5:
		return fmt.Sprintf("▼ %.0f%%", pct), colGreen
	default:
		return "—", colComment
	}
}

// renderBillingDetail shows the consumption table for the current period.
func (m rootModel) renderBillingDetail(w, h int) string {
	const scrollW = 1
	innerW := w - 2
	catW := 22
	valW := 10
	prodW := max(1, innerW-2-catW-valW-scrollW) // prefix(2) + catW + prodW + valW + scrollW = innerW

	filtered := m.filteredBillingDetail()
	filteredActive := m.billingCategoryFilter != ""

	// Reserve rows below the scroll area: divider + TOTAL (2), or divider + SUBTOTAL + DISCOUNT + TOTAL (4).
	// A category filter shows only the divider + the category TOTAL (2).
	footerRows := 2
	if m.billingCurrentDiscount > 0 && !filteredActive {
		footerRows = 4
	}
	listH := max(1, h-listRowOverhead-footerRows)

	// Scroll viewport
	scrollY := m.billingScrollY
	if m.billingCursor >= scrollY+listH {
		scrollY = m.billingCursor - listH + 1
	}
	if m.billingCursor < scrollY {
		scrollY = m.billingCursor
	}
	scrollY = max(0, scrollY)

	vScrollBar := renderVScrollBar(len(filtered), scrollY, listH)

	header := lipgloss.NewStyle().Foreground(colComment).Bold(true).Render(
		"  " + padRight("CATEGORY", catW) +
			padRight("PRODUCT", prodW) +
			padRight("COST (€)", valW),
	)

	var rows []string
	if len(filtered) == 0 {
		msg := "  No data for this period."
		if filteredActive {
			msg = "  No rows for this category in this period."
		}
		rows = append(rows, lipgloss.NewStyle().Faint(true).Render(msg))
	}

	end := min(scrollY+listH, len(filtered))
	for i := scrollY; i < end; i++ {
		r := filtered[i]
		cost := fmt.Sprintf("%.2f", r.valueEUR)
		sb := ""
		if i-scrollY < len(vScrollBar) {
			sb = vScrollBar[i-scrollY]
		}
		rowStr := padRight(r.category, catW) + padRight(r.product, prodW) + padRight(cost, valW) + sb
		if i == m.billingCursor {
			rowStr = lipgloss.NewStyle().
				Background(colBg3).Foreground(colFg).Bold(true).
				Width(innerW).Render("▌ " + rowStr)
		} else {
			rowStr = lipgloss.NewStyle().Foreground(colFg).Width(innerW).Render("  " + rowStr)
		}
		rows = append(rows, rowStr)
	}

	// Pinned footer — sum the displayed rows regardless of scroll position.
	// Under a category filter only the category TOTAL is shown (the org-level
	// discount is not broken down per category).
	var footerLines []string
	if filteredActive {
		catTotal := 0.0
		for _, r := range filtered {
			catTotal += r.valueEUR
		}
		totalRowStr := padRight("TOTAL", catW+prodW) + padRight(fmt.Sprintf("€%.2f", catTotal), valW)
		footerLines = append(footerLines,
			lipgloss.NewStyle().Foreground(colGreen).Bold(true).Width(innerW).Render("  "+totalRowStr),
		)
	} else {
		subtotalAmt := 0.0
		for _, r := range m.billingDetail {
			subtotalAmt += r.valueEUR
		}
		if m.billingCurrentDiscount > 0 {
			subtotalStr := fmt.Sprintf("€%.2f", subtotalAmt)
			subtotalRowStr := padRight("SUBTOTAL", catW+prodW) + padRight(subtotalStr, valW)
			footerLines = append(footerLines,
				lipgloss.NewStyle().Foreground(colComment).Width(innerW).Render("  "+subtotalRowStr),
			)
			discountStr := fmt.Sprintf("-€%.2f", m.billingCurrentDiscount)
			discountRowStr := padRight("DISCOUNT", catW+prodW) + padRight(discountStr, valW)
			footerLines = append(footerLines,
				lipgloss.NewStyle().Foreground(colYellow).Width(innerW).Render("  "+discountRowStr),
			)
			totalAmt := subtotalAmt - m.billingCurrentDiscount
			totalCostStr := fmt.Sprintf("€%.2f", totalAmt)
			totalRowStr := padRight("TOTAL", catW+prodW) + padRight(totalCostStr, valW)
			footerLines = append(footerLines,
				lipgloss.NewStyle().Foreground(colGreen).Bold(true).Width(innerW).Render("  "+totalRowStr),
			)
		} else {
			totalCostStr := fmt.Sprintf("€%.2f", subtotalAmt)
			totalRowStr := padRight("TOTAL", catW+prodW) + padRight(totalCostStr, valW)
			footerLines = append(footerLines,
				lipgloss.NewStyle().Foreground(colGreen).Bold(true).Width(innerW).Render("  "+totalRowStr),
			)
		}
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		append([]string{
			header,
			strings.Repeat("─", innerW),
			lipgloss.JoinVertical(lipgloss.Left, rows...),
			strings.Repeat("─", innerW),
		}, footerLines...)...,
	)
	title := m.billingPeriod
	if filteredActive {
		title = m.billingPeriod + " · " + m.billingCategoryFilter
	}
	return panelBox(truncateToWidth(title, max(1, w-5)), w, h, colGreen, content)
}
