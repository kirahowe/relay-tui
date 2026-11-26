package core

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"
)

// long is a paste long enough to be held: four lines.
const long = "an email\nwith\nfour\nlines"

// A short paste, three lines and 800 characters at most, is typed in as
// it is: nothing is held and the status line says nothing. Past either
// bound it is held.
func TestHubShortPasteIsTypedIn(t *testing.T) {
	for _, text := range []string{"x", "one\ntwo\nthree", "one\r\ntwo\r\nthree\r\n", strings.Repeat("é", 800)} {
		h, fx := apply(t, loadedHub(t), KeyPressed{At: t0}, Pasted{At: t0, Text: text})
		want := InsertInput{Role: "dev", Text: NormalizeLineBreaks(text)}
		if got := effectsOf[InsertInput](fx); len(got) != 1 || got[0] != want || len(h.DraftOf("dev").Pastes) != 0 || h.Notice != "" {
			t.Fatalf("%q: effects %v pastes %+v notice %q", text, fx, h.DraftOf("dev").Pastes, h.Notice)
		}
	}
	for _, text := range []string{"1\n2\n3\n4", strings.Repeat("é", 801)} {
		h, fx := apply(t, loadedHub(t), Pasted{At: t0, Text: text})
		if tok, ok := insertText(fx); !ok || !strings.HasPrefix(tok, "[pasted ") || len(h.DraftOf("dev").Pastes) != 1 {
			t.Fatalf("%q: effects %v", text, fx)
		}
	}
}

// Pasting the same text again while its placeholder is in the input shows
// the paste in full: the shell puts the text in the placeholder's place,
// the paste is no longer held, and the status line says so. A different
// text, or the same text once its placeholder is gone, is a new paste.
func TestHubPasteAgainShowsIt(t *testing.T) {
	h := loadedHub(t)
	h, fx := apply(t, h, KeyPressed{At: t0}, Pasted{At: t0, Text: strings.ReplaceAll(long, "\n", "\r\n")})
	tok, _ := insertText(fx)
	if h.Notice != PasteAgainNote {
		t.Fatalf("notice %q", h.Notice)
	}
	h = SetDraftText(h, "dev", "read "+tok+" please")
	h, fx = apply(t, h, KeyPressed{At: t0}, Pasted{At: t0, Text: long})
	want := ShowPaste{Role: "dev", Token: tok, Text: long}
	if got := effectsOf[ShowPaste](fx); len(got) != 1 || got[0] != want || len(effectsOf[InsertInput](fx)) != 0 {
		t.Fatalf("effects %v", fx)
	}
	if len(h.DraftOf("dev").Pastes) != 0 || h.Notice != PasteShownNote {
		t.Fatalf("pastes %+v notice %q", h.DraftOf("dev").Pastes, h.Notice)
	}
	// The shell writes the text back; it sends as typed.
	h = SetDraftText(h, "dev", "read "+long+" please")
	_, fx = apply(t, h, Submit{At: t0, Text: "read " + long + " please"})
	if got := sentTexts(fx); len(got) != 1 || got[0] != "read "+long+" please" {
		t.Fatalf("sent %q", got)
	}

	// The placeholder deleted: the same text is a new paste.
	h = loadedHub(t)
	h, _ = apply(t, h, Pasted{At: t0, Text: long})
	h = SetDraftText(h, "dev", "")
	h, fx = apply(t, h, Pasted{At: t0, Text: long})
	if tok, ok := insertText(fx); !ok || tok != "[pasted 4 lines #2]" || len(effectsOf[ShowPaste](fx)) != 0 {
		t.Fatalf("effects %v", fx)
	}
	// Another text beside a held one: a new paste too.
	h = SetDraftText(h, "dev", "[pasted 4 lines #2]")
	_, fx = apply(t, h, Pasted{At: t0, Text: long + "\nmore"})
	if tok, ok := insertText(fx); !ok || tok != "[pasted 5 lines #3]" {
		t.Fatalf("effects %v", fx)
	}
}

// ctrl+r shows a paste in full, as pasting it again does; with no
// placeholder in the input it shows nothing and says why.
func TestHubRevealShowsAPaste(t *testing.T) {
	h, fx := apply(t, loadedHub(t), Pasted{At: t0, Text: long})
	tok, _ := insertText(fx)
	h = SetDraftText(h, "dev", "see "+tok)
	h, fx = apply(t, h, KeyPressed{At: t0}, RevealPaste{At: t0, Cursor: 0})
	if got := effectsOf[ShowPaste](fx); len(got) != 1 || got[0] != (ShowPaste{Role: "dev", Token: tok, Text: long}) || len(h.DraftOf("dev").Pastes) != 0 || h.Notice != PasteShownNote {
		t.Fatalf("effects %v pastes %+v notice %q", fx, h.DraftOf("dev").Pastes, h.Notice)
	}
	h = SetDraftText(h, "dev", "see "+long)
	h, fx = apply(t, h, KeyPressed{At: t0}, RevealPaste{At: t0, Cursor: 3})
	if len(fx) != 0 || h.Notice != NoPasteNote {
		t.Fatalf("effects %v notice %q", fx, h.Notice)
	}
	// Not while not typing.
	h, _ = apply(t, loadedHub(t), Pasted{At: t0, Text: long})
	h = SetDraftText(h, "dev", "[pasted 4 lines #1]")
	h, _ = apply(t, h, StopTyping{At: t0})
	if _, fx = apply(t, h, RevealPaste{At: t0}); len(fx) != 0 {
		t.Fatalf("effects %v", fx)
	}
}

// pasteAt picks the placeholder the cursor is in or just after, else the
// nearest before the cursor, else the first after it. The oracle here
// measures each placeholder's distance from the cursor on its own.
func TestPasteAtPicksTheNearest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		var ps []Paste
		var text strings.Builder
		for i := range rapid.IntRange(0, 5).Draw(t, "pastes") {
			text.WriteString(rapid.StringMatching(`[a-zé \n]{0,6}`).Draw(t, "gap"))
			p := Paste{ID: i + 1, Text: fmt.Sprint("paste ", i)}
			ps = append(ps, p)
			if rapid.Bool().Draw(t, "in the input") {
				text.WriteString(p.Token())
			}
		}
		text.WriteString(rapid.StringMatching(`[a-z ]{0,4}`).Draw(t, "tail"))
		s := text.String()
		cursor := rapid.IntRange(0, utf8.RuneCountInString(s)).Draw(t, "cursor")

		// The oracle: in or touching wins; then the least gap before;
		// then the least gap after.
		type cand struct {
			p          Paste
			class, gap int
		}
		var best *cand
		for _, p := range ps {
			i := strings.Index(s, p.Token())
			if i < 0 {
				continue
			}
			start := utf8.RuneCountInString(s[:i])
			end := start + utf8.RuneCountInString(p.Token())
			c := cand{p: p}
			switch {
			case cursor >= start && cursor <= end:
				c.class = 0
			case end < cursor:
				c.class, c.gap = 1, cursor-end
			default:
				c.class, c.gap = 2, start-cursor
			}
			if best == nil || c.class < best.class || c.class == best.class && c.gap < best.gap {
				best = &c
			}
		}
		got, ok := pasteAt(ps, s, cursor)
		switch {
		case best == nil && ok:
			t.Fatalf("picked %v with no placeholder in %q", got, s)
		case best != nil && (!ok || got.ID != best.p.ID):
			t.Fatalf("in %q at %d picked %v (%v), want %v", s, cursor, got, ok, best.p)
		}
	})
}
