package render

import (
	"fmt"
	"strings"
)

// The conversation panel, and the chat under a page, decide how much room
// each of their parts gets before anything is drawn. Each part says what it
// keeps whole and what it gives up, and the drawing code draws into the room
// it was given: nothing is cut after the fact. Both steps here are pure.
//
// Across the top border, the embedded-chat note is kept whole and the title
// is cut instead; the title is kept whole before the turn count and the
// "N more". Down the panel, what gives way first is the input block's
// padding, then the queue (cut to a count), then the notes, then the lines of
// the owner's reply, and last the draft's top rows. Under a page the page
// above keeps pageMinRows of content whatever the rest holds.

const (
	// pageMinRows is how many content rows the page keeps above the chat.
	pageMinRows = 8
	// padKeepRows is how many rows the part above the input must still have
	// with the input block's two padding rows added, or the padding is left
	// out: at the least size (80x24) there are not that many.
	padKeepRows = 18
	// miniTextLines is how many lines of the owner's latest reply show under
	// a page.
	miniTextLines = 2
)

// topPart is one part of the top border's right side. Must says it is kept
// whole whatever the title would like; the others are kept only while the
// whole title still fits, lowest Rank first. The parts are drawn in the order
// they are given.
type topPart struct {
	Text string
	Must bool
	Rank int
}

// topJoin is what sits between the parts of the top border's right side.
func topJoin() string { return styled(faint, " · ") }

// fitTop is the title and the right side of a top border width wide. The
// frame spends ten columns on corners, rules and spaces when it has a right
// side. The parts that must stay do, and the title is cut to what they leave;
// the others stay while the whole title still fits, and are dropped whole
// otherwise, never cut. With no room even for the title's first column the
// last must-part goes.
func fitTop(width int, title string, parts []topPart) (string, string) {
	tw := Method.StringWidth(title)
	if len(parts) == 0 {
		return title, ""
	}
	avail := width - 10
	sep := Method.StringWidth(topJoin())
	keep := make([]bool, len(parts))
	rw := 0
	widthWith := func(i int) int {
		if rw == 0 {
			return Method.StringWidth(parts[i].Text)
		}
		return rw + sep + Method.StringWidth(parts[i].Text)
	}
	minTitle := min(tw, 1)
	for i, p := range parts {
		if w := widthWith(i); p.Must && w+minTitle <= avail {
			keep[i], rw = true, w
		}
	}
	for rank := 0; rank <= maxRank(parts); rank++ {
		for i, p := range parts {
			if w := widthWith(i); !p.Must && p.Rank == rank && !keep[i] && w+tw <= avail {
				keep[i], rw = true, w
			}
		}
	}
	var out []string
	for i, p := range parts {
		if keep[i] {
			out = append(out, p.Text)
		}
	}
	if rw == 0 {
		return title, ""
	}
	return truncate(title, max(avail-rw, 0)), strings.Join(out, topJoin())
}

func maxRank(parts []topPart) int {
	m := 0
	for _, p := range parts {
		m = max(m, p.Rank)
	}
	return m
}

// bottomSpec is what wants room under the conversation or the page, as rows
// already drawn at the panel's width: the queued messages, the notes (a
// notice, what became of a press, a question), the owner's reply under a
// page with the line that says it is cut, and the input block without its
// padding. PadRow is the padding row, or "" when the terminal has no tint to
// draw it with.
type bottomSpec struct {
	Queue, Notes, Reply []string
	ReplyCut            string
	Input               []string
	PadRow              string
}

// planBottom is the rows under the conversation or the page, and the index of
// the first row of the input among them (-1 with no input). budget is how
// many rows they may take and above how many rows the part over them has
// with none: what is left of it for the padding. The input is kept before
// anything else, a tall draft giving up its top rows; then the owner's reply
// lines, the notes, the queue (cut to a count) and last, if nothing else is
// cut and what is above keeps padKeepRows, the input block's padding.
func planBottom(s bottomSpec, budget, above int) ([]string, int) {
	left := max(budget, 0)
	in := s.Input
	if len(in) > left {
		in = in[len(in)-left:]
	}
	left -= len(in)
	cut := len(in) < len(s.Input)

	reply := s.Reply
	if len(reply) > left {
		reply, cut = reply[len(reply)-left:], true
	}
	left -= len(reply)
	var replyCut []string
	if s.ReplyCut != "" && len(reply) > 0 && left > 0 {
		replyCut = []string{s.ReplyCut}
		left--
	}

	notes := s.Notes
	if len(notes) > left {
		notes, cut = notes[len(notes)-left:], true
	}
	left -= len(notes)

	queue := s.Queue
	if len(queue) > left {
		cut = true
		switch {
		case left <= 0:
			queue = nil
		default:
			more := len(queue) - (left - 1)
			queue = append(append([]string(nil), queue[:left-1]...), styled(faint, fmt.Sprintf("… %d more queued", more)))
		}
	}
	left -= len(queue)

	pad := s.PadRow != "" && len(in) > 0 && !cut && left >= 2
	if pad {
		n := len(queue) + len(replyCut) + len(reply) + len(notes) + len(in) + 2
		pad = above-n >= padKeepRows
	}
	// With the padding there is room for a plain blank row too, between
	// what is above and the input block, so the prompt doesn't sit right
	// under the reply (decision 12).
	gap := pad && left >= 3
	if gap {
		n := len(queue) + len(replyCut) + len(reply) + len(notes) + len(in) + 3
		gap = above-n >= padKeepRows
	}
	var rows []string
	rows = append(rows, queue...)
	rows = append(rows, notes...)
	rows = append(rows, replyCut...)
	rows = append(rows, reply...)
	at := -1
	if gap {
		rows = append(rows, "")
	}
	if pad {
		rows = append(rows, s.PadRow)
	}
	if len(in) > 0 {
		at = len(rows)
		rows = append(rows, in...)
	}
	if pad {
		rows = append(rows, s.PadRow)
	}
	return rows, at
}

// replyTail is the end of the owner's latest turn, as rows already drawn: the
// last miniTextLines rows that have text, in order, without the blank rows
// between paragraphs, and whether earlier text was left out.
func replyTail(rows []string) (tail []string, cut bool) {
	var text []string
	for _, r := range rows {
		if strings.TrimSpace(ansiPlain(r)) != "" {
			text = append(text, r)
		}
	}
	if len(text) > miniTextLines {
		return text[len(text)-miniTextLines:], true
	}
	return text, false
}
