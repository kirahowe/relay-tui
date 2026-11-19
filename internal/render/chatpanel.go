package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The chat under an open page is the page owner's whole conversation, your
// messages and its replies, with the input as the last thing in it, as a
// role's conversation has it. Beside the page it has the full height; under
// it, its size follows the latest exchange, up to a third of the height, and
// never whether you are typing, so the page above doesn't jump. Scrolling
// (shift+up, pgup, the wheel) scrolls it in place.

// chatParts is what the chat holds before it is fitted to a height: the
// conversation's rows, those of the latest exchange (your last message and
// what came after), what wants room under them, and how far it is scrolled.
type chatParts struct {
	lines, latest []string
	spec          bottomSpec
	scroll        int
}

// chatContent is the chat under the open page, drawn width wide (the inside
// of its box).
func chatContent(h core.Hub, input string, now time.Time, width int) chatParts {
	c := h.ConvOf(h.ChatRole())
	var s core.State
	if c != nil {
		s = c.State
	}
	surf := core.HubSurface(h)
	spec, _, _ := hubBottom(h, s, surf, input, now, width, chatName(h))
	p := chatParts{spec: spec}
	switch {
	case h.ChatRole() == "":
	case c == nil:
		p.lines = []string{styled(faint, truncate("No conversation with "+chatName(h)+" yet. Type to start one.", width))}
		p.latest = p.lines
	default:
		ex := expand{tools: s.Transcript.Tools, thinking: s.Transcript.Thinking}
		es := namedCards(s.Entries, h.App.Board)
		p.lines = entriesAs(nil, es, ex, h.App.Links, width, now)
		from := 0
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].Kind == core.User {
				from = i
				break
			}
		}
		p.latest = entriesAs(nil, es[from:], ex, h.App.Links, width, now)
		if c.Truncated {
			p.lines = append([]string{styled(faint|italic, truncate("— relay: earlier history is not shown —", width)), ""}, p.lines...)
		}
		p.scroll = s.Transcript.Scroll
	}
	return p
}

// stackedChatHeight is how tall the chat box under a page is, borders
// included, when the main area is mid rows: the latest exchange and what is
// under it, up to a third of mid but always the input and a row above it,
// and never so much that the page keeps fewer than pageMinRows. need is the
// rows the page needs for a question it shows, which it gets first.
func stackedChatHeight(p chatParts, mid, need int) int {
	under := len(p.spec.Queue) + len(p.spec.Notes) + len(p.spec.Input)
	// The notes (what became of a press, a notice) and the input always,
	// with a row above the input to set it off.
	least := len(p.spec.Notes) + len(p.spec.Input) + 3
	if len(p.spec.Input) == 0 {
		least = len(p.spec.Notes) + 2
	}
	want := len(p.latest) + under + 3
	h := max(min(want, max(mid/3, least)), 3)
	h = min(h, mid-2-max(pageMinRows, need)) // a tall draft gives up its top rows
	return max(min(h, mid), min(3, mid))
}

// chatDrawn is the chat fitted to its box: exactly height rows, the input's
// first row among them (-1 with none), how far it can scroll and how many
// rows a page key moves, and the top border's parts.
type chatDrawn struct {
	rows      []string
	inputAt   int
	max, page int
	title     string
	right     string
}

// drawChat fits the chat to height rows, width wide.
func drawChat(h core.Hub, p chatParts, width, height int) chatDrawn {
	budget := max(height-1, 1) // a row above the input, while the input fits
	if len(p.spec.Input) == 0 || len(p.spec.Input) >= height {
		budget = height
	}
	bottom, at := planBottom(p.spec, budget, height)
	room := max(height-len(bottom), 0)
	if height <= 0 {
		return chatDrawn{inputAt: -1, page: 1}
	}
	lines := p.lines
	mx := max(len(lines)-room, 0)
	sc := min(max(p.scroll, 0), mx)
	lines = lines[:len(lines)-sc]
	if len(lines) > room {
		lines = lines[len(lines)-room:]
	}
	rows := append(make([]string, room-len(lines)), lines...)
	for i := range rows {
		rows[i] = truncate(rows[i], width)
	}
	d := chatDrawn{rows: append(rows, bottom...), inputAt: -1, max: mx, page: max(room-1, 1)}
	if at >= 0 {
		d.inputAt = room + at
	}
	title := "Chat"
	if h.ChatRole() != "" {
		title = chatName(h)
	}
	var top []topPart
	if sc > 0 {
		top = append(top, topPart{Text: styled(faint, fmt.Sprintf("↓ %d more", sc))})
	}
	if n := embeddedNote(h); n != "" {
		top = append(top, topPart{Text: styled(bold, n), Must: true})
	}
	d.title, d.right = fitTop(width+4, title, top)
	return d
}

// chatRows is the chat's box, width wide (the box's) and height tall.
func chatBox(h core.Hub, d chatDrawn, foot string, width, height int) []string {
	focus := h.Place().Box == core.BoxChat
	return hubBox(boxTitle(d.title, focus), d.right, foot, d.rows, width, height, focus)
}

// pageWithChat lays out the main area for an open page, mid rows tall: the
// page and its chat, beside it where there is width, else under it.
func pageWithChat(h core.Hub, input, hint string, now time.Time, width, mid int, help []string) (HubFrame, []string) {
	mw, chw := hubColumns(h, width)
	box := h.Place().Box
	p := chatContent(h, input, now, framed(chw))
	if ChatBeside(h, width) {
		f := hubConv(h, input, hint, now, framed(mw), mid-2, help)
		d := drawChat(h, p, framed(chw), mid-2)
		pg := hubBox(boxTitle(f.title, box == core.BoxMain), f.right, "", strings.Split(f.Content, "\n"), mw, mid, box == core.BoxMain)
		ch := chatBox(h, d, f.foot, chw, mid)
		main := make([]string, mid)
		for i := range main {
			main[i] = pg[i] + sgr(0) + ch[i]
		}
		f.Max, f.Page = d.max, d.page
		f.Cursor = core.HubSurface(h).Kind == core.SurfaceInput && d.inputAt >= 0
		f.InputY = 1 + 1 + d.inputAt // the top bar, the chat's border
		f.InputX += mw
		return f, main
	}
	need := 0
	if h.App.PaneFocus {
		// A question on the page is read whole before a key can answer it,
		// so the page gets its rows first.
		var s core.State
		if c := h.Focused(); c != nil {
			s = c.State
		}
		need = paneNeed(withPressNames(h), s, now, framed(mw))
	}
	chatH := stackedChatHeight(p, mid, need)
	pageH := mid - chatH
	f := hubConv(h, input, hint, now, framed(mw), pageH-2, help)
	d := drawChat(h, p, framed(chw), chatH-2)
	main := hubBox(boxTitle(f.title, box == core.BoxMain), f.right, "", strings.Split(f.Content, "\n"), mw, pageH, box == core.BoxMain)
	main = append(main, chatBox(h, d, f.foot, chw, chatH)...)
	f.Max, f.Page = d.max, d.page
	f.Cursor = core.HubSurface(h).Kind == core.SurfaceInput && d.inputAt >= 0
	f.InputY = 1 + pageH + 1 + d.inputAt // the top bar, the page's box, the chat's border
	return f, main
}
