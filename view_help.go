package main

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// ─────────────────────────────────────────────
// Help overlay
//
// ? / F1 opens a centred dialog listing the keys for the current screen.
// The rows mirror the per-screen tables in README.md — keep the two in
// sync when keys change.
// ─────────────────────────────────────────────

// helpRow is one "key | description" line.
type helpRow struct {
	key  string
	desc string
}

// helpContent returns the dialog title, its service-specific rows and the
// faint footer hint line for the current screen.
func (m rootModel) helpContent() (title string, rows []helpRow, hint string) {
	switch m.state {
	case stateProfilePicker:
		return "PROFILE PICKER", []helpRow{
			{"↑↓", "Navigate profiles"},
			{"←→", "Select action (Connect / Quit)"},
			{"Enter", "Connect / quit"},
		}, "q quit"
	case stateObjectBrowser:
		return "OBJECT STORAGE — BROWSER", []helpRow{
			{"↑↓", "Navigate entries"},
			{"Enter", "Descend into folder"},
			{"c", "Create folder"},
			{"u", "Upload file"},
			{"x", "Download file(s)"},
			{"y", "Copy full key to clipboard"},
			{"d", "Delete entry(ies)"},
			{"Space", "Toggle selection"},
			{"a", "Select all / deselect all"},
			{"←/→", "Scroll long names"},
		}, "Esc back one level · F5 refresh · q quit"
	case stateK8sBrowser:
		return "K8S CLUSTERS — BROWSER", []helpRow{
			{"↑↓", "Navigate pools / nodes"},
			{"Tab", "Pools / Nodes"},
			{"R", "Reboot node (with confirmation)"},
			{"X", "Replace node (with confirmation)"},
			{"S", "Scale pool — node count or autoscaling range (pools pane)"},
			{"H", "Toggle pool autohealing (pools pane)"},
			{"K", "Save kubeconfig"},
			{"C", "Copy node's public IP (nodes pane)"},
		}, "Esc back · F5 refresh · q quit"
	case stateRegistryBrowser:
		return "CONTAINER REGISTRY — BROWSER", []helpRow{
			{"↑↓", "Navigate images / tags"},
			{"Tab", "Images / Tags"},
			{"Enter", "Show pull command (tags pane)"},
			{"C", "Copy pull command (in pull dialog)"},
			{"/", "Filter images / tags"},
			{"d", "Delete tag(s)"},
			{"Space", "Toggle tag selection"},
			{"a", "Select all / deselect all tags"},
		}, "Esc back · F5 refresh images · q quit"
	case stateSecretsBrowser:
		return "SECRETS MANAGER — BROWSER", []helpRow{
			{"↑↓", "Navigate versions"},
			{"Enter", "View secret content"},
			{"C", "Copy secret value (in viewer)"},
			{"/", "Filter versions"},
			{"n", "Add a new version"},
			{"u", "Update version description"},
		}, "Esc back · F5 refresh versions · q quit"
	case stateIAMBrowser:
		return "IAM — BROWSER", []helpRow{
			{"←/→", "Switch tab (or Tab / Shift+Tab)"},
			{"↑↓", "Navigate rows"},
			{"/", "Filter active tab"},
			{"C", "Copy access key (API keys tab)"},
		}, "Esc back · F5 refresh · q quit"
	case stateDashboard:
		title, rows := m.helpDashboard()
		return title, rows, "Tab panes · F5 refresh · g region · q quit"
	}
	return "HELP", nil, "Esc close · q quit"
}

// helpDashboard returns the title and service-specific rows for the dashboard.
func (m rootModel) helpDashboard() (string, []helpRow) {
	serviceNames := []string{"Home", "Instances", "Object Storage", "K8s Clusters", "Billing", "Container Registry", "Secrets Manager", "IAM", "Volumes & Snapshots", "IPs & FIPs"}
	title := "HELP"
	if m.activeService < len(serviceNames) {
		title = strings.ToUpper(serviceNames[m.activeService]) + " — DASHBOARD"
	}
	switch m.activeService {
	case serviceHome:
		return title, []helpRow{
			{"↑↓ / ←→", "Move the card cursor"},
			{"Enter", "Jump to the focused card's service"},
		}
	case serviceInstance:
		return title, []helpRow{
			{"/", "Filter servers"},
			{"O", "Power on (with confirmation)"},
			{"S", "Power off (with confirmation)"},
			{"R", "Reboot (with confirmation)"},
			{"C", "Copy selected server's IP"},
			{"T", "Cycle list sort (name / type / state / AZ)"},
		}
	case serviceObjectStorage:
		return title, []helpRow{
			{"Enter", "Open selected bucket"},
			{"/", "Filter buckets"},
			{"S", "Exact size count (replaces estimate)"},
			{"O", "Cycle list order (size / growth)"},
			{"←/→", "Scroll long names"},
		}
	case serviceK8s:
		return title, []helpRow{
			{"Enter", "Open selected cluster"},
		}
	case serviceBilling:
		return title, []helpRow{
			{"←/→", "Previous / next month"},
			{"B", "Toggle category breakdown"},
			{"P", "Project picker"},
			{"C", "Category picker"},
			{"E", "Export date range to CSV"},
		}
	case serviceRegistry:
		return title, []helpRow{
			{"Enter", "Open selected namespace"},
			{"/", "Filter namespaces"},
		}
	case serviceSecrets:
		return title, []helpRow{
			{"Enter", "Open selected secret"},
			{"/", "Filter secrets"},
			{"C", "Create a new secret"},
			{"D", "Delete secret (with confirmation)"},
		}
	case serviceIAM:
		return title, []helpRow{
			{"Enter", "Open the IAM browser"},
		}
	case serviceVolumes:
		return title, []helpRow{
			{"←/→", "Switch Volumes / Snapshots tab"},
			{"/", "Filter volumes / snapshots"},
			{"A", "Attach (pick a server in the zone)"},
			{"X", "Detach (with confirmation)"},
			{"D", "Delete (with confirmation)"},
			{"T", "Cycle active tab's sort (name / size / type / state / server)"},
		}
	case serviceFIPs:
		return title, []helpRow{
			{"/", "Filter IPs"},
			{"A", "Attach / move (pick a server in the zone)"},
			{"X", "Detach (with confirmation)"},
			{"D", "Delete (with confirmation)"},
			{"R", "Reserve a new IP (zone input)"},
			{"C", "Copy selected IP address"},
			{"T", "Cycle list sort (address / state / server / zone)"},
		}
	}
	return title, nil
}

// truncateCell truncates s to at most w cells, appending "…" when cut.
func truncateCell(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	var b strings.Builder
	cells := 0
	for _, r := range s {
		cw := lipgloss.Width(string(r))
		if cells+cw > w-1 {
			break
		}
		b.WriteRune(r)
		cells += cw
	}
	return b.String() + "…"
}

// renderHelp draws a centred help dialog over the current screen.
func (m rootModel) renderHelp() string {
	title, rows, hint := m.helpContent()

	const keyPad = 2
	const pad = 6 // border (2) + padding (2 x 2)
	keyColW, descW := 0, 0
	for _, r := range rows {
		if w := lipgloss.Width(r.key); w > keyColW {
			keyColW = w
		}
		if w := lipgloss.Width(r.desc); w > descW {
			descW = w
		}
	}
	// Size the dialog to the wider of the service rows and the hint line.
	dialogW := max(keyColW+keyPad+descW, lipgloss.Width(hint)+2) + pad
	descLimit := descW
	titleLimit, hintLimit := 1<<30, 1<<30 // no truncation when it fits
	if maxW := m.width - 4; dialogW > maxW {
		dialogW = maxW
		descLimit = maxW - pad - keyColW - keyPad
		titleLimit = maxW - pad - 2
		hintLimit = maxW - pad - 2
	}
	if descLimit < 0 {
		descLimit = 0
	}

	for i, r := range rows {
		if lipgloss.Width(r.desc) > descLimit {
			rows[i].desc = truncateCell(r.desc, descLimit)
		}
	}

	lines := []string{
		lipgloss.NewStyle().Foreground(colBlue).Bold(true).Render("  " + truncateCell(title, titleLimit)),
		"",
	}
	for _, r := range rows {
		keyCell := lipgloss.NewStyle().
			Foreground(colBlue).Bold(true).
			Width(keyColW + keyPad).
			Render(r.key)
		descCell := lipgloss.NewStyle().
			Foreground(colFg).
			Render(r.desc)
		lines = append(lines, keyCell+descCell)
	}
	lines = append(lines,
		"",
		lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  "+truncateCell(hint, hintLimit)),
		lipgloss.NewStyle().Foreground(colComment).Faint(true).Render("  Esc or ? — close"),
	)

	body := lipgloss.JoinVertical(lipgloss.Left, lines...)

	dialog := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBlue).
		Background(colBg2).
		Padding(1, 2).
		Width(dialogW).
		Render(body)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, dialog,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Foreground(colBg)),
	)
}
