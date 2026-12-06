package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// press sends a key press through Update and returns the resulting model.
func press(m rootModel, k tea.KeyPressMsg) (rootModel, tea.Cmd) {
	res, cmd := m.Update(k)
	return res.(rootModel), cmd
}

func TestParsePoolRange(t *testing.T) {
	cases := []struct {
		in      string
		wantLo  uint32
		wantHi  uint32
		wantErr bool
	}{
		{"2-6", 2, 6, false},
		{"0-0", 0, 0, false},
		{" 3 - 8 ", 3, 8, false},
		{"6", 0, 0, true},     // no separator
		{"2-6-8", 0, 0, true}, // SplitN keeps "6-8" in max → parse error
		{"a-b", 0, 0, true},   // not numbers
		{"8-3", 0, 0, true},   // min > max
		{"", 0, 0, true},      // empty
		{"2-", 0, 0, true},    // empty max
	}
	for _, c := range cases {
		lo, hi, err := parsePoolRange(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parsePoolRange(%q): expected error, got %d-%d", c.in, lo, hi)
			}
			continue
		}
		if err != nil {
			t.Errorf("parsePoolRange(%q): unexpected error: %v", c.in, err)
			continue
		}
		if lo != c.wantLo || hi != c.wantHi {
			t.Errorf("parsePoolRange(%q) = %d-%d, want %d-%d", c.in, lo, hi, c.wantLo, c.wantHi)
		}
	}
}

func TestK8sScalePoolKeyPrefill(t *testing.T) {
	fixed := rootModel{k8sBrowserNodePools: []nodePool{{id: "p1", name: "default", size: 3}}}
	m, _ := fixed.k8sScalePoolKey()
	if !m.input.active || m.input.mode != inputModeK8sScale {
		t.Fatal("scale input did not open")
	}
	if m.input.value != "3" || m.input.cursor != 1 {
		t.Errorf("fixed pool prefill = %q (cursor %d), want %q (cursor 1)", m.input.value, m.input.cursor, "3")
	}

	auto := rootModel{k8sBrowserNodePools: []nodePool{{id: "p1", name: "default", autoscaling: true, minSize: 2, maxSize: 6}}}
	m, _ = auto.k8sScalePoolKey()
	if m.input.value != "2-6" || m.input.cursor != 3 {
		t.Errorf("autoscaling prefill = %q (cursor %d), want %q (cursor 3)", m.input.value, m.input.cursor, "2-6")
	}

	// No pools → dialog must not open.
	empty := rootModel{}
	m, _ = empty.k8sScalePoolKey()
	if m.input.active {
		t.Fatal("scale input opened without pools")
	}
}

// TestK8sScaleFlowViaUpdate drives the full S-key flow through Update:
// open the dialog, edit the prefilled value, submit.
func TestK8sScaleFlowViaUpdate(t *testing.T) {
	base := func(pools []nodePool) rootModel {
		return rootModel{
			width: 160, height: 45,
			state:               stateK8sBrowser,
			k8sBrowserFocus:     0,
			k8sBrowserNodePools: pools,
		}
	}

	t.Run("fixed size", func(t *testing.T) {
		m, _ := press(base([]nodePool{{id: "p1", name: "default", size: 3, status: "ready"}}),
			tea.KeyPressMsg{Code: 's', Text: "s"})
		if !m.input.active {
			t.Fatal("S did not open the scale dialog")
		}
		// Replace the prefilled "3" with "5".
		m, _ = press(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
		m, _ = press(m, tea.KeyPressMsg{Code: '5', Text: "5"})
		m, cmd := press(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil {
			t.Fatal("enter did not fire the scale command")
		}
		if m.input.active {
			t.Fatal("dialog still open after submit")
		}
		if !m.loading {
			t.Fatal("loading not set after submit")
		}
	})

	t.Run("invalid input keeps dialog open", func(t *testing.T) {
		m, _ := press(base([]nodePool{{id: "p1", name: "default", size: 3, status: "ready"}}),
			tea.KeyPressMsg{Code: 's', Text: "s"})
		m, _ = press(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
		m, _ = press(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
		m, cmd := press(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd != nil {
			t.Fatal("invalid input fired a command")
		}
		if !m.input.active || m.input.errStr == "" {
			t.Fatalf("dialog should stay open with an error: active=%v err=%q", m.input.active, m.input.errStr)
		}
	})

	t.Run("autoscaling range", func(t *testing.T) {
		m, _ := press(base([]nodePool{{id: "p1", name: "default", autoscaling: true, minSize: 2, maxSize: 6, status: "ready"}}),
			tea.KeyPressMsg{Code: 's', Text: "s"})
		if m.input.value != "2-6" {
			t.Fatalf("prefill = %q, want %q", m.input.value, "2-6")
		}
		// Clear "2-6" and type "3-8".
		for range 3 {
			m, _ = press(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		m, _ = press(m, tea.KeyPressMsg{Code: '3', Text: "3"})
		m, _ = press(m, tea.KeyPressMsg{Code: '-', Text: "-"})
		m, _ = press(m, tea.KeyPressMsg{Code: '8', Text: "8"})
		m, cmd := press(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil || m.input.active {
			t.Fatal("valid range did not submit")
		}
	})

	t.Run("inverted range errors", func(t *testing.T) {
		m, _ := press(base([]nodePool{{id: "p1", name: "default", autoscaling: true, minSize: 2, maxSize: 6, status: "ready"}}),
			tea.KeyPressMsg{Code: 's', Text: "s"})
		for range 3 {
			m, _ = press(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
		m, _ = press(m, tea.KeyPressMsg{Code: '8', Text: "8"})
		m, _ = press(m, tea.KeyPressMsg{Code: '-', Text: "-"})
		m, _ = press(m, tea.KeyPressMsg{Code: '3', Text: "3"})
		m, cmd := press(m, tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd != nil || !m.input.active || m.input.errStr == "" {
			t.Fatalf("inverted range should stay open with an error: cmd=%v active=%v err=%q", cmd != nil, m.input.active, m.input.errStr)
		}
	})

	t.Run("nodes pane ignores S", func(t *testing.T) {
		m := base([]nodePool{{id: "p1", name: "default", size: 3, status: "ready"}})
		m.k8sBrowserFocus = 1
		m, _ = press(m, tea.KeyPressMsg{Code: 's', Text: "s"})
		if m.input.active {
			t.Fatal("S opened the scale dialog from the nodes pane")
		}
	})
}

func TestK8sAutohealingKeyViaUpdate(t *testing.T) {
	m := rootModel{
		width: 160, height: 45,
		state:               stateK8sBrowser,
		k8sBrowserFocus:     0,
		k8sBrowserNodePools: []nodePool{{id: "p1", name: "default", autohealing: false, status: "ready"}},
	}
	m, cmd := press(m, tea.KeyPressMsg{Code: 'H', Text: "H"})
	if cmd == nil {
		t.Fatal("H did not fire the autohealing command")
	}
	if !m.loading {
		t.Fatal("loading not set after toggle")
	}

	// Nodes pane must ignore H.
	m2 := m
	m2.k8sBrowserFocus = 1
	m2.loading = false
	m2, cmd = press(m2, tea.KeyPressMsg{Code: 'H', Text: "H"})
	if cmd != nil {
		t.Fatal("H fired from the nodes pane")
	}
}

func TestHasTransientPool(t *testing.T) {
	if hasTransientPool([]nodePool{{status: "ready"}}) {
		t.Error("ready pool reported transient")
	}
	if !hasTransientPool([]nodePool{{status: "ready"}, {status: "scaling"}}) {
		t.Error("scaling pool not reported transient")
	}
	if !hasTransientPool([]nodePool{{status: "upgrading"}}) {
		t.Error("upgrading pool not reported transient")
	}
	if hasTransientPool(nil) {
		t.Error("nil pools reported transient")
	}
}

// TestK8sNodePoolsMsgRefreshKeepsCursor verifies a pool-list refresh (after a
// pool update) keeps the cursor, focus and nodes pane, while the initial open
// resets them.
func TestK8sNodePoolsMsgRefreshKeepsCursor(t *testing.T) {
	pools := func(status string) []nodePool {
		return []nodePool{
			{id: "p1", name: "a", status: status},
			{id: "p2", name: "b", status: status},
			{id: "p3", name: "c", status: status},
		}
	}

	t.Run("refresh keeps position", func(t *testing.T) {
		m := rootModel{
			state:                stateK8sBrowser,
			k8sBrowserCluster:    cluster{id: "c1", region: "fr-par-1"},
			k8sBrowserNodePools:  pools("ready")[:2],
			k8sBrowserPoolCursor: 1,
			k8sBrowserNodes:      []k8sNode{{id: "n1", name: "node-1"}},
		}
		res, cmd := m.Update(k8sNodePoolsMsg{cluster: cluster{id: "c1", region: "fr-par-1"}, nodePools: pools("ready")})
		m2 := res.(rootModel)
		if m2.k8sBrowserPoolCursor != 1 {
			t.Errorf("cursor = %d after refresh, want 1 (preserved)", m2.k8sBrowserPoolCursor)
		}
		if len(m2.k8sBrowserNodes) != 1 || m2.k8sBrowserNodes[0].id != "n1" {
			t.Error("nodes pane was cleared by the refresh")
		}
		if cmd == nil || !m2.k8sNodesLoading {
			t.Error("settled refresh should refetch the selected pool's nodes")
		}
	})

	t.Run("scaling pool keeps polling without refetching nodes", func(t *testing.T) {
		m := rootModel{
			state:                stateK8sBrowser,
			k8sBrowserNodePools:  pools("ready")[:2],
			k8sBrowserPoolCursor: 0,
		}
		res, cmd := m.Update(k8sNodePoolsMsg{cluster: cluster{id: "c1", region: "fr-par-1"}, nodePools: pools("scaling")})
		m2 := res.(rootModel)
		if cmd == nil {
			t.Fatal("scaling pool did not schedule a poll")
		}
		if m2.k8sNodesLoading {
			t.Error("nodes pane should not refetch while the pool is still scaling")
		}
	})

	t.Run("cursor clamps to shorter list", func(t *testing.T) {
		m := rootModel{
			state:                stateK8sBrowser,
			k8sBrowserNodePools:  pools("ready"),
			k8sBrowserPoolCursor: 2,
		}
		res, _ := m.Update(k8sNodePoolsMsg{cluster: cluster{id: "c1", region: "fr-par-1"}, nodePools: pools("ready")[:1]})
		m2 := res.(rootModel)
		if m2.k8sBrowserPoolCursor != 0 {
			t.Errorf("cursor = %d after list shrank to 1, want 0", m2.k8sBrowserPoolCursor)
		}
	})

	t.Run("initial open resets", func(t *testing.T) {
		m := rootModel{state: stateDashboard}
		res, cmd := m.Update(k8sNodePoolsMsg{cluster: cluster{id: "c1", region: "fr-par-1"}, nodePools: pools("ready")})
		m2 := res.(rootModel)
		if m2.state != stateK8sBrowser || m2.k8sBrowserPoolCursor != 0 {
			t.Fatal("initial open did not enter the browser at the first pool")
		}
		if cmd == nil || !m2.k8sNodesLoading {
			t.Error("initial open should fetch nodes for the first pool")
		}
	})
}
