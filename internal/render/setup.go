package render

import (
	"fmt"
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
	// Start is the first body row drawn, Max the furthest it can scroll and
	// Page how many rows a page key moves.
	Start, Max, Page int
	Content          string
	Cursor           bool
	CursorX, CursorY int
}

// setupRoom is the height the first-run box is centred for: the tallest a
// question's box usually is.
const setupRoom = 16

// setupWidth is how wide the first-run box is at screen width width.
func setupWidth(width int) int { return min(max(width-2, 1), 72) }

// settingsWidth is how wide the settings box is: wider than first run's,
// so a review's lines of relay.edn (up to 100 columns, as relay writes
// them) fit without wrapping.
func settingsWidth(width int) int { return min(max(width-2, 1), 112) }

// dots is a secret as it is drawn: a dot for each character, never the
// character, and never more than room.
func dots(n, room int) string {
	return strings.Repeat("•", max(min(n, room), 0))
}

// setupOpts are what first run and the settings overlay do differently
// when they draw the same screens.
type setupOpts struct {
	// title is the frame's title and bar the faint word after "◆ relay" in
	// the top bar; both mark the screen as relay's own (E6).
	title, bar string
	// hint is the row of keys along the bottom.
	hint func(core.Setup) string
	// text makes a string from relay safe to print. First run's own words
	// are sanitised; the settings, which come from a relay that is a hub
	// and may quote what a role could have shaped, are escaped and have
	// their links broken.
	text func(string) string
	// settings draws the overlay: the box starts at the top and the body
	// scrolls to keep the highlighted row in view, where first run centres
	// a short box. Review lines starting "- " or "+ " are tinted.
	settings bool
}

var (
	firstRunOpts = setupOpts{title: "relay · first run", bar: "first run", hint: core.SetupHint, text: sanitize}
	settingsOpts = setupOpts{title: "relay · settings", bar: "settings", hint: func(s core.Setup) string { return core.SettingsHint(s) },
		text: func(t string) string { return paneText(t, true) }, settings: true}
)

// SetupView draws the first-run screen s at width, height rows.
func SetupView(s core.Setup, now time.Time, width, height int) SetupFrame {
	return setupScreen(s, firstRunOpts, "", width, height)
}

// SettingsView draws the settings overlay: relay's own frame over the
// whole screen, the same as first run's. Nothing a role builds is drawn
// in it, and its title says whose it is. A notice, such as why a key was
// refused, takes the place of the key hints.
func SettingsView(s core.Setup, notice string, width, height int) HubFrame {
	f := setupScreen(s, settingsOpts, notice, width, height)
	return HubFrame{Content: f.Content, Active: core.SurfaceSettings, Top: f.Start, Max: f.Max, Page: f.Page,
		Cursor: f.Cursor, InputX: f.CursorX, InputY: f.CursorY}
}

func setupScreen(s core.Setup, o setupOpts, notice string, width, height int) SetupFrame {
	height = max(height, 2)
	bw := setupWidth(width)
	if o.settings {
		bw = settingsWidth(width)
	}
	inner := framed(bw)
	sc := s.Screen

	var body []string
	add := func(rows ...string) { body = append(body, rows...) }
	say := func(st style, text string) {
		for _, l := range wrap(o.text(text), inner) {
			add(styled(st, l))
		}
	}
	sel := -1 // the row the highlight is on, for the overlay's scrolling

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
			if i > 0 && !o.settings {
				add("")
			}
			if o.settings {
				// One line of relay's is one row (or more, wrapped): a review's
				// diff lines are read as a list, tinted by the sign relay gave.
				st := style(0)
				switch {
				case strings.HasPrefix(l, "- "):
					st = removedLine
				case strings.HasPrefix(l, "+ "):
					st = addedLine
				}
				if st == 0 {
					say(st, l)
					continue
				}
				// A diff line that wraps goes on under its own text, past the
				// sign and the line's indent, so each line of relay.edn reads
				// as one.
				for _, r := range hanging(o.text(l), inner) {
					add(styled(st, r))
				}
				continue
			}
			say(0, l)
		}
		if len(sc.Lines) > 0 {
			add("")
		}
		switch sc.Ask {
		case core.AskSecret:
			lead := o.text(oneLine(sc.Label)) + ": "
			shown := dots(len([]rune(s.Typed)), max(inner-Width(lead)-1, 1))
			add(styled(bold, lead) + shown)
			curRow, curCol = len(body)-1, Width(lead)+Width(shown)
		case core.AskText:
			lead := o.text(oneLine(sc.Label)) + ": "
			shown := truncate(oneLine(s.Typed), max(inner-Width(lead)-1, 1))
			row := styled(bold, lead) + shown
			if s.Typed == "" && sc.Suggestion != "" {
				row += styled(faint, truncate(o.text(oneLine(sc.Suggestion)), max(inner-Width(lead)-1, 1)))
			}
			add(row)
			curRow, curCol = len(body)-1, Width(lead)+Width(shown)
		case core.AskChoice:
			for i, opt := range sc.Options {
				mark, label := "( )", o.text(oneLine(opt.Label))
				if i == s.Pick {
					mark = styled(accent, "(•)")
					label = styled(bold, label)
					sel = len(body)
				}
				lead := "  "
				if i == s.Pick {
					lead = styled(accent, "› ")
				}
				add(truncate(lead+mark+" "+label, inner))
			}
		case core.AskMulti:
			for i, opt := range sc.Options {
				mark, label := "[ ]", o.text(oneLine(opt.Label))
				if i < len(s.Ticked) && s.Ticked[i] {
					mark = "[x]"
				}
				lead := "  "
				if i == s.Pick {
					mark, label = styled(accent, mark), styled(bold, label)
					lead = styled(accent, "› ")
					sel = len(body)
				}
				add(truncate(lead+mark+" "+label, inner))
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
	if o.settings {
		top = 0
	}
	bh := min(len(body)+2, rows-top)
	start, maxStart := 0, 0
	scrolls := len(body) > bh-2
	if scrolls {
		body, start, maxStart = scrollBody(body, sel, max(bh-2, 0), s.Scroll, s.Manual)
	}
	left := max((width-bw)/2, 0)
	live := !s.Sending && s.Loaded && (sc.Ask == core.AskSecret || sc.Ask == core.AskText) && curRow >= 0 && curRow < bh-2

	box := hubBox(styled(bold, o.title), "", "", body, bw, bh, true)
	pad := strings.Repeat(" ", left)
	out := []string{styled(accent, " ◆ ") + styled(bold, "relay") + "   " + styled(faint, o.bar)}
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	for _, l := range box {
		out = append(out, pad+l)
	}
	for len(out) < height-1 {
		out = append(out, "")
	}
	// A notice, or relay's problem with the last answer when the body
	// scrolls and so may hold it out of view, takes the key hints' row:
	// a refusal is never off the screen (relay#490).
	bottom := " " + Faint(o.hint(s), max(width-2, 1))
	switch {
	case notice != "":
		bottom = " " + styled(warnColour, said(notice))
	case scrolls && sc.Problem != "" && !s.Sending:
		bottom = " " + styled(warnColour, said("! "+sc.Problem))
	}
	out = append(out[:min(len(out), height-1)], bottom)
	for i := range out {
		out[i] = truncate(out[i], width)
	}
	f := SetupFrame{Content: strings.Join(out, "\n"), Start: start, Max: maxStart, Page: max(bh-4, 1)} // a page leaves out the two marker rows, so no row is skipped
	if live {
		f.Cursor = true
		f.CursorX = left + 2 + curCol // the border and a space
		f.CursorY = 1 + top + 1 + curRow
	}
	return f
}

// removedLine and addedLine tint the lines of a review that start with "- "
// and "+ ": relay's text, drawn as it came.
var (
	removedLine = warnColour
	addedLine   = accent
)

// scrollBody is the n rows of body that show: from the row the operator
// scrolled to (manual), else from where the highlighted row (sel, or -1 for
// none) is in view. A faint row at the top or the bottom says how many rows
// are out of view. It also gives the first row drawn and the furthest it can
// go, for the keys that scroll.
func scrollBody(body []string, sel, n, scroll int, manual bool) (rows []string, start, maxStart int) {
	maxStart = max(len(body)-n, 0)
	switch {
	case manual:
		start = scroll
	case sel >= 0 && len(body)-1-sel <= n/3:
		start = maxStart // the options are near the end: show the end, so none is hidden
	case sel >= 0:
		start = sel - n + 2 // the highlight on the last row but one: the marker below stays clear of it
	}
	start = min(max(start, 0), maxStart)
	rows = append([]string(nil), body[start:min(start+n, len(body))]...)
	if n >= 3 {
		if start > 0 {
			rows[0] = styled(faint, "↑ "+fmt.Sprint(start+1)+" more · pgup")
		}
		if hidden := len(body) - (start + n); hidden > 0 {
			rows[len(rows)-1] = styled(faint, "↓ "+fmt.Sprint(hidden+1)+" more · pgdn")
		}
	}
	return rows, start, maxStart
}

// hanging wraps a review's diff line to width, each row after the first
// indented to where the line's text starts after its sign ("- " or "+ ")
// and its own leading spaces. A line indented past half the width hangs
// at the sign instead, so every row keeps room for text.
func hanging(l string, width int) []string {
	if Width(l) <= width {
		return []string{l}
	}
	body := l[2:]
	ind := 2 + len(body) - len(strings.TrimLeft(body, " "))
	if ind > width/2 {
		ind = 2
	}
	first := wrap(l, width)
	if len(first) == 0 {
		return []string{l}
	}
	head := first[0]
	if !strings.HasPrefix(l, head) {
		return first // wrap reshaped the line: draw it as it wrapped
	}
	rest := strings.TrimLeft(strings.TrimPrefix(l, head), " ")
	out := []string{head}
	pad := strings.Repeat(" ", ind)
	for _, r := range wrap(rest, max(width-ind, 1)) {
		out = append(out, pad+r)
	}
	return out
}
