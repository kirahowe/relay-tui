package render

import (
	"strconv"
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// relay's first run is drawn in relay's own frame: the box with the keys
// (double rules, rounded corners, the accent colour), titled "relay · first
// run", under the top bar's "◆ relay". It is drawn only while the agent
// says it is asking its first-run questions, which is before there is a hub:
// no role, page or card exists then, so nothing a role wrote can be on
// this screen, and the sidebar that every role-built page sits beside is
// not there. The words are relay's, drawn as they come.

// SetupFrame is the first-run screen. When Cursor is set, the cursor goes at
// CursorX, CursorY.
type SetupFrame struct {
	Content          string
	Cursor           bool
	CursorX, CursorY int
}

// setupRoom is the height the first-run box is centred for: the tallest a
// question's box usually is.
const setupRoom = 16

// setupWidth is how wide the first-run box is at screen width width.
func setupWidth(width int) int { return min(max(width-2, 1), 72) }

// dots is a secret as it is drawn: a dot for each character, never the
// character, and never more than room.
func dots(n, room int) string {
	return strings.Repeat("•", max(min(n, room), 0))
}

// SetupView draws the first-run screen s at width, height rows.
func SetupView(s core.Setup, now time.Time, width, height int) SetupFrame {
	height = max(height, 2)
	bw := setupWidth(width)
	inner := framed(bw)
	sc := s.Screen

	var body []string
	add := func(rows ...string) { body = append(body, rows...) }
	say := func(st style, text string) {
		for _, l := range wrap(sanitize(text), inner) {
			add(styled(st, l))
		}
	}

	curRow, curCol := -1, 0
	add("")
	switch {
	case !s.Loaded && s.Err == "":
		add(styled(faint, "waiting for relay…"))
	case !s.Loaded:
		say(bold, "! "+s.Err)
	default:
		say(bold, sc.Title)
		if sc.Of > 1 {
			add(styled(faint, "question "+strconv.Itoa(sc.N)+" of "+strconv.Itoa(sc.Of)))
		}
		add("")
		for i, l := range sc.Lines {
			if i > 0 {
				add("")
			}
			say(0, l)
		}
		if len(sc.Lines) > 0 {
			add("")
		}
		switch sc.Ask {
		case core.AskSecret:
			lead := oneLine(sc.Label) + ": "
			shown := dots(len([]rune(s.Typed)), max(inner-Width(lead)-1, 1))
			add(styled(bold, lead) + shown)
			curRow, curCol = len(body)-1, Width(lead)+Width(shown)
		case core.AskText:
			lead := oneLine(sc.Label) + ": "
			shown := truncate(oneLine(s.Typed), max(inner-Width(lead)-1, 1))
			row := styled(bold, lead) + shown
			if s.Typed == "" && sc.Suggestion != "" {
				row += styled(faint, truncate(oneLine(sc.Suggestion), max(inner-Width(lead)-1, 1)))
			}
			add(row)
			curRow, curCol = len(body)-1, Width(lead)+Width(shown)
		case core.AskChoice:
			for i, o := range sc.Options {
				mark, label := "( )", oneLine(o.Label)
				if i == s.Pick {
					mark = styled(accent, "(•)")
					label = styled(bold, label)
				}
				lead := "  "
				if i == s.Pick {
					lead = styled(accent, "› ")
				}
				add(lead + mark + " " + label)
			}
		}
		if sc.Problem != "" && !s.Sending {
			add("")
			say(bold, "! "+sc.Problem)
		}
		if s.Sending {
			add("")
			add(styled(faint, "working…"))
		}
		if s.Err != "" {
			add("")
			say(bold, "! "+s.Err)
		}
	}
	add("")

	// The box is as tall as its words, and sits in the middle of the screen.
	rows := max(height-2, 2) // the top bar and the hints take two
	// It starts at the same row on every question, so the box does not jump as
	// the questions change.
	top := max((rows-setupRoom)/2, 0)
	bh := min(len(body)+2, rows-top)
	if len(body) > bh-2 {
		body = body[:max(bh-2, 0)]
	}
	left := max((width-bw)/2, 0)
	live := !s.Sending && s.Loaded && (sc.Ask == core.AskSecret || sc.Ask == core.AskText) && curRow >= 0 && curRow < bh-2

	box := hubBox(styled(bold, "relay · first run"), "", "", body, bw, bh, true)
	pad := strings.Repeat(" ", left)
	out := []string{styled(accent, " ◆ ") + styled(bold, "relay") + "   " + styled(faint, "first run")}
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	for _, l := range box {
		out = append(out, pad+l)
	}
	for len(out) < height-1 {
		out = append(out, "")
	}
	out = append(out[:min(len(out), height-1)], " "+Faint(core.SetupHint(s), max(width-2, 1)))
	for i := range out {
		out[i] = truncate(out[i], width)
	}
	f := SetupFrame{Content: strings.Join(out, "\n")}
	if live {
		f.Cursor = true
		f.CursorX = left + 2 + curCol // the border and a space
		f.CursorY = 1 + top + 1 + curRow
	}
	return f
}
