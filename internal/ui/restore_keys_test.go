package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The saved view against the real model: what the operator types before
// a restore has come back, and what is saved meanwhile.

// update hands the model messages in turn.
func update(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func ev(e core.Event) tea.Msg { return EventMsg{Event: e} }

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var restoreRoles = []core.Role{{ID: "dev", Title: "Dev"}, {ID: "mail", Title: "Mail"}}

// A key typed while connecting waits until the screen it lands on is
// known, so it does not cancel the restore: it acts on the restored
// screen. Against a plain agent that is once the session exists; against
// the hub, once the first roster has come. A key pressed after that,
// before the board has come, still cancels the card's part.
func TestTypingWhileConnectingLandsOnTheRestoredScreen(t *testing.T) {
	now := time.Now()
	saved := core.View{Hub: &core.HubView{Focus: "mail", Cursor: "mail"}, PaneFocus: true, Card: 1, Detail: true}
	m := update(New(nopConn{}).Restore(saved, ""), ev(core.HubConnected{At: now}), letter('n'))
	if m.Known() || len(m.held) != 1 {
		t.Fatalf("hub: the letter was handled before the roster: known %v held %d", m.Known(), len(m.held))
	}
	m = update(m, ev(core.RosterUpdate{At: now, Roles: restoreRoles}))
	if m.hub.Focus != "mail" || m.hub.Notice != core.UnboundNote {
		t.Fatalf("hub: pane %v focus %q notice %q", m.hub.App.PaneFocus, m.hub.Focus, m.hub.Notice)
	}
	// The letter came after the roster but before the board: the card is
	// not put back over it.
	m = update(m, ev(core.CardsLoaded{At: now, Rev: 2, Cards: navCards(), Pages: boardOnly(navCards())}))
	if m.hub.App.Board.Detail {
		t.Fatal("hub: the card came back over a key")
	}
	// A roster that fails releases what was held onto the default
	// screen, with a note.
	m = update(New(nopConn{}).Open("mail").Restore(saved, ""), ev(core.HubConnected{At: now}), letter('i'), letter('n'))
	m = update(m, ev(core.RosterUpdate{At: now, Err: "boom"}))
	if !m.Known() || m.input.Value() != "n" || !strings.Contains(m.hub.Notice, "no roster: boom") {
		t.Fatalf("failed roster: known %v input %q notice %q", m.Known(), m.input.Value(), m.hub.Notice)
	}
}

// A letter typed while connecting does not push the saved draft out of
// the next save, and nothing is saved before the screen is known.
func TestSavedDraftSurvivesTypingBeforeTheRestore(t *testing.T) {
	saved := core.View{Drafts: []core.Draft{{Text: "old draft"}}}
	m := update(New(nopConn{}).Restore(saved, ""), letter('n'))
	// Nothing is handled before the agent answers: the view is as loaded.
	if v := m.SavedView(); m.Known() || !reflect.DeepEqual(v, saved) {
		t.Fatalf("before initialize: known %v saved %+v", m.Known(), v)
	}
	saved = core.View{Drafts: []core.Draft{{Role: "mail", Text: "old draft"}}}
	m = update(New(nopConn{}).Open("mail").Restore(saved, ""), ev(core.HubConnected{At: time.Now()}),
		ev(core.RosterUpdate{At: time.Now(), Roles: restoreRoles}), letter('i'), letter('n'))
	if d := m.SavedView().Drafts; len(d) != 1 || d[0].Role != "mail" || d[0].Text != "old draftn" {
		t.Fatalf("hub: saved %+v", d)
	}
}

// A saved hub layout with nothing else in it comes back once the agent
// is the hub.
func TestSavedHubFocusComesBackAlone(t *testing.T) {
	now := time.Now()
	saved := core.View{Hub: &core.HubView{Focus: "mail", Cursor: "mail"}}
	m := update(New(nopConn{}).Restore(saved, ""), ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}))
	if m.hub.Focus != "mail" || m.hub.List {
		t.Fatalf("focus %q list %v", m.hub.Focus, m.hub.List)
	}
}

// pastesOf is the pastes the hub holds for a role.
func pastesOf(m Model, role string) []core.Paste {
	return m.hub.DraftOf(role).Pastes
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		m = update(m, letter(r))
	}
	return m
}

// Codex round 2, finding 3: enter before the agent has said it is the
// hub. With --open the held text and enter replay into that role's
// conversation, which sends it once its attach is answered.
func TestEnterBeforeTheHubIsKnownIsSent(t *testing.T) {
	now := time.Now()
	var calls []string
	m := update(New(recConn{calls: &calls}).Open("dev"), tea.WindowSizeMsg{Width: 120, Height: 30})
	m = update(m, letter('i')) // typing starts on i
	m = typeText(m, "hi")
	m = update(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = update(m, ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}))
	if c := m.hub.ConvOf("dev"); c == nil || len(c.State.Queue) != 1 || c.State.Queue[0].Text != "hi" {
		t.Fatalf("not queued: %+v", m.hub.Convs)
	}
	m = update(m, ev(core.Attached{At: now, Role: "dev", Session: "s1"}))
	if len(calls) != 1 || calls[0] != "prompt" || m.input.Value() != "" {
		t.Fatalf("calls %v input %q", calls, m.input.Value())
	}
}

// authorized says a call acted on the operator's yes: an archive, an
// end, a link kept or dropped.
func authorized(c call) bool {
	switch c.what {
	case "end", "link":
		return true
	case "card-op":
		return c.option == "archive"
	}
	return false
}

// While connecting, the screen says so, on the alternate screen so it
// leaves nothing behind, and how much is held; past
// maxHeld keys more are dropped, and the status line says how many once
// the agent answers.
func TestHeldInputIsBounded(t *testing.T) {
	m := update(New(nopConn{}), tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := m.View(); !strings.Contains(v.Content, "connecting…") || !v.AltScreen {
		t.Fatalf("screen %q alt %v", v.Content, v.AltScreen)
	}
	for range maxHeld + 3 {
		m = update(m, letter('a'))
	}
	if len(m.held) != maxHeld || !strings.Contains(m.View().Content, fmt.Sprint(maxHeld, " typed")) {
		t.Fatalf("held %d, screen %q", len(m.held), m.View().Content)
	}
	m = update(m, ev(core.HubConnected{At: time.Now()}), ev(core.RosterUpdate{At: time.Now(), Roles: restoreRoles}))
	if m.hub.Notice != "3 keys typed while connecting were dropped" {
		t.Fatalf("notice %q", m.hub.Notice)
	}
}

// A replayed key answers nothing. Keys held while connecting replay onto
// the restored screen, and may type and move there, but whatever the
// agent puts in front of them first (a restored board with a card to
// archive), no held y, enter, X or x archives or ends anything, even
// when held long before.
func TestAReplayedKeyAuthorizesNothing(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		clock := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
		var calls []call
		saved := core.View{PaneFocus: rapid.Bool().Draw(rt, "pane"), Card: 1}
		if rapid.Bool().Draw(rt, "saved hub") {
			saved.Hub = &core.HubView{Focus: "dev", Cursor: "dev"}
		}
		m := New(callConn{calls: &calls, clock: &clock}).Restore(saved, "")
		if rapid.Bool().Draw(rt, "open") {
			m = m.Open("dev")
		}
		m.clock = func() time.Time { return clock }
		m = update(m, tea.WindowSizeMsg{Width: 140, Height: 30})
		for range rapid.IntRange(0, 25).Draw(rt, "held") {
			m = update(m, key(rapid.SampledFrom([]string{"y", "Y", "enter", "esc", "j", "l", "h", "X", "x", "i"}).Draw(rt, "key")))
			clock = clock.Add(time.Duration(rapid.IntRange(0, 400).Draw(rt, "ms")) * time.Millisecond)
		}
		if rapid.Bool().Draw(rt, "paste") {
			m = update(m, tea.PasteMsg{Content: "pasted"})
		}
		clock = clock.Add(time.Duration(rapid.IntRange(0, 2000).Draw(rt, "wait")) * time.Millisecond)
		roles := []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}, {ID: "mail", Title: "Mail"}}
		m = update(m, ev(core.HubConnected{At: clock}), ev(core.Attached{At: clock, Role: "dev", Session: "s1"}),
			ev(core.CardsLoaded{At: clock, Rev: 2, Cards: navCards(), Pages: boardOnly(navCards())}), ev(core.RosterUpdate{At: clock, Roles: roles}))
		for _, c := range calls {
			if authorized(c) {
				rt.Fatalf("a replayed key authorized %+v (all %+v)", c, calls)
			}
		}
	})
}

// A held X then y on a restored board archives nothing; a live X and y
// once the question has been up a moment does.
func TestHeldXAndYArchiveNothing(t *testing.T) {
	clock := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	var calls []call
	roles := []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}
	saved := core.View{Hub: &core.HubView{Focus: "dev", Cursor: "dev"}, PaneFocus: true, Card: 1}
	m := New(callConn{calls: &calls, clock: &clock}).Restore(saved, "")
	m.clock = func() time.Time { return clock }
	m = update(m, tea.WindowSizeMsg{Width: 140, Height: 30}, key("X"), key("y"))
	clock = clock.Add(2 * time.Second)
	m = update(m, ev(core.HubConnected{At: clock}), ev(core.CardsLoaded{At: clock, Rev: 2, Cards: navCards(), Pages: boardOnly(navCards())}),
		ev(core.RosterUpdate{At: clock, Roles: roles}))
	if len(calls) != 0 {
		t.Fatalf("calls %+v", calls)
	}
	if m.app().Board.Confirm == 0 { // the held X may have opened the question
		m = update(m, key("X"))
	}
	clock = clock.Add(core.ArmDelay)
	if m = update(m, key("y")); len(calls) != 1 || calls[0].what != "card-op" || calls[0].option != "archive" {
		t.Fatalf("a live y once asked: %+v", calls)
	}
}

// What is typed and pasted before the screen is known is held, and
// replayed once the roster has come, through the normal path: with
// --open it lands in that role's input, pastes included, on after the
// saved draft that came back with the roster.
func TestTypingBeforeTheHubIsKnownIsReplayed(t *testing.T) {
	now := time.Now()
	roles := []core.Role{{ID: "dev", Title: "Dev"}, {ID: "mail", Title: "Mail"}}
	saved := core.View{Drafts: []core.Draft{{Role: "mail", Text: "old draft"}}}
	m := update(New(nopConn{}).Open("mail").Restore(saved, ""), tea.WindowSizeMsg{Width: 120, Height: 30})
	m = update(m, letter('i')) // typing starts on i
	m = typeText(m, "new ")
	m = update(m, tea.PasteMsg{Content: "my own words"})
	if m.input.Value() != "" || len(m.held) != 6 {
		t.Fatalf("handled before the agent answered: input %q held %d", m.input.Value(), len(m.held))
	}
	m = update(m, ev(core.HubConnected{At: now}))
	m = typeText(m, " more")
	m = update(m, ev(core.RosterUpdate{At: now, Roles: roles}))
	want := "old draftnew [pasted 1 line #1] more"
	if m.hub.Focus != "mail" || m.input.Value() != want {
		t.Fatalf("focus %q input %q, want %q", m.hub.Focus, m.input.Value(), want)
	}
	ps := pastesOf(m, "mail")
	if len(ps) != 1 || ps[0].Text != "my own words" {
		t.Fatalf("pastes %+v", ps)
	}

	// With no role named the hub starts on the list, moving, so the
	// replayed letters are the list's keys there, as if typed then: none
	// is typed into anything, and each that does nothing says how to
	// type. Nothing is saved for no role.
	m = update(New(nopConn{}), tea.WindowSizeMsg{Width: 120, Height: 30})
	m = typeText(m, "for whoever ")
	m = update(m, tea.PasteMsg{Content: "an email"})
	m = update(m, ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: roles}))
	if len(drafts(m)) != 0 || m.hub.Notice != core.UnboundNote || m.hub.Focus != "" {
		t.Fatalf("drafts %q notice %q focus %q", drafts(m), m.hub.Notice, m.hub.Focus)
	}
	for _, d := range m.SavedView().Drafts {
		if d.Role == "" {
			t.Fatalf("a draft saved for no role: %+v", d)
		}
	}
}

// A paste with --open goes to the role's conversation while its attach
// is on its way; when relay's replay makes the conversation first, the
// attach's answer folds the waiting one into it whole: the paste's text
// and the paste counter go too, so the placeholder still sends its text
// and the next paste takes a new number.
func TestAPasteBeforeTheAttachSurvivesAReplayThatCameFirst(t *testing.T) {
	now := time.Now()
	m := update(New(nopConn{}).Open("dev"), tea.WindowSizeMsg{Width: 120, Height: 30}, letter('i'),
		tea.PasteMsg{Content: "an email"}, ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}))
	tok := m.input.Value()
	m = update(m, ev(core.Routed{Session: "s1", Event: core.TextChunk{At: now, Text: "earlier"}}),
		ev(core.Attached{At: now, Role: "dev", Session: "s1"}))
	if len(m.hub.Convs) != 1 {
		t.Fatalf("convs %+v", m.hub.Convs)
	}
	m = update(m, tea.PasteMsg{Content: "another"})
	ps := pastesOf(m, "dev")
	if len(ps) != 2 || ps[0].Text != "an email" || ps[1].ID != 2 || m.input.Value() != tok+"[pasted 1 line #2]" {
		t.Fatalf("pastes %+v input %q", ps, m.input.Value())
	}
}

// held opens a hub model that restores to the pane with card 1 selected,
// types keys while it says "connecting", and lets the roster and the
// board come two seconds later on the fake clock. It returns the model
// and the clock, which the test moves on.
func heldHub(t *testing.T, calls *[]call, clock *time.Time, cards []core.Card, held ...tea.KeyPressMsg) Model {
	t.Helper()
	roles := []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}
	saved := core.View{Hub: &core.HubView{Focus: "dev", Cursor: "dev"}, PaneFocus: true, Card: 1}
	m := New(callConn{calls: calls, clock: clock}).Restore(saved, "")
	m.clock = func() time.Time { return *clock }
	m = update(m, tea.WindowSizeMsg{Width: 140, Height: 30})
	for _, k := range held {
		m = update(m, k)
	}
	*clock = clock.Add(2 * time.Second)
	return update(m, ev(core.HubConnected{At: *clock}), ev(core.CardsLoaded{At: *clock, Rev: 2, Cards: cards, Pages: boardOnly(cards)}),
		ev(core.RosterUpdate{At: *clock, Roles: roles}))
}

// A key held while connecting is replayed with the time it was typed. The
// surface it puts up was never drawn then, so a live archive y a moment
// after the screen appears must not answer the question the held X asked.
func TestALiveYRightAfterTheScreenAppearsDoesNotAnswerAHeldX(t *testing.T) {
	clock := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	var calls []call
	m := heldHub(t, &calls, &clock, navCards(), key("X"))
	if m.app().Board.Confirm == 0 {
		t.Fatal("the held X did not ask the question")
	}
	clock = clock.Add(50 * time.Millisecond)
	if m = update(m, key("y")); len(calls) != 0 {
		t.Fatalf("a live y 50ms after the screen appeared archived: %+v", calls)
	}
	clock = clock.Add(core.ArmDelay)
	if m = update(m, key("y")); len(calls) != 1 || calls[0].option != "archive" {
		t.Fatalf("a live y once armed: %+v", calls)
	}
}

// The same for a button: held enter and tab put the focus on it, and a
// live x a moment after the screen appears presses nothing.
func TestALiveXRightAfterTheScreenAppearsDoesNotPressAHeldFocus(t *testing.T) {
	clock := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	var calls []call
	m := heldHub(t, &calls, &clock, []core.Card{tallButtons(t, 1, 0, 0)}, key("enter"), tea.KeyPressMsg{Code: tea.KeyTab})
	if c, _ := core.BoardCard(m.app().Board); !m.app().Board.Detail || core.BoardLine(m.app().Board, c) == 0 {
		t.Fatalf("the held keys did not focus the button: %+v", m.app().Board.Line)
	}
	clock = clock.Add(50 * time.Millisecond)
	if m = update(m, letter(' ')); len(calls) != 0 {
		t.Fatalf("a live x 50ms after the screen appeared pressed: %+v", calls)
	}
	clock = clock.Add(core.ArmDelay)
	if m = update(m, letter(' ')); len(calls) != 1 || calls[0].option != "press" {
		t.Fatalf("a live x once armed: %+v", calls)
	}
}

// Pasting the same text again opens its placeholder in the input box:
// the text takes its place, editable, with the cursor just after it, so
// typing goes on from there.
func TestPasteAgainShowsItInTheBox(t *testing.T) {
	now := time.Now()
	m := update(New(nopConn{}).Open("dev"), tea.WindowSizeMsg{Width: 120, Height: 30}, letter('i'),
		ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}),
		ev(core.Attached{At: now, Role: "dev", Session: "s1"}))
	m = typeText(m, "read ")
	m = update(m, tea.PasteMsg{Content: "one\ntwo\nthree"})
	m = typeText(m, " and ")
	m = update(m, tea.PasteMsg{Content: "four"})
	m = typeText(m, " now")
	if got := m.input.Value(); got != "read [pasted 3 lines #1] and [pasted 1 line #2] now" {
		t.Fatalf("input %q", got)
	}
	m = update(m, tea.PasteMsg{Content: "one\ntwo\nthree"})
	if got := m.input.Value(); got != "read one\ntwo\nthree and [pasted 1 line #2] now" {
		t.Fatalf("input %q", got)
	}
	if m.hub.Notice != core.PasteShownNote {
		t.Fatalf("notice %q", m.hub.Notice)
	}
	m = typeText(m, "!")
	if got := m.input.Value(); got != "read one\ntwo\nthree! and [pasted 1 line #2] now" {
		t.Fatalf("typing after the shown paste went to %q", got)
	}
	if ps := pastesOf(m, "dev"); len(ps) != 1 || ps[0].Text != "four" {
		t.Fatalf("pastes %+v", ps)
	}
}

// The cursor lands after the shown paste when the lines before it wrap
// in the box.
func TestPasteAgainCursorPastWrappedLines(t *testing.T) {
	now := time.Now()
	m := update(New(nopConn{}).Open("dev"), tea.WindowSizeMsg{Width: 80, Height: 24}, letter('i'),
		ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}),
		ev(core.Attached{At: now, Role: "dev", Session: "s1"}))
	long := strings.Repeat("word ", 60)
	m = typeText(m, long)
	m = update(m, tea.PasteMsg{Content: "a\nb"})
	m = typeText(m, " tail")
	m = update(m, tea.PasteMsg{Content: "a\nb"})
	m = typeText(m, "!")
	if got, want := m.input.Value(), long+"a\nb! tail"; got != want {
		t.Fatalf("input %q, want %q", got, want)
	}
}
