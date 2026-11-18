package ui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
)

// Caps is what the terminal told us about its keyboard.
type Caps struct {
	// Disambiguation means the kitty keyboard protocol is on, so
	// shift+enter reaches us as itself.
	Disambiguation bool
}

// printable says the key would type text: an unbound one says "i to
// type" rather than doing nothing without a word.
func printable(k tea.KeyPressMsg) bool { return k.Text != "" && k.Mod&^tea.ModShift == 0 }

// NewlineHint tells the user how to type a new line.
func NewlineHint(c Caps) string {
	if c.Disambiguation {
		return "shift+enter for a new line"
	}
	return "ctrl+j for a new line"
}

// EscThenKey is the keys a key press stands for. A terminal sends Esc and
// then the key to go with it so close together that Bubble Tea's reader
// cannot tell them from an alt chord (its timeout is its own, not a setting
// of ours), so Esc then h, the way out of a page, arrives as alt+h. The
// program binds no alt+letter, only alt+digit and alt+enter, so an alt chord
// of a plain character is Esc and then that character. While typing in the
// chat box, alt+b, alt+d and alt+f stay what the input makes of them (the
// word keys). In a page's text field or the ready view's reply an alt chord
// is never split: Esc there throws away what was typed and the letter would
// then run as a command, so Option+letter set as Meta (alt+b, alt+d, alt+f,
// alt+v) does nothing, as it always did. It is pure.
func EscThenKey(k tea.KeyPressMsg, typing core.TypingKind) []tea.KeyPressMsg {
	typingChat := typing == core.TypingChat
	if typing != core.TypingNone && !typingChat {
		return []tea.KeyPressMsg{k}
	}
	if k.Mod&^tea.ModShift != tea.ModAlt || k.Code == 0 || !unicode.IsPrint(k.Code) || k.Code == ' ' || (k.Code >= '0' && k.Code <= '9') {
		return []tea.KeyPressMsg{k}
	}
	if typingChat && (k.Code == 'b' || k.Code == 'd' || k.Code == 'f') {
		return []tea.KeyPressMsg{k}
	}
	text := string(k.Code)
	if k.Mod&tea.ModShift != 0 {
		text = string(unicode.ToUpper(k.Code))
	}
	return []tea.KeyPressMsg{{Code: tea.KeyEscape}, {Code: k.Code, Text: text, ShiftedCode: k.ShiftedCode, Mod: k.Mod & tea.ModShift}}
}
