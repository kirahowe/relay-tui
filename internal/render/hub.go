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

// hubColumns is how wide the main area is: the page or the conversation,
// and the chat under it. There is no pane beside it: a page is drawn in the
// main area, and what a reply cites is listed under the reply.
func hubColumns(h core.Hub, width int) (conv, pane int) { return HubMainWidth(width), 0 }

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
	cw, _ := hubColumns(h, width)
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
	if conv != nil && role != nil && role.Conv != nil && role.Conv.Turns > 0 && page == nil {
		top = append(top, topPart{Text: styled(faint, plural(role.Conv.Turns, "turn")), Rank: 1})
	}

	// What wants room under the conversation or the page.
	spec, showInput, active := hubBottom(h, s, surf, input, now, width, title)

	// The room. A conversation keeps a row above its input. Under a page the
	// page keeps pageMinRows of content, and the chat gives up rows first.
	above, budget := height, max(height-1, 1)
	if !merged {
		above = height - 2
		budget = max(above-pageMinRows, 1)
	}
	bottom, inputAt := planBottom(spec, budget, above)
	free := above - len(bottom)
	if page != nil && h.App.PaneFocus && showInput {
		// The pane covers the conversation and needs room for its question: a
		// question is read whole before a key can answer it, so the chat
		// gives up more rows, down to the input's last one.
		need := paneNeed(withPressNames(h), s, now, width)
		if free < need {
			bottom, inputAt = planBottom(spec, max(len(bottom)-(need-free), 1), above)
			free = above - len(bottom)
		}
	}
	room := max(free, 0)

	// The conversation, or what covers it.
	scroll := 0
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
	case conv == nil:
		lines = []string{styled(faint, "No conversation with "+title+" yet.")}
	default:
		ex := expand{tools: s.Transcript.Tools, thinking: s.Transcript.Thinking}
		lines = entriesAs(nil, namedCards(s.Entries, h.App.Board), ex, h.App.Links, width, now)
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
		}
		if !detailOpen {
			mx = max(len(lines)-room, 0)
			scroll = min(s.Transcript.Scroll, mx)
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
		Content: strings.Join(all, "\n"), Max: mx, Page: max(room-1, 1), DetailMax: detail.Max, Card: detail.Card, AskShown: shown,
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
		spec.Notes = append(spec.Notes, styled(faint, truncate("! "+said(h.Notice), width)))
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
		if page != nil {
			spec.Reply, spec.ReplyCut = miniReply(h, width, now)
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
	role := h.RoleByID(h.Focus)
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
		if r := h.RoleByID(h.ChatRole()); r != nil && r.Conv != nil && r.Conv.Session == chatConv.Session {
			cs.Remote = r.Conv.Turn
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
	st := core.Status(h.App, conv.State, now)
	if role != nil && role.Conv != nil && role.Conv.Session == conv.Session { // the roster may not have come yet
		st.Remote = role.Conv.Turn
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

// latestTurn is what the conversation holds since the operator last spoke:
// the owner's tool calls, thinking and reply, in order.
func latestTurn(s core.State) []core.Entry {
	from := 0
	for i := len(s.Entries) - 1; i >= 0; i-- {
		if s.Entries[i].Kind == core.User {
			from = i + 1
			break
		}
	}
	return s.Entries[from:]
}

// miniReply is the end of the page owner's latest turn, the last two lines
// of text it has (never a blank row between paragraphs), drawn as the
// conversation draws it: ctrl+t and ctrl+o show the tool calls and the
// thinking in full, here as there. cut is the line that says there is more,
// or "" when nothing was left out.
func miniReply(h core.Hub, width int, now time.Time) (rows []string, cut string) {
	c := h.ConvOf(h.ChatRole())
	if c == nil {
		return []string{styled(faint, truncate("no conversation with "+chatName(h)+" yet · type to start one", width))}, ""
	}
	es := latestTurn(c.State)
	if len(es) == 0 {
		return []string{styled(faint, truncate("nothing from "+chatName(h)+" yet", width))}, ""
	}
	ex := expand{tools: c.State.Transcript.Tools, thinking: c.State.Transcript.Thinking}
	rows, more := replyTail(entriesAs(nil, es, ex, h.App.Links, width, now))
	if more {
		cut = styled(faint, truncate("… pgup opens the whole conversation", width))
	}
	return rows, cut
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

	f := hubConv(h, input, hint, now, framed(cw), mid-2, help)
	box := h.Place().Box
	var main []string
	chatH := 0
	if f.merged {
		// A role's conversation is one box, as core has it: the input is the
		// last thing in it, and the hints are in its bottom border.
		focus := box == core.BoxMain
		lines := append(strings.Split(f.Content, "\n"), f.bottom...)
		main = hubBox(boxTitle(f.title, focus), f.right, f.foot, lines, cw, mid, focus)
		f.InputY = 1 + 1 + f.room + f.inputAt // the top bar, the panel's border
	} else {
		// Under a page the chat is a small box of its own, titled with the
		// owner's name. Its size does not depend on whether it has the keys.
		chatH = min(len(f.bottom)+2, max(mid-2, 2))
		mainH := mid - chatH
		main = hubBox(boxTitle(f.title, box == core.BoxMain), f.right, "", strings.Split(f.Content, "\n"), cw, mainH, box == core.BoxMain)
		chatTitle := "Chat"
		if h.ChatRole() != "" {
			chatTitle = f.chatTitle
		}
		main = append(main, hubBox(boxTitle(chatTitle, box == core.BoxChat), "", f.foot, f.bottom, cw, chatH, box == core.BoxChat)...)
		f.InputY = 1 + mainH + 1 + f.inputAt // the top bar, the main panel, the chat panel's border
	}
	side := sidebarPanels(h, now, sw, mid)

	if help == nil {
		switch surf.Kind {
		case core.SurfaceOuter, core.SurfaceList, core.SurfaceConversation:
			f.Active = surf.Kind // what the frame drew as having the keys
		}
	}
	keys := hubKeys(h, surf)
	rows := []string{topBar(h, now, width)}
	for i := 0; i < mid; i++ {
		rows = append(rows, side[i]+sgr(0)+main[i])
	}
	rows = append(rows, modeRow(h, surf, keys, width))
	for i := range rows {
		rows[i] = truncate(rows[i], width)
	}
	f.Content = strings.Join(rows[:min(len(rows), height)], "\n")
	f.InputX += sw + 3 // the sidebar, the border and its space, the space before the mark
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
	ph := pagesHeight(h, height)
	roles := rolesPanel(h, now, width, height-ph)
	if ph == 0 {
		return roles
	}
	return append(roles, pagesPanel(h, width, ph)...)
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
	var rows []string
	for _, r := range h.Roles {
		m := marks(h, r, now)
		title := truncate(roleName(r), max(inner-Method.StringWidth(m)-1, 1))
		inFocus := h.Shown().Role == r.ID
		switch {
		case inFocus:
			title = styled(bold, title)
		case r.Conv == nil:
			title = styled(faint, title)
		}
		l := title + strings.Repeat(" ", max(inner-Method.StringWidth(title)-Method.StringWidth(m), 1)) + m
		if (h.List && h.Into && h.CursorPage == "" && r.ID == h.Cursor) || inFocus {
			l = barRow(l, inner)
		}
		rows = append(rows, l)
	}
	lines = append(lines, window(rows, 1, selected(h), max(height-2-len(lines), 0))...)
	count := ""
	if len(h.Roles) > 0 {
		count = styled(faint, fmt.Sprint(len(h.Roles)))
	}
	return hubBox(boxTitle("Roles", h.Place().Box == core.BoxRoles), count, "", lines, width, height, h.Place().Box == core.BoxRoles)
}
