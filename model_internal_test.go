package finder

import (
	"testing"

	"github.com/rummage-dev/rummage/internal/core"
)

// TestCoreNumbering guards the conversions between the public Mode and State
// and their core counterparts, which rely on matching numbering.
func TestCoreNumbering(t *testing.T) {
	modes := map[Mode]core.Mode{
		ModeFile:     core.ModeFile,
		ModeFolder:   core.ModeFolder,
		ModeAny:      core.ModeAny,
		ModeMultiple: core.ModeMultiple,
	}
	for m, c := range modes {
		if core.Mode(m) != c {
			t.Errorf("Mode %v converts to core mode %d, want %d", m, core.Mode(m), c)
		}
	}
	states := map[State]core.Status{
		StateBrowsing:  core.Browsing,
		StateSelected:  core.Selected,
		StateCancelled: core.Cancelled,
	}
	for s, c := range states {
		if State(c) != s {
			t.Errorf("core status %d converts to State %d, want %d", c, State(c), s)
		}
	}
}
