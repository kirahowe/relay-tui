package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
)

const long = "one\ntwo\nthree\nfour"

func typingInDev(t *testing.T, w, h int) Model {
	t.Helper()
	now := time.Now()
	return update(New(nopConn{}).Open("dev"), tea.WindowSizeMsg{Width: w, Height: h}, letter('i'),
		ev(core.HubConnected{At: now}), ev(core.RosterUpdate{At: now, Roles: restoreRoles}),
		ev(core.Attached{At: now, Role: "dev", Session: "s1"}))
}

var ctrlR = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}

// Pasting the same text again opens its placeholder in the input box:
// the text takes its place, editable, with the cursor just after it, so
// typing goes on from there.
func TestPasteAgainShowsItInTheBox(t *testing.T) {
	m := typingInDev(t, 120, 30)
	m = typeText(m, "read ")
	m = update(m, tea.PasteMsg{Content: long})
	m = typeText(m, " and ")
	m = update(m, tea.PasteMsg{Content: long + "\nfive"})
	m = typeText(m, " now")
	if got := m.input.Value(); got != "read [pasted 4 lines #1] and [pasted 5 lines #2] now" {
		t.Fatalf("input %q", got)
	}
	m = update(m, tea.PasteMsg{Content: long})
	if got := m.input.Value(); got != "read "+long+" and [pasted 5 lines #2] now" {
		t.Fatalf("input %q", got)
	}
	if m.hub.Notice != core.PasteShownNote {
		t.Fatalf("notice %q", m.hub.Notice)
	}
	m = typeText(m, "!")
	if got := m.input.Value(); got != "read "+long+"! and [pasted 5 lines #2] now" {
		t.Fatalf("typing after the shown paste went to %q", got)
	}
	if ps := pastesOf(m, "dev"); len(ps) != 1 || ps[0].Text != long+"\nfive" {
		t.Fatalf("pastes %+v", ps)
	}
}

// The cursor lands after the shown paste when the lines before it wrap
// in the box.
func TestPasteAgainCursorPastWrappedLines(t *testing.T) {
	m := typingInDev(t, 80, 24)
	words := strings.Repeat("word ", 60)
	m = typeText(m, words)
	m = update(m, tea.PasteMsg{Content: long})
	m = typeText(m, " tail")
	m = update(m, tea.PasteMsg{Content: long})
	m = typeText(m, "!")
	if got, want := m.input.Value(), words+long+"! tail"; got != want {
		t.Fatalf("input %q, want %q", got, want)
	}
}

// A short paste goes into the box as typed text.
func TestShortPasteIsTypedInTheBox(t *testing.T) {
	m := typingInDev(t, 120, 30)
	m = typeText(m, "see ")
	m = update(m, tea.PasteMsg{Content: "a\nb"})
	m = typeText(m, "!")
	if got := m.input.Value(); got != "see a\nb!" || len(pastesOf(m, "dev")) != 0 {
		t.Fatalf("input %q pastes %+v", got, pastesOf(m, "dev"))
	}
}

// ctrl+r shows the paste the cursor is by, else the nearest before it,
// and the cursor ends just after the text shown.
func TestCtrlRShowsThePasteByTheCursor(t *testing.T) {
	m := typingInDev(t, 120, 30)
	m = update(m, tea.PasteMsg{Content: long})
	m = typeText(m, " é ")
	m = update(m, tea.PasteMsg{Content: long + "\nfive"})
	m = typeText(m, " end")
	// The cursor at the end: the nearest before it is #2.
	m = update(m, ctrlR)
	if got := m.input.Value(); got != "[pasted 4 lines #1] é "+long+"\nfive end" {
		t.Fatalf("input %q", got)
	}
	m = typeText(m, "!")
	if got := m.input.Value(); got != "[pasted 4 lines #1] é "+long+"\nfive! end" {
		t.Fatalf("cursor not after the text: %q", got)
	}
	// Up to the first line, inside #1.
	for range 5 {
		m = update(m, tea.KeyPressMsg{Code: tea.KeyUp})
	}
	m = update(m, tea.KeyPressMsg{Code: tea.KeyHome}, tea.KeyPressMsg{Code: tea.KeyRight}, ctrlR)
	if got := m.input.Value(); got != long+" é "+long+"\nfive! end" || len(pastesOf(m, "dev")) != 0 {
		t.Fatalf("input %q pastes %+v", got, pastesOf(m, "dev"))
	}
	// None left: it says so.
	m = update(m, ctrlR)
	if m.hub.Notice != core.NoPasteNote {
		t.Fatalf("notice %q", m.hub.Notice)
	}
}
