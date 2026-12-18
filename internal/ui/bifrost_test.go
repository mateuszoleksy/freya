package ui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Each band must be one unbroken line, or pulses would jump across gaps.
func TestBridgePathsAreContinuous(t *testing.T) {
	for i, p := range bridgePaths {
		for j := 1; j < len(p); j++ {
			a, b := p[j-1], p[j]
			if d := abs(a.row-b.row) + abs(a.col-b.col); d != 1 {
				t.Errorf("band %d: %v → %v is not adjacent", i, a, b)
			}
		}
	}
}

func TestBridgeShape(t *testing.T) {
	for _, mode := range []bridgeMode{bridgeLit, bridgeIdle, bridgeWarn} {
		lines := bridge(mode, 6, 7)
		if len(lines) != bridgeH {
			t.Fatalf("bridge has %d lines, want %d", len(lines), bridgeH)
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != bridgeW {
				t.Errorf("mode %d line %d is %d wide, want %d", mode, i, w, bridgeW)
			}
		}
	}
	// Pulses only change colour, never the drawing.
	if ansi.Strip(bridge(bridgeLit, 6, 3)[0]) != ansi.Strip(bridge(bridgeLit, 0, 0)[0]) {
		t.Error("pulses changed the bridge's characters")
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
