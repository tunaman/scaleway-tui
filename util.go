package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

// ─────────────────────────────────────────────
// Render helpers
// ─────────────────────────────────────────────

// panelBox renders a btop-style bordered box with a title embedded in the top border.
func panelBox(title string, w, h int, borderColor color.Color, content string, rightGutter ...string) string {
	bc := lipgloss.NormalBorder()

	titleStr := " " + title + " "
	titleRendered := lipgloss.NewStyle().Foreground(borderColor).Bold(true).Render(titleStr)

	dashCount := max(0, w-lipgloss.Width(titleStr)-3)
	borderSt := lipgloss.NewStyle().Foreground(borderColor)
	topLine := borderSt.Render(bc.TopLeft+bc.Top) +
		titleRendered +
		borderSt.Render(strings.Repeat(bc.Top, dashCount)+bc.TopRight)

	innerH := max(1, h-2)
	innerW := max(1, w-2)
	contentW := innerW

	contentLines := strings.Split(content, "\n")
	for len(contentLines) < innerH {
		contentLines = append(contentLines, "")
	}
	if len(contentLines) > innerH {
		contentLines = contentLines[:innerH]
	}

	side := borderSt.Render(bc.Left)
	defaultSideR := borderSt.Render(bc.Right)
	bottomLine := borderSt.Render(bc.BottomLeft + strings.Repeat(bc.Bottom, innerW) + bc.BottomRight)

	var sb strings.Builder
	sb.WriteString(topLine + "\n")
	for i, line := range contentLines {
		vis := lipgloss.Width(line)
		pad := ""
		if vis < contentW {
			pad = strings.Repeat(" ", contentW-vis)
		}
		sideR := defaultSideR
		if i < len(rightGutter) {
			sideR = rightGutter[i]
		}
		sb.WriteString(side + line + pad + sideR + "\n")
	}
	sb.WriteString(bottomLine)
	return sb.String()
}

// renderVScrollBar returns a slice of single-character strings representing a
// minimal vertical scrollbar, one string per visible row.
func renderVScrollBar(total, offset, visible int) []string {
	out := make([]string, visible)
	for i := range out {
		out[i] = lipgloss.NewStyle().Foreground(colBg3).Render("│")
	}
	if total <= visible {
		return out
	}
	thumbH := max(1, visible*visible/total)
	thumbTop := (offset * (visible - thumbH)) / max(1, total-visible)
	for i := thumbTop; i < thumbTop+thumbH && i < visible; i++ {
		out[i] = lipgloss.NewStyle().Foreground(colComment).Render("█")
	}
	return out
}

// fuzzyMatch reports whether query is a case-insensitive subsequence of text.
// It is intentionally rune-based so non-ASCII names filter correctly. An empty
// query matches everything.
func fuzzyMatch(text, query string) bool {
	if query == "" {
		return true
	}
	queryRunes := []rune(strings.ToLower(query))
	match := 0
	for _, r := range strings.ToLower(text) {
		if r == queryRunes[match] {
			match++
			if match == len(queryRunes) {
				return true
			}
		}
	}
	return false
}

// fuzzyMatchAny applies fuzzyMatch to each field, preserving the existing
// per-field matching semantics of the list filters.
func fuzzyMatchAny(query string, fields ...string) bool {
	if query == "" {
		return true
	}
	for _, field := range fields {
		if fuzzyMatch(field, query) {
			return true
		}
	}
	return false
}

// substringMatch reports whether query occurs contiguously in text,
// case-insensitively. Empty queries match everything.
func substringMatch(text, query string) bool {
	return query == "" || strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

// highlightMatch wraps the first case-insensitive substring match in s with a
// yellow colour. If there is no substring match but the query is a fuzzy
// subsequence, it highlights the individual matched runes instead.
func highlightMatch(s, needle string) string {
	if needle == "" {
		return s
	}
	textRunes := []rune(s)
	lowerText := make([]rune, len(textRunes))
	for i, r := range textRunes {
		lowerText[i] = unicode.ToLower(r)
	}
	lowerNeedle := make([]rune, 0, len(needle))
	for _, r := range needle {
		lowerNeedle = append(lowerNeedle, unicode.ToLower(r))
	}
	if len(lowerText) < len(lowerNeedle) {
		return s
	}
	matched := make([]bool, len(textRunes))

	// Prefer the existing contiguous-substring highlight.
	for i := 0; i+len(lowerNeedle) <= len(lowerText); i++ {
		equal := true
		for j := range lowerNeedle {
			if lowerText[i+j] != lowerNeedle[j] {
				equal = false
				break
			}
		}
		if equal {
			for j := range lowerNeedle {
				matched[i+j] = true
			}
			return renderHighlightedRunes(textRunes, matched)
		}
	}

	// Otherwise highlight the runes selected by the fuzzy subsequence match.
	next := 0
	for i, r := range lowerText {
		if r == lowerNeedle[next] {
			matched[i] = true
			next++
			if next == len(lowerNeedle) {
				break
			}
		}
	}
	if next < len(lowerNeedle) {
		return s
	}
	return renderHighlightedRunes(textRunes, matched)
}

func renderHighlightedRunes(text []rune, matched []bool) string {
	style := lipgloss.NewStyle().Foreground(colYellow).Bold(true)
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if !matched[i] {
			b.WriteRune(text[i])
			continue
		}
		start := i
		for i+1 < len(text) && matched[i+1] {
			i++
		}
		b.WriteString(style.Render(string(text[start : i+1])))
	}
	return b.String()
}

// stripANSI removes ANSI SGR escape sequences (e.g. color codes) from s,
// leaving plain text of the same visible width. Used to render a selected row
// on a solid background — inline color resets would otherwise punch holes in it.
func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inEsc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inEsc {
			// SGR sequences terminate with 'm'; bail on any letter to be safe.
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				inEsc = false
			}
			continue
		}
		if c == 0x1b {
			inEsc = true
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// padRight pads s to exactly n visible characters.
// If s is wider than n it is truncated and a trailing … is appended.
func padRight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	vis := lipgloss.Width(s)
	if vis <= n {
		return s + strings.Repeat(" ", n-vis)
	}
	runes := []rune(s)
	cut := n - 1
	if cut < 0 {
		cut = 0
	}
	return string(runes[:cut]) + "…"
}

// truncateToWidth shortens s to at most w visible columns (rune-safe),
// appending an ellipsis when it had to cut. Strings already within w are
// returned unchanged; unlike padRight it never pads.
func truncateToWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	runes := []rune(s)
	cut := w - 1
	if cut < 0 {
		cut = 0
	}
	return string(runes[:cut]) + "…"
}

// fmtDate renders a date as "2 Jan 2006", or "—" for the zero time.
func fmtDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2 Jan 2006")
}

// fmtDateTime renders a timestamp as "2 Jan 06 15:04", or "—" for the zero time.
func fmtDateTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("2 Jan 06 15:04")
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.2f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// formatEuroShort formats a float as a short euro value (e.g. "€12K", "€1.2K", "€345").
func formatEuroShort(v float64) string {
	switch {
	case v >= 10000:
		return fmt.Sprintf("€%.0fK", v/1000)
	case v >= 1000:
		return fmt.Sprintf("€%.1fK", v/1000)
	default:
		return fmt.Sprintf("€%.0f", v)
	}
}

// parentPrefix returns the prefix one level up.
// e.g. "a/b/c/" → "a/b/"  "a/" → ""
func parentPrefix(prefix string) string {
	trimmed := strings.TrimSuffix(prefix, "/")
	idx := strings.LastIndex(trimmed, "/")
	if idx < 0 {
		return ""
	}
	return trimmed[:idx+1]
}

// expandHome replaces a leading "~" in a local path with the user's home
// directory (e.g. "~/Downloads" → "/home/user/Downloads").
// tildePath is the inverse of expandHome: it shortens a path under the home
// directory to "~/…" for display.
func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p == home {
			return "~"
		}
		if strings.HasPrefix(p, home+string(os.PathSeparator)) {
			return "~" + p[len(home):]
		}
	}
	return p
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return home + strings.TrimPrefix(p, "~")
		}
	}
	return p
}

// safeRelPath turns an S3 key (relative to the current prefix) into a local
// file path, dropping empty, "." and ".." segments so a hostile key can never
// escape the download directory.
func safeRelPath(key string) string {
	segments := strings.Split(key, "/")
	parts := make([]string, 0, len(segments))
	for _, s := range segments {
		if s == "" || s == "." || s == ".." {
			continue
		}
		parts = append(parts, s)
	}
	return filepath.Join(parts...)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// min is a helper for Go versions before 1.21.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// hasTransientNode returns true if any node is in a transient state that
// warrants continued polling (creating, deleting, rebooting, etc.).
func hasTransientNode(nodes []k8sNode) bool {
	for _, n := range nodes {
		switch strings.ToLower(n.status) {
		case "creating", "not_ready", "deleting", "rebooting", "upgrading", "starting", "registering":
			return true
		}
	}
	return false
}

// hasTransientServer returns true if any server is in a transient state that
// warrants continued polling (starting, stopping).
func hasTransientServer(servers []instanceServer) bool {
	for _, s := range servers {
		switch s.status {
		case "starting", "stopping":
			return true
		}
	}
	return false
}

// ─────────────────────────────────────────────
// Region helpers
// ─────────────────────────────────────────────

// region returns the active region, falling back to nl-ams when unset.
func (m rootModel) region() scw.Region {
	if m.activeRegion == "" {
		return scw.RegionNlAms
	}
	return scw.Region(m.activeRegion)
}

// ─────────────────────────────────────────────
// Billing helpers
// ─────────────────────────────────────────────

// moneyToFloat converts a *scw.Money to a float64 EUR value.
func moneyToFloat(m *scw.Money) float64 {
	if m == nil {
		return 0
	}
	return float64(m.Units) + float64(m.Nanos)/1e9
}

// prevMonth returns the YYYY-MM string one month before the given one.
func prevMonth(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return t.AddDate(0, -1, 0).Format("2006-01")
}

// nextMonth returns the YYYY-MM string one month after the given one.
func nextMonth(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}
