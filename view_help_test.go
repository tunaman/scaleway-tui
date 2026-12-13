package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestHelpKeyOpensOverlay checks the ? / F1 key opens the overlay and that
// opening it twice is a no-op.
func TestHelpKeyOpensOverlay(t *testing.T) {
	m := rootModel{state: stateDashboard, width: 120, height: 40}
	m, cmd := m.helpKey()
	if cmd != nil {
		t.Error("helpKey returned a non-nil cmd")
	}
	if !m.helpOverlay {
		t.Error("helpKey did not open the overlay")
	}

	// Already open: no-op (stays open, no state change).
	m2, cmd := m.helpKey()
	if cmd != nil {
		t.Error("helpKey already-open returned a non-nil cmd")
	}
	if !m2.helpOverlay {
		t.Error("helpKey already-open closed the overlay")
	}
}

// TestHandleHelpKeyClosesOnEscQuestionMarkF1 checks the close keys and that
// unrelated keys leave the overlay open.
func TestHandleHelpKeyClosesOnEscQuestionMarkF1(t *testing.T) {
	for i, tc := range []tea.KeyPressMsg{
		{Code: tea.KeyEsc},
		{Text: "?"},
		{Code: tea.KeyF1},
	} {
		m := rootModel{state: stateDashboard, helpOverlay: true, width: 120, height: 40}
		m, _ = m.handleHelpKey(tc)
		if m.helpOverlay {
			t.Errorf("case %d: key %v did not close the overlay", i, tc)
		}
	}

	// Unrelated keys leave the overlay up.
	m := rootModel{state: stateDashboard, helpOverlay: true, width: 120, height: 40}
	m, _ = m.handleHelpKey(tea.KeyPressMsg{Code: tea.KeyDown})
	if !m.helpOverlay {
		t.Error("unrelated key closed the overlay")
	}
}

// TestHelpContentDashboard checks the per-service rows render.
func TestHelpContentDashboard(t *testing.T) {
	serviceNames := []struct {
		service int
		title   string
	}{
		{serviceHome, "HOME — DASHBOARD"},
		{serviceInstance, "INSTANCES — DASHBOARD"},
		{serviceObjectStorage, "OBJECT STORAGE — DASHBOARD"},
		{serviceK8s, "K8S CLUSTERS — DASHBOARD"},
		{serviceBilling, "BILLING — DASHBOARD"},
		{serviceRegistry, "CONTAINER REGISTRY — DASHBOARD"},
		{serviceSecrets, "SECRETS MANAGER — DASHBOARD"},
		{serviceIAM, "IAM — DASHBOARD"},
		{serviceVolumes, "VOLUMES & SNAPSHOTS — DASHBOARD"},
		{serviceFIPs, "IPS & FIPS — DASHBOARD"},
	}
	for _, tc := range serviceNames {
		m := rootModel{state: stateDashboard, activeService: tc.service, width: 120, height: 40}
		title, rows, hint := m.helpContent()
		if title != tc.title {
			t.Errorf("service %d: title = %q, want %q", tc.service, title, tc.title)
		}
		if len(rows) == 0 {
			t.Errorf("service %d: no rows", tc.service)
		}
		if hint == "" {
			t.Errorf("service %d: empty hint", tc.service)
		}
	}
}

// TestHelpContentBrowsers checks the browser-screen titles and rows render.
func TestHelpContentBrowsers(t *testing.T) {
	for _, tc := range []struct {
		state   int
		title   string
		keyword string
	}{
		{stateObjectBrowser, "OBJECT STORAGE — BROWSER", "Download"},
		{stateK8sBrowser, "K8S CLUSTERS — BROWSER", "kubeconfig"},
		{stateRegistryBrowser, "CONTAINER REGISTRY — BROWSER", "pull"},
		{stateSecretsBrowser, "SECRETS MANAGER — BROWSER", "new version"},
		{stateIAMBrowser, "IAM — BROWSER", "Switch tab"},
		{stateProfilePicker, "PROFILE PICKER", "Connect"},
	} {
		m := rootModel{state: tc.state, width: 120, height: 40}
		title, rows, _ := m.helpContent()
		if title != tc.title {
			t.Errorf("state %d: title = %q, want %q", tc.state, title, tc.title)
		}
		if len(rows) == 0 {
			t.Errorf("state %d: no rows", tc.state)
		}
		joined := ""
		for _, r := range rows {
			joined += r.key + " " + r.desc
		}
		if !strings.Contains(joined, tc.keyword) {
			t.Errorf("state %d: rows missing %q\n%s", tc.state, tc.keyword, joined)
		}
	}
}

// TestRenderHelp checks the dialog renders (without panicking) for every
// screen, and that the narrow-terminal path truncates rather than panics.
func TestRenderHelp(t *testing.T) {
	screens := []rootModel{
		{state: stateProfilePicker, width: 100, height: 40},
		{state: stateDashboard, activeService: serviceHome, width: 100, height: 40},
		{state: stateDashboard, activeService: serviceInstance, width: 100, height: 40},
		{state: stateDashboard, activeService: serviceObjectStorage, width: 100, height: 40},
		{state: stateDashboard, activeService: serviceFIPs, width: 100, height: 40},
		{state: stateObjectBrowser, width: 100, height: 40},
		{state: stateK8sBrowser, width: 100, height: 40},
		{state: stateRegistryBrowser, width: 100, height: 40},
		{state: stateSecretsBrowser, width: 100, height: 40},
		{state: stateIAMBrowser, width: 100, height: 40},
	}
	for _, m := range screens {
		title, _, hint := m.helpContent()
		out := m.renderHelp()
		if !strings.Contains(out, title) {
			t.Errorf("state %d: renderHelp missing title %q", m.state, title)
		}
		if !strings.Contains(out, hint) {
			t.Errorf("state %d: renderHelp missing hint %q", m.state, hint)
		}
	}

	// Narrow terminal: truncation must not panic and must stay non-empty.
	m := rootModel{state: stateDashboard, activeService: serviceObjectStorage, width: 30, height: 40}
	if out := m.renderHelp(); strings.TrimSpace(out) == "" {
		t.Error("renderHelp produced empty output on a narrow terminal")
	}
}
