package core

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// A form with two text fields, a choice and its button, as relay sends
// one: Enter on a text field types, and Enter that saves it moves on to
// the next text field and opens it for typing, so a form fills in at once.
func twoFieldForm(rev int64, name, due string) Card {
	c := formCard(rev, name)
	// The role that built the form last wrote it at rev 10: a later rev is
	// the operator's own save.
	c.RoleRev = 10
	comps := c.Surface.A2UI.Components
	comps["root"] = a2ui.Component{ID: "root", Type: "Column", Props: map[string]any{"children": []any{"name", "due", "status", "add"}}}
	comps["due"] = a2ui.Component{ID: "due", Type: "TextField", Props: map[string]any{"label": "Due date", "value": map[string]any{"@path": "/form/due"}}}
	c.Surface.A2UI.Data.(map[string]any)["form"].(map[string]any)["due"] = due
	return c
}

func TestEnterThatSavesAFieldOpensTheNextTextFieldForTyping(t *testing.T) {
	s := opened(twoFieldForm(10, "", ""), 1) // the Name field
	s, _ = boardKeys(s, PaneEnter)           // enter on a text field starts typing
	s = typeText(s, "Harbor Fund")
	s, fx := boardKeys(s, PaneEnter) // saves, and the Due date opens
	ops := effectsOf[SendCardOp](fx)
	if len(ops) != 1 || ops[0].Op.Value != "Harbor Fund" || !reflect.DeepEqual(ops[0].Op.Path, strp("/form/name")) {
		t.Fatalf("ops %+v", ops)
	}
	in := s.Board.Input
	if in == nil || in.Prompt != "Due date" || !SingleSurface(s).Typing() {
		t.Fatalf("the next field did not open: %+v surface %+v", in, SingleSurface(s))
	}
	// The next letters type into it and are not commands.
	s = typeText(s, "June")
	if s.Board.Input == nil || s.Board.Input.Text != "June" {
		t.Fatalf("input %+v", s.Board.Input)
	}
	// What it sends names the rev relay answered the first op with, not the
	// one the field opened at: the only change since is the operator's own.
	answer := twoFieldForm(11, "Harbor Fund", "")
	s, _ = feedS(s, CardOpDone{At: t0, CardID: 10, Card: &answer})
	s, fx = boardKeys(s, PaneEnter)
	ops = effectsOf[SendCardOp](fx)
	if len(ops) != 1 || ops[0].Op.Value != "June" || ops[0].Op.Seen == nil || *ops[0].Op.Seen != 11 {
		t.Fatalf("ops %+v", ops)
	}
	// The next control is the choice: not a text field, so no typing.
	if s.Board.Input != nil || SingleSurface(s).Typing() {
		t.Fatalf("typing went on past the last text field: %+v", s.Board.Input)
	}
}

func TestTabAndANonTextFieldNeverStartTyping(t *testing.T) {
	// Tab saves and moves on without typing, and Enter on a field whose next
	// control is not a text field does not either.
	s := opened(twoFieldForm(10, "", ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, "x")
	s, _ = boardKeys(s, PaneTab)
	if s.Board.Input != nil || SingleSurface(s).Typing() {
		t.Fatalf("tab started typing: %+v", s.Board.Input)
	}
	// Landing on a text field with the arrows never starts typing.
	s = opened(twoFieldForm(10, "", ""), 1)
	s, _ = boardKeys(s, PaneDown)
	if s.Board.Input != nil || BoardLine(s.Board, mustCard(s)) != 2 {
		t.Fatalf("landing started typing: %+v", s.Board.Input)
	}
}

// A press is one step in relay, which clears the form: relay's answer is
// the card with its fields empty, and the focus stays on the button with
// no notice that the boxes changed.
func TestARelayClearedFormKeepsTheFocusAndSaysNothing(t *testing.T) {
	filled := formCard(10, "Harbor Fund", "drafting")
	s := opened(filled, 3) // the button
	if c := mustCard(s); BoardLine(s.Board, c) != 3 || !c.Inputs()[2].Button {
		t.Fatal("the cursor is not on the button")
	}
	s, ops := press(s, t0.Add(ArmDelay))
	if len(ops) != 1 || ops[0].Op.Op != "press" {
		t.Fatalf("ops %+v", ops)
	}
	cleared := formCard(11, "")
	s, _ = feedS(s, CardOpDone{At: t0.Add(ArmDelay), CardID: 10, Card: &cleared})
	s, _ = feedS(s, CardsChanged{At: t0.Add(ArmDelay), Rev: 11, Cards: []Card{cleared}})
	c := mustCard(s)
	if got := BoardLine(s.Board, c); got != 3 {
		t.Fatalf("the focus moved to line %d", got)
	}
	if strings.Contains(s.Board.Message, "boxes changed") {
		t.Fatalf("relay clearing the form said %q", s.Board.Message)
	}
	// Relay's notification may come first: the same.
	s = opened(filled, 3)
	s, _ = press(s, t0.Add(ArmDelay))
	s, _ = feedS(s, CardsChanged{At: t0.Add(ArmDelay), Rev: 11, Cards: []Card{cleared}})
	s, _ = feedS(s, CardOpDone{At: t0.Add(ArmDelay), CardID: 10, Card: &cleared})
	if c := mustCard(s); BoardLine(s.Board, c) != 3 || strings.Contains(s.Board.Message, "boxes changed") {
		t.Fatalf("line %d, message %q", BoardLine(s.Board, c), s.Board.Message)
	}
}

// relay's word on a press reaches the page whole, and a page drawn from it
// shows what relay said: the press, to whom, and its state.
func TestAPressesStateIsRelaysAndComesWithThePage(t *testing.T) {
	press := Press{Card: 10, Component: "add", To: "steward", Since: t0, State: PressSent}
	h := pagesHub(t)
	pg := page("page-41", "Grants", 40)
	pg.Presses = []Press{press}
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 101, HasPages: true, Pages: []Page{boardPage(10, 30), pg}})
	if got := h.App.Board.PageByID("page-41").Presses; !reflect.DeepEqual(got, []Press{press}) {
		t.Fatalf("presses %+v", got)
	}
	// relay takes it up: the new state replaces the old, and it goes when
	// relay says the owner has finished.
	pg.Presses = []Press{{Card: 10, Component: "add", To: "steward", Since: t0, State: PressWorking}}
	h, _ = apply(t, h, CardsChanged{At: t0.Add(time.Second), Rev: 102, HasPages: true, Pages: []Page{boardPage(10, 30), pg}})
	if got := h.App.Board.PageByID("page-41").Presses; len(got) != 1 || got[0].State != PressWorking {
		t.Fatalf("presses %+v", got)
	}
	pg.Presses = nil
	h, _ = apply(t, h, CardsChanged{At: t0.Add(2 * time.Second), Rev: 103, HasPages: true, Pages: []Page{boardPage(10, 30), pg}})
	if got := h.App.Board.PageByID("page-41").Presses; len(got) != 0 {
		t.Fatalf("presses %+v", got)
	}
	// A notification with no arrangement leaves what was there alone: the
	// client never forgets or invents a press.
	pg.Presses = []Press{press}
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 104, HasPages: true, Pages: []Page{boardPage(10, 30), pg}})
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 105})
	if got := h.App.Board.PageByID("page-41").Presses; len(got) != 1 {
		t.Fatalf("presses %+v", got)
	}
}

func TestSpaceNeverStartsTypingInAField(t *testing.T) {
	s := opened(twoFieldForm(10, "", ""), 1) // the Name field
	s, fx := boardKeys(s, PaneMark)
	if s.Board.Input != nil || SingleSurface(s).Typing() || len(effectsOf[SendCardOp](fx)) != 0 {
		t.Fatalf("space on a text field: input %+v effects %v", s.Board.Input, fx)
	}
	s, _ = boardKeys(s, PaneEnter)
	if s.Board.Input == nil {
		t.Fatal("enter did not start typing")
	}
}

// After a press relay clears the form, and then the owner takes it up and
// adds what the form collected to the page below it. That changes the
// surface's components, but not the boxes up to the one the cursor is on, so
// the focus stays and nothing is said.
func TestAnOwnersRowBelowTheFormKeepsTheFocusOnTheButton(t *testing.T) {
	filled := formCard(10, "Harbor Fund", "drafting")
	s := opened(filled, 3)
	s, _ = press(s, t0.Add(ArmDelay))
	cleared := formCard(11, "")
	s, _ = feedS(s, CardOpDone{At: t0.Add(ArmDelay), CardID: 10, Card: &cleared})
	added := formCard(12, "")
	comps := added.Surface.A2UI.Components
	comps["row1"] = a2ui.Component{ID: "row1", Type: "Text", Props: map[string]any{"text": "Harbor Fund: drafting"}}
	root := comps["root"]
	root.Props = map[string]any{"children": append(append([]any{}, root.Props["children"].([]any)...), "row1")}
	comps["root"] = root
	s, _ = feedS(s, CardsChanged{At: t0.Add(2 * ArmDelay), Rev: 12, Cards: []Card{added}})
	c := mustCard(s)
	if got := BoardLine(s.Board, c); got != 3 || s.Board.Message != "" {
		t.Fatalf("line %d, message %q", got, s.Board.Message)
	}
	// A box added above the cursor's still sends it to the title.
	other := formCard(13, "")
	other.Surface.A2UI.Components["extra"] = a2ui.Component{ID: "extra", Type: "TextField", Props: map[string]any{"label": "Extra", "value": map[string]any{"@path": "/form/extra"}}}
	r := other.Surface.A2UI.Components["root"]
	r.Props = map[string]any{"children": []any{"extra", "name", "status", "add"}}
	other.Surface.A2UI.Components["root"] = r
	s, _ = feedS(s, CardsChanged{At: t0.Add(3 * ArmDelay), Rev: 13, Cards: []Card{other}})
	if got := BoardLine(s.Board, mustCard(s)); got != 0 {
		t.Fatalf("line %d after a box was added above", got)
	}
}
