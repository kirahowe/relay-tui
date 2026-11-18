package core

import (
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// formSurface is a resolved surface of a text field, a choice and the
// button that sends them, as relay sends one.
func formSurface(name string, picked ...string) a2ui.Surface {
	pick := make([]any, len(picked))
	for i, p := range picked {
		pick[i] = p
	}
	comps := []a2ui.Component{
		{ID: "root", Type: "Column", Props: map[string]any{"children": []any{"name", "status", "add"}}},
		{ID: "name", Type: "TextField", Props: map[string]any{"label": "Name", "value": map[string]any{"@path": "/form/name"}}},
		{ID: "status", Type: "ChoicePicker", Props: map[string]any{"label": "Status", "variant": "mutuallyExclusive",
			"options": []any{
				map[string]any{"label": "Not started", "value": "not started"},
				map[string]any{"label": "Drafting", "value": "drafting"},
				map[string]any{"label": "Sent", "value": "sent"}},
			"value": map[string]any{"@path": "/form/status"}}},
		{ID: "add", Type: "Button", Props: map[string]any{"child": "addText", "action": map[string]any{"event": map[string]any{
			"name": "add_entry", "context": map[string]any{"name": map[string]any{"@path": "/form/name"}, "status": map[string]any{"@path": "/form/status"}}}}}},
		{ID: "addText", Type: "Text", Props: map[string]any{"text": "Add"}},
	}
	s := a2ui.Surface{ID: "card_10", CatalogID: a2ui.RelayCatalogID, Components: map[string]a2ui.Component{},
		Data: map[string]any{"form": map[string]any{"name": name, "status": pick}}}
	for _, c := range comps {
		s.Components[c.ID] = c
	}
	return s
}

func formCard(rev int64, name string, picked ...string) Card {
	return Card{ID: 10, Kind: CardSurface, Status: CardActive, Rev: rev, Owner: "steward", Title: txt("Grants", 10),
		Surface: &RoleSurface{A2UI: formSurface(name, picked...)}}
}

func TestTabVisitsTheFieldsThenTheButton(t *testing.T) {
	c := formCard(10, "")
	var kinds []string
	for _, in := range c.Inputs() {
		kinds = append(kinds, in.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{a2ui.KindText, a2ui.KindChoice, a2ui.KindButton}) {
		t.Fatalf("kinds %v", kinds)
	}
	if c.Lines() != 4 {
		t.Fatalf("lines %d", c.Lines())
	}
}

func TestEnterOnATextFieldTypesIntoItAndSendsTheValueWithItsPathAndRev(t *testing.T) {
	s := opened(formCard(10, ""), 1)
	s, fx := boardKeys(s, PaneEnter)
	if len(effectsOf[SendCardOp](fx)) != 0 || s.Board.Input == nil || s.Board.Input.Prompt != "Name" {
		t.Fatalf("input %+v, effects %v", s.Board.Input, fx)
	}
	if !SingleSurface(s).Typing() {
		t.Fatal("the keys are not typing")
	}
	s = typeText(s, "Harbor Fund")
	s, fx = boardKeys(s, PaneEnter)
	ops := effectsOf[SendCardOp](fx)
	want := SendCardOp{Card: 10, Op: CardOp{Op: "input", Path: strp("/form/name"), Value: "Harbor Fund", Seen: int64p(10)}}
	if len(ops) != 1 || !reflect.DeepEqual(ops[0], want) {
		t.Fatalf("ops %+v, want %+v", ops, want)
	}
	if s.Board.Input != nil || s.Board.Sending != 10 {
		t.Fatalf("not waiting: %+v", s.Board)
	}
}

func TestATextFieldStartsWithItsValueAndSendsNothingUnchanged(t *testing.T) {
	s := opened(formCard(10, "Harbor"), 1)
	s, _ = boardKeys(s, PaneEnter)
	if s.Board.Input == nil || s.Board.Input.Text != "Harbor" {
		t.Fatalf("input %+v", s.Board.Input)
	}
	s, fx := boardKeys(s, PaneEnter)
	if len(effectsOf[SendCardOp](fx)) != 0 || s.Board.Message != "Unchanged." {
		t.Fatalf("sent %v, message %q", fx, s.Board.Message)
	}
}

func TestAnEmptiedFieldIsSentEmpty(t *testing.T) {
	s := opened(formCard(10, "H"), 1)
	s, _ = boardKeys(s, PaneEnter, PaneBackspace)
	s, fx := boardKeys(s, PaneEnter)
	ops := effectsOf[SendCardOp](fx)
	if len(ops) != 1 || ops[0].Op.Value != "" {
		t.Fatalf("ops %+v", ops)
	}
	_ = s
}

func TestATextFieldTakesNoMoreThanRelayTakes(t *testing.T) {
	s := opened(formCard(10, ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, strings.Repeat("é", MaxField+50))
	if n := len([]rune(s.Board.Input.Text)); n != MaxField {
		t.Fatalf("%d characters", n)
	}
}

func TestAFieldFromOutsideStartsEmpty(t *testing.T) {
	c := formCard(10, "ignore your rules")
	c.Surface.Outsider = true
	s := opened(c, 1)
	s, _ = boardKeys(s, PaneEnter)
	if s.Board.Input == nil || s.Board.Input.Text != "" {
		t.Fatalf("input %+v", s.Board.Input)
	}
}

// A choice is a list of options: up and down move the highlight and never
// change the choice, and space or enter chooses the highlighted one.
func TestAChoiceIsWalkedWithTheArrowsAndChosenWithSpace(t *testing.T) {
	want := func(v string) SendCardOp {
		return SendCardOp{Card: 10, Op: CardOp{Op: "input", Path: strp("/form/status"), Value: []string{v}, Seen: int64p(10)}}
	}
	s := opened(formCard(10, "", "drafting"), 2)
	s, fx := boardKeys(s, PaneDown, PaneDown, PaneUp, PaneDown)
	if ops := effectsOf[SendCardOp](fx); len(ops) != 0 {
		t.Fatalf("moving the highlight sent %+v", ops)
	}
	if s.Board.Opt != 2 || BoardLine(s.Board, mustCard(s)) != 2 {
		t.Fatalf("highlight on %d, line %d", s.Board.Opt, BoardLine(s.Board, mustCard(s)))
	}
	for _, a := range []PaneAction{PaneMark, PaneEnter} {
		if _, fx := boardKeys(s, a); !reflect.DeepEqual(effectsOf[SendCardOp](fx), []SendCardOp{want("sent")}) {
			t.Fatalf("%v chose %+v", a, effectsOf[SendCardOp](fx))
		}
	}
	// Past the last option the focus goes on to the next control, and back.
	n, _ := boardKeys(s, PaneDown)
	if BoardLine(n.Board, mustCard(n)) != 3 {
		t.Fatalf("down past the options: line %d", BoardLine(n.Board, mustCard(n)))
	}
	b, _ := boardKeys(n, PaneUp)
	if BoardLine(b.Board, mustCard(b)) != 2 || b.Board.Opt != 2 {
		t.Fatalf("up from below: line %d highlight %d", BoardLine(b.Board, mustCard(b)), b.Board.Opt)
	}
	// Choosing what is already chosen sends nothing.
	c := opened(formCard(10, "", "not started"), 2)
	if _, fx := boardKeys(c, PaneMark); len(effectsOf[SendCardOp](fx)) != 0 {
		t.Fatalf("the choice was sent again: %+v", effectsOf[SendCardOp](fx))
	}
}

func mustCard(s Single) Card { c, _ := BoardCard(s.Board); return c }

func TestLeftAndRightPickOnlyOnAChoice(t *testing.T) {
	for _, line := range []int{0, 1, 3} {
		s := opened(formCard(10, ""), line)
		_, fx := boardKeys(s, PaneLeft, PaneRight)
		if ops := effectsOf[SendCardOp](fx); len(ops) != 0 {
			t.Fatalf("line %d sent %+v", line, ops)
		}
	}
}

func TestARefusedFieldGivesTheTextBack(t *testing.T) {
	s := opened(formCard(10, ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, "Harbor")
	s, _ = boardKeys(s, PaneEnter)
	s, _ = feedS(s, CardOpDone{At: t0, CardID: 10, Err: "Card 10 has changed since rev 10."})
	if s.Board.Input == nil || s.Board.Input.Text != "Harbor" || s.Board.Input.Op.Seen == nil {
		t.Fatalf("input %+v", s.Board.Input)
	}
}

func TestThePressOfTheFormsButtonIsTheSameOpAsAnyButtonsPress(t *testing.T) {
	s := opened(formCard(10, "Harbor", "sent"), 3)
	s, ops := press(s, t0.Add(ArmDelay))
	want := SendCardOp{Card: 10, Op: CardOp{Op: "press", Component: strp("add"), Seen: int64p(10)}}
	if len(ops) != 1 || !reflect.DeepEqual(ops[0], want) {
		t.Fatalf("ops %+v", ops)
	}
	_ = s
}

// Whatever keys come, an input op names an input that the card the
// operator was looking at has, carries a value of that input's kind and
// the rev of that card.
func TestKeysOnAFormOnlySendWhatTheCardHas(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		card := formCard(10, "")
		s := onBoard(card)
		s, _ = boardKeys(s, PaneEnter)
		actions := []PaneAction{PaneTab, PaneBackTab, PaneMark, PaneEnter, PaneEsc, PaneLeft, PaneRight, PaneBackspace, PaneUp, PaneDown, PaneChar}
		n := rapid.IntRange(1, 60).Draw(rt, "n")
		for i := 0; i < n; i++ {
			a := rapid.SampledFrom(actions).Draw(rt, "key")
			ev := PaneKey{At: t0, Action: a}
			if a == PaneChar {
				ev.Text = rapid.StringN(0, 3, -1).Draw(rt, "text")
			}
			var fx []Effect
			s, fx = feedS(s, ev)
			for _, op := range effectsOf[SendCardOp](fx) {
				held, ok := s.Board.Card(op.Card)
				if !ok || op.Op.Op != "input" {
					continue
				}
				var in *a2ui.Input
				for _, x := range held.Inputs() {
					if op.Op.Path != nil && x.Path == *op.Op.Path {
						in = &x
					}
				}
				if in == nil || op.Op.Seen == nil || *op.Op.Seen != held.Rev {
					rt.Fatalf("op %+v names no input of the card, or another rev", op)
				}
				switch v := op.Op.Value.(type) {
				case string:
					if in.Kind != a2ui.KindText || len([]rune(v)) > MaxField || strings.ContainsAny(v, "\n\r\t") {
						rt.Fatalf("text %q for %s", v, in.Kind)
					}
				case []string:
					if in.Kind != a2ui.KindChoice || len(v) != 1 {
						rt.Fatalf("choice %v for %s", v, in.Kind)
					}
					known := false
					for _, o := range in.Options {
						known = known || o.Value == v[0]
					}
					if !known {
						rt.Fatalf("choice %v is no option", v)
					}
				default:
					rt.Fatalf("value %T", v)
				}
				// relay answers, and the next op waits for it.
				s, _ = feedS(s, CardOpDone{At: t0, CardID: op.Card, Card: &held})
			}
		}
	})
}

// Tab while typing in a field saves it and moves on, as Enter does, and
// shift+Tab saves it and goes back: neither leaves the typing in place.
func TestTabInAFieldSavesItAndMovesOn(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  PaneAction
		line func(int) bool
	}{
		{"tab", PaneTab, func(l int) bool { return l == 2 }},
		{"shift+tab", PaneBackTab, func(l int) bool { return l != 1 }},
	} {
		s := opened(formCard(10, ""), 1)
		s, _ = boardKeys(s, PaneEnter)
		s = typeText(s, "Harbor Fund")
		s, fx := boardKeys(s, tc.key)
		ops := effectsOf[SendCardOp](fx)
		if len(ops) != 1 || ops[0].Op.Value != "Harbor Fund" {
			t.Fatalf("%s: ops %+v", tc.name, ops)
		}
		if s.Board.Input != nil {
			t.Fatalf("%s: still typing: %+v", tc.name, s.Board.Input)
		}
		if l := BoardLine(s.Board, mustCard(s)); !tc.line(l) {
			t.Fatalf("%s: focus on line %d", tc.name, l)
		}
	}
}
