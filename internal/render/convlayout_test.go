package render

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// fitTop keeps the parts that must stay whole, cuts the title to what they
// leave, and keeps the others only whole and only while the whole title fits.
func TestFitTopKeepsTheMustPartsWholeAndCutsTheTitle(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		width := rapid.IntRange(30, 140).Draw(rt, "width")
		title := rapid.StringMatching(`[A-Za-z ]{1,60}`).Draw(rt, "title")
		note := rapid.StringMatching(`[a-z ]{1,29}x`).Draw(rt, "note")
		parts := []topPart{{Text: note, Must: true}}
		if rapid.Bool().Draw(rt, "tag") {
			parts = append(parts, topPart{Text: "item · esc closes", Must: true})
		}
		turns, more := rapid.Bool().Draw(rt, "turns"), rapid.Bool().Draw(rt, "more")
		if turns {
			parts = append(parts, topPart{Text: "12 turns", Rank: 1})
		}
		if more {
			parts = append(parts, topPart{Text: "↓ 3 more"})
		}
		gotTitle, right := fitTop(width, title, parts)
		if Method.StringWidth(gotTitle)+Method.StringWidth(right)+10 > width && right != "" {
			rt.Fatalf("title %q and right %q do not fit %d", gotTitle, right, width)
		}
		if width >= 60 && !strings.Contains(right, note) {
			rt.Fatalf("the note %q is not whole in %q at %d (title %q)", note, right, width, gotTitle)
		}
		for _, p := range parts {
			if !p.Must && strings.Contains(right, p.Text[:3]) && !strings.Contains(right, p.Text) {
				rt.Fatalf("part %q is cut in %q", p.Text, right)
			}
			if !p.Must && strings.Contains(right, p.Text) && gotTitle != title {
				rt.Fatalf("part %q kept while the title is cut to %q", p.Text, gotTitle)
			}
		}
		if strings.Contains(right, "12 turns") && !strings.Contains(right, "↓ 3 more") && more {
			rt.Fatalf("the turn count was kept before the more: %q", right)
		}
	})
}

// The embedded-chat note stays whole whatever the role's title is, and while
// an item is open under a reply (relay#331, relay#338).
func TestTheEmbeddedNoteStaysWholeBesideALongTitleAndAnOpenItem(t *testing.T) {
	h := hubStep(hubFixture(), core.HubConnected{At: t0, KeepsKnown: true, Keeps: false})
	h.Roles = slices.Clone(h.Roles)
	h.Roles[0].Title = "Grant applications assistant for the foundation board"
	for _, w := range []int{80, 99, 160} {
		rows := column(screenRows(h, "", w, 24), w)
		if !strings.Contains(rows[1], EmbeddedNote) || !strings.HasPrefix(rows[1], "╭─ Grant") || !strings.HasSuffix(rows[1], "─╮") {
			t.Errorf("%d wide: the note is not whole beside a long title: %q", w, rows[1])
		}
		if w == 80 && !strings.Contains(rows[1], "…") {
			t.Errorf("%d wide: the title was not the part that was cut: %q", w, rows[1])
		}
	}
	// An item open under a reply keeps the note, and says how to close it
	// where the whole title fits beside it.
	g := openedItem(t, h)
	if !g.Focused().State.Pane.Detail {
		t.Fatal("the item did not open")
	}
	for _, w := range []int{80, 160} {
		rows := column(screenRows(g, "", w, 24), w)
		if !strings.Contains(rows[1], EmbeddedNote) {
			t.Errorf("%d wide: the open item dropped the note: %q", w, rows[1])
		}
	}
	if rows := column(screenRows(g, "", 160, 24), 160); !strings.Contains(rows[1], "item · esc closes") {
		t.Errorf("the open item does not say how to close it: %q", rows[1])
	}
}

// openedItem is h with the first item listed under its conversation's latest
// reply chosen and opened.
func openedItem(t testing.TB, h core.Hub) core.Hub {
	t.Helper()
	c := h.Focused()
	cp := *c
	cp.State.Pane.Local = []core.Item{{Title: "Notes", Text: "body"}}
	cp.State.Pane.OnItem, cp.State.Pane.Detail, cp.State.Pane.Sel = true, true, 0
	cp.State.Pane.SelKey = core.PaneItems(cp.State)[0].Key()
	h.Convs = slices.Clone(h.Convs)
	for i := range h.Convs {
		if h.Convs[i].Session == c.Session {
			h.Convs[i] = cp
		}
	}
	return h
}

// planBottom keeps the input, never takes more than its budget, cuts a long
// queue to a count, and shows the input block's padding only when nothing
// else is cut and the part above keeps padKeepRows.
func TestPlanBottomKeepsTheInputAndCutsTheQueueToACount(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		nq := rapid.IntRange(0, 30).Draw(rt, "queued")
		nn := rapid.IntRange(0, 4).Draw(rt, "notes")
		ni := rapid.IntRange(1, 10).Draw(rt, "input")
		budget := rapid.IntRange(1, 25).Draw(rt, "budget")
		above := rapid.IntRange(budget, 60).Draw(rt, "above")
		rows := func(prefix string, n int) []string {
			var out []string
			for i := 0; i < n; i++ {
				out = append(out, prefix)
			}
			return out
		}
		input := rows("in", ni)
		input[ni-1] = "LAST"
		spec := bottomSpec{Queue: rows("q", nq), Notes: rows("note", nn), Input: input}
		if rapid.Bool().Draw(rt, "tint") {
			spec.PadRow = "PAD"
		}
		got, at := planBottom(spec, budget, above)
		pad := strings.Count(strings.Join(got, "\n"), "PAD")
		if len(got) > budget && len(got)-pad > budget {
			rt.Fatalf("%d rows for a budget of %d", len(got), budget)
		}
		if at < 0 || at >= len(got) {
			rt.Fatalf("the input is at %d of %d rows", at, len(got))
		}
		last := at + min(ni, budget) - 1
		if got[last] != "LAST" {
			rt.Fatalf("the draft's last row is not the input's last: %v at %d", got, at)
		}
		if pad > 0 {
			if pad != 2 || got[at-1] != "PAD" || got[last+1] != "PAD" {
				rt.Fatalf("padding is not above and below the input: %v at %d", got, at)
			}
			if above-len(got) < padKeepRows {
				rt.Fatalf("padding with only %d rows left above of %d", above-len(got), padKeepRows)
			}
			if len(got) > budget {
				rt.Fatalf("padding took rows over the budget: %d > %d", len(got), budget)
			}
		}
		shown := 0
		for _, r := range got {
			if r == "q" {
				shown++
			}
		}
		var more int
		hasCount := false
		for _, r := range got {
			if n, err := fmt.Sscanf(ansi.Strip(r), "… %d more queued", &more); err == nil && n == 1 {
				hasCount = true
			}
		}
		switch {
		case nq == 0:
		case hasCount:
			if shown+more != nq {
				rt.Fatalf("%d shown and %d more, of %d queued: %v", shown, more, nq, got)
			}
		case shown != nq && !(shown == 0 && len(got)-pad == budget):
			rt.Fatalf("a cut queue has no count (%d of %d shown): %v", shown, nq, got)
		}
	})
}

func TestACutQueueSaysHowManyMoreThereAre(t *testing.T) {
	var q []string
	for i := 0; i < 12; i++ {
		q = append(q, "queued")
	}
	got, at := planBottom(bottomSpec{Queue: q, Input: []string{"in"}}, 5, 30)
	plain := ansi.Strip(strings.Join(got, "\n"))
	if len(got) != 5 || at != 4 || !strings.Contains(plain, "… 9 more queued") || strings.Count(plain, "queued") != 4 {
		t.Fatalf("%d rows at %d:\n%s", len(got), at, plain)
	}
}

// Under a page the page keeps pageMinRows of content however long the queue
// and the draft are, and the queue says how many were left out (relay#335).
func TestAPageKeepsItsContentRowsUnderALongQueueAndDraft(t *testing.T) {
	page := ownedGrants(t)
	rapid.Check(t, func(rt *rapid.T) {
		w := rapid.IntRange(80, 129).Draw(rt, "width") // the chat is under the page
		rows := rapid.IntRange(24, 40).Draw(rt, "rows")
		queued := rapid.IntRange(0, 40).Draw(rt, "queued")
		n := rapid.IntRange(1, max(rows/2-2, 1)).Draw(rt, "draft rows")
		h := page
		h.Convs = slices.Clone(h.Convs)
		c := h.Focused()
		for i := 0; i < queued; i++ {
			c.State.Queue = append(slices.Clone(c.State.Queue), core.Queued{Text: "later"})
		}
		if rapid.Bool().Draw(rt, "notice") {
			h.Notice = "something to say"
		}
		draft := strings.TrimSuffix(strings.Repeat("› w\n", n), "\n")
		lines := column(screenRows(h, draft, w, rows), w)
		top, chat := -1, -1
		for i, l := range lines {
			if strings.HasPrefix(l, "╭─ Grants") {
				top = i
			}
			if strings.HasPrefix(l, "╭─ Dev") {
				chat = i
			}
		}
		if top < 0 || chat < 0 {
			rt.Fatalf("no page or chat panel at %dx%d:\n%s", w, rows, strings.Join(lines, "\n"))
		}
		if content := chat - top - 2; content < pageMinRows {
			rt.Fatalf("the page has %d content rows at %dx%d with %d queued and %d draft rows:\n%s", content, w, rows, queued, n, strings.Join(lines, "\n"))
		}
	})
}

// Under a page that leaves no room beside it, the chat shows the latest
// exchange: your last message and the whole reply after it, when it fits in
// a third of the height (decision 13).
func TestTheChatUnderAPageShowsTheLatestExchange(t *testing.T) {
	got := ansi.Strip(strings.Join(column(screenRows(ownedGrants(t), "", 80, 40), 80), "\n"))
	for _, want := range []string{"add fields", "I added Submission URL.", "And Draft files.", "And a third thing to read."} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing:\n%s", want, got)
		}
	}
}

// Beside a page the chat is the owner's whole conversation, the full height
// of the main area, at the right of the page; the page keeps its own box.
func TestTheChatSitsBesideAPageWhereThereIsWidth(t *testing.T) {
	h := ownedGrants(t)
	for _, w := range []int{130, 160, 200} {
		if !ChatBeside(h, w) {
			t.Fatalf("%d wide: the chat is not beside the page", w)
		}
		rows := strings.Split(ansi.Strip(HubView(h, "", "", t0, w, 30).Content), "\n")
		head := rows[1]
		if !strings.Contains(head, "Grants") || !strings.Contains(head, "Dev") || strings.Index(head, "Dev") < strings.Index(head, "Grants") {
			t.Errorf("%d wide: the page and the chat are not side by side: %q", w, head)
		}
		joined := strings.Join(rows, "\n")
		for _, want := range []string{"What is on today?", "And a third thing to read."} {
			if !strings.Contains(joined, want) {
				t.Errorf("%d wide: %q missing from the chat:\n%s", w, want, joined)
			}
		}
	}
	if ChatBeside(h, 120) {
		t.Errorf("120 wide: beside, with no room for both")
	}
}

// The input block's padding is left out at 80x24, where every row counts,
// and comes back where the height allows (relay#337). It is a tinted blank
// row above and below the text, in a conversation and under a page.
func TestTheInputBlockIsPaddedWhereHeightAllows(t *testing.T) {
	SetTerminalColors(color.RGBA{0x1d, 0x1f, 0x23, 0xff}, color.RGBA{0xc8, 0xcc, 0xd4, 0xff})
	defer SetTerminalColors(nil, nil)
	padded := func(h core.Hub, w, rows int) bool {
		f := HubView(h, "", "", t0, w, rows)
		lines := strings.Split(f.Content, "\n")
		blankTint := func(i int) bool {
			main := string([]rune(ansi.Strip(lines[i]))[SidebarWidth(w):])
			return strings.Contains(lines[i], "48;2;") && strings.Trim(main, "│║ ") == ""
		}
		return blankTint(f.InputY-1) && blankTint(f.InputY+1)
	}
	// Under a page the chat is beside it here: under it, a third of the
	// height never leaves the room.
	for name, h := range map[string]core.Hub{"conversation": hubFixture(), "page": ownedGrants(t)} {
		w := map[string]int{"conversation": 100, "page": 160}[name]
		if padded(h, w, 24) {
			t.Errorf("%s: padded at 24 rows", name)
		}
		if !padded(h, w, 40) {
			t.Errorf("%s: not padded at 40 rows", name)
		}
	}
}

// A status has no lead of its own, so nothing needs to strip one.
func TestAStatusLineStartsWithItsFirstWord(t *testing.T) {
	for _, k := range []core.StatusKind{core.StatusIdle, core.StatusExited, core.StatusCancelling} {
		got := ansi.Strip(StatusText(core.StatusLine{Kind: k}, "", t0, 80))
		if strings.HasPrefix(got, " ") {
			t.Errorf("kind %v: %q starts with a space", k, got)
		}
	}
}
