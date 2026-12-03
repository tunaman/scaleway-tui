package main

import (
	tea "charm.land/bubbletea/v2"
)

// ─────────────────────────────────────────────
// Key handling — help overlay
// ─────────────────────────────────────────────

// helpKey opens the help overlay (? / F1).
func (m rootModel) helpKey() (rootModel, tea.Cmd) {
	if m.helpOverlay {
		return m, nil
	}
	m.helpOverlay = true
	return m, nil
}

// handleHelpKey closes the help overlay on Esc / ? / F1; ctrl+c quits.
func (m rootModel) handleHelpKey(msg tea.KeyPressMsg) (rootModel, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "?", "f1":
		m.helpOverlay = false
	}
	return m, nil
}
