package main

import (
	"strings"
	"testing"
)

func TestBillingToggleChartKey(t *testing.T) {
	m := rootModel{state: stateDashboard, activeService: serviceBilling}
	m, _ = m.billingToggleChartKey()
	if m.billingChartView != billingChartBreakdown {
		t.Fatalf("after toggle: billingChartView = %d, want billingChartBreakdown", m.billingChartView)
	}
	m, _ = m.billingToggleChartKey()
	if m.billingChartView != billingChartTrend {
		t.Fatalf("after second toggle: billingChartView = %d, want billingChartTrend", m.billingChartView)
	}
	// Other services are unaffected.
	other := rootModel{state: stateDashboard, activeService: serviceInstance}
	other, _ = other.billingToggleChartKey()
	if other.billingChartView != billingChartTrend {
		t.Fatal("toggle should do nothing outside billing")
	}
}

func TestBillingMoMDelta(t *testing.T) {
	cur := map[string]float64{"Compute": 110, "Net": 40, "Storage": 5}
	prev := map[string]float64{"Compute": 100, "Net": 50}

	if s, _ := billingMoMDelta(cur, prev, "Compute"); !strings.Contains(s, "+10%") {
		t.Errorf("increase: delta = %q, want it to contain +10%%", s)
	}
	if s, _ := billingMoMDelta(cur, prev, "Net"); !strings.Contains(s, "-20%") {
		t.Errorf("decrease: delta = %q, want it to contain -20%%", s)
	}
	if s, _ := billingMoMDelta(cur, prev, "Storage"); s != "new" {
		t.Errorf("new category: delta = %q, want new", s)
	}
	if s, _ := billingMoMDelta(cur, cur, "Compute"); s != "—" {
		t.Errorf("unchanged: delta = %q, want —", s)
	}
}

func TestRenderBillingCategoryBreakdown(t *testing.T) {
	m := rootModel{
		width: 160, height: 45,
		state:         stateDashboard,
		focus:         focusContent,
		activeService: serviceBilling,
		billingPeriod: "2026-12",
		billingMonths: []billingMonth{
			{period: "2026-11", byCategory: map[string]float64{"Compute": 100, "Network": 50}},
			{period: "2026-12", byCategory: map[string]float64{"Compute": 110, "Network": 40}},
		},
	}
	out := m.renderBillingCategoryBreakdown(80, 20)
	for _, want := range []string{"CATEGORY BREAKDOWN", "Compute", "Network", "€110.00", "€40.00"} {
		if !strings.Contains(out, want) {
			t.Errorf("breakdown output missing %q", want)
		}
	}
	// Largest category first.
	if strings.Index(out, "Compute") > strings.Index(out, "Network") {
		t.Error("categories should be sorted by amount, largest first")
	}
}

func TestRenderBillingCategoryBreakdownNoData(t *testing.T) {
	m := rootModel{width: 100, height: 20, billingPeriod: "2026-12"}
	out := m.renderBillingCategoryBreakdown(60, 20)
	if !strings.Contains(out, "No data") {
		t.Error("expected 'No data' when the period has no categories")
	}
}

// TestRenderBillingCategoryBreakdownNegativeAmount is a regression test: a
// credit/refund arrives as a negative consumption value, which used to feed a
// negative count to strings.Repeat and panic the whole program. It must render
// with an empty bar instead.
func TestRenderBillingCategoryBreakdownNegativeAmount(t *testing.T) {
	m := rootModel{
		width: 160, height: 45,
		state:         stateDashboard,
		focus:         focusContent,
		activeService: serviceBilling,
		billingPeriod: "2026-11",
		billingMonths: []billingMonth{
			{period: "2026-11", byCategory: map[string]float64{"Compute": 47.5, "Credit": -5.0}},
		},
	}
	out := m.renderBillingCategoryBreakdown(80, 20)
	if !strings.Contains(out, "Compute") || !strings.Contains(out, "Credit") {
		t.Error("breakdown missing a category with a negative amount")
	}
}

func TestRenderBillingContentDispatch(t *testing.T) {
	m := rootModel{
		width: 160, height: 45,
		state:         stateDashboard,
		focus:         focusContent,
		activeService: serviceBilling,
		billingPeriod: "2026-12",
		billingMonths: []billingMonth{
			{period: "2026-11", byCategory: map[string]float64{"Compute": 100}},
			{period: "2026-12", byCategory: map[string]float64{"Compute": 110, "Network": 40}},
		},
		billingDetail: []billingConsumptionRow{
			{category: "Compute", product: "Instance A", valueEUR: 110},
		},
	}
	m.billingChartView = billingChartBreakdown
	if out := m.renderBillingContent(120, 30, colPurple); !strings.Contains(out, "CATEGORY BREAKDOWN") {
		t.Error("expected the CATEGORY BREAKDOWN panel in breakdown view")
	}
	m.billingChartView = billingChartTrend
	if out := m.renderBillingContent(120, 30, colPurple); !strings.Contains(out, "6-MONTH OVERVIEW") {
		t.Error("expected the 6-MONTH OVERVIEW panel in trend view")
	}
}
