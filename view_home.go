package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ─────────────────────────────────────────────
// Home overview (landing pane)
//
// The dashboard's first service: a grid of stat cards summarising the data
// fetchData already loads, plus a "needs attention" panel for resources that
// are not in a steady state. Enter on a card jumps to that service.
// ─────────────────────────────────────────────

// homeCardTarget is where Enter on a card jumps: a dashboard service plus,
// for the volumes service, which tab to land on (0 = Volumes, 1 = Snapshots).
// volTab is -1 for cards that do not target the volumes tabs.
type homeCardTarget struct {
	service int
	volTab  int
}

// homeCardTargets maps each overview card (in grid order) to its jump target.
// homeCards() builds exactly one card per entry, in the same order.
var homeCardTargets = []homeCardTarget{
	{serviceInstance, -1},
	{serviceObjectStorage, -1},
	{serviceVolumes, 0}, // volumes card → Volumes tab
	{serviceVolumes, 1}, // snapshots card → Snapshots tab
	{serviceK8s, -1},
	{serviceBilling, -1},
	{serviceRegistry, -1},
	{serviceSecrets, -1},
	{serviceFIPs, -1},
}

// homeCardHeight is the rendered height of one stat card (border top +
// value line + sub line + border bottom).
const homeCardHeight = 4

// homeCard is one rendered stat card: a title embedded in the border, a bold
// value line and a comment-coloured sub line (subColor overrides it — the
// billing delta is coloured by direction).
type homeCard struct {
	title    string
	value    string
	sub      string
	subColor color.Color
}

// homeCardMove moves the card cursor by delta, wrapping around.
func (m rootModel) homeCardMove(delta int) (rootModel, tea.Cmd) {
	n := len(homeCardTargets)
	m.homeCardCursor = (m.homeCardCursor + delta + n) % n
	return m, nil
}

// homeEnterKey jumps the dashboard to the service of the focused card. The
// snapshots card lands on the volumes service's Snapshots tab; landing on
// billing refreshes its overview, exactly like navigating to it from the nav.
func (m rootModel) homeEnterKey() (rootModel, tea.Cmd) {
	if m.homeCardCursor < 0 || m.homeCardCursor >= len(homeCardTargets) {
		return m, nil
	}
	target := homeCardTargets[m.homeCardCursor]
	m.activeService = target.service
	m.focus = focusContent
	if target.volTab >= 0 {
		m.volFocus = target.volTab
	}
	if target.service == serviceBilling && !m.loading {
		m.loading = true
		m.billingExportMsg = ""
		return m, tea.Batch(m.spin.Tick, m.fetchBillingOverview(m.billingPeriod))
	}
	return m, nil
}

// renderHome draws the Home overview inside the content panel.
func (m rootModel) renderHome(totalW, height int, borderColor color.Color) string {
	innerW := max(1, totalW-2) // panelBox borders
	cols := 2
	if innerW >= 84 {
		cols = 3
	}
	// If the grid would overflow the panel vertically, widen it (fewer rows)
	// as long as the cards stay readable — clipping cards away is worse.
	cardCount := len(homeCardTargets)
	colFits := func(c int) int { return (innerW - (c - 1)) / c }
	for (cardCount+cols-1)/cols*homeCardHeight > height-2 && cols < cardCount && colFits(cols+1) >= 20 {
		cols++
	}
	cardW := max(10, colFits(cols))

	cards := m.homeCards()
	var rowStrs []string
	for i := 0; i < len(cards); i += cols {
		end := min(i+cols, len(cards))
		var row []string
		for j := i; j < end; j++ {
			row = append(row, m.renderHomeCard(cards[j], cardW, j == m.homeCardCursor))
		}
		// Pad a short last row so the boxes stay aligned.
		for len(row) < cols {
			row = append(row, strings.Repeat(" ", cardW))
		}
		rowStrs = append(rowStrs, lipgloss.JoinHorizontal(lipgloss.Top, row...))
	}
	grid := lipgloss.JoinVertical(lipgloss.Left, rowStrs...)
	gridH := len(rowStrs) * homeCardHeight // rows are joined flush, no gap lines

	// The attention panel takes whatever is left under the grid; skip it when
	// fewer than four lines remain (it needs a border plus content).
	attentionH := (height - 2) - gridH - 1
	body := grid
	if attentionH >= 4 {
		body = lipgloss.JoinVertical(lipgloss.Left, grid, "", m.renderHomeAttention(innerW, attentionH))
	}
	return panelBox("HOME", totalW, height, borderColor, body)
}

// homeCards builds the stat cards from the already-fetched dashboard data, in
// the same order as homeCardTargets. Each card shows a placeholder until its
// own service's fetch has landed (its *Loaded flag), so the cards fill in
// individually as the parallel load answers instead of all at once.
func (m rootModel) homeCards() []homeCard {
	cards := make([]homeCard, 0, len(homeCardTargets))

	// ── Instances ──
	if !m.serversLoaded {
		cards = append(cards, homeCard{"INSTANCES", "…", "loading", colComment})
	} else {
		running, stopped, other := 0, 0, 0
		for _, s := range m.servers {
			switch s.status {
			case "running":
				running++
			case "stopped", "stopped in place":
				stopped++
			default:
				other++
			}
		}
		sub := fmt.Sprintf("%d running", running)
		if stopped > 0 {
			sub += fmt.Sprintf(" · %d stopped", stopped)
		}
		if other > 0 {
			sub += fmt.Sprintf(" · %d other", other)
		}
		cards = append(cards, homeCard{"INSTANCES", homePlural(len(m.servers), "server"), sub, colComment})
	}

	// ── Object Storage (buckets) ──
	if !m.bucketsLoaded {
		cards = append(cards, homeCard{"OBJECT STORAGE", "…", "loading", colComment})
	} else {
		var total int64
		sized := false
		for _, b := range m.buckets {
			if b.sizeReady {
				total += b.sizeBytes
				sized = true
			}
		}
		sub := "—"
		if sized {
			sub = formatBytesShort(total)
		}
		cards = append(cards, homeCard{"OBJECT STORAGE", homePlural(len(m.buckets), "bucket"), sub, colComment})
	}

	// ── Volumes ──
	if !m.volumesLoaded {
		cards = append(cards, homeCard{"VOLUMES", "…", "loading", colComment})
	} else {
		var total uint64
		attached := 0
		for _, v := range m.volumes {
			total += v.size
			if v.serverID != "" || v.state == "in_use" {
				attached++
			}
		}
		sub := "—"
		if len(m.volumes) > 0 {
			sub = formatBytesShort(int64(total))
			if attached > 0 {
				sub += fmt.Sprintf(" · %d attached", attached)
			}
		}
		cards = append(cards, homeCard{"VOLUMES", homePlural(len(m.volumes), "volume"), sub, colComment})
	}

	// ── Snapshots ──
	if !m.volumesLoaded {
		cards = append(cards, homeCard{"SNAPSHOTS", "…", "loading", colComment})
	} else {
		var total uint64
		for _, s := range m.snapshots {
			total += s.size
		}
		sub := "—"
		if len(m.snapshots) > 0 {
			sub = formatBytesShort(int64(total))
		}
		cards = append(cards, homeCard{"SNAPSHOTS", homePlural(len(m.snapshots), "snapshot"), sub, colComment})
	}

	// ── Kubernetes ──
	if !m.clustersLoaded {
		cards = append(cards, homeCard{"KUBERNETES", "…", "loading", colComment})
	} else {
		ready := 0
		for _, c := range m.clusters {
			if c.status == "ready" {
				ready++
			}
		}
		sub := "—"
		if len(m.clusters) > 0 {
			sub = fmt.Sprintf("%d ready", ready)
			if other := len(m.clusters) - ready; other > 0 {
				sub += fmt.Sprintf(" · %d other", other)
			}
		}
		cards = append(cards, homeCard{"KUBERNETES", homePlural(len(m.clusters), "cluster"), sub, colComment})
	}

	// ── Billing (current month, org-scoped homeBillingMsg) ──
	billing := homeCard{"BILLING", "…", "loading", colComment}
	if m.homeBillingLoaded {
		if m.homeBillingOK {
			billing.title = "BILLING · " + time.Now().Format("Jan")
			billing.value = homeEuro(m.homeBillingCurrent)
			billing.sub = "this month so far"
			billing.subColor = colComment
			if m.homeBillingPrev > 0 {
				pct := (m.homeBillingCurrent - m.homeBillingPrev) / m.homeBillingPrev * 100
				arrow, col := "▲", colRed
				if pct < 0 {
					arrow, col = "▼", colGreen
				}
				billing.sub = fmt.Sprintf("%s %+.1f%% vs %s", arrow, pct, time.Now().AddDate(0, -1, 0).Format("Jan"))
				billing.subColor = col
			}
		} else {
			billing.value = "—"
			billing.sub = "unavailable"
		}
	}
	cards = append(cards, billing)

	// ── Container Registry ──
	if !m.registryLoaded {
		cards = append(cards, homeCard{"REGISTRY", "…", "loading", colComment})
	} else {
		var images uint64
		var size uint64
		for _, ns := range m.registryNamespaces {
			images += uint64(ns.imageCount)
			size += ns.sizeBytes
		}
		sub := fmt.Sprintf("%d images", images)
		if size > 0 {
			sub += " · " + formatBytesShort(int64(size))
		}
		cards = append(cards, homeCard{"REGISTRY", homePlural(len(m.registryNamespaces), "namespace"), sub, colComment})
	}

	// ── Secrets ──
	if !m.secretsLoaded {
		cards = append(cards, homeCard{"SECRETS", "…", "loading", colComment})
	} else {
		sub := "—"
		var latest time.Time
		for _, s := range m.secrets {
			if s.updatedAt.After(latest) {
				latest = s.updatedAt
			}
		}
		if !latest.IsZero() {
			sub = "updated " + fmtDate(latest)
		}
		cards = append(cards, homeCard{"SECRETS", homePlural(len(m.secrets), "secret"), sub, colComment})
	}

	// ── IPs & FIPs ──
	if !m.fipsLoaded {
		cards = append(cards, homeCard{"IPS & FIPS", "…", "loading", colComment})
	} else {
		attached := 0
		for _, f := range m.fips {
			if f.serverID != "" {
				attached++
			}
		}
		sub := "—"
		if len(m.fips) > 0 {
			sub = fmt.Sprintf("%d attached", attached)
			if detached := len(m.fips) - attached; detached > 0 {
				sub += fmt.Sprintf(" · %d detached", detached)
			}
		}
		cards = append(cards, homeCard{"IPS & FIPS", homePlural(len(m.fips), "IP"), sub, colComment})
	}

	return cards
}

// renderHomeCard draws one stat card as a small bordered box. The focused
// card gets a yellow border and a ▸ marker in its title.
func (m rootModel) renderHomeCard(c homeCard, w int, focused bool) string {
	border := colComment
	title := c.title
	if focused {
		border = colYellow
		title = "▸ " + c.title
	}
	inner := max(1, w-2)
	subColor := c.subColor
	if subColor == nil {
		subColor = colComment
	}
	value := lipgloss.NewStyle().Foreground(colFg).Bold(true).
		Render(truncateToWidth(" "+c.value, inner))
	sub := lipgloss.NewStyle().Foreground(subColor).
		Render(truncateToWidth(" "+c.sub, inner))
	return panelBox(title, w, homeCardHeight, border,
		lipgloss.JoinVertical(lipgloss.Left, value, sub))
}

// renderHomeAttention lists resources that are not in a steady state:
// stopped/errored/locked servers, volumes in an error state, and clusters
// that are not ready.
func (m rootModel) renderHomeAttention(w, h int) string {
	// The panel scans servers, volumes and clusters, so it waits for those
	// three to land rather than the whole dashboard load.
	if !m.serversLoaded || !m.volumesLoaded || !m.clustersLoaded {
		return panelBox("NEEDS ATTENTION", w, h, colComment,
			lipgloss.NewStyle().Foreground(colComment).Render(" …"))
	}

	var lines []string
	line := func(s string) string {
		return truncateToWidth(" "+s, max(1, w-2))
	}
	for _, s := range m.servers {
		switch s.status {
		case "stopped", "stopped in place", "error", "locked":
			lines = append(lines, line(fmt.Sprintf("⚠ server %s — %s · %s", s.name, s.status, s.zone)))
		}
	}
	for _, v := range m.volumes {
		if v.state == "error" {
			lines = append(lines, line(fmt.Sprintf("⚠ volume %s — error · %s", volumeDisplayName(v.name), v.zone)))
		}
	}
	for _, c := range m.clusters {
		if c.status != "ready" {
			lines = append(lines, line(fmt.Sprintf("⚠ cluster %s — %s", c.name, c.status)))
		}
	}

	borderColor := colYellow
	if len(lines) == 0 {
		lines = []string{lipgloss.NewStyle().Foreground(colGreen).Render(" ✓ All clear — nothing needs attention")}
		borderColor = colGreen
	}

	// Clip to the panel's inner height, keeping a "+N more" tail.
	innerH := max(1, h-2)
	if len(lines) > innerH {
		extra := len(lines) - innerH + 1
		lines = append(lines[:innerH-1], fmt.Sprintf("  + %d more", extra))
	}
	return panelBox("NEEDS ATTENTION", w, h, borderColor, strings.Join(lines, "\n"))
}

// homeEuro formats a euro amount for the billing card: two decimals below
// €1000, short K above (matches the billing chart's scale).
func homeEuro(v float64) string {
	switch {
	case v >= 10000:
		return fmt.Sprintf("€%.0fK", v/1000)
	case v >= 1000:
		return fmt.Sprintf("€%.1fK", v/1000)
	default:
		return fmt.Sprintf("€%.2f", v)
	}
}

// homePlural renders "N word" / "N words" for card values.
func homePlural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
