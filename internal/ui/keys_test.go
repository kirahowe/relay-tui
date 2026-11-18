package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
	"pgregory.net/rapid"
)

type nopConn struct{}

func (nopConn) Prompt(string, string)     {}
func (nopConn) Cancel(string)             {}
func (nopConn) Items(string)              {}
func (nopConn) Resolve(string, string)    {}
func (nopConn) Cards()                    {}
func (nopConn) Links()                    {}
func (nopConn) Link(string, bool)         {}
func (nopConn) CardOp(int64, core.CardOp) {}
func (nopConn) Attach(string, string)     {}
func (nopConn) End(string)                {}
func (nopConn) Seen(string, int)          {}
func (nopConn) Ready()                    {}
func (nopConn) Reply(int64, string)       {}
func (nopConn) Undo(int64)                {}
func (nopConn) Act(int64, int, string)    {}
func (nopConn) Shutdown()                 {}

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
		m := New(nopConn{}, "")
		for range rapid.IntRange(1, 20).Draw(t, "keys") {
			k := genKey(t)
			if cls(k, false) == Newline && k.String() == "enter" {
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
		if a := cls(k, true); a != Newline {
			t.Errorf("%s gave %v, want Newline", k, a)
		}
	}
	if a := cls(tea.KeyPressMsg{Code: tea.KeyEnter}, false); a != Send {
		t.Errorf("enter gave %v", a)
	}
	if a := cls(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, false); a != PassThrough {
		t.Errorf("ctrl+d with text gave %v", a)
	}
}

// P13: every chunk fits the room and is not empty, and the chunks give
// back the lines.
func TestPrintChunks(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOf(rapid.SampledFrom([]string{"", "a", "bb", "世界", "\x1b[1mx\x1b[m"})).Draw(t, "lines")
		room := rapid.IntRange(-3, 30).Draw(t, "room")
		var back []string
		for _, c := range PrintChunks(lines, room) {
			if c == "" {
				t.Fatal("an empty chunk: Bubble Tea would drop it")
			}
			if n := strings.Count(c, "\n") + 1; n > max(room, 1) {
				t.Fatalf("chunk of %d lines for room %d", n, room)
			}
			if c == " " {
				c = ""
			}
			back = append(back, strings.Split(c, "\n")...)
		}
		if len(lines) == 0 && len(back) == 0 {
			return
		}
		if !reflect.DeepEqual(back, lines) {
			t.Fatalf("chunks give %q, want %q", back, lines)
		}
	})
}

// While the board's input is open, enter and esc never type, a typed key
// types its text, and a modified key types nothing.
func TestBoardInputKeys(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		k := genKey(t)
		a, text := ClassifyBoardInput(k)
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
		if a, text := ClassifyBoardInput(k); a != core.PaneChar || text != k.Text {
			t.Errorf("%q gave %v %q", k.String(), a, text)
		}
	}
	if ClassifyBoard(tea.KeyPressMsg{Code: ' ', Text: " "}) != core.PaneMark || ClassifyBoard(tea.KeyPressMsg{Code: 'x', Text: "x"}) != core.PaneOther || ClassifyPane(tea.KeyPressMsg{Code: 'b', Text: "b"}) != core.PaneBoard {
		t.Error("board keys")
	}
}

// cls is what Classify says a key does, without the role index.
func cls(k tea.KeyPressMsg, empty bool) Action {
	a, _ := Classify(k, empty)
	return a
}

// The keys of the list of links: L opens it on the board and in the
// ready view, d drops in it, and its question takes y for yes and every
// other key for no.
func TestLinkKeys(t *testing.T) {
	if ClassifyBoard(tea.KeyPressMsg{Code: 'L', Text: "L", Mod: tea.ModShift}) != core.PaneLinks || ClassifyBoard(tea.KeyPressMsg{Code: 'd', Text: "d"}) != core.PaneDrop {
		t.Error("the board's L and d")
	}
	// Lower-case l is still the next tracker column.
	if ClassifyBoard(tea.KeyPressMsg{Code: 'l', Text: "l"}) != core.PaneRight {
		t.Error("l on the board")
	}
	if a, _ := ClassifyReady(tea.KeyPressMsg{Code: 'L', Text: "L", Mod: tea.ModShift}); a != core.ReadyLinksKey {
		t.Errorf("L in the ready view gave %v", a)
	}
	if a, _ := ClassifyReady(tea.KeyPressMsg{Code: 'd', Text: "d"}); a != core.ReadyDismiss {
		t.Errorf("d in the ready view gave %v", a)
	}
	rapid.Check(t, func(t *rapid.T) {
		k := genKey(t)
		yes := k.String() == "y" || k.String() == "Y"
		if got := ClassifyReadyAsk(k); (got == core.ReadyYes) != yes || (!yes && got != core.ReadyEsc) {
			t.Fatalf("key %q answered the question %v", k.String(), got)
		}
	})
}
