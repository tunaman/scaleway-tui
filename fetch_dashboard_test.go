package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// loadCycleMsgs returns one message per per-service dashboard fetch, in a
// deliberately shuffled order, to prove the load coordination is
// order-independent.
func loadCycleMsgs() []tea.Msg {
	return []tea.Msg{
		bucketsMsg{},
		loadServersMsg{},
		projectsMsg{projects: []projectItem{{name: "proj", id: "proj-1"}}},
		secretsMsg{},
		loadVolumesMsg{},
		clustersMsg{},
		registryMsg{},
	}
}

// TestDashboardLoadWaitsForAllServices checks that dataReady stays false until
// every per-service message has landed, no matter the arrival order, and only
// then flips true and clears the loading flag. This is the behaviour the old
// single dataMsg gave for free; the split must preserve it (otherwise the Home
// cards would flash misleading zeros mid-load).
func TestDashboardLoadWaitsForAllServices(t *testing.T) {
	for _, order := range [][]tea.Msg{loadCycleMsgs(), reverse(loadCycleMsgs())} {
		m := rootModel{loading: true}
		m.pendingLoads = loadServiceCount // as fetchData arms it

		for i, msg := range order {
			updated, _ := m.Update(msg)
			m = updated.(rootModel)
			if m.pendingLoads != loadServiceCount-(i+1) {
				t.Fatalf("pendingLoads = %d after %d messages, want %d",
					m.pendingLoads, i+1, loadServiceCount-(i+1))
			}
			last := i == len(order)-1
			if m.dataReady != last {
				t.Fatalf("dataReady = %v after %d/%d messages, want %v",
					m.dataReady, i+1, len(order), last)
			}
			// loading must stay set until the very last service lands.
			if m.loading != !last {
				t.Fatalf("loading = %v after %d/%d messages, want %v",
					m.loading, i+1, len(order), !last)
			}
		}
		if m.loading {
			t.Error("loading should be cleared once the load completes")
		}
	}
}

// TestDashboardLoadResolvesProjectName checks the active project's display name
// is resolved from the projects list when the load completes.
func TestDashboardLoadResolvesProjectName(t *testing.T) {
	m := rootModel{loading: true, projectID: "proj-2"}
	m.pendingLoads = loadServiceCount

	msgs := loadCycleMsgs()
	msgs[2] = projectsMsg{projects: []projectItem{{name: "one", id: "proj-1"}, {name: "two", id: "proj-2"}}}
	for _, msg := range msgs {
		updated, _ := m.Update(msg)
		m = updated.(rootModel)
	}
	if m.project != "two" {
		t.Errorf("project display name = %q, want %q", m.project, "two")
	}
}

// TestDashboardLoadKicksOffCockpit checks the load-complete coordination kicks
// off the Cockpit bucket-size fetch (a non-nil batch cmd is returned with the
// final message).
func TestDashboardLoadKicksOffCockpit(t *testing.T) {
	m := rootModel{loading: true, projectID: "proj-1"}
	m.pendingLoads = loadServiceCount

	msgs := loadCycleMsgs()
	var lastCmd tea.Cmd
	for _, msg := range msgs {
		updated, cmd := m.Update(msg)
		m = updated.(rootModel)
		lastCmd = cmd
	}
	if lastCmd == nil {
		t.Error("final load message should return the coordination cmds (cockpit kick-off)")
	}
	if m.cockpitState != cockpitPending {
		t.Errorf("cockpitState = %d, want cockpitPending after load", m.cockpitState)
	}
}

func reverse(in []tea.Msg) []tea.Msg {
	out := make([]tea.Msg, len(in))
	for i, v := range in {
		out[len(in)-1-i] = v
	}
	return out
}
