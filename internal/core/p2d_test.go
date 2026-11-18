package core

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// The one-line editor has a cursor: typed text goes in at it, Backspace and
// Delete edit at it, and Left, Right, Home and End move it (relay#277). Over
// any run of keys, the text and the cursor are those of a plain model of an
// editing line.
func TestTheEditorEditsAtItsCursor(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := onBoard(checklist(10, 10, false))
		s, _ = boardKeys(s, PaneEnter, PaneEnter) // the card, then its title line: the retitle editor
		in := s.Board.Input
		if in == nil || in.Op.Op != "retitle" {
			rt.Fatalf("input %+v", in)
		}
		text, at := []rune(in.Text), len([]rune(in.Text))
		if in.At != at {
			rt.Fatalf("the cursor starts at %d, the end is %d", in.At, at)
		}
		for step := range rapid.IntRange(1, 60).Draw(rt, "steps") {
			switch k := rapid.IntRange(0, 6).Draw(rt, "key"); k {
			case 0, 1:
				c := rapid.SampledFrom([]string{"a", "é", "x", " ", "9"}).Draw(rt, "char")
				s, _ = ReduceSingle(s, PaneKey{At: t0, Action: PaneChar, Text: c})
				text = slices.Insert(text, at, []rune(c)...)
				at++
			case 2:
				s, _ = boardKeys(s, PaneBackspace)
				if at > 0 {
					text = slices.Delete(text, at-1, at)
					at--
				}
			case 3:
				s, _ = boardKeys(s, PaneDelete)
				if at < len(text) {
					text = slices.Delete(text, at, at+1)
				}
			case 4:
				s, _ = boardKeys(s, PaneLeft)
				at = max(at-1, 0)
			case 5:
				s, _ = boardKeys(s, PaneRight)
				at = min(at+1, len(text))
			default:
				if rapid.Bool().Draw(rt, "home") {
					s, _ = boardKeys(s, PaneTop)
					at = 0
				} else {
					s, _ = boardKeys(s, PaneBottom)
					at = len(text)
				}
			}
			got := s.Board.Input
			if got == nil || got.Text != string(text) || got.cursor() != at {
				rt.Fatalf("step %d: the editor is %+v, the model %q at %d", step, got, string(text), at)
			}
		}
	})
}

// A text field takes at most MaxField characters wherever the cursor is, and
// never drops the ones already there to make room.
func TestAFieldNeverLosesItsTextToTheLimit(t *testing.T) {
	s := onBoard(formCard(10, ""))
	s, _ = boardKeys(s, PaneEnter, PaneDown, PaneEnter)
	s = typeText(s, "Harbor")
	s, _ = boardKeys(s, PaneTop)
	for range MaxField {
		s, _ = ReduceSingle(s, PaneKey{At: t0, Action: PaneChar, Text: "z"})
	}
	if got := s.Board.Input.Text; len([]rune(got)) != MaxField || got[len(got)-6:] != "Harbor" {
		t.Fatalf("the field holds %q", got)
	}
}
