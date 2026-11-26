package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
	"pgregory.net/rapid"
)

type nopConn struct{}

func (nopConn) Prompt(string, string)       {}
func (nopConn) Cancel(string)               {}
func (nopConn) Items(string)                {}
func (nopConn) Resolve(string, string)      {}
func (nopConn) Cards()                      {}
func (nopConn) Links()                      {}
func (nopConn) Link(string, bool)           {}
func (nopConn) CardOp(int64, core.CardOp)   {}
func (nopConn) Attach(string, string)       {}
func (nopConn) End(string)                  {}
func (nopConn) Seen(string, int)            {}
func (nopConn) AttachNew(string)            {}
func (nopConn) Threads()                    {}
func (nopConn) ReadThread(string)           {}
func (nopConn) ReopenThread(string)         {}
func (nopConn) DumpThread(string)           {}
func (nopConn) Ready()                      {}
func (nopConn) Reply(int64, string)         {}
func (nopConn) Undo(int64)                  {}
func (nopConn) Act(int64, int, string)      {}
func (nopConn) SetupScreen()                {}
func (nopConn) SetupAnswer(string, string)  {}
func (nopConn) SetupMulti(string, []string) {}
func (nopConn) SettingsScreen()             {}
func (nopConn) SettingsAnswer(string, any)  {}
func (nopConn) Shutdown()                   {}

func genKey(t *rapid.T) tea.KeyPressMsg {
	code := rapid.OneOf(
		rapid.SampledFrom([]rune{tea.KeyEnter, tea.KeyEscape, tea.KeyTab, tea.KeyBackspace, tea.KeyUp, 'j', 'c', 'd', 'm', '[', 0x1b, 0x07, 0}),
		rapid.Rune(),
	).Draw(t, "code")
	return tea.KeyPressMsg{
		Code: code,
		Mod:  tea.KeyMod(rapid.IntRange(0, 0xff).Draw(t, "mod")),
		Text: rapid.OneOf(rapid.String(), rapid.SampledFrom([]string{"", "\x1b[27;5;13~", "\x1b", "\r", "\x00", "a\tb"})).Draw(t, "text"),
	}
}

// P12: no key puts an escape or another control character into the
// input, every newline key gives Newline, and enter never does.
func TestKeysNeverLeakEscapes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		m := New(nopConn{})
		for range rapid.IntRange(1, 20).Draw(t, "keys") {
			k := genKey(t)
			if cmd, _ := core.Classify(core.KeysTyping, k.String()); cmd == core.CmdNewline && k.String() == "enter" {
				t.Fatalf("enter gave Newline")
			}
			next, _ := m.Update(k)
			m = next.(Model)
			for _, r := range m.input.Value() {
				if r == 0x1b || (r < 0x20 && r != '\n') || r == 0x7f {
					t.Fatalf("key %#v left %q in the input", k, m.input.Value())
				}
			}
		}
	})
	newline := []tea.KeyPressMsg{
		{Code: tea.KeyEnter, Mod: tea.ModShift},
		{Code: tea.KeyEnter, Mod: tea.ModCtrl},
		{Code: tea.KeyEnter, Mod: tea.ModAlt},
		{Code: 'j', Mod: tea.ModCtrl},
	}
	for _, k := range newline {
		if cmd, _ := core.Classify(core.KeysTyping, k.String()); cmd != core.CmdNewline {
			t.Errorf("%s gave %v, want a new line", k, cmd)
		}
	}
	if cmd, _ := core.Classify(core.KeysTyping, "enter"); cmd != core.CmdSend {
		t.Errorf("enter gave %v", cmd)
	}
}

// While a page's one-line editor is open, enter and esc never type, a
// typed key types its text, and a modified key types nothing.
func TestEditorKeys(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		k := genKey(t)
		a, text := core.ClassifyEditor(k.String(), typedText(k))
		switch k.String() {
		case "enter":
			if a != core.PaneEnter {
				t.Fatalf("enter gave %v", a)
			}
		case "esc":
			if a != core.PaneEsc {
				t.Fatalf("esc gave %v", a)
			}
		}
		if a == core.PaneChar && (text == "" || k.Mod&^tea.ModShift != 0) {
			t.Fatalf("key %q typed %q", k.String(), text)
		}
	})
	for _, k := range []tea.KeyPressMsg{{Code: 'x', Text: "x"}, {Code: 'X', Text: "X", Mod: tea.ModShift}, {Code: ' ', Text: " "}, {Code: 'h', Text: "h"}} {
		if a, text := core.ClassifyEditor(k.String(), typedText(k)); a != core.PaneChar || text != k.Text {
			t.Errorf("%q gave %v %q", k.String(), a, text)
		}
	}
}

// The ready view's list of links: L opens it, d drops in it, and its
// question takes y for yes and every other key for no.
func TestLinkKeys(t *testing.T) {
	if a, _ := core.ClassifyReady("L"); a != core.ReadyLinksKey {
		t.Errorf("L in the ready view gave %v", a)
	}
	if a, _ := core.ClassifyReady("d"); a != core.ReadyDismiss {
		t.Errorf("d in the ready view gave %v", a)
	}
	rapid.Check(t, func(t *rapid.T) {
		k := genKey(t)
		yes := k.String() == "y" || k.String() == "Y"
		if got := core.ClassifyReadyAsk(k.String()); (got == core.ReadyYes) != yes || (!yes && got != core.ReadyEsc) {
			t.Fatalf("key %q answered the question %v", k.String(), got)
		}
	})
}

// Esc and the next key, sent close together, reach Bubble Tea as one alt
// chord (relay#266): relay-tui reads an alt chord of a plain character as
// the two keys, and leaves alt+digit and the chat box's word keys alone.
func TestEscThenKeyReadsAnAltChordAsTwoKeys(t *testing.T) {
	alt := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModAlt} }
	got := EscThenKey(alt('h'), core.TypingNone)
	if len(got) != 2 || got[0].String() != "esc" || got[1].String() != "h" || got[1].Text != "h" {
		t.Fatalf("alt+h: %v", got)
	}
	for _, k := range []tea.KeyPressMsg{alt('1'), alt('9'), {Code: tea.KeyEnter, Mod: tea.ModAlt}, {Code: 'h'}, {Code: 'h', Mod: tea.ModCtrl}, alt(' ')} {
		if got := EscThenKey(k, core.TypingNone); len(got) != 1 || got[0] != k {
			t.Errorf("%q was split: %v", k.String(), got)
		}
	}
	if got := EscThenKey(alt('b'), core.TypingChat); len(got) != 1 {
		t.Errorf("alt+b while typing in the chat box was split")
	}
	if got := EscThenKey(alt('b'), core.TypingNone); len(got) != 2 {
		t.Errorf("alt+b while moving was not split")
	}
	rapid.Check(t, func(t *rapid.T) {
		k := genKey(t)
		keys := EscThenKey(k, rapid.SampledFrom([]core.TypingKind{core.TypingNone, core.TypingChat}).Draw(t, "typing"))
		switch len(keys) {
		case 1:
			if keys[0] != k {
				t.Fatalf("one key, not the same: %v", keys)
			}
		case 2:
			if keys[0].String() != "esc" || k.Mod&tea.ModAlt == 0 {
				t.Fatalf("split %q into %v", k.String(), keys)
			}
		default:
			t.Fatalf("%d keys", len(keys))
		}
	})
}

// On a page, Esc then h arriving as alt+h leaves the page as the two keys
// do.
func TestEscThenHOnAPageLeavesIt(t *testing.T) {
	var ops []core.CardOp
	a, b := formPage(t, &ops), formPage(t, &ops)
	a = update(a, key("esc"), key("h"))
	b = update(b, tea.KeyPressMsg{Code: 'h', Mod: tea.ModAlt})
	if a.hub.Place() != b.hub.Place() || b.hub.App.PaneFocus {
		t.Fatalf("esc h %+v, alt+h %+v pane %v", a.hub.Place(), b.hub.Place(), b.hub.App.PaneFocus)
	}
}

// An alt chord while typing in a page's text field or the ready view's reply
// is left alone: Esc there would throw away what was typed and the letter
// would run as a command (alt+b, alt+d, alt+f are word keys, and Option set
// as Meta sends alt+letter for every letter).
func TestAnAltChordNeverEndsTypingInAFieldOrReply(t *testing.T) {
	for _, kind := range []core.TypingKind{core.TypingField, core.TypingReply} {
		rapid.Check(t, func(t *rapid.T) {
			k := genKey(t)
			if got := EscThenKey(k, kind); len(got) != 1 || got[0] != k {
				t.Fatalf("typing kind %v: %q became %v", kind, k.String(), got)
			}
		})
	}
}

func TestAnAltChordInAFieldKeepsTheTextAndSendsNothing(t *testing.T) {
	var ops []core.CardOp
	m := formPage(t, &ops)
	m = update(m, key("j"), key("enter"))
	m = typeText(m, "Wellcome Trust")
	for _, r := range "bdfvhmx" {
		m = update(m, tea.KeyPressMsg{Code: r, Mod: tea.ModAlt})
		if in := typingOf(m); in.Kind != core.TypingField || m.hub.App.Board.Input == nil {
			t.Fatalf("alt+%c ended typing: %+v", r, in)
		}
	}
	if len(ops) != 0 {
		t.Fatalf("an alt chord sent %+v", ops)
	}
}

func TestAnAltChordInTheReplyDoesNotActOnTheNote(t *testing.T) {
	var acts []string
	m := update(noteModel(&acts), key("esc"), key("R"), key("enter"), key("a"))
	m = typeText(m, "ok")
	if typingOf(m).Kind != core.TypingReply {
		t.Fatalf("not typing a reply: %+v", typingOf(m))
	}
	for _, r := range "vd7" {
		m = update(m, tea.KeyPressMsg{Code: r, Mod: tea.ModAlt})
	}
	if len(acts) != 0 || typingOf(m).Kind != core.TypingReply || m.hub.Ready.Input == nil || m.hub.Ready.Input.Text != "ok" {
		t.Fatalf("acts %v typing %+v input %+v", acts, typingOf(m), m.hub.Ready.Input)
	}
}
