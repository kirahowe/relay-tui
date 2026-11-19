package core

import (
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// genPage is a page of a generated mix of controls (checkboxes, text
// fields, choices of several options, buttons) with text between.
func genPage(t *rapid.T) Card {
	n := rapid.IntRange(1, 8).Draw(t, "controls")
	comps := map[string]a2ui.Component{}
	var kids []any
	data := map[string]any{}
	for i := range n {
		id := "c" + strconv.Itoa(i)
		path := "/v" + strconv.Itoa(i)
		kids = append(kids, id)
		switch rapid.IntRange(0, 3).Draw(t, "kind") {
		case 0:
			data["v"+strconv.Itoa(i)] = false
			comps[id] = a2ui.Component{ID: id, Type: "CheckBox", Props: map[string]any{"label": "box " + id, "value": map[string]any{"@path": path}}}
		case 1:
			data["v"+strconv.Itoa(i)] = ""
			comps[id] = a2ui.Component{ID: id, Type: "TextField", Props: map[string]any{"label": "field " + id, "value": map[string]any{"@path": path}}}
		case 2:
			k := rapid.IntRange(1, 5).Draw(t, "options")
			var opts []any
			for j := range k {
				opts = append(opts, map[string]any{"label": "opt " + strconv.Itoa(j), "value": "o" + strconv.Itoa(j)})
			}
			data["v"+strconv.Itoa(i)] = []any{}
			comps[id] = a2ui.Component{ID: id, Type: "ChoicePicker", Props: map[string]any{"label": "choice " + id, "variant": "mutuallyExclusive",
				"options": opts, "value": map[string]any{"@path": path}}}
		default:
			tid := id + "t"
			comps[id] = a2ui.Component{ID: id, Type: "Button", Props: map[string]any{"child": tid, "action": map[string]any{"event": map[string]any{"name": "go"}}}}
			comps[tid] = a2ui.Component{ID: tid, Type: "Text", Props: map[string]any{"text": "Go"}}
		}
	}
	comps["root"] = a2ui.Component{ID: "root", Type: "Column", Props: map[string]any{"children": kids}}
	s := a2ui.Surface{ID: "card_10", CatalogID: a2ui.RelayCatalogID, Components: comps, Data: data}
	return Card{ID: 10, Kind: CardSurface, Status: CardActive, Rev: 10, Owner: "steward", Title: txt("Page", 10), Surface: &RoleSurface{A2UI: s}}
}

// Every control on a generated page is reachable from the page's first
// control with the move key (j, down) alone, and with Tab alone, and
// moving through a choice's options never changes the choice.
func TestEveryControlOfAPageIsReachableWithJAloneAndWithTabAlone(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		card := genPage(rt)
		lines := card.Lines()
		options := 0
		for _, in := range card.Inputs() {
			options += len(in.Options)
		}
		for _, key := range []PaneAction{PaneDown, PaneTab} {
			s := onBoard(card)
			s, _ = boardKeys(s, PaneEnter) // open it: the focus is on the title
			seen := map[int]bool{0: true}
			var sent []Effect
			for range lines + options + 2 {
				var fx []Effect
				s, fx = boardKeys(s, key)
				sent = append(sent, fx...)
				c, _ := BoardCard(s.Board)
				seen[BoardLine(s.Board, c)] = true
			}
			for line := 0; line < lines; line++ {
				if !seen[line] {
					rt.Fatalf("line %d of %d is not reachable with %v (options %d)", line, lines, key, options)
				}
			}
			if len(effectsOf[SendCardOp](sent)) != 0 {
				rt.Fatalf("moving with %v sent %v", key, sent)
			}
		}
	})
}

// While typing in a field, no printable key leaves the field: it types,
// whatever it is (hjkl and space too), and only enter, tab and esc end it.
func TestWhileTypingInAFieldNoPrintableKeyLeavesIt(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := opened(formCard(10, ""), 1)
		s, _ = boardKeys(s, PaneEnter)
		if s.Board.Input == nil {
			rt.Fatal("the field did not open")
		}
		line := BoardLine(s.Board, mustCard(s))
		for range rapid.IntRange(1, 30).Draw(rt, "keys") {
			r := rapid.SampledFrom([]string{"h", "j", "k", "l", "i", "q", " ", "x", "X", "g", "G", "y", "é", "?"}).Draw(rt, "key")
			var fx []Effect
			s, fx = ReduceSingle(s, PaneKey{At: t0, Action: PaneChar, Text: r}) // what the shell sends for a printable key
			_ = fx
			if s.Board.Input == nil || BoardLine(s.Board, mustCard(s)) != line {
				rt.Fatalf("%q left the field", r)
			}
			if SingleSurface(s).Kind != SurfaceEditor {
				rt.Fatalf("%q: the keys are on %v", r, SingleSurface(s).Kind)
			}
		}
	})
}

// A key's meaning is a pure function of the state of the keys and the key.
// The classifier takes nothing else (no relay data, no client state), and
// the same pair always gives the same answer.
func TestClassifyIsAPureFunctionOfTheStateAndTheKey(t *testing.T) {
	keys := []string{"h", "j", "k", "l", "up", "down", "left", "right", "enter", "esc", "tab", "shift+tab", "space", "g", "G", "home", "end",
		"pgup", "pgdown", "i", "1", "alt+3", "X", "R", "?", "ctrl+c", "ctrl+t", "ctrl+o", "a", "z", "y"}
	rapid.Check(t, func(rt *rapid.T) {
		st := rapid.SampledFrom(KeyStates).Draw(rt, "state")
		k := rapid.SampledFrom(keys).Draw(rt, "key")
		c1, i1 := Classify(st, k)
		c2, i2 := Classify(st, k)
		if c1 != c2 || i1 != i2 {
			rt.Fatalf("%v %q: %v/%d then %v/%d", st, k, c1, i1, c2, i2)
		}
	})
}

// Space never scrolls or pages, in any state: it is bound only to ticking,
// choosing and pressing on a page.
func TestSpaceNeverScrollsOrPages(t *testing.T) {
	for _, st := range KeyStates {
		cmd, _ := Classify(st, "space")
		switch cmd {
		case CmdNone:
		case CmdMark:
			if st != KeysPage {
				t.Errorf("space is a mark in %v", st)
			}
		default:
			t.Errorf("space is %v in %v", cmd, st)
		}
	}
}

// Esc never sends anything to relay and only goes outward: for any
// sequence of focus steps, an Esc never moves the keys inward and never
// emits an effect.
func TestEscNeverSendsAndOnlyGoesOutward(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := pagesHub(rt)
		steps := []Event{
			FocusStep{At: t0, Intent: IntentLeft}, FocusStep{At: t0, Intent: IntentRight}, FocusStep{At: t0, Intent: IntentUp},
			FocusStep{At: t0, Intent: IntentDown}, FocusStep{At: t0, Intent: IntentEnter}, FocusStep{At: t0, Intent: IntentNext},
			ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: -1}, ListOpen{At: t0}, Type{At: t0}, FocusIndex{At: t0, Index: 0},
			PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneEnter},
		}
		for range rapid.IntRange(1, 25).Draw(rt, "steps") {
			h, _ = ReduceHub(h, rapid.SampledFrom(steps).Draw(rt, "step"))
		}
		before := h.Place()
		wasTyping := h.chatTyping()
		var fx []Effect
		var esc Event = FocusStep{At: t0, Intent: IntentBack}
		switch {
		case h.chatTyping():
			esc = StopTyping{At: t0}
		case h.App.PaneFocus:
			esc = PaneKey{At: t0, Action: PaneEsc}
		}
		h, fx = ReduceHub(h, esc)
		after := h.Place()
		if len(fx) != 0 {
			rt.Fatalf("esc from %+v emitted %v", before, fx)
		}
		if after.In && !before.In {
			rt.Fatalf("esc went inward: %+v to %+v", before, after)
		}
		if !before.In && after != before {
			rt.Fatalf("esc at the top moved %+v to %+v", before, after)
		}
		if wasTyping && (after.Box != before.Box || h.chatTyping()) {
			rt.Fatalf("esc from typing went %+v to %+v (typing %v): one level only", before, after, h.chatTyping())
		}
	})
}
