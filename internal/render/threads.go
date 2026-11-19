package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// Threads are drawn from what relay says: a conversation under its role in
// the sidebar by its name (relay names it from its opening), a task marked
// as one with who asked for it, and the retired ones under "older". The
// words around them (task, asked by, read-only) are this client's; the
// names and the asker's name are relay's, ready to show.

// threadName is a thread's name as text that may be shown. relay sends it
// ready to show, as a role's title is: hidden characters already escaped
// and, when an outsider may have shaped it, its links broken. Anything that
// does not print is still escaped here, and every link broken whatever
// relay did, since a task's name may be a memo's subject.
func threadName(t core.Thread) string {
	name := Defang(strings.ReplaceAll(core.EscapeNonPrinting(t.Name), "\n", `\n`))
	if name == "" {
		switch {
		case t.Kind == core.ThreadTask:
			return "task"
		case t.Live():
			return "new conversation"
		}
		return "conversation"
	}
	return name
}

// askedBy says who asked for a task: the role's title, "a routine", "you",
// or the outside sender, each as relay named it.
func askedBy(a core.Asker) string {
	name := Defang(strings.ReplaceAll(core.EscapeNonPrinting(a.Name), "\n", `\n`))
	switch a.Kind {
	case "routine":
		return "a routine"
	case "operator":
		return "you"
	case "role":
		if name != "" {
			return name
		}
		return "another role"
	}
	if name != "" {
		return name
	}
	return "outside"
}

// askedWords is "asked by" and who asked.
func askedWords(a core.Asker) string { return "asked by " + askedBy(a) }

// threadTitle is the title of the panel that shows a thread read-only: a
// task says it is one, and who asked.
func threadTitle(t core.Thread) string {
	if t.Kind == core.ThreadTask {
		return "task: " + threadName(t) + ", " + askedWords(t.AskedBy)
	}
	return threadName(t)
}

// threadState is the top border's word for a thread read-only.
func threadState(t core.Thread) string {
	switch {
	case t.Kind == core.ThreadTask && t.State == core.ThreadRunning:
		return "running · read-only"
	case t.Kind == core.ThreadTask:
		return "done · read-only"
	}
	return "ended · read-only"
}

// threadStatus is the status line under a thread read-only.
func threadStatus(t core.Thread) string {
	if t.Kind == core.ThreadTask {
		return "a task: nothing can be sent into it · esc out · ? keys"
	}
	return "this conversation has ended: nothing can be sent into it · esc out · ? keys"
}

// readOnlyHint is the first hint of the row of keys over a thread read-only.
func readOnlyHint(t core.Thread) string {
	if t.Kind == core.ThreadTask {
		return "task, read-only"
	}
	return "ended, read-only"
}

// threadReading is what the view says while a thread's transcript is on its
// way, or could not be had.
func threadReading(c core.Conv) string {
	if c.ReadErr != "" {
		return "could not read it: " + c.ReadErr
	}
	if c.Thread != nil && c.Thread.Kind == core.ThreadTask {
		return "reading the task…"
	}
	return "reading the conversation…"
}

// liveOf is what relay lists of a conversation that is live, or nil.
func liveOf(h core.Hub, c *core.Conv) *core.RosterConv {
	if c == nil || c.Thread != nil {
		return nil
	}
	return h.LiveConv(c.Session)
}

// focusedThread is the thread whose row is the one on screen: the
// conversation open, or the thread read-only.
func focusedThread(h core.Hub) string {
	c := h.Focused()
	if c == nil || h.Shown().Role == "" {
		return ""
	}
	if c.Thread != nil {
		return c.Thread.ID
	}
	for _, t := range h.ThreadsOf(c.Role) {
		if t.Live() && t.SessionID == c.Session {
			return t.ID
		}
	}
	return ""
}

// threadMarks are the indicators beside a thread, styled: unread, the turn
// that runs, and a task that runs.
func threadMarks(t core.Thread) string {
	var parts []string
	if t.Kind == core.ThreadConversation {
		if t.Unread {
			parts = append(parts, styled(bold, "●"))
		}
		switch t.Turn {
		case core.TurnRunning:
			parts = append(parts, "▶")
		case core.TurnQueued:
			parts = append(parts, "…")
		}
	} else if t.State == core.ThreadRunning {
		parts = append(parts, "~")
	}
	return strings.Join(parts, " ")
}

// threadRow is a thread's row in the sidebar, inner wide: indented under
// its role, a conversation by name and a task as "task: name ← who asked".
func threadRow(t core.Thread, inner int) string {
	m := threadMarks(t)
	text := threadName(t)
	if t.Kind == core.ThreadTask {
		text = "task: " + threadName(t) + " ← " + askedBy(t.AskedBy)
	}
	text = truncate(text, max(inner-2-Method.StringWidth(m)-1, 1))
	if t.Kind == core.ThreadTask || t.State == core.ThreadEnded {
		text = styled(faint, text)
	}
	l := "  " + text
	return l + strings.Repeat(" ", max(inner-Method.StringWidth(l)-Method.StringWidth(m), 1)) + m
}

// olderRow is the line that lists a role's retired threads, or hides them.
func olderRow(h core.Hub, role string, n, inner int) string {
	mark := "▸"
	if h.OlderOpen(role) {
		mark = "▾"
	}
	return styled(faint, truncate(fmt.Sprintf("  %s older (%d)", mark, n), inner))
}

// sidebarLines are the rows of the Roles box, one per row of the sidebar,
// and the index of the one that has the bar: the row under the cursor
// while the list has the keys, else the thread or role on screen.
func sidebarLines(h core.Hub, now time.Time, inner int) (rows []string, sel int) {
	onScreen := focusedThread(h)
	cursorHere := h.List && h.Into && h.CursorPage == ""
	focusAt := -1
	mainSeen, helpersShown := false, false
	for _, row := range h.SidebarRows() {
		var l string
		atCursor, onShow := cursorHere && h.OnRow(row), false
		if row.Thread == nil && !row.Older {
			if r := h.RoleByID(row.Role); r != nil && !r.Main && mainSeen && !helpersShown {
				rows = append(rows, styled(faint, edgeLabel("helpers", inner)))
				helpersShown = true
			}
		}
		switch {
		case row.Thread != nil:
			l = threadRow(*row.Thread, inner)
			onShow = onScreen == row.Thread.ID
		case row.Older:
			l = olderRow(h, row.Role, row.OlderCount, inner)
		default:
			r := h.RoleByID(row.Role)
			if r == nil {
				continue
			}
			m := marks(h, *r, now)
			if tag := reachTag(*r); tag != "" {
				m = strings.TrimSpace(styled(faint, tag) + " " + m)
			}
			lead := ""
			if r.Main {
				// The main role leads the list, marked as relay is in the
				// top bar: it coordinates the others.
				lead = styled(accent, "◆") + " "
			}
			title := lead + truncate(roleName(*r), max(inner-Method.StringWidth(m)-Method.StringWidth(lead)-1, 1))
			inFocus := h.Shown().Role == r.ID
			switch {
			case inFocus:
				title = styled(bold, title)
			case r.Conv == nil:
				title = styled(faint, title)
			}
			l = title + strings.Repeat(" ", max(inner-Method.StringWidth(title)-Method.StringWidth(m), 1)) + m
			onShow = inFocus && onScreen == ""
		}
		if atCursor || onShow {
			l = barRow(l, inner)
		}
		var detail string
		if row.Thread != nil && row.Thread.Kind == core.ThreadTask && (atCursor || onShow && !cursorHere) {
			// The row is short: under the one that has the bar, who asked, in
			// words.
			detail = styled(faint, truncate("  "+askedWords(row.Thread.AskedBy), inner))
		}
		switch {
		case atCursor:
			sel = len(rows)
		case onShow:
			focusAt = len(rows)
		}
		rows = append(rows, l)
		if r := h.RoleByID(row.Role); row.Thread == nil && !row.Older && r != nil && r.Main {
			mainSeen = true
			rows = append(rows, styled(faint, truncate("  leads the others", inner)))
		}
		if detail != "" {
			rows = append(rows, detail)
		}
	}
	if !cursorHere && focusAt >= 0 {
		sel = focusAt
	}
	return rows, sel
}

// reachTag is the word beside a helper for what it can touch, or "" for
// the main role and for a role relay gave no reach: private for one that
// reads the operator's things, public for one that never sees them, web
// for a public one that reaches the internet.
func reachTag(r core.Role) string {
	if r.Main {
		return ""
	}
	return map[string]string{"house": "private", "public": "public", "web": "web"}[r.Reach]
}

// edgeLabel is a faint rule across the sidebar with a word in it, setting
// the helpers apart from the main role.
func edgeLabel(word string, width int) string {
	l := "── " + word + " "
	return truncate(l+strings.Repeat("─", max(width-Method.StringWidth(l), 0)), width)
}
