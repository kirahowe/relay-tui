package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// P2d: typing only ever starts on Enter or i, and the keys inside a box never
// carry the focus out of it. Both are properties of the whole shell, driven
// with keys.

// p2dHub is a model with a board of a checklist and a tracker, a Grants page
// with a form (kept by steward) and two roles, the keys at the start of the
// dev conversation, not typing. ops collects what the shell sends relay.
func p2dHub(t testing.TB, ops *[]core.CardOp) Model {
	t.Helper()
	now := time.Now()
	return p2dHubAt(t, ops, &now)
}

// p2dHubAt is p2dHub with the clock the test moves.
func p2dHubAt(t testing.TB, ops *[]core.CardOp, clock *time.Time) Model {
	t.Helper()
	now := *clock
	text := func(s string) core.CardText { return core.CardText{Text: s, Rev: 1} }
	roles := []core.Role{
		{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}},
		{ID: "steward", Title: "Steward", Conv: &core.RosterConv{Session: "s2", Turn: core.TurnIdle}},
	}
	trip := navCards()[0]
	grid := core.Card{ID: 3, Rev: 3, Kind: core.CardTracker, Status: "active", Title: text("Grid"),
		Columns: []core.CardElem{{ID: 1, CardText: text("Mon")}, {ID: 2, CardText: text("Tue")}},
		Rows:    []core.CardElem{{ID: 1, CardText: text("walk")}, {ID: 2, CardText: text("swim")}}}
	form := grantsForm(10, emptyForm(10))
	cards := []core.Card{trip, grid, form}
	pages := []core.Page{
		{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}, Cards: []int64{1, 3}, Owner: "steward"},
		{ID: "page-7", Kind: core.PagePage, Title: core.CardText{Text: "Grants"}, Cards: []int64{7}, Owner: "steward"},
	}
	m := New(opConn{ops: ops}).Open("dev")
	m.clock = func() time.Time { return *clock }
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 36},
		ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: roles}),
		ev(core.Attached{At: now, Role: "dev", Session: "s1"}), ev(core.Attached{At: now, Role: "steward", Session: "s2"}),
		ev(core.CardsLoaded{At: now, Rev: 10, Cards: cards, Pages: pages}))
	return update(m, key("esc"))
}

// p2dBoxes are the ways to put the keys inside each box, by the keys that
// get there from the start of p2dHub.
var p2dBoxes = map[string][]string{
	"roles":        {"h", "enter"},
	"pages":        {"h", "j", "enter"},
	"conversation": {"enter"},
	"grants page":  {"h", "j", "enter", "j", "enter"},
	"board page":   {"h", "j", "enter", "enter"},
}

// textOps are the ops that carry words the operator typed.
func textOps(ops []core.CardOp) []core.CardOp {
	var out []core.CardOp
	for _, op := range ops {
		if _, isText := op.Value.(string); op.Text != nil || isText {
			out = append(out, op)
		}
	}
	return out
}

// From any state that is not typing, no printable key other than i starts
// typing, and no run of keys that leaves out Enter and i changes any card's
// text: a letter never opens an editor (relay#271, #290).
func TestNoLetterEverStartsTypingOrEditsText(t *testing.T) {
	keys := []string{"esc", "tab", "shift+tab", "up", "down", "left", "right", "pgup", "pgdown", "home", "end",
		"ctrl+t", "ctrl+o", "alt+1", "alt+2", "space", "backspace",
		"h", "j", "k", "l", "e", "E", "a", "A", "g", "G", "x", "X", "y", "Y", "n", "r", "R", "L", "d", "q", "z", "1", "2", "?", "I", "w"}
	rapid.Check(t, func(rt *rapid.T) {
		var ops []core.CardOp
		m := p2dHub(t, &ops)
		// Start from any box the keys can be in.
		names := make([]string, 0, len(p2dBoxes))
		for n := range p2dBoxes {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, k := range p2dBoxes[rapid.SampledFrom(names).Draw(rt, "box")] {
			m = update(m, key(k))
		}
		before := len(ops)
		for step := range rapid.IntRange(1, 80).Draw(rt, "steps") {
			k := rapid.SampledFrom(keys).Draw(rt, "key")
			m = update(m, key(k))
			if typingOf(m).Kind != core.TypingNone {
				rt.Fatalf("step %d: %q started typing: %+v", step, k, typingOf(m))
			}
			if got := textOps(ops[before:]); len(got) != 0 {
				rt.Fatalf("step %d: %q sent text %+v", step, k, got)
			}
		}
	})
}

// Enter on a card's title line retitles it, with the title to edit.
func TestEnterOnTheTitleLineRetitles(t *testing.T) {
	var ops []core.CardOp
	m := p2dHub(t, &ops)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter")) // Grants: the keys on its title line
	if typingOf(m).Kind != core.TypingNone {
		t.Fatalf("opening a page typed: %+v", typingOf(m))
	}
	m = update(m, key("enter"))
	if in := typingOf(m); in.Kind != core.TypingField || in.Name != "title" {
		t.Fatalf("enter on the title line: %+v", in)
	}
	if in := m.hub.App.Board.Input; in == nil || in.Text != "Grants" {
		t.Fatalf("input %+v", in)
	}
}

// Inside a box, the keys that move through what it holds never change which
// box has the keys, or whether they are inside it: they stop at the first and
// the last line. Only Esc, Tab and the keys between boxes leave.
func TestInsideABoxMovingNeverChangesTheBox(t *testing.T) {
	keys := []string{"j", "k", "up", "down", "h", "l", "left", "right", "g", "G", "home", "end"}
	for name, path := range p2dBoxes {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(rt *rapid.T) {
				var ops []core.CardOp
				m := p2dHub(t, &ops)
				for _, k := range path {
					m = update(m, key(k))
				}
				at := m.hub.Place()
				if !at.In {
					rt.Fatalf("not inside a box after %v: %+v", path, at)
				}
				for step := range rapid.IntRange(1, 60).Draw(rt, "steps") {
					k := rapid.SampledFrom(keys).Draw(rt, "key")
					m = update(m, key(k))
					if got := m.hub.Place(); got != at {
						rt.Fatalf("step %d: %q moved the keys from %+v to %+v", step, k, at, got)
					}
					if typingOf(m).Kind != core.TypingNone {
						rt.Fatalf("step %d: %q started typing", step, k)
					}
				}
			})
		})
	}
}

// hint is the Enter hint on the row of hints along the bottom, or "".
func enterHint(m Model) string {
	row := func() string {
		rows := strings.Split(screen(m), "\n")
		return rows[len(rows)-1]
	}()
	for _, part := range strings.Split(row, "•") {
		if p := strings.TrimSpace(part); strings.Contains(p, "enter ") {
			return p[strings.Index(p, "enter "):]
		}
	}
	return ""
}

// The hint for Enter says what Enter does where the keys are: it never
// promises "open" where Enter types, and it follows the focused line of a page
// (relay#246, #278). Each case checks the words on the screen against what the
// key then does.
func TestTheEnterHintIsWhatEnterDoes(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		hint string
		did  func(m Model, ops []core.CardOp) bool
	}{
		{"the roles", []string{"h", "enter"}, "enter open", func(m Model, _ []core.CardOp) bool {
			return m.hub.Place() == core.Place{Box: core.BoxMain, In: true} && typingOf(m).Kind == core.TypingNone
		}},
		{"the pages", []string{"h", "j", "enter"}, "enter open", func(m Model, _ []core.CardOp) bool {
			return m.hub.App.Board.OpenPage() != nil && typingOf(m).Kind == core.TypingNone
		}},
		{"the conversation", []string{"enter"}, "enter type", func(m Model, _ []core.CardOp) bool { return typingOf(m).Kind == core.TypingChat }},
		{"outside a box", []string{}, "enter in", func(m Model, _ []core.CardOp) bool { return m.hub.Place().In }},
		{"outside the conversation, nothing below it", []string{"j"}, "enter in", func(m Model, _ []core.CardOp) bool {
			return m.hub.Place() == core.Place{Box: core.BoxMain, In: true} && typingOf(m).Kind == core.TypingNone
		}},
		{"the chat box under a page", []string{"h", "j", "enter", "j", "enter", "esc", "j"}, "enter open chat", func(m Model, _ []core.CardOp) bool {
			return m.hub.App.Board.OpenPage() == nil && m.hub.Focus == "steward" && typingOf(m).Kind == core.TypingChat
		}},
		{"the board's cards", []string{"h", "j", "enter", "enter"}, "enter open", func(m Model, _ []core.CardOp) bool { return m.hub.App.Board.Detail }},
		{"a card's title", []string{"h", "j", "enter", "enter", "enter"}, "enter retitle", func(m Model, _ []core.CardOp) bool {
			return typingOf(m).Kind == core.TypingField && typingOf(m).Name == "title"
		}},
		{"a checklist item", []string{"h", "j", "enter", "enter", "enter", "j"}, "enter edit", func(m Model, ops []core.CardOp) bool {
			return typingOf(m).Kind == core.TypingField && typingOf(m).Name == "item 1" && len(ops) == 0
		}},
		{"the add line", []string{"h", "j", "enter", "enter", "enter", "G"}, "enter add", func(m Model, ops []core.CardOp) bool {
			return typingOf(m).Kind == core.TypingField && typingOf(m).Name == "new item" && len(ops) == 0
		}},
		{"the grants title", []string{"h", "j", "enter", "j", "enter"}, "enter retitle", func(m Model, _ []core.CardOp) bool {
			return typingOf(m).Kind == core.TypingField && typingOf(m).Name == "title"
		}},
		{"a text field", []string{"h", "j", "enter", "j", "enter", "j"}, "enter type", func(m Model, _ []core.CardOp) bool {
			return typingOf(m).Kind == core.TypingField && typingOf(m).Name == "Name"
		}},
		{"a choice", []string{"h", "j", "enter", "j", "enter", "j", "j", "j"}, "enter choose", func(_ Model, ops []core.CardOp) bool {
			return len(ops) == 1 && ops[0].Op == "input"
		}},
		{"a button", []string{"h", "j", "enter", "j", "enter", "j", "j", "j", "j", "j"}, "enter press", func(m Model, _ []core.CardOp) bool { return true }},
		{"typing in the chat", []string{"i"}, "enter send", func(m Model, _ []core.CardOp) bool { return true }},
		{"typing in a field", []string{"h", "j", "enter", "j", "enter", "j", "enter"}, "enter save", func(m Model, _ []core.CardOp) bool { return true }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ops []core.CardOp
			m := p2dHub(t, &ops)
			for _, k := range c.keys {
				m = update(m, key(k))
			}
			if got := enterHint(m); got != c.hint {
				t.Fatalf("the hint is %q, want %q:\n%s", got, c.hint, screen(m))
			}
			ops = ops[:0]
			if got := m.hub.EnterHint(); got != c.hint {
				t.Fatalf("core says %q, the screen %q", got, c.hint)
			}
			m = update(m, key("enter"))
			if !c.did(m, ops) {
				t.Fatalf("enter after the hint %q did something else: place %+v typing %+v ops %+v", c.hint, m.hub.Place(), typingOf(m), ops)
			}
		})
	}
}

// Under a page, the chat box's own hint follows the typing state: it invites
// typing only while the keys are outside it.
func TestTheChatHintUnderAPageFollowsTheTypingState(t *testing.T) {
	var ops []core.CardOp
	m := p2dHub(t, &ops)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter")) // Grants open
	if s := screen(m); !strings.Contains(s, "i to type to Steward") {
		t.Fatalf("moving: no invitation:\n%s", s)
	}
	m = update(m, key("i"))
	s := screen(m)
	if strings.Contains(s, "i to type to Steward") || !strings.Contains(s, "TYPING to Steward") {
		t.Fatalf("typing: the hint still invites:\n%s", s)
	}
}

// withPresses is m with the Grants page carrying these presses, as relay sends
// them.
func withPresses(m Model, presses ...core.Press) Model {
	pages := slices.Clone(m.hub.App.Board.Pages)
	for i := range pages {
		if pages[i].ID == "page-7" {
			pages[i].Presses = presses
		}
	}
	return update(m, ev(core.CardsChanged{At: m.now(), Rev: m.hub.App.Board.Rev, HasPages: true, Pages: pages}))
}

// relay's word on a press is drawn on the page, on the row of the button
// that was pressed, until the button is pressed again: sent, then working,
// then done. The chat box under the page says the first two as well, and
// not the last (relay#236, P2d).
func TestAPressIsDrawnOnThePageBesideItsButton(t *testing.T) {
	for _, c := range []struct {
		state core.PressState
		words string
		chat  bool
	}{
		{core.PressSent, "Sent to Steward", true},
		{core.PressWorking, "Steward is working on it", true},
		{core.PressDone, "Steward is done", false},
	} {
		t.Run(string(c.state), func(t *testing.T) {
			var ops []core.CardOp
			m := p2dHub(t, &ops)
			m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter"))
			m = withPresses(m, core.Press{Card: 7, Component: "add", To: "steward", Since: m.now(), State: c.state})
			var row string
			chat := 0
			for _, l := range strings.Split(screen(m), "\n") {
				if strings.Contains(l, c.words) {
					chat++
				}
				if strings.Contains(l, "[ Add ]") {
					row = l
				}
			}
			if !strings.Contains(row, "[ Add ]") || !strings.Contains(row, c.words) {
				t.Fatalf("the button's row is %q, want %q on it:\n%s", row, c.words, screen(m))
			}
			if want := map[bool]int{true: 2, false: 1}[c.chat]; chat != want {
				t.Fatalf("%q is on %d rows, want %d:\n%s", c.words, chat, want, screen(m))
			}
		})
	}
	// A press relay no longer lists is gone from the page.
	var ops []core.CardOp
	m := p2dHub(t, &ops)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter"))
	m = withPresses(m, core.Press{Card: 7, Component: "add", To: "steward", Since: m.now(), State: core.PressSent})
	m = withPresses(m)
	if s := screen(m); strings.Contains(s, "Sent to") || strings.Contains(s, "is done") {
		t.Fatalf("a press relay stopped listing is still drawn:\n%s", s)
	}
}

// A press right after the focus reached the button is refused for arming
// (ArmDelay, against a replayed or stray key), and the screen says so on the
// button: it reads "ready in a moment" until it is armed, then it is lit and a
// press is taken. A refused press is never silent (P2d).
func TestAButtonSaysWhenItIsNotYetArmed(t *testing.T) {
	var ops []core.CardOp
	clock := time.Now()
	m := p2dHubAt(t, &ops, &clock)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter"))
	// To the button: the Name, the Due date, the two options and the button.
	for range 5 {
		clock = clock.Add(10 * time.Millisecond)
		m = update(m, key("j"))
	}
	row := func() string {
		for _, l := range strings.Split(screen(m), "\n") {
			if strings.Contains(l, "[ Add ]") {
				return l
			}
		}
		return ""
	}
	if !strings.Contains(row(), "ready in a moment") {
		t.Fatalf("no word on the button just reached: %q\n%s", row(), screen(m))
	}
	clock = clock.Add(50 * time.Millisecond)
	m = update(m, key("enter"))
	for _, op := range ops {
		if op.Op == "press" {
			t.Fatalf("a press went out before the button was armed: %+v", ops)
		}
	}
	if !strings.Contains(row(), "ready in a moment") {
		t.Fatalf("after a refused press the button says nothing: %q", row())
	}
	clock = clock.Add(core.ArmDelay)
	m = update(m, tea.WindowSizeMsg{Width: 120, Height: 36}) // any event redraws
	if strings.Contains(row(), "ready in a moment") {
		t.Fatalf("still unarmed after the delay: %q", row())
	}
	m = update(m, key("enter"))
	pressed := false
	for _, op := range ops {
		pressed = pressed || op.Op == "press"
	}
	if !pressed {
		t.Fatalf("an armed button was not pressed: %+v", ops)
	}
}

// In a field being typed in, Left, Right, Home and End move the cursor,
// Backspace and Delete edit at it, typed text goes in at it, and the screen
// draws the cursor in a cell of its own (relay#277).
func TestAFieldBeingTypedInHasACursorThatMoves(t *testing.T) {
	var ops []core.CardOp
	m := p2dHub(t, &ops)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter"), key("j"), key("enter")) // typing in Name
	m = typeText(m, "Harbor")
	cursor := func() string {
		raw := m.hubFrame(m.now()).Content
		const on = "\x1b[0;1;4;7m"
		i := strings.Index(raw, on)
		if i < 0 {
			t.Fatalf("no cursor cell on the screen:\n%s", screen(m))
		}
		cell, _, _ := strings.Cut(raw[i+len(on):], "\x1b")
		return cell
	}
	if got := cursor(); got != " " {
		t.Fatalf("at the end the cursor is on %q", got)
	}
	m = update(m, key("left"), key("left"), key("left"))
	if got := cursor(); got != "b" {
		t.Fatalf("after left x3 the cursor is on %q", got)
	}
	m = typeText(m, "X")
	if in := m.hub.App.Board.Input; in.Text != "HarXbor" || in.At != 4 {
		t.Fatalf("typed after left x3: %+v", in)
	}
	m = update(m, key("home"), key("delete"), key("end"), key("backspace"))
	if in := m.hub.App.Board.Input; in.Text != "arXbo" || in.At != 5 {
		t.Fatalf("after home, delete, end, backspace: %+v", in)
	}
	m = update(m, key("ctrl+a"), key("ctrl+f"), key("ctrl+e"), key("ctrl+b"))
	if in := m.hub.App.Board.Input; in.At != 4 {
		t.Fatalf("emacs keys: %+v", in)
	}
	m = update(m, key("enter"))
	if len(ops) == 0 || ops[len(ops)-1].Value != "arXbo" {
		t.Fatalf("saved %+v", ops)
	}
}

// No letter opens an editor or gets one ready (relay#302): a, A, e and E on
// the board, from any line of a checklist or a tracker, change nothing.
func TestNoLetterOpensAnEditorOnTheBoard(t *testing.T) {
	for name, base := range map[string][]string{
		"checklist": {"h", "j", "enter", "enter", "enter"},
		"tracker":   {"h", "j", "enter", "enter", "enter", "esc", "j", "enter"},
	} {
		for lines := 0; lines < 8; lines++ {
			for _, k := range []string{"a", "A", "e", "E"} {
				var ops []core.CardOp
				m := p2dHub(t, &ops)
				for _, key0 := range base {
					m = update(m, key(key0))
				}
				for range lines {
					m = update(m, key("j"))
				}
				before, hint := m.hub.App.Board, m.hub.EnterHint()
				m = update(m, key(k))
				if m.hub.App.Board.Input != nil || typingOf(m).Kind != core.TypingNone || len(ops) != 0 ||
					m.hub.App.Board.Line != before.Line || m.hub.EnterHint() != hint {
					t.Fatalf("%s line %d: %q changed things: input %+v ops %v hint %q", name, lines, k, m.hub.App.Board.Input, ops, m.hub.EnterHint())
				}
			}
		}
	}
}

// The hint for Enter says what Enter then does, on every line of a checklist
// and of a tracker, and Enter on an item, a row, a column or a title edits it,
// and on a "+ add" line opens the editor for a new one (relay#302, #301).
func TestTheEnterHintIsRightOnEveryLineOfAList(t *testing.T) {
	for name, base := range map[string][]string{
		"checklist": {"h", "j", "enter", "enter", "enter"},
		"tracker":   {"h", "j", "enter", "enter", "enter", "esc", "j", "enter"},
	} {
		seen := map[string]bool{}
		for lines := 0; lines < 12; lines++ {
			var ops []core.CardOp
			m := p2dHub(t, &ops)
			for _, k := range base {
				m = update(m, key(k))
			}
			for range lines {
				m = update(m, key("j"))
			}
			hint := m.hub.EnterHint()
			seen[hint] = true
			prompt := ""
			m = update(m, key("enter"))
			if in := m.hub.App.Board.Input; in != nil {
				prompt = in.Prompt
			}
			switch hint {
			case "enter retitle", "enter edit", "enter rename", "enter add":
				if prompt == "" || typingOf(m).Kind == core.TypingNone {
					t.Fatalf("%s line %d: hint %q but enter opened no editor", name, lines, hint)
				}
				if (hint == "enter add") != strings.HasPrefix(prompt, "new ") {
					t.Fatalf("%s line %d: hint %q but the editor is for %q", name, lines, hint, prompt)
				}
			default:
				if m.hub.App.Board.Input != nil {
					t.Fatalf("%s line %d: hint %q but enter opened an editor", name, lines, hint)
				}
			}
			if len(ops) != 0 {
				t.Fatalf("%s line %d: enter sent %v", name, lines, ops)
			}
		}
		for _, want := range []string{"enter retitle", "enter edit", "enter add"} {
			if !seen[want] {
				t.Errorf("%s: no line had the hint %q (saw %v)", name, want, seen)
			}
		}
	}
}

// The one-line editor under the board (retitle, add, rename) draws its cursor
// where the next key lands, as a field does.
func TestTheRetitleEditorDrawsItsCursorWhereTypingLands(t *testing.T) {
	var ops []core.CardOp
	m := p2dHub(t, &ops)
	m = update(m, key("h"), key("j"), key("enter"), key("j"), key("enter"), key("enter")) // retitle Grants
	if typingOf(m).Name != "title" {
		t.Fatalf("not retitling: %+v", typingOf(m))
	}
	cursor := func() string {
		raw := m.hubFrame(m.now()).Content
		const on = "\x1b[0;1;4;7m"
		i := strings.Index(raw, on)
		if i < 0 {
			t.Fatalf("no cursor cell:\n%s", screen(m))
		}
		cell, _, _ := strings.Cut(raw[i+len(on):], "\x1b")
		return cell
	}
	if got := cursor(); got != " " {
		t.Fatalf("at the end the cursor is on %q", got)
	}
	m = update(m, key("left"), key("left"), key("left"))
	if got := cursor(); got != "n" {
		t.Fatalf("after left x3 the cursor is on %q, want n (Gra|n|ts)", got)
	}
	m = typeText(m, "X")
	if in := m.hub.App.Board.Input; in.Text != "GraXnts" {
		t.Fatalf("typed %+v", in)
	}
	if got := cursor(); got != "n" {
		t.Fatalf("after typing X the cursor is on %q", got)
	}
}
