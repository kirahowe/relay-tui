package render

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// ownedGrants is the Grants page, open, with Dev as its owner, and Dev's
// latest reply three paragraphs long.
func ownedGrants(t testing.TB) core.Hub {
	t.Helper()
	h := openGrants(pagesHubFixture(t, "Grants"))
	pages := h.App.Board.Pages
	for i := range pages {
		if pages[i].ID == "page-40" {
			pages[i].Owner = "dev"
		}
	}
	return hubStep(h, core.CardsChanged{At: t0, Rev: 101, HasPages: true, Pages: pages},
		core.Routed{Session: "s1", Event: core.UserChunk{At: t0, Text: "add fields"}},
		core.Routed{Session: "s1", Event: core.TextChunk{At: t0, Text: "I added Submission URL.\n\nAnd Draft files.\n\nAnd a third thing to read."}})
}

func screenRows(h core.Hub, input string, w, rows int) []string {
	return strings.Split(ansi.Strip(HubView(h, input, "ctrl+j for a new line", t0, w, rows).Content), "\n")
}

// column is each row from the main area's left edge to the right.
func column(rows []string, w int) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		rs := []rune(r)
		from := min(SidebarWidth(w), len(rs))
		out[i] = lightRules(string(rs[from:]))
	}
	return out
}

// lightRules draws the focused box's double rules as light ones, for tests
// of where things sit that don't care which box has the keys.
func lightRules(s string) string { return strings.NewReplacer("═", "─", "║", "│").Replace(s) }

// A role's conversation is one box: no Chat panel, the input is the last
// thing inside it, and the hints are in its bottom border.
func TestARolesConversationHasNoChatBoxAndTheHintsAreInItsBorder(t *testing.T) {
	for _, w := range []int{80, 99, 160} {
		rows := column(screenRows(hubFixture(), strings.Repeat(" ", HubInputWidth(hubFixture(), w)), w, 24), w)
		body := rows[1:23]                                             // between the top bar and the mode line
		if n := strings.Count(strings.Join(body, "\n"), "╭"); n != 2 { // the panel and the user's box
			t.Errorf("%d wide: %d boxes in the main area:\n%s", w, n, strings.Join(body, "\n"))
		}
		if strings.Contains(strings.Join(rows, "\n"), "Chat") {
			t.Errorf("%d wide: a Chat title:\n%s", w, strings.Join(rows, "\n"))
		}
		last := body[len(body)-1]
		if !strings.HasPrefix(last, "╰─ ready · ctrl+j for a new line · ? keys") || !strings.HasSuffix(last, "╯") {
			t.Errorf("%d wide: the hints are not in the bottom border: %q", w, last)
		}
		input := body[len(body)-2]
		if !strings.HasPrefix(input, "│  › ") || !strings.HasSuffix(input, " │") {
			t.Errorf("%d wide: the input is not the last row inside the panel: %q", w, input)
		}
		if above := strings.Join(body[:len(body)-2], "\n"); !strings.Contains(above, "Two meetings") || !strings.Contains(above, "What is on today?") {
			t.Errorf("%d wide: the conversation is not above the input:\n%s", w, above)
		}
		if strings.Contains(strings.Join(body[:len(body)-1], "\n"), "ready ·") {
			t.Errorf("%d wide: the hints are also inside the panel", w)
		}
	}
}

// The input is drawn in the tinted block a sent message has.
func TestTheInputIsTheTintedBlockASentMessageHas(t *testing.T) {
	SetTerminalColors(color.RGBA{0x1d, 0x1f, 0x23, 0xff}, color.RGBA{0xc8, 0xcc, 0xd4, 0xff})
	defer SetTerminalColors(nil, nil)
	h := hubFixture()
	f := HubView(h, strings.Repeat(" ", HubInputWidth(h, 100)), "", t0, 100, 24)
	rows := strings.Split(f.Content, "\n")
	input := rows[f.InputY]
	user := ""
	for _, r := range rows {
		if strings.Contains(ansi.Strip(r), "› What is on today?") {
			user = r
		}
	}
	tintOf := func(r string) string {
		i := strings.Index(r, "48;2;")
		if i < 0 {
			return ""
		}
		j := strings.Index(r[i:], "m")
		return r[i : i+j]
	}
	if tintOf(input) == "" || tintOf(input) != tintOf(user) {
		t.Errorf("the input's tint %q is not the sent message's %q:\ninput %q\nuser  %q", tintOf(input), tintOf(user), input, user)
	}
}

// The embedded-chat note is on the top border's right side, never in the
// reply area.
func TestTheEmbeddedNoteIsInTheTopBorder(t *testing.T) {
	h := hubStep(hubFixture(), core.HubConnected{At: t0, KeepsKnown: true, Keeps: false})
	for _, w := range []int{80, 99} {
		rows := column(screenRows(h, "", w, 24), w)
		if !strings.Contains(rows[1], EmbeddedNote) || !strings.HasPrefix(rows[1], "╭─ Dev ") || !strings.HasSuffix(rows[1], "─╮") {
			t.Errorf("%d wide: the note is not on the top border: %q", w, rows[1])
		}
		if rest := strings.Join(rows[2:], "\n"); strings.Contains(rest, EmbeddedNote) {
			t.Errorf("%d wide: the note is in the reply area:\n%s", w, rest)
		}
	}
}

// The cursor is on the first column of the text of the row it is drawn
// at, however many rows the draft has, and the input grows upward: the
// last row is always the one on the bottom.
func TestTheCursorFollowsAGrowingInput(t *testing.T) {
	h := hubFixture()
	for n := 1; n <= 6; n++ {
		var rows []string
		for i := 0; i < n; i++ {
			lead := "  "
			if i == 0 {
				lead = "› "
			}
			rows = append(rows, lead+string(rune('a'+i))+"Q")
		}
		f := HubView(h, strings.Join(rows, "\n"), "", t0, 100, 24)
		lines := strings.Split(ansi.Strip(f.Content), "\n")
		for i := 0; i < n; i++ {
			row := []rune(lines[f.InputY+i])
			if row[f.InputX] != '›' && i == 0 || row[f.InputX+2] != rune('a'+i) {
				t.Errorf("%d rows: row %d at %d,%d: %q", n, i, f.InputX, f.InputY+i, lines[f.InputY+i])
			}
		}
		if bottom := lines[f.InputY+n-1+1]; !strings.HasPrefix(lightRules(string([]rune(bottom)[SidebarWidth(100):])), "╰─") {
			t.Errorf("%d rows: the last input row is not on the bottom: %q", n, bottom)
		}
	}
}

// Under a page the chat is a small box titled with the owner's name: up to
// two lines of the reply, then the input. Its size is the same typing or
// not, and so is the page above it.
func TestTheChatUnderAPageKeepsItsSizeWhetherOrNotItIsTyped(t *testing.T) {
	still := ownedGrants(t)
	typing := hubStep(still, core.Type{At: t0})
	for _, w := range []int{80, 120} {
		in := strings.Repeat(" ", HubInputWidth(still, w))
		a, b := column(screenRows(still, in, w, 24), w), column(screenRows(typing, in, w, 24), w)
		top := func(rows []string) int {
			for i, r := range rows {
				if strings.HasPrefix(r, "╭─ Dev ") {
					return i
				}
			}
			return -1
		}
		if top(a) < 0 || top(a) != top(b) {
			t.Fatalf("%d wide: the chat box starts at %d, then %d:\n%s", w, top(a), top(b), strings.Join(a, "\n"))
		}
		for i := 0; i < top(a); i++ {
			if a[i] != b[i] {
				t.Errorf("%d wide: the page changed at row %d: %q then %q", w, i, a[i], b[i])
			}
		}
		chat := a[top(a) : len(a)-1]
		joined := strings.Join(chat, "\n")
		if !strings.Contains(joined, "… pgup opens the whole conversation") || !strings.Contains(joined, "And a third thing to read.") {
			t.Errorf("%d wide: the cut reply is not marked:\n%s", w, joined)
		}
		if strings.Contains(joined, "Submission URL") {
			t.Errorf("%d wide: more than two lines of the reply:\n%s", w, joined)
		}
		if in := chat[len(chat)-2]; !strings.HasPrefix(in, "│  › ") {
			t.Errorf("%d wide: the input is not the last row of the box: %q", w, in)
		}
	}
}

// The chat under a page draws faint when the keys are not typing in it.
func TestTheChatUnderAPageIsFaintUntilItIsTypedIn(t *testing.T) {
	still := ownedGrants(t)
	typing := hubStep(still, core.Type{At: t0})
	if raw := HubView(still, "", "", t0, 100, 30).Content; !strings.Contains(raw, "\x1b[0;2m›") || strings.Contains(raw, "\x1b[0;36m›") {
		t.Errorf("not faint when not typing: %q", raw)
	}
	if raw := HubView(typing, "", "", t0, 100, 30).Content; !strings.Contains(raw, "\x1b[0;36m›") {
		t.Errorf("not in the accent colour when typing: %q", raw)
	}
}

// At 80x24 and up the input and at least one row of what is above it show,
// whatever the draft's length, in a conversation and under a page.
func TestTheInputAndARowOfTheConversationAlwaysShow(t *testing.T) {
	conv, page := hubFixture(), ownedGrants(t)
	rapid.Check(t, func(rt *rapid.T) {
		w := rapid.IntRange(80, 140).Draw(rt, "width")
		rows := rapid.IntRange(24, 40).Draw(rt, "rows")
		n := rapid.IntRange(1, max(rows/2-2, 1)).Draw(rt, "draft rows") // the text area is at most this tall (ui.MaxHeight)
		h := rapid.SampledFrom([]core.Hub{conv, page}).Draw(rt, "view")
		// Queued messages and a notice sit above the input and can fill the
		// screen: s.Queue has no cap.
		h.Convs = slices.Clone(h.Convs)
		c := h.Focused()
		queued := rapid.IntRange(0, 30).Draw(rt, "queued")
		for i := queued; i > 0; i-- {
			c.State.Queue = append(slices.Clone(c.State.Queue), core.Queued{Text: "later"})
		}
		if rapid.Bool().Draw(rt, "notice") {
			h.Notice = "something to say"
		}
		var draft []string
		for i := 0; i < n; i++ {
			lead := "  "
			if i == 0 {
				lead = "› "
			}
			draft = append(draft, lead+"w"+strings.Repeat("x", i%5))
		}
		draft[n-1] += "ZZ"
		f := HubView(h, strings.Join(draft, "\n"), "hint", t0, w, rows)
		lines := strings.Split(ansi.Strip(f.Content), "\n")
		if len(lines) != rows {
			rt.Fatalf("%d rows for %d", len(lines), rows)
		}
		for i, l := range lines {
			if Width(l) > w {
				rt.Fatalf("row %d is %d wide", i, Width(l))
			}
		}
		all := strings.Join(lines, "\n")
		if f.InputY < 0 || f.InputY >= len(lines) || !strings.Contains(lines[f.InputY], "› w") {
			rt.Fatalf("the cursor row %d is not the draft's first row at %dx%d with %d rows:\n%s", f.InputY, w, rows, n, all)
		}
		if !strings.Contains(all, "ZZ") {
			rt.Fatalf("the input is not on screen at %dx%d with %d rows:\n%s", w, rows, n, all)
		}
		if h.App.Board.OpenPage() == nil && !strings.Contains(all, "Two meetings") && !strings.Contains(all, "What is on today?") {
			rt.Fatalf("no row of the conversation at %dx%d with %d rows:\n%s", w, rows, n, all)
		}
		// Under a page a long queue can still take the page's rows; that is
		// filed apart, and the input and the cursor row hold regardless.
		if h.App.Board.OpenPage() != nil && queued == 0 && !strings.Contains(all, "For Saturday") {
			rt.Fatalf("no row of the page at %dx%d with %d rows:\n%s", w, rows, n, all)
		}
	})
}
