package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// Hub mode draws the whole screen, from the hub's state alone: a sidebar
// of roles beside the conversation in focus. The terminal is always wide
// enough for both (ui.MinWidth).

// SidebarWidth is how wide the sidebar is at width.
func SidebarWidth(width int) int { return min(max(width/4, 22), 30) }

// HubMainWidth is the width beside the sidebar: the conversation's panel,
// and the workspace pane when there is room for it.
func HubMainWidth(width int) int { return width - SidebarWidth(width) }

// Under an open page the chat is the page owner's whole conversation. Where
// the main area is wide enough it sits beside the page, at the right, the
// full height; otherwise it is under the page, sized by the latest exchange
// up to a third of the height (decision 13, amended after Kira tried it).
const (
	// besideMain is the main area's width from which the chat sits beside
	// the page.
	besideMain = 100
	// chatMinCols is the least width of the chat beside a page.
	chatMinCols = 44
)

// ChatBeside says the chat sits beside the open page: there is a page, a
// role to talk to under it, and the width for both.
func ChatBeside(h core.Hub, width int) bool {
	return h.App.Board.OpenPage() != nil && h.ChatRole() != "" && HubMainWidth(width) >= besideMain
}

// hubColumns is how wide the main area's columns are: the page or the
// conversation, and the chat. Beside a page the chat takes two fifths;
// otherwise both are the whole main area, the chat being under the page or
// part of the conversation. What a reply cites is listed under the reply.
func hubColumns(h core.Hub, width int) (main, chat int) {
	m := HubMainWidth(width)
	if h.Bare() {
		return width, width // no sidebar: the conversation has the whole screen
	}
	if ChatBeside(h, width) {
		c := max(m*2/5, chatMinCols)
		return m - c, c
	}
	return m, m
}

// HubFrame is the whole screen in hub mode. Max is how far the
// conversation can scroll and Page how many lines a page key moves;
// DetailMax is the same for the pane's detail view. When Cursor is set
// the input box is on screen with its first row at InputX, InputY.
type HubFrame struct {
	Content   string
	Max, Page int
	DetailMax int
	// Card is the open card in the pane as drawn, for the board's keys.
	Card core.CardScroll
	// Top is the first row of the ready view's open item as drawn.
	Top            int
	Cursor         bool
	InputX, InputY int
	// Active is what the frame drew as having the keys.
	Active core.SurfaceKind
	// Reply is the index in the conversation's entries of the reply the
	// view rests on, the one y copies: the last reply with a line on
	// screen. It is -1 when no reply is on screen.
	Reply int
	// AskShown says a question about a link is open and the frame shows
	// that link's whole host. Without it a yes is refused: a frame that
	// did not look counts as not shown.
	AskShown bool
	// title and right are the header's parts, for a panel's top border.
	title, right string
	// foot is the hint line along the bottom border of the panel with the
	// input: the status, and the keys that go with it.
	foot string
	// bottom is the rows under the conversation or the page: the queue, a
	// note, the reply under a page and the input. inputAt is the input's
	// first row in them.
	bottom  []string
	inputAt int
	// merged says the input is the last thing inside the conversation's
	// panel, as on a role's conversation, and bottom is part of that panel
	// rather than a box of its own under a page. room is the rows above it.
	merged bool
	room   int
	// chatTitle names who the chat box talks to.
	chatTitle string
}

// HelpRows are the rows of the help screen for a state of the keys: the
// keymap's own, so the help cannot say what the classifier does not do.
func HelpRows(st core.KeyState) []KeyHelp {
	var out []KeyHelp
	for _, r := range core.Keymap(st) {
		out = append(out, KeyHelp{Keys: r.Keys, What: r.Help})
	}
	return out
}

// hubLegend explains, in plain words, the marks beside a role, what the
// status line means by working, and the words a press goes through.
var hubLegend = []string{
	"● unread: new since you last looked",
	"▶ replying now   … queued behind its scheduled work",
	"~ working: its scheduled work is running",
	"task: work a role did on its own, read-only (~ while it runs)",
	"working in the status line: it is running a tool",
	"a press goes Sent, working on it, done",
}

// roleName is a role's title as text that may be shown. relay sends it
// ready to show, as it does a card's text (relay#120): hidden characters
// and newlines already escaped and, when an outsider may have shaped it,
// its links broken. So a backslash is not doubled again here. Anything
// that does not print is still escaped, a newline included, and every
// link broken whatever relay did: a role that may add roles names them,
// and it may have read text from outside first.
func roleName(r core.Role) string {
	return Defang(strings.ReplaceAll(core.EscapeNonPrinting(r.Title), "\n", `\n`))
}

// marks are the indicators beside a role, styled. They are in the order
// of how much they need the operator.
func marks(h core.Hub, r core.Role, now time.Time) string {
	var parts []string
	if r.Conv != nil && r.Conv.Unread {
		parts = append(parts, styled(bold, "●"))
	}
	if r.Conv != nil {
		switch r.Conv.Turn {
		case core.TurnRunning:
			parts = append(parts, "▶")
		case core.TurnQueued:
			parts = append(parts, "…")
		}
	}
	if r.Working {
		parts = append(parts, "~")
	}
	return strings.Join(parts, " ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// EmbeddedNote is what the view says all the time when relay is not
// running as a service, so conversations end with this client.
const EmbeddedNote = "Chats end when you close this"

// embeddedNote is the note, or "" when relay keeps the conversations or
// did not say.
func embeddedNote(h core.Hub) string {
	if h.KeepsKnown && !h.Keeps {
		return EmbeddedNote
	}
	return ""
}

// selected is the index of the role the list shows as selected: the
// cursor when the list has the keys, else the one in focus. It is 0 for
// none.
func selected(h core.Hub) int {
	id := h.Focus
	if h.List {
		id = h.Cursor
	}
	for i, r := range h.Roles {
		if r.ID == id {
			return i
		}
	}
	return 0
}

// window is the rows that fit in room, per roles of per rows each, with
// the selected role in them: the list scrolls to keep it in sight.
func window(rows []string, per, sel, room int) []string {
	fit := max(room/per, 0)
	n := len(rows) / per
	if n <= fit {
		return rows
	}
	start := min(max(sel-fit+1, 0), n-fit)
	return rows[start*per : (start+fit)*per]
}

// HubInputWidth is the width of the input box that HubView draws at
// width: the text area must be the box's inside, or text typed past it
// would be out of sight.
func HubInputWidth(h core.Hub, width int) int {
	if welcomeShown(h) {
		return max(welcomeWidth(width)-1, 1)
	}
	_, cw := hubColumns(h, width)
	// The text area has a prompt mark of its own, two columns, and the
	// block it is drawn in leads with a space before it.
	return max(framed(cw)-1, 1)
}

// HubView draws the whole screen at width, height rows. input is the text
// area as already drawn, InputWidth(HubMainWidth(width)) wide.
func HubView(h core.Hub, input, hint string, now time.Time, width, height int) HubFrame {
	f := hubScreen(h, input, hint, now, width, height)
	// Everything that goes to the terminal passes the gate.
	f.Content = gate(f.Content, h.App.Links)
	return f
}

func hubScreen(h core.Hub, input, hint string, now time.Time, width, height int) HubFrame {
	height = max(height, 2)
	// What has the keys is what is drawn as active: core.HubSurface
	// decides it, and nothing here decides it again.
	switch surf := core.HubSurface(h); surf.Kind {
	case core.SurfaceSettings:
		return SettingsView(h.Settings.Setup, h.Notice, width, height)
	case core.SurfaceReady, core.SurfaceReadyInput, core.SurfaceReadyLinkAsk:
		return readyScreen(h, now, width, height)
	case core.SurfaceHelp:
		f := withHelp(h, input, hint, now, width, height)
		f.Active = core.SurfaceHelp
		return f
	}
	return panels(h, input, hint, now, width, height, nil)
}

func withHelp(h core.Hub, input, hint string, now time.Time, width, height int) HubFrame {
	cw, _ := hubColumns(h, width)
	mw := framed(cw)
	st := helpState(core.HubSurface(h).Covered().Kind)
	help := helpBox(st.String()+" · keys", HelpRows(st), mw)
	var legend []string
	for _, l := range hubLegend {
		legend = append(legend, styled(faint, truncate(l, InputWidth(mw))))
	}
	help = append(help, legend...)
	return panels(h, input, hint, now, width, height, help)
}

// helpState is the state of the keys the help lists for a surface.
func helpState(k core.SurfaceKind) core.KeyState {
	switch k {
	case core.SurfaceInput:
		return core.KeysTyping
	case core.SurfaceList:
		return core.KeysList
	case core.SurfaceConversation:
		return core.KeysConversation
	case core.SurfaceEditor:
		return core.KeysField
	case core.SurfacePane, core.SurfaceArchive, core.SurfaceLinkAsk:
		return core.KeysPage
	}
	return core.KeysOuter
}

// elsewhere summarises the other roles that want the operator, for the
// top bar.
func elsewhere(h core.Hub) string {
	unread := 0
	for _, r := range h.Roles {
		if r.ID == h.Focus {
			continue
		}
		if r.Conv != nil && r.Conv.Unread {
			unread++
		}
	}
	var parts []string
	if unread > 0 {
		parts = append(parts, styled(bold, fmt.Sprintf("● %d", unread)))
	}
	return strings.Join(parts, " ")
}

// hubConv draws what is in the main area at width (the inside of its panel)
// and height rows: a role's conversation with its input as the last thing in
// it, or an open page with the chat's rows kept apart for the box under it.
// How much room each part gets is decided first (planBottom, fitTop) and
// drawn into: nothing is cut after it is drawn.
func hubConv(h core.Hub, input, hint string, now time.Time, width, height int, help []string) HubFrame {
	role := h.RoleByID(h.Focus)
	conv := h.Focused()
	var s core.State
	if conv != nil {
		s = conv.State
	}
	surf := core.HubSurface(h)
	moving := !surf.Covered().Typing()
	typing := surf.Kind == core.SurfaceInput
	page := h.App.Board.OpenPage()
	merged := page == nil

	title := paneLine(h.Focus, true) // a name that came from the command line, not the config
	if role != nil {
		title = roleName(*role)
	}
	if conv != nil && conv.Thread != nil {
		title = threadTitle(*conv.Thread) // a task, or a conversation that has ended
	}
	panelTitle := title // the panel makes it bold while it has the keys
	if h.Focus == "" {
		panelTitle = "" // no role, so nothing to name: the frame goes unbroken
	}
	if page != nil {
		panelTitle = pageName(*page) // an open page is drawn where the conversation was
	}
	detailOpen := page == nil && h.Focus != "" && conv != nil && s.Pane.Detail && core.SelectedIndex(s) >= 0

	// The top border's right side. The note that a chat ends with this
	// client is kept whole there, never in the reply area. It is about
	// conversations, so it does not sit above a page.
	var top []topPart
	if n := embeddedNote(h); n != "" && page == nil {
		top = append(top, topPart{Text: styled(bold, n), Must: true})
	}
	if detailOpen {
		top = append(top, topPart{Text: styled(faint, "item · esc closes")})
	}
	if lc := liveOf(h, conv); lc != nil && lc.Turns > 0 && page == nil {
		top = append(top, topPart{Text: styled(faint, plural(lc.Turns, "turn")), Rank: 1})
	}
	if conv != nil && conv.Thread != nil && page == nil {
		top = append(top, topPart{Text: styled(faint, threadState(*conv.Thread)), Rank: 1})
	}

	// What wants room under the conversation or the page.
	spec, showInput, active := hubBottom(h, s, surf, input, now, width, title)

	// The room. A conversation keeps a row above its input. An open page
	// has all of height: its chat is a box of its own (chatPanel), sized by
	// panels before the page is drawn.
	var bottom []string
	inputAt, room := -1, max(height, 0)
	if merged {
		bottom, inputAt = planBottom(spec, max(height-1, 1), height)
		room = max(height-len(bottom), 0)
	} else {
		showInput = false
	}

	// The conversation, or what covers it.
	scroll, reply, off := 0, -1, 0
	var lines []string
	mx, shown := 0, false
	var detail paneDrawn
	switch {
	case page != nil:
		// The page is drawn in the main area, with the keys or without.
		lines, detail = paneRender(withPressNames(h), s, now, width, room)
		shown = askShown(boardAsk(h.App), lines)
		if h.App.PaneFocus {
			active = paneActive(h.App, s)
		}
	case h.Focus == "":
		lines = []string{styled(faint, "No role in focus. Pick one from the roles.")}
	case conv != nil && conv.Thread != nil && (!conv.Loaded || conv.ReadErr != ""):
		lines = []string{styled(faint, threadReading(*conv))}
	case conv == nil:
		lines = []string{styled(faint, "No conversation with "+title+" yet.")}
	default:
		ex := expand{tools: s.Transcript.Tools, thinking: s.Transcript.Thinking}
		var spans []lineSpan
		lines, spans = entriesAt(nil, namedCards(s.Entries, h.App.Board), ex, h.App.Links, width, now)
		lines = append(lines, citedBelow(s, width)...)
		if detailOpen {
			// An item opened from under the reply fills the area.
			body := detailBody(core.PaneItems(s)[core.SelectedIndex(s)], width)
			detail.Max = max(len(body)-room, 0)
			from := min(max(s.Pane.Scroll, 0), detail.Max)
			lines = body[from:min(from+room, len(body))]
		}
		if conv.Truncated {
			// relay's word, not the agent's: set apart by a rule on each
			// side, in italics, where no agent text is.
			lines = append([]string{styled(faint|italic, truncate("— relay: earlier history is not shown —", width)), ""}, lines...)
			off = 2
		}
		if !detailOpen {
			mx = max(len(lines)-room, 0)
			scroll = min(s.Transcript.Scroll, mx)
			// The rows on screen, as lines of the entries.
			end := len(lines) - scroll - off
			reply = replyAt(s.Entries, spans, end-room, end)
			lines = lines[:len(lines)-scroll]
		}
	}
	if scroll > 0 {
		top = append(top, topPart{Text: styled(faint, fmt.Sprintf("↓ %d more", scroll))})
	}
	if help != nil {
		lines = append(lines, help...)
		active = core.SurfaceHelp
	}
	if len(lines) > room {
		lines = lines[len(lines)-room:]
	}
	pad := make([]string, max(room-len(lines), 0))
	all := append(pad, lines...)
	if len(all) > room {
		all = all[len(all)-room:]
	}
	for i := range all {
		all[i] = truncate(all[i], width)
	}
	right := ""
	if merged {
		panelTitle, right = fitTop(width+4, panelTitle, top)
	}
	return HubFrame{
		Content: strings.Join(all, "\n"), Reply: reply, Max: mx, Page: max(room-1, 1), DetailMax: detail.Max, Card: detail.Card, AskShown: shown,
		Cursor: showInput && surf.Kind == core.SurfaceInput, InputY: inputAt,
		title: panelTitle, right: right, Active: active,
		foot: hubStatus(h, typing, moving, hint, now, max(width-2, 1)), bottom: bottom, inputAt: inputAt, merged: merged, room: room, chatTitle: chatName(h),
	}
}

// hubBottom is what wants room under the conversation or the page, as rows
// drawn at width: the queued messages, the notes, the owner's reply under a
// page and the input block. showInput says the input is there, and active
// what it makes of the surface that has the keys.
func hubBottom(h core.Hub, s core.State, surf core.Surface, input string, now time.Time, width int, title string) (spec bottomSpec, showInput bool, active core.SurfaceKind) {
	page := h.App.Board.OpenPage()
	typing := surf.Kind == core.SurfaceInput
	active = core.SurfaceConversation
	for _, q := range s.Queue {
		first, _, more := strings.Cut(strings.TrimSpace(q.Text), "\n")
		first = oneLine(first)
		if more {
			first += "…"
		}
		spec.Queue = append(spec.Queue, styled(faint, truncate("queued › "+first, width)))
	}
	if h.Notice != "" {
		// A note that does not fit on a row goes on to the next, up to
		// three, so what it says to do is not cut off.
		rows := wrap(said(h.Notice), max(width-2, 1))
		if len(rows) > 3 {
			rows = rows[:3]
			rows[2] = truncate(rows[2]+" …", max(width-2, 1))
		}
		for i, r := range rows {
			lead := "! "
			if i > 0 {
				lead = "  "
			}
			spec.Notes = append(spec.Notes, styled(faint, truncate(lead+r, width)))
		}
	}
	if typing && h.ChatRole() != "" {
		if row := slashHint(h.DraftOf(h.ChatRole()).Text, width); row != "" {
			spec.Notes = append(spec.Notes, row)
		}
	}
	if page != nil {
		spec.Notes = append(spec.Notes, pressLines(h, *page, width)...)
	}
	switch {
	case surf.Kind == core.SurfaceEnd:
		ask := fmt.Sprintf("End the conversation with %s? y to end it, n to keep it", title)
		spec.Notes = append(spec.Notes, box("end conversation", wrap(ask, InputWidth(width)), width)...)
		active = core.SurfaceEnd
	case h.ChatRole() == "":
		if page != nil {
			spec.Notes = append(spec.Notes, styled(faint, truncate("this page has no role to talk to", width)))
		}
	default:
		if typing {
			active = core.SurfaceInput
		}
		spec.Input = inputBlock(strings.Split(input, "\n"), width, typing, h.OnInput())
		spec.PadRow = inputPad(width)
		showInput = true
	}
	return spec, showInput, active
}

// hubStatus is the status drawn in the bottom border of the panel with the
// input, fw wide, which is the panel less its corners and two spaces. It
// is chosen from where the keys are and what the conversation in focus is
// doing, and never has a lead of its own.
func hubStatus(h core.Hub, typing, moving bool, hint string, now time.Time, fw int) string {
	page := h.App.Board.OpenPage()
	conv := h.Focused()
	chatConv := h.ConvOf(h.ChatRole())
	switch {
	case page != nil && h.ChatRole() == "":
		return styled(faint, truncate("? keys", fw))
	case page != nil && typing:
		// Typing in the chat under the page: the status is the typing state's,
		// as the conversation view's is, and never an invitation to type.
		if chatConv == nil {
			return styled(faint, truncate("typing to "+chatName(h)+" · "+hint+" · ? keys", fw))
		}
		cs := core.Status(h.App, chatConv.State, now)
		if lc := h.LiveConv(chatConv.Session); lc != nil {
			cs.Remote = lc.Turn
		}
		cs.ShowMode, cs.Moving = false, false
		return StatusText(cs, hint, now, fw)
	case page != nil:
		return styled(faint, truncate("i to type to "+chatName(h)+" · ? keys", fw))
	case h.Focus == "":
		return styled(faint, truncate("no role in focus · h roles · ? keys", fw))
	case conv == nil:
		// Typing sends the first message and starts one; the esc hint comes
		// before the rest so the narrowest panel keeps it.
		start := "esc moves"
		if moving {
			start = "i to type a message and start one"
		}
		return styled(faint, truncate("no conversation · "+start+" · ? keys", fw))
	}
	if conv.Thread != nil {
		return styled(faint, truncate(threadStatus(*conv.Thread), fw))
	}
	st := core.Status(h.App, conv.State, now)
	if lc := h.LiveConv(conv.Session); lc != nil { // the roster may not have come yet
		st.Remote = lc.Turn
	}
	st.ShowMode = false // the panels name it in the row of keys
	st.Moving = moving
	return StatusText(st, hint, now, fw)
}

// chatName is who the chat box talks to, as text that may be shown.
func chatName(h core.Hub) string {
	if r := h.RoleByID(h.ChatRole()); r != nil {
		return roleName(*r)
	}
	return paneLine(h.ChatRole(), true)
}

// citedBelow is what the latest reply cites and what a tool showed, listed
// under the reply, with the cursor on the item it is on.
func citedBelow(s core.State, width int) []string {
	refs := core.LatestRefs(s)
	items := core.PaneItems(s)
	if len(refs) == 0 && len(items) == 0 {
		return nil
	}
	out := []string{""}
	if len(refs) > 0 {
		out = append(out, styled(faint, fmt.Sprintf("cited in this reply (%d)", len(refs))))
		for _, ref := range refs {
			out = append(out, citationBlock(s, ref, width)...)
		}
	}
	if len(items) > 0 {
		out = append(out, styled(faint, fmt.Sprintf("shown (%d) · k reaches them · enter opens one", len(items))))
		sel := core.SelectedIndex(s)
		for i, it := range items {
			out = append(out, listBlock(it, s.Pane.OnItem && i == sel, width)...)
		}
	}
	return out
}

// pressLines say what relay says became of the presses of the page's
// buttons: sent to the role, then the role working on it. They are relay's
// word, drawn as it came: nothing here works out a press from the keys
// that were sent, and a press relay no longer lists is not drawn.
func pressLines(h core.Hub, pg core.Page, width int) []string {
	var out []string
	for _, p := range pg.Presses {
		if p.State == core.PressDone {
			continue // told beside the button, not again here
		}
		out = append(out, truncate(styled(accent, "● ")+styled(bold, pressWords(p, pressName(named(h, p)))), width))
	}
	return out
}

// named is press p with the name of the role it went to, as the roster
// names it, made safe to print as a role's title is.
func named(h core.Hub, p core.Press) core.Press {
	name := roleName(core.Role{Title: p.To})
	if r := h.RoleByID(p.To); r != nil {
		name = roleName(*r)
	}
	p.Name = name
	return p
}

// withPressNames is the app with each press of the pages named for who it
// went to, as the roster names them. It is a copy for drawing: the board
// holds only what relay sent.
func withPressNames(h core.Hub) core.App {
	a := h.App
	pages := make([]core.Page, len(a.Board.Pages))
	for i, pg := range a.Board.Pages {
		pages[i] = pg
		pages[i].Presses = make([]core.Press, len(pg.Presses))
		for j, p := range pg.Presses {
			pages[i].Presses[j] = named(h, p)
		}
	}
	a.Board.Pages = pages
	return a
}

// inputBlock is the input as drawn in a panel: the text area's rows in the
// tinted block a sent message has, led by its mark in the accent colour,
// and with no frame of its own. While the keys are not typing in it, it is
// drawn faint, except when they are on it (here: the input is the last item
// of the conversation, reached by moving down), which gives it the accent
// mark. Without a tint to use, it is plain rows.
func inputBlock(rows []string, width int, live, here bool) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		lead := "   "
		if i == 0 {
			mark := styled(accent, "›")
			if !live && !here {
				mark = styled(faint, "›")
			}
			lead = " " + mark + " "
		}
		l := lead + Method.TruncateLeft(r, 2, "")
		if !live && !here {
			l = styled(faint, l)
		}
		l = truncate(l, width)
		if tinted() {
			l = tint(l+strings.Repeat(" ", max(width-Method.StringWidth(l), 0)), chipBg)
		}
		out[i] = l
	}
	return out
}

// inputPad is a blank row of the input block, as the tinted block a sent
// message has draws above and below its text, or "" when the terminal's
// colours are not known and there is no tint to draw it with.
func inputPad(width int) string {
	if !tinted() {
		return ""
	}
	return tint(strings.Repeat(" ", max(width, 0)), chipBg)
}

// panels is the whole screen in hub mode: a top bar, the boxes (the roles
// and the pages in the sidebar, the page or the conversation beside them
// with the chat under it) and a row of key hints along the bottom. The box
// that has the keys has its frame in the accent colour.
func panels(h core.Hub, input, hint string, now time.Time, width, height int, help []string) HubFrame {
	mid := max(height-2, 2)
	sw := SidebarWidth(width)
	cw, _ := hubColumns(h, width)
	surf := core.HubSurface(h)

	bare := h.Bare() && h.App.Board.OpenPage() == nil
	if bare {
		sw = 0 // relay said there is nothing to list: no sidebar
	}

	var f HubFrame
	box := h.Place().Box
	var main []string
	inputX := sw + 3 // the sidebar, the border and its space, the space before the mark
	if welcomeShown(h) && help == nil {
		// The first screen: relay's welcome and the prompt, centred, with no
		// frame and no sidebar.
		f, main, inputX = welcomeScreen(h, input, hint, now, width, mid)
	} else if h.App.Board.OpenPage() != nil {
		f, main = pageWithChat(h, input, hint, now, width, mid, help)
	} else {
		f = hubConv(h, input, hint, now, framed(cw), mid-2, help)
		// A role's conversation is one box, as core has it: the input is the
		// last thing in it, and the hints are in its bottom border.
		focus := box == core.BoxMain
		lines := append(strings.Split(f.Content, "\n"), f.bottom...)
		main = hubBox(boxTitle(f.title, focus), f.right, f.foot, lines, cw, mid, focus)
		f.InputY = 1 + 1 + f.room + f.inputAt // the top bar, the panel's border
	}
	var side []string
	if !bare {
		side = sidebarPanels(h, now, sw, mid)
	}

	if help == nil {
		switch surf.Kind {
		case core.SurfaceOuter, core.SurfaceList, core.SurfaceConversation:
			f.Active = surf.Kind // what the frame drew as having the keys
		}
	}
	keys := hubKeys(h, surf)
	rows := []string{topBar(h, now, width)}
	for i := 0; i < mid; i++ {
		if bare {
			rows = append(rows, main[i])
			continue
		}
		rows = append(rows, side[i]+sgr(0)+main[i])
	}
	rows = append(rows, modeRow(h, surf, keys, width))
	for i := range rows {
		rows[i] = truncate(rows[i], width)
	}
	f.Content = strings.Join(rows[:min(len(rows), height)], "\n")
	f.InputX += inputX
	return f
}

// boxName is the name of the box that has the keys, for the row of hints:
// the roles, the pages, the open page, the conversation or the chat.
func boxName(h core.Hub) string {
	pl := h.Place()
	switch pl.Box {
	case core.BoxRoles:
		return "Roles"
	case core.BoxPages:
		return "Pages"
	case core.BoxChat:
		return "Chat" // under an open page only
	case core.BoxSettings:
		return "Settings"
	}
	if pg := h.App.Board.OpenPage(); pg != nil {
		return "Page"
	}
	return "Conversation"
}

// hubKeys is the row of hints for where the keys are, from the keymap.
func hubKeys(h core.Hub, surf core.Surface) string {
	var st core.KeyState
	switch under := surf.Covered().Kind; under {
	case core.SurfaceEnd:
		return "y end it · n keep it"
	case core.SurfaceInput:
		st = core.KeysTyping
	case core.SurfaceList:
		st = core.KeysList
	case core.SurfaceConversation:
		st = core.KeysConversation
	case core.SurfaceEditor:
		st = core.KeysField
	case core.SurfacePane, core.SurfaceArchive, core.SurfaceLinkAsk:
		st = core.KeysPage
	default:
		st = core.KeysOuter
	}
	hints := h.Hints(st)
	if t := h.ReadOnly(); t != nil && st == core.KeysConversation && h.App.Board.OpenPage() == nil {
		hints = append([]string{readOnlyHint(*t), "ctrl+t details"}, hints...) // the row says what this is
	}
	for i, x := range hints {
		if x == "R ready" {
			hints[i] = readyKey(h) // with how many things wait
		}
	}
	return strings.Join(hints, " · ")
}

// readyKey is how the keys row names the ready view: R ready, with how
// many things are in it.
func readyKey(h core.Hub) string {
	if n := len(h.Ready.Items); n > 0 {
		return fmt.Sprintf("R ready %d", n)
	}
	return "R ready"
}

// modeRow is the row of keys along the bottom, led by the mode. While
// typing it says what is typed into (TYPING to Dev, TYPING in Name); while
// moving it names the box that has the keys, so the hints that follow are
// the box's (Pages: jk move • enter open).
func modeRow(h core.Hub, surf core.Surface, keys string, width int) string {
	typing := surf.Covered().Typing()
	tag := " " + styled(bold, Mode(!typing)) + " "
	label := ""
	if typing {
		if in := h.Typing(); in.Kind != core.TypingNone {
			label = typingText(in)
		}
	} else if covered := surf.Covered().Kind; covered != core.SurfaceEnd && covered != core.SurfaceReady && covered != core.SurfaceReadyLinkAsk {
		label = boxName(h)
	}
	if label != "" {
		tag += styled(bold, label) + styled(faint, ":") + " "
	}
	if keys == "" {
		return truncate(tag, width)
	}
	return tag + hintRow(keys, max(width-Method.StringWidth(tag), 1))
}

// typingText is what the mode line says is being typed into.
func typingText(in core.TypingInto) string {
	name := oneLine(in.Name)
	switch in.Kind {
	case core.TypingChat:
		if name == "" {
			return "to nobody"
		}
		return "to " + name
	case core.TypingField:
		if name == "" {
			return "in a field"
		}
		return "in " + name
	case core.TypingReply:
		return "a reply"
	}
	return ""
}

// topBar is the screen's first row: relay, the role in focus and what
// the other roles want, and the time at the right.
func topBar(h core.Hub, now time.Time, width int) string {
	left := styled(accent, " ◆ ") + styled(bold, "relay")
	if open := h.Shown(); open.Page != nil {
		left += "   " + styled(faint, pageName(*open.Page))
	} else if r := h.RoleByID(open.Role); r != nil {
		left += "   " + styled(faint, roleName(*r))
	}
	if e := elsewhere(h); e != "" {
		left += "   " + e
	}
	right := styled(faint, now.Format("Mon Jan 2 · 15:04")+" ")
	n := width - Method.StringWidth(left) - Method.StringWidth(right)
	if n < 1 {
		return truncate(left, width)
	}
	return left + strings.Repeat(" ", n) + right
}

// newMark follows the name of a page that appeared since the operator last
// opened the list of pages, until the page is opened.
const newMark = "new"

// pageName is a page's title as text that may be shown: relay sends it
// ready to show, as it does a card's text, and its links are broken when
// an outsider may have shaped it.
func pageName(p core.Page) string {
	return Defang(oneLine(cardLine(p.Title.Text, p.Title.Outsider, core.Links{})))
}

// pagesHeight is how tall the PAGES panel is in a sidebar height rows
// tall: its rows and a frame, and never more than half, so the roles
// keep their room.
func pagesHeight(h core.Hub, height int) int {
	// A sidebar too short for both leaves the pages out, so the roles keep it.
	if !h.App.Board.Loaded || h.App.Board.Unavailable || len(h.App.Board.Pages) == 0 || height < 8 {
		return 0
	}
	return min(len(h.App.Board.Pages)+2, max(height/2, 3))
}

// sidebarPanels is the sidebar: the roles over the pages, each in a panel
// of its own, height rows between them.
func sidebarPanels(h core.Hub, now time.Time, width, height int) []string {
	panels := height - 1 // the Settings line is the last row
	ph := pagesHeight(h, panels)
	roles := rolesPanel(h, now, width, panels-ph)
	if ph > 0 {
		roles = append(roles, pagesPanel(h, width, ph)...)
	}
	return append(roles, settingsLine(h, width))
}

// SettingsLabel is the sidebar's line that opens the settings, and the
// command that does the same from the input.
const SettingsLabel = "Settings"

// settingsLine is the foot of the sidebar: one row, not a box. It is on a
// tinted bar while the keys are on it, and says the command that opens the
// same screen.
func settingsLine(h core.Hub, width int) string {
	on := h.Place().Box == core.BoxSettings
	hint := "/setup"
	label := " " + SettingsLabel
	if on {
		label = styled(accent, " › ") + styled(bold, SettingsLabel)
	}
	gap := width - Method.StringWidth(label) - len(hint) - 1
	row := label
	if gap > 0 {
		row += strings.Repeat(" ", gap) + styled(faint, hint)
	}
	if on {
		return barRow(row, width)
	}
	return truncate(row, width) + strings.Repeat(" ", max(width-Method.StringWidth(truncate(row, width)), 0))
}

// pagesPanel is the PAGES section: one row per page in the order relay
// listed them, the board first. The page open in the main area is bold,
// and the cursor's row, while the list has the keys, is on a tinted bar.
func pagesPanel(h core.Hub, width, height int) []string {
	inner := framed(width)
	b := h.App.Board
	var rows []string
	sel := 0
	for i, p := range b.Pages {
		fresh := b.Fresh[p.ID]
		name := truncate(pageName(p), max(inner-len(newMark)-1, 1))
		if open := h.Shown(); open.Page != nil && p.ID == open.Page.ID {
			name = styled(bold, name)
		}
		if fresh {
			name += " " + styled(accent, newMark)
		}
		if h.List && h.Into && p.ID == h.CursorPage {
			name = barRow(name, inner)
			sel = i
		}
		rows = append(rows, name)
	}
	lines := window(rows, 1, sel, max(height-2, 0))
	count := ""
	if n := len(b.Pages); n > 1 {
		count = styled(faint, fmt.Sprint(n-1)) // the board is not counted
	}
	return hubBox(boxTitle("Pages", h.Place().Box == core.BoxPages), count, "", lines, width, height, h.Place().Box == core.BoxPages)
}

// rolesPanel is the sidebar as a panel: one row per role, the one in
// focus (or under the cursor, while the list has the keys) on a tinted
// bar, and the marks at the right.
func rolesPanel(h core.Hub, now time.Time, width, height int) []string {
	inner := framed(width)
	var lines []string
	switch {
	case !h.RosterLoaded:
		lines = append(lines, styled(faint, "loading roles…"))
	case len(h.Roles) == 0:
		lines = append(lines, styled(faint, "no roles"))
	}
	rows, sel := sidebarLines(h, now, inner)
	lines = append(lines, window(rows, 1, sel, max(height-2-len(lines), 0))...)
	count := ""
	if len(h.Roles) > 0 {
		count = styled(faint, fmt.Sprint(len(h.Roles)))
	}
	return hubBox(boxTitle("Roles", h.Place().Box == core.BoxRoles), count, "", lines, width, height, h.Place().Box == core.BoxRoles)
}

// slashHint is the row under the input while the draft is a slash command
// still being typed: the commands it could become, each with what it does.
// It is a hint only: nothing needs Tab to get there. Names and summaries
// are relay-tui's own words, never relay's.
func slashHint(draft string, width int) string {
	ms := core.SlashMatches(draft)
	if len(ms) == 0 {
		return ""
	}
	parts := make([]string, len(ms))
	for i, c := range ms {
		parts[i] = styled(accent, "/"+c.Name) + styled(faint, "  "+c.Summary)
	}
	row := strings.Join(parts, styled(faint, " · "))
	if len(ms) == 1 {
		row += styled(faint, " · tab completes · enter runs it")
	}
	return truncate(" "+row, width)
}
