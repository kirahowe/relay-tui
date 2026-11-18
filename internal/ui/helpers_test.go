package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/render"
)

// press is the key press Bubble Tea reports for a key it names so.
func press(t *testing.T, name string) tea.KeyPressMsg {
	t.Helper()
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "up": tea.KeyUp, "down": tea.KeyDown,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd, "space": tea.KeySpace,
		"tab": tea.KeyTab, "left": tea.KeyLeft, "right": tea.KeyRight}
	var k tea.KeyPressMsg
	mods, key, ok := strings.Cut(name, "+")
	if ok && len(key) > 0 {
		switch mods {
		case "ctrl":
			k.Mod = tea.ModCtrl
		case "shift":
			k.Mod = tea.ModShift
		case "alt":
			k.Mod = tea.ModAlt
		}
	} else {
		key = name
	}
	if c, ok := codes[key]; ok {
		k.Code = c
	} else {
		k.Code = []rune(key)[0]
		if k.Mod == 0 {
			k.Text = key
		}
	}
	if got := k.String(); got != name {
		t.Fatalf("press(%q) is %q", name, got)
	}
	return k
}

// digit says s is one of 1 to 9.
func digit(s string) bool { return len(s) == 1 && s[0] >= '1' && s[0] <= '9' }

// named is every key a help row names.
func named(rows []render.KeyHelp) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Keys...)
	}
	return out
}

// candidates is every key worth asking a classifier about: the named
// keys, every printable character, and ctrl and alt with a letter or a
// digit.
func candidates() []string {
	out := []string{"enter", "esc", "up", "down", "left", "right", "pgup", "pgdown", "home", "end", "space",
		"shift+enter", "ctrl+enter", "alt+enter"}
	for c := '!'; c <= '~'; c++ {
		out = append(out, string(c))
	}
	for c := 'a'; c <= 'z'; c++ {
		out = append(out, "ctrl+"+string(c), "alt+"+string(c))
	}
	for c := '0'; c <= '9'; c++ {
		out = append(out, "alt+"+string(c))
	}
	return append(out, "ctrl+/", "ctrl+_")
}

// alias is the key a help row names for k, when the row stands for a
// family: "1" for 1 to 9, "alt+1" for alt+1 to alt+9, and the newline
// keys some terminals send instead.
func alias(k string, rows []render.KeyHelp) string {
	if n, ok := strings.CutPrefix(k, "alt+"); ok && digit(n) {
		if slices.Contains(named(rows), "alt+1") {
			return "alt+1"
		}
		return "1"
	}
	if digit(k) {
		return "1"
	}
	switch k {
	case "ctrl+enter", "alt+enter":
		return "shift+enter"
	}
	return k
}
