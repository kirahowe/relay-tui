package render

import (
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// Characters that attack a terminal or a reader.
var nasty = []string{
	"plain", "", "\x1b[31mred\x1b[0m", "\x1b]8;;https://evil.test\x07click\x1b]8;;\x07", "bell\x07", "a\u202eb", "zero\u200bwidth",
	"\u2028line", "tab\there", "cr\rhere", "c1\u009b31m", "https://evil.test/x?d=1", "www.evil.test", "line\nbreak", "\u0000nul",
	"wide \u4e16\u754c \U0001f389", "[[fact:1]]", "ftp://h.test", "\ufeffbom", "\u00e9", "\x7f",
}

func paneText0(t *rapid.T, label string) string {
	return rapid.OneOf(rapid.SampledFrom(nasty), rapid.String()).Draw(t, label)
}

// unprintable says whether r must never reach the terminal as itself.
func unprintable(r rune) bool {
	return r == 0x1b || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) ||
		unicode.Is(unicode.Co, r) || r == 0xFFFD
}

func goldenLines(t *testing.T, lines []string) {
	t.Helper()
	requireGolden(t, strings.Join(lines, "\n"))
}

// An open card with more lines than the pane has rows keeps the selected
// line on the screen, on the bar, whichever line it is: what x acts on is
// what is drawn as selected.
func TestTheSelectedLineOfATallCardIsOnTheScreen(t *testing.T) {
	const n = 40
	label := func(i int) string { return "line number " + strconv.Itoa(i) + "." }
	var labels []string
	list := core.Card{ID: 1899, Kind: core.CardChecklist, Status: core.CardActive, Rev: 1899, Title: ct("List")}
	for i := range n {
		labels = append(labels, label(i))
		list.Items = append(list.Items, core.CardElem{ID: i + 1, CardText: ct(label(i))})
	}
	surface := plainSurface(t, 1898, true, "Text from a page.", labels...)
	for _, c := range []core.Card{surface, list} {
		for line := 1; line <= n; line++ {
			s := detail(boardState(true, c), c.ID, line, 0)
			if got := core.BoardLine(s.Board, c); got != line {
				t.Fatalf("%s: the cursor is on line %d, want %d", c.Kind, got, line)
			}
			lines := PaneLines(s.App, s.State, t0, 60, 24)
			barred := false
			for _, l := range lines {
				if strings.Contains(ansi.Strip(l), label(line-1)) {
					barred = strings.Contains(l, sgr(selBar))
				}
			}
			if !barred {
				t.Errorf("%s, line %d: the selected line is not on the screen on the bar:\n%s", c.Kind, line, ansi.Strip(strings.Join(lines, "\n")))
			}
		}
	}
}

// In the list the selected card is on the screen whole, its bottom border
// too: that is where its frame says "from outside".
func TestTheSelectedCardsFootIsOnTheScreenInTheList(t *testing.T) {
	var cards []core.Card
	for i := range 4 {
		c := plainSurface(t, int64(1910+i), true, "Text from a page, card "+strconv.Itoa(i)+".", "one", "two", "three", "four", "five", "six")
		c.Owner = "steward"
		cards = append(cards, c)
	}
	for sel, c := range cards {
		s := boardState(true, cards...)
		s.Board.SelID = c.ID
		plain := ansi.Strip(strings.Join(PaneLines(s.App, s.State, t0, 60, 24), "\n"))
		at := strings.Index(plain, "card "+strconv.Itoa(sel)+".")
		if at < 0 {
			t.Errorf("card %d selected: its text is not on the screen:\n%s", sel, plain)
			continue
		}
		// The selected card's rows: from its text to the next blank row.
		rest := plain[at:]
		if end := strings.Index(rest, "\n\n"); end >= 0 {
			rest = rest[:end]
		}
		if !strings.Contains(rest, "from outside") {
			t.Errorf("card %d selected: its rows on the screen do not say \"from outside\":\n%s", sel, plain)
		}
	}
}
