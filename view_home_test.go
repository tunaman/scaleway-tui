package main

import (
	"strings"
	"testing"
	"time"
)

// homeTestModel returns a dashboard model on the Home service with a full
// set of fake data loaded, for render tests.
func homeTestModel() rootModel {
	return rootModel{
		width:          160,
		height:         45,
		state:          stateDashboard,
		focus:          focusContent,
		activeService:  serviceHome,
		project:        "test-project",
		activeRegion:   "nl-ams",
		serversLoaded:  true,
		bucketsLoaded:  true,
		volumesLoaded:  true,
		clustersLoaded: true,
		registryLoaded: true,
		secretsLoaded:  true,
		servers: []instanceServer{
			{id: "1", name: "web-prod-1", status: "running", zone: "nl-ams-1"},
			{id: "2", name: "web-prod-2", status: "running", zone: "nl-ams-2"},
			{id: "3", name: "batch-worker", status: "stopped", zone: "nl-ams-1"},
		},
		buckets: []bucket{
			{name: "assets", sizeBytes: 1 << 30, sizeReady: true},
			{name: "logs", sizeBytes: 2 << 30, sizeReady: true},
		},
		volumes: []volumeItem{
			{id: "v1", name: "data", state: "in_use", zone: "nl-ams-1", size: 100 << 30, serverID: "1"},
			{id: "v2", name: "backup", state: "available", zone: "nl-ams-2", size: 50 << 30},
		},
		snapshots: []snapshotItem{
			{id: "s1", name: "daily", state: "available", zone: "nl-ams-1", size: 20 << 30},
		},
		clusters: []cluster{
			{id: "c1", name: "prod", status: "ready"},
		},
		registryNamespaces: []registryNamespace{
			{id: "n1", name: "backend", imageCount: 3, sizeBytes: 500 << 20},
		},
		secrets: []secretItem{
			{id: "sec1", name: "api-key", updatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)},
		},
		fipsLoaded: true,
		fips: []fipItem{
			{id: "f1", address: "51.15.78.127", state: "attached", zone: "nl-ams-1", serverID: "s1", serverName: "web-prod-1"},
			{id: "f2", address: "51.15.43.127", state: "attached", zone: "nl-ams-1", serverID: "s2", serverName: "web-prod-2"},
			{id: "f3", address: "51.158.179.178", state: "detached", zone: "nl-ams-1"},
		},
		homeBillingLoaded:  true,
		homeBillingOK:      true,
		homeBillingCurrent: 84.20,
		homeBillingPrev:    79.40,
	}
}

// TestRenderHomeCards checks the stat cards render with the aggregated values
// from the loaded data, including the split storage cards.
func TestRenderHomeCards(t *testing.T) {
	m := homeTestModel()
	out := m.renderHome(120, 30, colBorder)

	for _, want := range []string{
		"HOME",
		"INSTANCES", "3 servers", "2 running", "1 stopped",
		"OBJECT STORAGE", "2 buckets", "3.0 GB",
		"VOLUMES", "2 volumes", "150.0 GB", "1 attached",
		"SNAPSHOTS", "1 snapshot", "20.0 GB",
		"KUBERNETES", "1 cluster", "1 ready",
		"BILLING", "€84.20",
		"REGISTRY", "1 namespace", "3 images",
		"SECRETS", "1 secret", "updated 1 Dec 2026",
		"IPS & FIPS", "3 IPs", "2 attached", "1 detached",
		"NEEDS ATTENTION",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("home output missing %q", want)
		}
	}
	// The old combined sub-line must be gone now that storage is split.
	if strings.Contains(out, "1 vol · 1 snap") {
		t.Error("storage should no longer be shown as a combined sub-line")
	}
}

// TestRenderHomeBillingDelta checks the month-over-month delta is shown with
// the correct arrow when spending is up.
func TestRenderHomeBillingDelta(t *testing.T) {
	m := homeTestModel()
	out := m.renderHome(120, 30, colBorder)
	if !strings.Contains(out, "▲") {
		t.Error("rising spend should show the ▲ arrow")
	}
	prevMonth := time.Now().AddDate(0, -1, 0).Format("Jan")
	if !strings.Contains(out, "vs "+prevMonth) {
		t.Errorf("delta should reference the previous month (%q)", prevMonth)
	}
}

// TestRenderHomePlaceholders checks that before the initial fetch lands every
// card shows a placeholder instead of misleading zeros.
func TestRenderHomePlaceholders(t *testing.T) {
	m := rootModel{width: 120, height: 40, state: stateDashboard, activeService: serviceHome}
	out := m.renderHome(120, 30, colBorder)
	if !strings.Contains(out, "…") {
		t.Error("placeholder cards should show …")
	}
	if strings.Contains(out, "0 servers") || strings.Contains(out, "0 buckets") {
		t.Error("placeholders must not render zero counts")
	}
}

// TestRenderHomePerServiceFilling checks each card fills in as soon as its own
// service's data lands, rather than every card waiting on the slowest service.
// Cards whose service has not landed keep the placeholder and never render a
// misleading zero.
func TestRenderHomePerServiceFilling(t *testing.T) {
	m := rootModel{
		width: 120, height: 40, state: stateDashboard, activeService: serviceHome,
		serversLoaded:  true, // only Instances + Kubernetes have landed …
		clustersLoaded: true,
		servers: []instanceServer{
			{id: "1", name: "web", status: "running", zone: "nl-ams-1"},
		},
		clusters: []cluster{{id: "c1", name: "prod", status: "ready"}},
	}
	out := m.renderHome(120, 30, colBorder)

	// … their cards show real numbers …
	if !strings.Contains(out, "1 server") {
		t.Error("Instances card should show its value once serversLoaded")
	}
	if !strings.Contains(out, "1 cluster") {
		t.Error("Kubernetes card should show its value once clustersLoaded")
	}
	// … while cards for services that have not landed keep the placeholder.
	if !strings.Contains(out, "…") {
		t.Error("cards for services that have not landed should show …")
	}
	for _, zero := range []string{"0 buckets", "0 volumes", "0 snapshots", "0 namespaces", "0 secrets"} {
		if strings.Contains(out, zero) {
			t.Errorf("card for a service that has not landed should not render %q", zero)
		}
	}
}

// TestRenderHomeBillingUnavailable checks the billing card degrades gracefully
// when the billing API is unreachable (ok=false).
func TestRenderHomeBillingUnavailable(t *testing.T) {
	m := homeTestModel()
	m.homeBillingOK = false
	out := m.renderHome(120, 30, colBorder)
	if !strings.Contains(out, "unavailable") {
		t.Error("billing card should say unavailable when the fetch failed")
	}
}

// TestRenderHomeAttention checks the attention panel flags non-steady-state
// resources and stays quiet when everything is healthy.
func TestRenderHomeAttention(t *testing.T) {
	m := homeTestModel()
	out := m.renderHome(120, 30, colBorder)
	if !strings.Contains(out, "batch-worker") || !strings.Contains(out, "stopped") {
		t.Error("attention panel should flag the stopped server")
	}

	// Everything healthy → all-clear line, no warnings.
	m.servers[2].status = "running"
	out = m.renderHome(120, 30, colBorder)
	if !strings.Contains(out, "All clear") {
		t.Error("healthy resources should render the all-clear line")
	}
	if strings.Contains(out, "⚠") {
		t.Error("healthy resources should not render warnings")
	}
}

// TestRenderHomeNarrowTerminal checks a narrow terminal (2-column grid) and a
// short terminal render without panicking and stay non-empty.
func TestRenderHomeNarrowTerminal(t *testing.T) {
	m := homeTestModel()
	if out := m.renderHome(50, 30, colBorder); strings.TrimSpace(out) == "" {
		t.Error("narrow home rendered empty")
	}
	m2 := homeTestModel()
	m2.height = 12
	if out := m2.renderHome(120, 6, colBorder); strings.TrimSpace(out) == "" {
		t.Error("short home rendered empty")
	}
}

// TestHomeCardMoveWraps checks the card cursor wraps in both directions.
func TestHomeCardMoveWraps(t *testing.T) {
	m := rootModel{activeService: serviceHome}
	n := len(homeCardTargets)

	m, _ = m.homeCardMove(1)
	if m.homeCardCursor != 1 {
		t.Errorf("cursor = %d, want 1", m.homeCardCursor)
	}
	m, _ = m.homeCardMove(-1)
	if m.homeCardCursor != 0 {
		t.Errorf("cursor = %d, want 0", m.homeCardCursor)
	}
	m, _ = m.homeCardMove(-1) // wrap backwards
	if m.homeCardCursor != n-1 {
		t.Errorf("cursor = %d, want %d (wrap)", m.homeCardCursor, n-1)
	}
	m, _ = m.homeCardMove(1) // wrap forwards
	if m.homeCardCursor != 0 {
		t.Errorf("cursor = %d, want 0 (wrap)", m.homeCardCursor)
	}
}

// TestHomeEnterKeyJumpsService checks Enter moves the dashboard to the
// focused card's service, and that the volumes/snapshots cards land on the
// right tab. Driven by homeCardTargets so the order stays the source of truth.
func TestHomeEnterKeyJumpsService(t *testing.T) {
	for cursor, want := range homeCardTargets {
		m := rootModel{activeService: serviceHome, homeCardCursor: cursor, loading: true, volFocus: 0}
		m, cmd := m.homeEnterKey()
		if m.activeService != want.service {
			t.Errorf("cursor %d: activeService = %d, want %d", cursor, m.activeService, want.service)
		}
		if m.focus != focusContent {
			t.Errorf("cursor %d: focus should move to content", cursor)
		}
		if want.volTab >= 0 {
			if m.volFocus != want.volTab {
				t.Errorf("cursor %d: volFocus = %d, want %d", cursor, m.volFocus, want.volTab)
			}
		} else if m.volFocus != 0 {
			t.Errorf("cursor %d: volFocus should be untouched for non-volumes cards", cursor)
		}
		if cmd != nil {
			t.Errorf("cursor %d: non-billing jump should not return a cmd", cursor)
		}
	}
}

// TestHomeCardsMatchTargets guards the invariant that homeCards() builds
// exactly one card per homeCardTargets entry, in the same order — otherwise
// the cursor and the Enter jump would drift out of sync.
func TestHomeCardsMatchTargets(t *testing.T) {
	m := homeTestModel()
	cards := m.homeCards()
	if len(cards) != len(homeCardTargets) {
		t.Fatalf("homeCards() = %d cards, want %d (one per target)", len(cards), len(homeCardTargets))
	}
	// Spot-check the storage split is in the expected grid positions.
	titles := make([]string, len(cards))
	for i, c := range cards {
		titles[i] = c.title
	}
	for i, want := range []string{"INSTANCES", "OBJECT STORAGE", "VOLUMES", "SNAPSHOTS", "KUBERNETES", "BILLING", "REGISTRY", "SECRETS"} {
		if !strings.HasPrefix(titles[i], want) {
			t.Errorf("card %d: title = %q, want prefix %q", i, titles[i], want)
		}
	}
}

// TestHomeEnterKeyBillingRefresh checks landing on billing via Enter triggers
// the overview refresh, exactly like navigating to it from the nav.
func TestHomeEnterKeyBillingRefresh(t *testing.T) {
	m := rootModel{activeService: serviceHome, homeCardCursor: 5} // billing card
	m, cmd := m.homeEnterKey()
	if m.activeService != serviceBilling {
		t.Errorf("activeService = %d, want serviceBilling", m.activeService)
	}
	if !m.loading {
		t.Error("billing jump should set loading")
	}
	if cmd == nil {
		t.Error("billing jump should return a refresh cmd")
	}
}

// TestHomeEuroFormatting checks the euro helper's scale thresholds.
func TestHomeEuroFormatting(t *testing.T) {
	for _, tc := range []struct {
		v    float64
		want string
	}{
		{84.2, "€84.20"},
		{999.99, "€999.99"},
		{1234, "€1.2K"},
		{12345, "€12K"},
	} {
		if got := homeEuro(tc.v); got != tc.want {
			t.Errorf("homeEuro(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}

// TestDrawDashboardHomeLanding checks the dashboard lands on Home and that a
// still-loading Home keeps the nav visible instead of the full-screen spinner.
func TestDrawDashboardHomeLanding(t *testing.T) {
	m := homeTestModel()
	out := m.drawDashboard()
	if !strings.Contains(out, "HOME") {
		t.Error("dashboard should render the Home pane by default")
	}

	// Loading on Home: nav + placeholder cards, not the full-screen spinner.
	m2 := rootModel{width: 120, height: 40, state: stateDashboard, activeService: serviceHome, loading: true}
	out2 := m2.drawDashboard()
	if strings.Contains(out2, "Syncing Scaleway...") {
		t.Error("Home should not show the full-screen loading spinner")
	}
	if !strings.Contains(out2, "NAV") || !strings.Contains(out2, "HOME") {
		t.Error("Home should keep the nav and pane visible while loading")
	}
}
