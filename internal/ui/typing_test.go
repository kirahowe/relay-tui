package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
	"github.com/kirahowe/relay-tui/internal/core"
)

// Typing is never a surprise (relay#271, decision 10). It starts on Enter
// on a text field, on i, and on the Enter that saves a text field and moves
// on to another text field. It ends on Esc, Tab, shift+tab and, in a field,
// on the Enter that saves it where no text field follows. The tests here
// drive the whole shell with keys.

// grantsForm is a page's surface: two text fields, a choice and its button,
// as relay sends it.
func grantsForm(rev int64, data map[string]any) core.Card {
	comps := []a2ui.Component{
		{ID: "root", Type: "Column", Props: map[string]any{"children": []any{"name", "due", "status", "add"}}},
		{ID: "name", Type: "TextField", Props: map[string]any{"label": "Name", "value": map[string]any{"@path": "/form/name"}}},
		{ID: "due", Type: "TextField", Props: map[string]any{"label": "Due date", "value": map[string]any{"@path": "/form/due"}}},
		{ID: "status", Type: "ChoicePicker", Props: map[string]any{"label": "Status", "variant": "mutuallyExclusive",
			"options": []any{map[string]any{"label": "Drafting", "value": "drafting"}, map[string]any{"label": "Sent", "value": "sent"}},
			"value":   map[string]any{"@path": "/form/status"}}},
		{ID: "add", Type: "Button", Props: map[string]any{"child": "addText", "action": map[string]any{"event": map[string]any{
			"name": "add_application", "context": map[string]any{"name": map[string]any{"@path": "/form/name"}}}}}},
		{ID: "addText", Type: "Text", Props: map[string]any{"text": "Add"}},
	}
	s := a2ui.Surface{ID: "card_7", CatalogID: a2ui.RelayCatalogID, Components: map[string]a2ui.Component{}, Data: data}
	for _, c := range comps {
		s.Components[c.ID] = c
	}
	return core.Card{ID: 7, Kind: core.CardSurface, Status: core.CardActive, Rev: rev, Owner: "steward",
		Title: core.CardText{Text: "Grants", Rev: 7}, Surface: &core.RoleSurface{A2UI: s}}
}

func emptyForm(rev int64) map[string]any {
	return map[string]any{"form": map[string]any{"name": "", "due": "", "status": []any{}}}
}

// formPage is a model on the Grants page, which steward keeps, with the keys
// on the Pages box inside, so enter opens the page and the next enter goes to
// the first control. calls collects what the shell sends relay.
func formPage(t testing.TB, ops *[]core.CardOp) Model {
	t.Helper()
	now := time.Now()
	roles := []core.Role{{ID: "steward", Title: "Steward", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}
	card := grantsForm(10, emptyForm(10))
	pages := []core.Page{
		{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}},
		{ID: "page-7", Kind: core.PagePage, Title: core.CardText{Text: "Grants"}, Cards: []int64{7}, Owner: "steward"},
	}
	m := New(opConn{ops: ops}).Open("steward")
	m.clock = func() time.Time { return now }
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 36},
		ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: roles}),
		ev(core.Attached{At: now, Role: "steward", Session: "s1"}),
		ev(core.CardsLoaded{At: now, Rev: 10, Cards: []core.Card{card}, Pages: pages}))
	// esc out of the conversation, h to the roles, j to the pages, in, down
	// to Grants, open it: the keys are inside the page on its title.
	m = update(m, key("esc"), key("h"), key("j"), key("enter"), key("j"), key("enter"))
	if !m.hub.App.PaneFocus || m.hub.App.Board.OpenPage() == nil || m.hub.Typing().Kind != core.TypingNone {
		t.Fatalf("the page is not open: pane %v typing %+v", m.hub.App.PaneFocus, m.hub.Typing())
	}
	return m
}

func typingOf(m Model) core.TypingInto { return m.hub.Typing() }

// A form fills in with the keyboard alone, and typing is where the operator
// asked for it: j landing on a field types nothing, Enter types, and the
// Enter that saves a field opens the next text field, so a form fills in one
// go; the choice after it is not typed in.
func TestAFormFillsInWithEnterAndTypingNeverStartsByItself(t *testing.T) {
	var ops []core.CardOp
	m := formPage(t, &ops)
	m = update(m, key("j")) // the Name field
	if typingOf(m).Kind != core.TypingNone {
		t.Fatalf("landing on a field typed: %+v", typingOf(m))
	}
	// Letters typed now are commands, not text.
	if m = update(m, key("w")); m.hub.Notice != core.UnboundNote || m.hub.App.Board.Input != nil {
		t.Fatalf("a letter on a field: notice %q input %+v", m.hub.Notice, m.hub.App.Board.Input)
	}
	m = update(m, key("enter"))
	if in := typingOf(m); in.Kind != core.TypingField || in.Name != "Name" {
		t.Fatalf("enter on a text field: %+v", in)
	}
	m = typeText(m, "Wellcome Trust")
	m = update(m, key("enter")) // saves it, and the Due date opens
	if in := typingOf(m); in.Kind != core.TypingField || in.Name != "Due date" {
		t.Fatalf("enter that saves a field: %+v", in)
	}
	if len(ops) != 1 || ops[0].Value != "Wellcome Trust" {
		t.Fatalf("ops %+v", ops)
	}
	m = typeText(m, "June 5") // typed, not read as commands: no page left, no chat opened
	if m.hub.App.Board.Input == nil || m.hub.App.Board.Input.Text != "June 5" || !m.hub.App.PaneFocus {
		t.Fatalf("what followed went elsewhere: %+v", m.hub.App.Board.Input)
	}
	// relay answers the first op, with the card at its new rev, and the second
	// field's text is sent against that rev.
	answer := grantsForm(11, map[string]any{"form": map[string]any{"name": "Wellcome Trust", "due": "", "status": []any{}}})
	m = update(m, ev(core.CardOpDone{At: time.Now(), CardID: 7, Card: &answer}), key("enter"))
	if len(ops) != 2 || ops[1].Value != "June 5" || ops[1].Seen == nil || *ops[1].Seen != 11 {
		t.Fatalf("ops %+v", ops)
	}
	// The next control is the choice: not typed in.
	if typingOf(m).Kind != core.TypingNone {
		t.Fatalf("typing went on to the choice: %+v", typingOf(m))
	}
}

// Tab and Esc leave typing in a field, and neither starts it on the next.
func TestTabAndEscLeaveAFieldAndStartNothing(t *testing.T) {
	var ops []core.CardOp
	m := formPage(t, &ops)
	m = update(m, key("j"), key("enter"))
	m = typeText(m, "x")
	if m = update(m, key("tab")); typingOf(m).Kind != core.TypingNone {
		t.Fatalf("tab: %+v", typingOf(m))
	}
	m = update(m, key("enter"), key("esc"))
	if typingOf(m).Kind != core.TypingNone || !m.hub.App.PaneFocus {
		t.Fatalf("esc: %+v pane %v", typingOf(m), m.hub.App.PaneFocus)
	}
}

// Enter on a role opens its conversation with the keys inside it and no
// typing (relay#261). Enter again, or i, starts typing, and what is typed
// before that is not sent to the role (relay#265).
func TestEnterOnARoleOpensItWithoutTyping(t *testing.T) {
	var calls []call
	clock := time.Now()
	m := surfaceHub(&calls, &clock)
	m = update(m, key("esc"), key("h"), key("k")) // out of typing, left to the pages, up to the roles
	m = update(m, key("enter"))                   // in the roles
	m = update(m, key("enter"))                   // opens Dev
	if m.hub.Focus != "dev" || typingOf(m).Kind != core.TypingNone {
		t.Fatalf("focus %q typing %+v", m.hub.Focus, typingOf(m))
	}
	m = update(m, key("j"), key("x"))
	for _, c := range calls {
		if c.what == "prompt" {
			t.Fatalf("a stray letter was sent: %+v", calls)
		}
	}
	if m = update(m, key("enter")); typingOf(m).Kind != core.TypingChat {
		t.Fatalf("enter in the conversation did not start typing: %+v", typingOf(m))
	}
	if m = update(m, key("esc"), key("i")); typingOf(m).Kind != core.TypingChat {
		t.Fatalf("i did not start typing: %+v", typingOf(m))
	}
}

// The screen says what the keys do: the box typed in has a double border and
// the mode row says what is typed into; the box with the keys is heavy, the
// others quiet, and the hints are the box's.
func TestTheScreenSaysWhatTheKeysDo(t *testing.T) {
	var ops []core.CardOp
	m := formPage(t, &ops)
	screen := func() string { return ansi.Strip(m.hubFrame(m.now()).Content) }
	last := func() string { rows := strings.Split(screen(), "\n"); return rows[len(rows)-1] }
	if row := last(); !strings.Contains(row, "MOVING") || !strings.Contains(row, "Page:") {
		t.Fatalf("moving on a page: %q", row)
	}
	if !strings.Contains(screen(), "┏") || strings.Contains(screen(), "╔") {
		t.Fatalf("no heavy border for the box with the keys, or a double one while moving:\n%s", screen())
	}
	m = update(m, key("j"), key("enter"))
	if row := last(); !strings.Contains(row, "TYPING in Name") {
		t.Fatalf("typing in a field: %q", row)
	}
	if !strings.Contains(screen(), "╔") {
		t.Fatalf("no double border while typing:\n%s", screen())
	}
	m = update(m, key("esc"), key("i"))
	if row := last(); !strings.Contains(row, "TYPING to Steward") {
		t.Fatalf("typing in the chat: %q", row)
	}
	m = update(m, key("esc"), key("h"), key("k")) // out of typing, left to the pages, up to the roles
	if row := last(); !strings.Contains(row, "Roles:") || strings.Contains(row, "TYPING") {
		t.Fatalf("on the roles: %q", row)
	}
}

// typingStarters are the keys that may start typing: Enter, i, and the keys
// of a card's one-line editor, which the operator presses to edit a line.
var typingStarters = []string{"enter", "i", "e", "E", "a", "A"}

// typingLeavers are the keys that may end it: Esc, Tab and shift+tab, the
// Enter that saves a field or sends an editor's line, and ctrl+c, which
// stops a turn or clears the line.
var typingLeavers = []string{"esc", "tab", "shift+tab", "enter", "ctrl+c", "ctrl+d"}

// Over any run of keys, typing starts only on a key that may start it and
// ends only on a key that may end it, and a key that is not typed never
// changes what is being typed into.
func TestTypingStartsAndEndsOnlyOnItsKeys(t *testing.T) {
	keys := []string{"enter", "esc", "tab", "shift+tab", "up", "down", "left", "right", "pgup", "pgdown", "home", "end",
		"ctrl+c", "ctrl+t", "ctrl+o", "alt+1", "h", "j", "k", "l", "i", "e", "E", "a", "A", "g", "G", "x", "X", "y", "n", "t", "b", "?", " ", "1", "2", "R", "r", "L", "d", "z"}
	rapid.Check(t, func(rt *rapid.T) {
		var ops []core.CardOp
		m := formPage(t, &ops)
		for step := range rapid.IntRange(1, 80).Draw(rt, "steps") {
			k := rapid.SampledFrom(keys).Draw(rt, "key")
			before := typingOf(m).Kind != core.TypingNone
			m = update(m, key(k))
			after := typingOf(m).Kind != core.TypingNone
			switch {
			case !before && after && !slices.Contains(typingStarters, k):
				rt.Fatalf("step %d: %q started typing: %+v", step, k, typingOf(m))
			case before && !after && !slices.Contains(typingLeavers, k):
				rt.Fatalf("step %d: %q ended typing", step, k)
			}
			// Typing in a field never leaves the page, and a letter typed in it is
			// text: it opens no chat, jumps to no role, ends nothing.
			if before && after && typingOf(m).Kind == core.TypingField && !m.hub.App.PaneFocus {
				rt.Fatalf("step %d: %q left the page while typing in a field", step, k)
			}
			if m.hub.Ready.Open && typingOf(m).Kind == core.TypingNone && fmt.Sprint(core.HubSurface(m.hub).Kind) == "" {
				rt.Fatal("unreachable")
			}
		}
	})
}
