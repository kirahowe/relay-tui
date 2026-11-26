package render

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

// What y and Y put on the clipboard. The terminal's own selection cannot
// reach the conversation, since relay-tui takes the mouse for the wheel,
// so these keys copy what the screen shows. A reply is copied as it is
// drawn, at a width that wraps nothing and with its styling taken off,
// never as the markdown source: the source can hold text the screen
// never draws (a link's title, a code block's info string), and spacing
// a reader of addresses skips, as in "https:" then a tab then "//",
// which the screen draws as a broken link. So what is pasted is what the
// operator could read where they copied it, links broken where the
// screen breaks them and relay's live links as their addresses.

// copyWidth is wide enough that no line of a reply wraps.
const copyWidth = 1 << 14

// replyAt is the index of the last reply with a line in the rows from
// top up to bottom, given the lines each entry is drawn on (entriesAt),
// or -1 when no reply has one.
func replyAt(es []core.Entry, spans []lineSpan, top, bottom int) int {
	at := -1
	for i, e := range es {
		if i < len(spans) && e.Kind == core.Agent && spans[i].from < spans[i].to && spans[i].from < bottom && spans[i].to > top {
			at = i
		}
	}
	return at
}

// Copied is the text y copies, for the reply that holds the entry at
// index reply of the conversation in focus (HubFrame.Reply), or Y, with
// all, the whole conversation: each message under who wrote it, the
// operator's as "You" and the role's under its name as drawn. A reply is
// everything the role wrote between two of the operator's messages, the
// text either side of its tool calls together, since the core keeps each
// paragraph as an entry of its own. It is empty when there is nothing to
// copy.
func Copied(h core.Hub, reply int, all bool) string {
	c := h.Focused()
	if c == nil {
		return ""
	}
	name := paneLine(h.Focus, true)
	if r := h.RoleByID(h.Focus); r != nil {
		name = roleName(*r)
	}
	es := namedCards(c.State.Entries, h.App.Board)
	var parts []string
	for _, t := range turns(es, h.App.Links) {
		if !all {
			if reply >= t.from && reply < t.to && es[reply].Kind == core.Agent {
				return t.reply
			}
			continue
		}
		if t.user != "" {
			parts = append(parts, "You:\n"+t.user)
		}
		if t.reply != "" {
			parts = append(parts, name+":\n"+t.reply)
		}
	}
	return strings.Join(parts, "\n\n")
}

// turn is one of the operator's messages and the reply to it, as copied:
// the entries from up to to.
type turn struct {
	from, to    int
	user, reply string
}

// turns cuts the entries at each of the operator's messages. Text before
// the first is a turn with no message of the operator's.
func turns(es []core.Entry, live core.Links) []turn {
	var out []turn
	var cur turn
	var replies []string
	flush := func(to int) {
		cur.to, cur.reply = to, strings.Join(replies, "\n\n")
		if to > cur.from {
			out = append(out, cur)
		}
	}
	for i, e := range es {
		switch e.Kind {
		case core.User:
			flush(i)
			cur, replies = turn{from: i, user: userText(e)}, nil
		case core.Agent:
			if t := replyText(e, live); t != "" {
				replies = append(replies, t)
			}
		}
	}
	flush(len(es))
	return out
}

// replyText is a reply's text as drawn, unwrapped and unstyled, with no
// blank lines at either end.
func replyText(e core.Entry, live core.Links) string {
	lines := entryAs(e, expand{}, live, copyWidth, time.Time{})
	for i, l := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(l), " ")
	}
	return strings.Trim(core.DropHidden(strings.Join(lines, "\n")), "\n")
}

// userText is the operator's own message as typed, with the characters
// nobody sees taken out and line ends as newlines.
func userText(e core.Entry) string {
	t := core.DropHidden(e.Text)
	t = strings.ReplaceAll(t, "\r\n", "\n")
	t = strings.ReplaceAll(t, "\r", "\n")
	return strings.Trim(t, "\n")
}
