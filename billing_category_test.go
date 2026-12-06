package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// billingTestModel builds a rootModel with fake billing detail rows for the
// category-filter tests.
func billingTestModel() rootModel {
	return rootModel{
		width:         160,
		height:        45,
		state:         stateDashboard,
		focus:         focusContent,
		activeService: serviceBilling,
		billingPeriod: "2026-12",
		billingDetail: []billingConsumptionRow{
			{category: "Compute", product: "Instance A", valueEUR: 10.0},
			{category: "Network", product: "VPC GW", valueEUR: 5.0},
			{category: "Compute", product: "Instance B", valueEUR: 3.0},
		},
	}
}

func TestBillingCategories(t *testing.T) {
	m := billingTestModel()
	cats := m.billingCategories()
	if len(cats) != 2 || cats[0] != "Compute" || cats[1] != "Network" {
		t.Fatalf("billingCategories = %v, want [Compute Network]", cats)
	}
}

func TestFilteredBillingDetail(t *testing.T) {
	m := billingTestModel()
	if got := len(m.filteredBillingDetail()); got != 3 {
		t.Fatalf("unfiltered = %d rows, want 3", got)
	}
	m.billingCategoryFilter = "Compute"
	got := m.filteredBillingDetail()
	if len(got) != 2 {
		t.Fatalf("filtered = %d rows, want 2", len(got))
	}
	for _, r := range got {
		if r.category != "Compute" {
			t.Fatalf("filtered row has wrong category %q", r.category)
		}
	}
	m.billingCategoryFilter = "Storage"
	if got := len(m.filteredBillingDetail()); got != 0 {
		t.Fatalf("non-matching filter = %d rows, want 0", got)
	}
}

func TestBillingCategoryKeyOpensOverlay(t *testing.T) {
	m := billingTestModel()
	m, _ = m.billingCategoryKey()
	if !m.billingCategoryOverlay {
		t.Fatal("billingCategoryKey did not open the overlay")
	}
	if m.billingCategoryCursor != 0 {
		t.Fatalf("cursor = %d, want 0 (All categories)", m.billingCategoryCursor)
	}
	// With an active filter, the cursor starts on that category (0=All, 1=Compute, 2=Network).
	m.billingCategoryFilter = "Network"
	m.billingCategoryOverlay = false
	m, _ = m.billingCategoryKey()
	if m.billingCategoryCursor != 2 {
		t.Fatalf("cursor = %d, want 2 (Network)", m.billingCategoryCursor)
	}
}

func TestBillingCategoryOverlaySelect(t *testing.T) {
	m := billingTestModel()

	// Selecting "All categories" (cursor 0) clears the filter.
	m.billingCategoryOverlay = true
	m.billingCategoryCursor = 0
	m, _ = m.handleBillingCategoryOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.billingCategoryOverlay {
		t.Fatal("enter did not close the overlay")
	}
	if m.billingCategoryFilter != "" {
		t.Fatalf("filter = %q, want empty (All)", m.billingCategoryFilter)
	}

	// Selecting Compute (cursor 1) sets the filter and resets the cursor/scroll.
	m.billingCategoryOverlay = true
	m.billingCategoryCursor = 1
	m.billingCursor = 2
	m.billingScrollY = 1
	m, _ = m.handleBillingCategoryOverlayKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.billingCategoryFilter != "Compute" {
		t.Fatalf("filter = %q, want Compute", m.billingCategoryFilter)
	}
	if m.billingCursor != 0 || m.billingScrollY != 0 {
		t.Fatalf("cursor/scroll not reset: %d/%d", m.billingCursor, m.billingScrollY)
	}

	// Esc closes without changing the filter.
	m.billingCategoryOverlay = true
	m, _ = m.handleBillingCategoryOverlayKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.billingCategoryOverlay {
		t.Fatal("esc did not close the overlay")
	}
	if m.billingCategoryFilter != "Compute" {
		t.Fatalf("esc changed the filter to %q", m.billingCategoryFilter)
	}
}

func TestRenderBillingDetailFiltered(t *testing.T) {
	m := billingTestModel()
	m.billingCategoryFilter = "Compute"
	out := m.renderBillingDetail(60, 20)
	for _, want := range []string{"Instance A", "Instance B", "TOTAL"} {
		if !strings.Contains(out, want) {
			t.Errorf("filtered detail missing %q", want)
		}
	}
	if strings.Contains(out, "VPC GW") {
		t.Error("filtered detail should not contain the Network product")
	}
	if !strings.Contains(out, "2026-12 · Compute") {
		t.Error("detail title missing the active category filter")
	}
}

func TestRenderBillingCategoryOverlay(t *testing.T) {
	m := billingTestModel()
	m.billingCategoryOverlay = true
	out := m.renderBillingCategoryOverlay()
	for _, want := range []string{"All categories", "Compute", "Network"} {
		if !strings.Contains(out, want) {
			t.Errorf("category overlay missing %q", want)
		}
	}
}
