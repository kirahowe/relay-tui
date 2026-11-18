package ui

import (
	"testing"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The help screen, the row of hints and the README read one keymap
// (core.Keymap), and the shell classifies every key with it
// (core.Classify), a pure function of (state, key). Every key a row names
// does what the row says.
func TestEveryKeymapRowClassifiesToItself(t *testing.T) {
	for _, st := range core.KeyStates {
		for _, r := range core.Keymap(st) {
			for _, k := range r.Keys {
				if cmd, _ := core.Classify(st, k); cmd != r.Cmd {
					t.Errorf("%v: %q is %v, the row (%s) says %v", st, k, cmd, r.Help, r.Cmd)
				}
			}
		}
	}
}

func TestClassifyEndOnlyYesEnds(t *testing.T) {
	for name, want := range map[string][2]bool{"y": {true, true}, "n": {true, false}, "esc": {true, false},
		"enter": {false, false}, "x": {false, false}, "ctrl+c": {true, false}} {
		a, y := core.ClassifyEnd(name)
		if a != want[0] || y != want[1] {
			t.Errorf("%q: %v %v, want %v", name, a, y, want)
		}
	}
}
