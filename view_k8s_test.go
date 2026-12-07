package main

import (
	"strings"
	"testing"
)

// TestK8sScaleDialogRendered checks that pressing S in the K8s browser's
// pools pane actually shows the scale dialog. The input overlay used to be
// missing from drawK8sBrowser, so the dialog was active (swallowing keys)
// but invisible.
func TestK8sScaleDialogRendered(t *testing.T) {
	m := rootModel{
		width:  160,
		height: 45,
		state:  stateK8sBrowser,
		k8sBrowserCluster: cluster{
			name: "test-cluster",
		},
		k8sBrowserNodePools: []nodePool{
			{id: "p1", name: "default-pool", status: "ready", nodeType: "pro2_s", size: 3},
		},
	}

	m, _ = m.k8sScalePoolKey()
	if !m.input.active || m.input.mode != inputModeK8sScale {
		t.Fatalf("S should open the scale input, got active=%v mode=%v", m.input.active, m.input.mode)
	}

	out := m.drawK8sBrowser()
	for _, want := range []string{"SCALE POOL", "default-pool: desired node count (current 3)."} {
		if !strings.Contains(out, want) {
			t.Errorf("K8s browser with scale input active missing %q", want)
		}
	}
}
