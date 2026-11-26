package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A pasted block of text is the operator's own: what Kira pastes is hers,
// and relay cleans it on arrival. A short paste is typed into the prompt
// as it is. A longer one is held, the input shows a placeholder so it
// does not fill the box, and on send the placeholder is replaced by the
// text itself. Delete the placeholder and the paste is not sent. Paste
// the same text again while its placeholder is in the input, or press
// ctrl+r by it, and the placeholder opens up: the text itself takes its
// place, to read and edit like typed text.

// Paste is a block of pasted text held until its placeholder is sent.
type Paste struct {
	ID   int
	Text string
}

// Lines is how many lines the paste has.
func (p Paste) Lines() int { return pasteLines(p.Text) }

// Token is the placeholder the input shows for the paste. The id makes
// it unique, so deleting it from the input drops the paste.
func (p Paste) Token() string {
	n := p.Lines()
	unit := "lines"
	if n == 1 {
		unit = "line"
	}
	return fmt.Sprintf("[pasted %d %s #%d]", n, unit, p.ID)
}

// NormalizeLineBreaks makes every line break LF. Terminals send CR, CRLF
// or LF for a line break in a bracketed paste.
func NormalizeLineBreaks(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// A paste of at most shortPasteLines lines and shortPasteChars characters
// is short: it is typed in, not held.
const shortPasteLines, shortPasteChars = 3, 800

func shortPaste(text string) bool {
	return pasteLines(text) <= shortPasteLines && utf8.RuneCountInString(text) <= shortPasteChars
}

func pasteLines(text string) int {
	text = strings.TrimRight(NormalizeLineBreaks(text), "\n")
	return strings.Count(text, "\n") + 1
}

// Events and effects for pastes.
type (
	// Pasted is a bracketed paste into the input.
	Pasted struct {
		At   time.Time
		Text string
	}
	// RevealPaste is ctrl+r in the input: show a paste in full. Cursor is
	// where the cursor is in the input's text, in runes from the start.
	RevealPaste struct {
		At     time.Time
		Cursor int
	}
)

func (e Pasted) at() time.Time      { return e.At }
func (e RevealPaste) at() time.Time { return e.At }

// InsertInput asks the shell to insert text at the cursor of Role's
// input ("" against a single agent).
type InsertInput struct{ Role, Text string }

func (InsertInput) effect() {}

// ShowPaste asks the shell to put Text in place of Token, the first time
// it appears in Role's input ("" against a single agent), with the
// cursor just after it.
type ShowPaste struct{ Role, Token, Text string }

func (ShowPaste) effect() {}

// PasteAgainNote is what the status line says when text is pasted: how
// to see it.
const PasteAgainNote = "ctrl+r, or paste it again, shows it in full"

// NoPasteNote is what the status line says for ctrl+r with no paste held
// in the input.
const NoPasteNote = "no paste to show: ctrl+r shows a [pasted …] placeholder in full"

// PasteShownNote is what the status line says when a paste is shown.
const PasteShownNote = "the paste is shown in full"

// Message is a short word for the status line that goes by itself.
type Message struct {
	Text string
	At   time.Time
}

// MessageFor is how long a Message shows.
const MessageFor = 6 * time.Second

// paste holds text pasted into the draft, numbered after every paste the
// draft has had (numbers are never used twice).
func (d *Draft) paste(text string) Paste {
	d.Pastes = slices.Clone(d.Pastes)
	for _, q := range d.Pastes {
		d.NextPaste = max(d.NextPaste, q.ID)
	}
	d.NextPaste++
	p := Paste{ID: d.NextPaste, Text: NormalizeLineBreaks(text)}
	d.Pastes = append(d.Pastes, p)
	return p
}

// pasted is what a paste into the draft does: when the draft holds a
// paste of the same text whose placeholder is still in the input, that
// paste is shown in full; a short paste is typed in as it is; otherwise
// the text is held as a new paste. role is the input's role ("" against
// a single agent). The note is for the status line.
func (d *Draft) pasted(role, text string) (f Effect, note string) {
	text = NormalizeLineBreaks(text)
	for _, p := range d.Pastes {
		if p.Text == text && strings.Contains(d.Text, p.Token()) {
			return d.show(role, p), PasteShownNote
		}
	}
	if shortPaste(text) {
		return InsertInput{Role: role, Text: text}, ""
	}
	return InsertInput{Role: role, Text: d.paste(text).Token()}, PasteAgainNote
}

// reveal is ctrl+r in the draft's input with the cursor at cursor: the
// paste pasteAt picks is shown in full.
func (d *Draft) reveal(role string, cursor int) (f Effect, note string) {
	p, ok := pasteAt(d.Pastes, d.Text, cursor)
	if !ok {
		return nil, NoPasteNote
	}
	return d.show(role, p), PasteShownNote
}

// show is p shown in full: no longer held, since the shell puts its text
// in the input, which syncs back as the draft's text.
func (d *Draft) show(role string, p Paste) Effect {
	d.Pastes = slices.DeleteFunc(slices.Clone(d.Pastes), func(q Paste) bool { return q.ID == p.ID })
	return ShowPaste{Role: role, Token: p.Token(), Text: p.Text}
}

// pasteAt is the paste ctrl+r shows, with the cursor cursor runes into
// text: the one whose placeholder the cursor is in or just after, else
// the nearest before the cursor, else the first after it. A placeholder
// counts where it first appears in text, as ShowPaste replaces it there.
func pasteAt(ps []Paste, text string, cursor int) (Paste, bool) {
	var best Paste
	found := false
	bestStart, bestEnd := 0, 0
	for _, p := range ps {
		i := strings.Index(text, p.Token())
		if i < 0 {
			continue
		}
		start := utf8.RuneCountInString(text[:i])
		end := start + utf8.RuneCountInString(p.Token())
		if start <= cursor && cursor <= end {
			return p, true
		}
		better := !found
		switch {
		case found && end < cursor:
			better = bestEnd > cursor || end > bestEnd // before the cursor, and nearer
		case found:
			better = bestEnd > cursor && start < bestStart // after it, and first
		}
		if better {
			best, bestStart, bestEnd, found = p, start, end, true
		}
	}
	return best, found
}

// take removes from the draft, and gives back, the pastes text names: a
// message sent or queued carries its pastes with it.
func (d *Draft) take(text string) []Paste {
	took := referenced(d.Pastes, text)
	d.Pastes = slices.DeleteFunc(slices.Clone(d.Pastes), func(p Paste) bool {
		return slices.ContainsFunc(took, func(q Paste) bool { return q.ID == p.ID })
	})
	return took
}

// giveBack puts pastes a message carried back in the draft, with the text
// that names them (the shell puts the text in the input): numbers are
// the draft's own, so none clashes.
func (d *Draft) giveBack(ps []Paste) {
	d.Pastes = slices.Clone(d.Pastes)
	for _, p := range ps {
		if !slices.ContainsFunc(d.Pastes, func(q Paste) bool { return q.ID == p.ID }) {
			d.Pastes = append(d.Pastes, p)
		}
		d.NextPaste = max(d.NextPaste, p.ID)
	}
}

// Queued is a message submitted while the conversation could not take it
// yet: its text, and the pastes it names, which it carries until sent.
type Queued struct {
	Text   string
	Pastes []Paste
}

// joinQueued is queued messages as one: their texts, and all their
// pastes.
func joinQueued(qs []Queued) Queued {
	var texts []string
	var pastes []Paste
	for _, q := range qs {
		texts = append(texts, q.Text)
		pastes = append(pastes, q.Pastes...)
	}
	return Queued{Text: strings.Join(texts, "\n\n"), Pastes: pastes}
}

// resolve turns the text of a prompt into what is sent: each placeholder
// it still holds becomes the pasted text. Pastes whose placeholder was
// deleted are not sent.
func resolve(text string, pastes []Paste) string {
	if len(pastes) == 0 {
		return text
	}
	// One pass, so pasted text that happens to spell another placeholder
	// is not expanded again.
	pairs := make([]string, 0, 2*len(pastes))
	for _, p := range pastes {
		pairs = append(pairs, p.Token(), p.Text)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}
