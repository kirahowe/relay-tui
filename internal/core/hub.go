package core

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Hub mode: relay's hub answers one ACP connection with the whole roster
// of roles and a live conversation per role. Hub is the top-level state
// then. It holds the roster as relay last sent it, one State per
// conversation attached, and which role is in focus. ReduceHub is pure,
// as Reduce is: it applies an event to the hub, hands events for one
// conversation to Reduce, and returns effects for the shell.
//
// Nothing here is true of its own accord. The roster is relay's, and
// replaces itself whole whenever relay sends it. A conversation's
// entries are what its updates said, in the order they came, whether
// they were replayed or live.

// TurnState is where a conversation's turn stands, as the roster says.
type TurnState string

const (
	TurnIdle    TurnState = "idle"
	TurnRunning TurnState = "running"
	// TurnQueued means a prompt waits for the role's scheduled work to
	// finish: a role runs one turn at a time.
	TurnQueued TurnState = "queued"
)

// Role is one row of the roster.
type Role struct {
	ID, Title string
	// Working says a scheduled wake of the role runs.
	Working bool
	// Conv is the role's live conversation, or nil.
	Conv *RosterConv
}

// RosterConv is the roster's account of a live conversation.
type RosterConv struct {
	Session                string
	OpenedAt, LastActivity time.Time
	Turn                   TurnState
	Turns                  int
	// Unread says a turn ended after the last one the operator saw.
	Unread bool
}

// Conv is a conversation this client has attached to, or is attaching
// to. Session is empty while a new one is being opened and relay has not
// yet said its id.
type Conv struct {
	Session, Role string
	// Attached says the attach has been answered.
	Attached bool
	// InRoster says the roster has listed the session. A listed session
	// the roster stops listing has ended.
	InRoster bool
	// Loaded says relay has finished the replay (_relay/replayed), or a
	// turn of ours has ended, so what is on screen is the latest.
	Loaded bool
	// Truncated says relay dropped the oldest history from the replay; the
	// view says so at the top of the conversation, in its own words.
	Truncated bool
	// Closed says what was left open by the replay has been closed, once
	// the roster reported the conversation idle.
	Closed bool
	// SeenSent is the highest turn this client has told relay it saw.
	SeenSent int
	State    State
}

// Hub is the whole client state in hub mode: the app, which holds the
// board, beside the roster and the conversations.
type Hub struct {
	// App is the connection's own state (see App): the board, there with
	// or without a conversation, and the pane that shows it.
	App App
	// Open is the role named by --open, focused at the start.
	Open string
	// Connected says initialize has answered; Agent, Title and Version
	// come from agentInfo.
	Connected             bool
	Agent, Title, Version string
	// KeepsKnown says relay told us whether it keeps conversations when this
	// client goes (_meta["relay/keeps"]); Keeps is the answer. False is
	// embedded mode: they end when this client closes.
	KeepsKnown, Keeps bool
	Roles             []Role
	RosterLoaded      bool
	Convs             []Conv
	// Focus is the role whose conversation is on screen ("" for none).
	// Cursor is the role the list has selected. List says the list has
	// the keys. The keys are in one
	// of three columns: the list, the conversation in focus, or the pane
	// (App.PaneFocus). With no role in focus there is no conversation
	// column, so the keys are in the list or the pane.
	Focus, Cursor string
	// CursorPage is the page the list has selected, by relay's id, when
	// the cursor is on the PAGES rows below the roles; Cursor is then
	// the role it last was on.
	CursorPage string
	List       bool
	// EndAsk says the operator is being asked to confirm ending Focus's
	// conversation. Ending says the request is out.
	EndAsk, Ending bool
	// EndSession is the session the question is about. It is asked for
	// that conversation only: if the role's conversation is another by the
	// time the answer comes, the question is dropped.
	EndSession string
	// Ended are the sessions this client ended, so a roster that still
	// lists one is not taken for a new conversation.
	Ended []string
	// Notice is a note for the status line, cleared by the next key.
	Notice string
	Help   bool
	// Ready is the view of what is ready for the operator (see ready.go).
	Ready Ready
	// Drafts are what the operator is writing to each role: the text, as
	// the shell last wrote it back, and the pastes it names. A role owns
	// its draft; its conversations come and go without touching it.
	Drafts []Draft
	// Restore is a saved view still on its way back (see view.go).
	Restore *Restore
	// Exit is why the connection went away, once Gone.
	Exit string
	Gone bool
}

// maxEnded bounds the sessions remembered as ended or failed.
const maxEnded = 64

// noteEnded is Ended with a session added, oldest dropped past maxEnded.
func (h Hub) noteEnded(session string) []string {
	out := append(slices.Clone(h.Ended), session)
	return out[max(len(out)-maxEnded, 0):]
}

// NewHub is the state at start: open names the role to focus, or "".
func NewHub(open string) Hub {
	return Hub{Open: open, List: open == "", App: App{Moving: true}}
}

// PaneShown says the workspace pane has something to show: the
// conversation in focus, or the board, which needs no conversation.
func (h Hub) PaneShown() bool { return h.Focused() != nil || !h.App.Board.Unavailable }

// RoleByID is the role with this id, or nil.
func (h Hub) RoleByID(id string) *Role {
	for i := range h.Roles {
		if h.Roles[i].ID == id {
			return &h.Roles[i]
		}
	}
	return nil
}

// ConvOf is the conversation attached for a role, or nil. A conversation
// whose role is not yet known counts when the roster lists its session
// under the role.
func (h Hub) ConvOf(role string) *Conv {
	for i := range h.Convs {
		if h.Convs[i].Role == role {
			return &h.Convs[i]
		}
	}
	if r := h.RoleByID(role); r != nil && r.Conv != nil {
		for i := range h.Convs {
			if h.Convs[i].Role == "" && h.Convs[i].Session == r.Conv.Session {
				return &h.Convs[i]
			}
		}
	}
	return nil
}

// Focused is the conversation on screen, or nil.
func (h Hub) Focused() *Conv {
	if h.Focus == "" {
		return nil
	}
	return h.ConvOf(h.Focus)
}

// ConvBySession is the conversation with this session id, or nil.
func (h Hub) ConvBySession(session string) *Conv {
	if session == "" {
		return nil
	}
	for i := range h.Convs {
		if h.Convs[i].Session == session {
			return &h.Convs[i]
		}
	}
	return nil
}

// Events from the hub's connection, translated by package wire.
type (
	// HubConnected means initialize answered with _meta["relay/hub"].
	HubConnected struct {
		At                    time.Time
		Agent, Title, Version string
		KeepsKnown, Keeps     bool
		// InertText says initialize carried relay/inertText (see
		// Links.InertText).
		InertText bool
	}
	// RosterUpdate is the whole roster, from _relay/roles or
	// _relay/roles/changed. Err is set when the roster could not be had.
	RosterUpdate struct {
		At    time.Time
		Roles []Role
		Err   string
	}
	// Routed is an event for the conversation with this session id.
	Routed struct {
		Session string
		Event   Event
	}
	// Attached is the answer to an attach. Session is the conversation's
	// id; Role the role it was asked for.
	Attached struct {
		At            time.Time
		Role, Session string
		Err           string
	}
	// Replayed is _relay/replayed: the replay of a conversation is over.
	Replayed struct {
		At        time.Time
		Session   string
		Truncated bool // relay dropped the oldest history; see Conv.Truncated
	}
	// ConversationEnded is the answer to ending a conversation.
	ConversationEnded struct {
		At      time.Time
		Session string
		Err     string
	}
)

// Events from the user in hub mode. Events of the single-session kind
// (Submit, Interrupt, PaneKey and so on) apply to the conversation in
// focus.
type (
	// FocusIndex brings a role's conversation on screen, in the mode the
	// operator was in: 1 (moving) or alt+1 (typing) is Index 0.
	FocusIndex struct {
		At    time.Time
		Index int
	}
	ListMove struct {
		At    time.Time
		Delta int
	}
	// ListPanel is tab on the list: the cursor goes to the other panel,
	// from the roles to the pages and back, and each panel keeps to its
	// own rows.
	ListPanel struct{ At time.Time }
	// ListOpen is enter on the list: the role under the cursor, typing.
	ListOpen          struct{ At time.Time }
	StartConversation struct{ At time.Time }
	AskEnd            struct{ At time.Time } // X on the conversation
	ConfirmEnd        struct {
		At  time.Time
		Yes bool
	}
)

func (e HubConnected) at() time.Time      { return e.At }
func (e RosterUpdate) at() time.Time      { return e.At }
func (e Routed) at() time.Time            { return e.Event.at() }
func (e Attached) at() time.Time          { return e.At }
func (e Replayed) at() time.Time          { return e.At }
func (e ConversationEnded) at() time.Time { return e.At }
func (e FocusIndex) at() time.Time        { return e.At }
func (e ListMove) at() time.Time          { return e.At }
func (e ListPanel) at() time.Time         { return e.At }
func (e ListOpen) at() time.Time          { return e.At }
func (e StartConversation) at() time.Time { return e.At }
func (e AskEnd) at() time.Time            { return e.At }
func (e ConfirmEnd) at() time.Time        { return e.At }

// Effects for the hub's shell.
type (
	// ForSession is an effect of Reduce for the conversation with this
	// session id.
	ForSession struct {
		Session string
		Effect  Effect
	}
	// Attach opens a role's conversation: session/load of Session when
	// relay listed one, else session/new for Role.
	Attach struct{ Role, Session string }
	// EndConversation asks relay to end the conversation.
	EndConversation struct{ Session string }
	// SendSeen tells relay the operator has seen the conversation
	// through Turn.
	SendSeen struct {
		Session string
		Turn    int
	}
)

func (ForSession) effect()      {}
func (Attach) effect()          {}
func (EndConversation) effect() {}
func (SendSeen) effect()        {}

// ReduceHub applies one event. It never mutates h's slices in place. An
// operator's event that the surface does not take (see HubSurface) is
// dropped whole: whatever the shell made of a key, it acts only where
// the keys are.
func ReduceHub(h Hub, e Event) (Hub, []Effect) {
	out, fx := reduceHubTop(h, e)
	out.App = settleSurface(out.App, HubSurfaceID(out), e.at())
	return out, fx
}

func reduceHubTop(h Hub, e Event) (Hub, []Effect) {
	h.App = noteReveal(h.App, e)
	surf := HubSurface(h)
	id := HubSurfaceID(h)
	if !surf.takes(e) {
		return h, nil
	}
	if need := authorityOf(e, surf, h.App); !h.App.mayTake(need, id, e.at()) {
		h.Notice = h.App.refusal(need)
		return h, nil
	}
	if k, ok := e.(KeyPressed); ok {
		h.App.KeyReplayed, h.App.Pressed = k.Replayed, true
	}
	h.Roles = slices.Clone(h.Roles)
	h.Convs = slices.Clone(h.Convs)
	h.Ended = slices.Clone(h.Ended)
	h.Drafts = slices.Clone(h.Drafts)
	h.Restore = pending(h.Restore, e)
	r := &hubReducer{h: h}
	if _, ok := e.(Unbound); ok && (surf.Kind == SurfaceEditor || surf.Kind == SurfaceReadyInput) {
		r.h.Notice = EditorPasteNote // only a paste reaches the editor as Unbound
	} else {
		r.apply(e)
	}
	r.restoreHub(e.at())
	r.settlePage()
	r.clampPageCursor()
	r.settleColumn()
	r.settle(e.at())
	r.markSeen(e.at())
	if !fromOperator(e) && surf.Typing() && !HubSurface(r.h).Typing() && h.App.Pressed {
		keepTypingHub(&r.h, h, surf)
	}
	return r.h, r.fx
}

// draftOf is the role's draft, made when asked.
func (r *hubReducer) draftOf(role string) *Draft {
	for i := range r.h.Drafts {
		if r.h.Drafts[i].Role == role {
			return &r.h.Drafts[i]
		}
	}
	r.h.Drafts = append(r.h.Drafts, Draft{Role: role})
	return &r.h.Drafts[len(r.h.Drafts)-1]
}

// DraftOf is the role's draft (empty for none yet).
func (h Hub) DraftOf(role string) Draft {
	for _, d := range h.Drafts {
		if d.Role == role {
			return d
		}
	}
	return Draft{Role: role}
}

// SetDraftText is h with the text of role's draft as the shell's input
// holds it: the one path by which typed text reaches the core.
func SetDraftText(h Hub, role, text string) Hub {
	h.Drafts = slices.Clone(h.Drafts)
	r := &hubReducer{h: h}
	r.draftOf(role).Text = text
	return r.h
}

// onScreen is the session of the conversation the operator can see the
// whole of: in focus and not behind the list, the help or the end
// question. It is "" when there is none.
func (h Hub) onScreen() string {
	c := h.Focused()
	if c == nil || h.List || h.EndAsk || h.Help || h.Ready.Open {
		return ""
	}
	return c.Session
}

// settle acts on what a transition did to what is on screen, whatever
// caused it: the question whether to end a conversation is dropped when
// the conversation it was about is no longer in focus. Doing it here, on
// the change, means no way of moving about can skip it.
func (r *hubReducer) settle(at time.Time) {
	h := &r.h
	if h.EndAsk {
		if c := h.Focused(); c == nil || c.Session != h.EndSession {
			h.EndAsk = false
			h.Notice = "the conversation changed, so it was not ended"
		}
	}
}

type hubReducer struct {
	h  Hub
	fx []Effect
}

func (r *hubReducer) emit(f Effect) { r.fx = append(r.fx, f) }

// convIndex is where the conversation for a role is in h.Convs, or -1.
func (r *hubReducer) convIndex(role string) int {
	c := r.h.ConvOf(role)
	if c == nil {
		return -1
	}
	return slices.IndexFunc(r.h.Convs, func(x Conv) bool { return x.Session == c.Session && x.Role == c.Role })
}

func (r *hubReducer) sessionIndex(session string) int {
	if session == "" {
		return -1
	}
	return slices.IndexFunc(r.h.Convs, func(x Conv) bool { return x.Session == session })
}

func newConv(session, role string) Conv {
	return Conv{Session: session, Role: role, State: State{Shared: true, Transcript: Transcript{Open: true}}}
}

func (r *hubReducer) apply(e Event) {
	h := &r.h
	switch e.(type) {
	case Tick, TerminalReady, Printed, HubConnected, RosterUpdate, Routed, Attached, Replayed,
		ConversationEnded, CardsLoaded, CardsChanged, CardOpDone, AgentExited,
		ReadyLoaded, ReadyChanged, ReplyDone, UndoDone, ActDone, LinksLoaded, LinksChanged, LinkDone:
	default:
		h.Notice = "" // a key was pressed
	}
	switch e := e.(type) {
	case HubConnected:
		h.Connected = true
		h.Agent, h.Title, h.Version = e.Agent, e.Title, e.Version
		h.KeepsKnown, h.Keeps = e.KeepsKnown, e.Keeps
		// The board is the connection's: it is asked for now, before any
		// conversation opens.
		h.App.Live = true
		h.App.Links.InertText = e.InertText
		// The live links first, so what the board and the ready view
		// hold can be drawn against them at once.
		r.withApp(func(rd *reducer) { rd.askLinks(); rd.askCards() })
		r.askReady()
		if h.Open != "" {
			r.focus(h.Open, true, e.At)
			h.App.Moving = false // opened to talk to it
		}
	case RosterUpdate:
		r.roster(e)
	case Routed:
		r.routed(e)
	case CardsLoaded, CardsChanged, CardOpDone:
		r.toApp(e, false)
	case LinksLoaded, LinksChanged:
		r.toApp(e, false)
		// A link that became live, or stopped being, changes what the
		// ready view's list holds.
		r.keepReadyLinks()
	case LinkDone:
		// Whichever list sent it takes the answer: the ready view's, or
		// the board's.
		r.ready(e)
		r.toApp(e, false)
	case ReadyLoaded, ReadyChanged, ReplyDone, UndoDone, ActDone, ReadyOpen, ReadyKey:
		r.ready(e)
	case PaneKey:
		if h.List {
			return // the pane does not have the keys
		}
		r.toApp(e, true)
	case Attached:
		r.attached(e)
	case Replayed:
		if i := r.sessionIndex(e.Session); i >= 0 {
			h.Convs[i].Loaded = true
			h.Convs[i].Truncated = e.Truncated
			// A call still open when the replay ends is running if the
			// turn is (it was started on another device and its update will
			// arrive live). It stops only when the roster says no turn runs;
			// before the roster has come, the roster going idle closes it.
			if r.turnIdle(h.Convs[i]) {
				r.toConv(i, ReplayEnd{At: e.At}, false)
			}
		}
	case ConversationEnded:
		r.ended(e)
	case AgentExited:
		if h.Gone {
			return
		}
		h.Gone, h.Exit = true, e.Err
		h.App.Live = false
		for i := range h.Convs {
			r.toConv(i, e, false)
		}
		r.emit(Quit{})
	case Tick, TerminalReady, Printed, KeyPressed:
	case FocusIndex:
		if e.Index >= 0 && e.Index < len(h.Roles) {
			r.focus(h.Roles[e.Index].ID, false, e.At)
		}
	case Move:
		r.column(e.Delta, e.At)
	case Type:
		r.startTyping(e.At)
	case StopTyping:
		h.App.Moving = true
	case Unbound:
		h.Notice = UnboundNote
	case ListMove:
		if h.List {
			r.moveCursor(e.Delta)
		}
	case ListPanel:
		if h.List {
			r.switchPanel()
		}
	case ListOpen:
		switch {
		case h.List && h.CursorPage != "":
			r.openPage(h.CursorPage, e.At)
		case h.List && h.RoleByID(h.Cursor) != nil:
			r.focus(h.Cursor, false, e.At)
			h.App.Moving = false
		}
	case StartConversation:
		if h.Focus != "" && h.Focused() == nil && !h.List {
			r.ensureAttached(h.Focus, true)
		}
	case AskEnd:
		if c := h.Focused(); c != nil && c.Attached && c.Session != "" && !h.Ending && !h.List {
			h.EndAsk, h.EndSession = true, c.Session
		}
	case ConfirmEnd:
		if !h.EndAsk {
			return
		}
		h.EndAsk = false
		if c := h.Focused(); e.Yes && c != nil && c.Session != "" && c.Session == h.EndSession {
			h.Ending = true
			r.emit(EndConversation{Session: c.Session})
		}
	case ToggleHelp:
		h.Help = !h.Help
	case Pasted:
		if h.Focus == "" || e.Text == "" || r.focusedExited() {
			return // not at the input
		}
		p := r.draftOf(h.Focus).paste(e.Text)
		r.emit(InsertInput{Role: h.Focus, Text: p.Token()})
	case Submit:
		if strings.TrimSpace(e.Text) == "" || h.Focus == "" || h.List {
			return
		}
		if h.RosterLoaded && h.RoleByID(h.Focus) == nil {
			// The role has gone: nothing to send to. The text goes back.
			h.Notice = "no role " + oneLineText(h.Focus) + ": nothing was sent"
			r.emit(RestoreInput{Role: h.Focus, Text: e.Text})
			return
		}
		if h.Focused() == nil {
			r.ensureAttached(h.Focus, true)
		}
		e.Pastes = r.draftOf(h.Focus).take(e.Text) // the message carries its pastes
		r.toFocused(e)
	case Interrupt:
		r.interrupt(e)
	case EOF:
		r.emit(Quit{}) // detach only; see interrupt
	default:
		r.toFocused(e)
	}
}

// col is the column with the keys. With no role in focus there is no
// conversation column, so the keys are in the list unless the pane has
// them.
func (h Hub) col() Column {
	switch {
	case h.List:
		return ColumnList
	case h.App.PaneFocus:
		return ColumnPane
	case h.Focus == "":
		return ColumnList
	}
	return ColumnConversation
}

// has says a column has something in it: the conversation only with a
// role in focus, the pane only with something to show.
func (h Hub) has(col Column) bool {
	switch col {
	case ColumnList:
		return true
	case ColumnConversation:
		return h.Focus != ""
	case ColumnPane:
		return h.PaneShown()
	}
	return false
}

// column is h or l: the keys go to the next column with something in
// it, delta's way, and stay put at the edge. The pane is entered and
// left as a toggle, which drops what was unsent there and refuses while
// a request has the keys.
func (r *hubReducer) column(delta int, at time.Time) {
	h := &r.h
	h.App.Moving = true
	if delta == 0 {
		return
	}
	step := Column(1)
	if delta < 0 {
		step = -1
	}
	to := h.col() + step
	for to >= ColumnList && to <= ColumnPane && !h.has(to) {
		to += step
	}
	if to < ColumnList || to > ColumnPane {
		return
	}
	r.toColumn(to, at)
}

// toColumn gives the keys to column to.
func (r *hubReducer) toColumn(to Column, at time.Time) {
	h := &r.h
	if h.App.PaneFocus && to != ColumnPane {
		r.toApp(PaneKey{At: at, Action: PaneToggle}, true)
		if h.App.PaneFocus {
			return // the pane is waiting on relay, and keeps the keys
		}
	}
	switch to {
	case ColumnList:
		if !h.List {
			h.List = true
			// Coming to the list from a page leaves the cursor on it.
			if h.CursorPage == "" && h.Focus != "" {
				h.Cursor = h.Focus
			}
			r.clampCursor()
		}
	case ColumnConversation:
		h.List = false
	case ColumnPane:
		h.List = false
		if !h.App.PaneFocus {
			r.toApp(PaneKey{At: at, Action: PaneToggle}, true)
		}
	}
}

// hasConversation says the role has a conversation, live or attached.
func (h Hub) hasConversation(role string) bool {
	if h.ConvOf(role) != nil {
		return true
	}
	r := h.RoleByID(role)
	return r != nil && r.Conv != nil
}

// startTyping is i, or enter on the conversation: the keys go to the
// conversation in focus, to type. With no role in focus there is
// nothing to type into, and the status line says so.
func (r *hubReducer) startTyping(at time.Time) {
	h := &r.h
	if h.Focus == "" {
		h.Notice = "no role in focus: pick one first"
		return
	}
	r.toColumn(ColumnConversation, at)
	if h.col() == ColumnConversation {
		h.App.Moving = false
	}
}

// settleColumn keeps the keys somewhere they can be: with no role in
// focus there is no conversation to have them, so the list does; and
// anywhere but the conversation is moving.
func (r *hubReducer) settleColumn() {
	h := &r.h
	if h.Focus == "" && !h.List && !h.App.PaneFocus {
		h.List = true
		r.clampCursor()
	}
	if h.List {
		h.App.PaneFocus = false // one column has the keys
	}
	if h.List || h.App.PaneFocus || h.Focus == "" {
		h.App.Moving = true
	}
}

// toFocused applies a single-session event to the conversation in focus.
func (r *hubReducer) toFocused(e Event) {
	if r.h.List {
		return
	}
	if i := r.convIndex(r.h.Focus); i >= 0 {
		r.toConv(i, e, true)
	}
}

// toConv reduces one conversation, with the app around it, and maps its
// effects. user says the event came from the operator, so Quit means
// quit.
func (r *hubReducer) toConv(i int, e Event, user bool) {
	shown := r.h.Focus != "" && i == r.convIndex(r.h.Focus)
	c := &r.h.Convs[i]
	var fx []Effect
	r.h.App, c.State, fx = reduce(r.h.App, c.State, e, shown)
	for _, f := range fx {
		r.mapEffect(*c, f, user)
	}
}

// toApp applies an event about the connection's own state: the board,
// or a key for the pane. The pane shows the conversation in focus beside
// the board, so the event is reduced with that conversation when there
// is one, and with none otherwise: the board works with no conversation
// open.
func (r *hubReducer) toApp(e Event, user bool) {
	if i := r.convIndex(r.h.Focus); r.h.Focus != "" && i >= 0 {
		r.toConv(i, e, user)
		return
	}
	r.withApp(func(rd *reducer) { rd.apply(e) })
}

// withApp runs f on the app with no conversation, and maps its effects.
func (r *hubReducer) withApp(f func(*reducer)) {
	rd := &reducer{a: r.h.App, shown: true}
	rd.a.Board.cards = slices.Clone(rd.a.Board.cards)
	f(rd)
	r.h.App = rd.a
	for _, x := range rd.fx {
		r.mapEffect(Conv{}, x, false)
	}
}

func (r *hubReducer) mapEffect(c Conv, f Effect, user bool) {
	switch f := f.(type) {
	case RequestCards, SendCardOp, RequestReady, SendReply, SendUndo, SendAct, RequestLinks, SendLink:
		// The board's and the ready view's calls are the connection's,
		// about no conversation.
		r.emit(f)
	case RestoreInput:
		r.giveBack(c.Role, f)
	case Quit:
		if user {
			r.emit(f)
		}
	default:
		r.emit(ForSession{Session: c.Session, Effect: f})
	}
}

// oneLineText is s on one line, for a note.
func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

// interrupt is Ctrl-C: it stops what is running in the conversation in
// focus, here or on another device, and otherwise quits.
func (r *hubReducer) interrupt(e Interrupt) {
	h := &r.h
	c := h.Focused()
	if c == nil && !h.List && !e.InputEmpty {
		return // Ctrl-C clears the line; there is nothing else to stop
	}
	if c == nil || h.List {
		r.emit(Quit{}) // detach
		return
	}
	if role := h.RoleByID(h.Focus); c.State.Phase == Idle && e.InputEmpty && role != nil && role.Conv != nil &&
		role.Conv.Session == c.Session && role.Conv.Turn != TurnIdle && role.Conv.Turn != "" {
		// A turn another device started, or a prompt waiting its turn.
		r.emit(ForSession{Session: c.Session, Effect: SendCancel{}})
		return
	}
	st := c.State
	if (st.Phase == Busy && !st.Turn.Cancelling) || (st.Phase == Idle && !e.InputEmpty) {
		// A turn of ours is stopped, on purpose and in view (its own
		// requests are cancelled with it), or the line is cleared.
		r.toFocused(e)
		return
	}
	// Quitting only detaches. No request in any conversation is answered:
	// agentloop takes "cancelled" as a denial, and relay holds an
	// unanswered request for the operator and tells them.
	r.emit(Quit{})
}

// OnScreen is what the main area shows: a page, or a role's
// conversation, never both. Every reader of what is open (the title bar,
// the roles panel, the pages panel) reads it, so none of them has to
// remember that a page can be open over a role in focus.
type OnScreen struct {
	Page *Page
	Role string
}

// Shown is what the main area shows now.
func (h Hub) Shown() OnScreen {
	if pg := h.App.Board.OpenPage(); pg != nil {
		return OnScreen{Page: pg}
	}
	return OnScreen{Role: h.Focus}
}

// ListRows is what the list holds, top to bottom: the roles, then the
// pages. Each row is a role id or a page id, and Page says which.
type ListRow struct {
	ID   string
	Page bool
}

// ListRows are the rows of the list: every role, then every page relay
// listed, the board first. With no board there are no pages.
func (h Hub) ListRows() []ListRow {
	rows := make([]ListRow, 0, len(h.Roles)+len(h.App.Board.Pages))
	for _, r := range h.Roles {
		rows = append(rows, ListRow{ID: r.ID})
	}
	if h.App.Board.Loaded && !h.App.Board.Unavailable {
		for _, p := range h.App.Board.Pages {
			rows = append(rows, ListRow{ID: p.ID, Page: true})
		}
	}
	return rows
}

// cursorRow is where the cursor is in rows, or -1.
func (h Hub) cursorRow(rows []ListRow) int {
	return slices.IndexFunc(rows, func(x ListRow) bool {
		if h.CursorPage != "" {
			return x.Page && x.ID == h.CursorPage
		}
		return !x.Page && x.ID == h.Cursor
	})
}

// moveCursor moves the cursor within its own panel and stops at the
// ends: the roles and the pages are two lists, and a key that goes past
// the last role does not land on a page. ListPanel moves between them.
func (r *hubReducer) moveCursor(delta int) {
	h := &r.h
	var group []ListRow
	for _, row := range h.ListRows() {
		if row.Page == (h.CursorPage != "") {
			group = append(group, row)
		}
	}
	if len(group) == 0 {
		return
	}
	from := slices.IndexFunc(group, func(x ListRow) bool {
		if h.CursorPage != "" {
			return x.ID == h.CursorPage
		}
		return x.ID == h.Cursor
	})
	if from < 0 {
		from, delta = 0, 0
	}
	to := group[min(max(from+delta, 0), len(group)-1)]
	if to.Page {
		h.CursorPage = to.ID
	} else {
		h.Cursor, h.CursorPage = to.ID, ""
	}
}

// switchPanel puts the cursor on the other panel: the roles' on the
// open page or the first page, and the pages' on the role in focus or the
// first role. With nothing in the other panel it stays.
func (r *hubReducer) switchPanel() {
	h := &r.h
	if h.CursorPage != "" {
		if len(h.Roles) > 0 {
			h.CursorPage = ""
			if h.RoleByID(h.Cursor) == nil || h.Cursor == "" {
				h.Cursor = h.Roles[0].ID
			}
		}
		return
	}
	var pages []ListRow
	for _, row := range h.ListRows() {
		if row.Page {
			pages = append(pages, row)
		}
	}
	if len(pages) > 0 {
		h.CursorPage = pages[0].ID
	}
}

// openPage opens a page in the main area at full width: the pane has the
// keys and draws it. A page of the agent's holds one surface, which is
// opened at its top; the board is the pane's list of cards.
func (r *hubReducer) openPage(id string, at time.Time) {
	h := &r.h
	b := &h.App.Board
	pg := b.PageByID(id)
	if pg == nil {
		return
	}
	b.Items = false
	b.Page = id
	if b.Fresh[id] { // seen now
		b.Fresh = maps.Clone(b.Fresh)
		delete(b.Fresh, id)
	}
	b.Input, b.Confirm = nil, 0
	switch {
	case pg.Kind == PagePage && len(b.Shown(id)) > 0:
		b.SelID, b.Detail, b.Line, b.Col, b.Box = b.Shown(id)[0].ID, true, 0, 0, nil
		b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
	case pg.Kind == PageBoard:
		b.Detail, b.Line, b.Col, b.Box = false, 0, 0, nil
		if !b.onBoard(b.SelID) {
			if l := b.Shown(PageBoard); len(l) > 0 {
				b.SelID = l[0].ID
			}
		}
	}
	h.CursorPage = id
	r.toColumn(ColumnPane, at)
}

// clampPageCursor puts the list's cursor back on a role when the page it
// was on is no longer listed.
func (r *hubReducer) clampPageCursor() {
	h := &r.h
	if h.CursorPage != "" && h.App.Board.PageByID(h.CursorPage) == nil {
		h.CursorPage = ""
	}
}

// settlePage keeps the open page true to what is on screen, whatever
// caused it: a page is open only while the pane has the keys and relay
// still lists it. When it closes, the cursor goes back to its row if the
// list has the keys, and a page's surface no longer fills the board's
// pane.
func (r *hubReducer) settlePage() {
	h := &r.h
	b := &h.App.Board
	if b.Page == "" {
		return
	}
	pg := b.OpenPage()
	if h.App.PaneFocus && pg != nil {
		return
	}
	if pg != nil && h.List {
		h.CursorPage = pg.ID
	} else if !h.List {
		h.CursorPage = ""
	}
	if pg == nil || pg.Kind == PagePage {
		b.Detail, b.Box = false, nil
		b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
	}
	b.Page = ""
	// The board is drawn again: what a key acts on is a card it lists.
	if !b.onBoard(b.SelID) {
		b.SelID = 0
		if l := b.Shown(PageBoard); len(l) > 0 {
			b.SelID = l[0].ID
		}
	}
	if pg == nil && h.App.PaneFocus {
		h.App.PaneFocus = false
	}
}

func (r *hubReducer) clampCursor() {
	h := &r.h
	r.clampPageCursor()
	if h.RoleByID(h.Cursor) == nil {
		h.Cursor = ""
		if len(h.Roles) > 0 {
			h.Cursor = h.Roles[0].ID
		}
	}
}

// focus brings a role's conversation on screen, attaching to it when
// relay lists one. force opens one when there is none.
func (r *hubReducer) focus(role string, force bool, at time.Time) {
	h := &r.h
	// The operator came to the role for its conversation: the keys go to
	// it, not to the pane or the list they left. The board keeps its
	// place; what was unsent in the pane goes, as leaving it with h does.
	if h.App.PaneFocus {
		r.toApp(PaneKey{At: at, Action: PaneToggle}, true)
		h.App.PaneFocus = false
	}
	h.Focus, h.Cursor, h.CursorPage, h.List = role, role, "", false
	h.EndAsk, h.Ending = false, false
	r.ensureAttached(role, force)
}

// ensureAttached makes sure a conversation is attached or attaching for
// the role: a live one in the roster, or, with force, a new one.
func (r *hubReducer) ensureAttached(role string, force bool) {
	h := &r.h
	if h.ConvOf(role) != nil {
		return
	}
	if rl := h.RoleByID(role); rl != nil && rl.Conv != nil && !slices.Contains(h.Ended, rl.Conv.Session) {
		c := newConv(rl.Conv.Session, role)
		c.InRoster = true // the roster is where the session came from
		h.Convs = append(h.Convs, c)
		r.emit(Attach{Role: role, Session: rl.Conv.Session})
		return
	}
	if force {
		h.Convs = append(h.Convs, newConv("", role))
		r.emit(Attach{Role: role})
	}
}

// routed hands an event to the conversation it names, which a replay may
// meet before its attach has been answered.
func (r *hubReducer) routed(e Routed) {
	i := r.sessionIndex(e.Session)
	if i < 0 {
		if e.Session == "" || slices.Contains(r.h.Ended, e.Session) {
			return
		}
		r.h.Convs = append(r.h.Convs, newConv(e.Session, ""))
		i = len(r.h.Convs) - 1
	}
	// More of the conversation has come in, so whatever the roster said
	// about it closing is out of date until the roster says it again.
	r.h.Convs[i].Closed = false
	switch e.Event.(type) {
	case PromptDone, PromptFailed:
		// A turn this client ran was seen live; a fresh conversation has no
		// replay to wait for.
		r.h.Convs[i].Loaded = true
	}
	r.toConv(i, e.Event, false)
}

func (r *hubReducer) attached(e Attached) {
	h := &r.h
	if e.Err != "" {
		i := slices.IndexFunc(h.Convs, func(x Conv) bool {
			return x.Role == e.Role && !x.Attached && (x.Session == "" || x.Session == e.Session)
		})
		if i >= 0 {
			r.dropConv(i)
		}
		if e.Session != "" {
			// Not live any more, whatever a roster still in flight says.
			h.Ended = h.noteEnded(e.Session)
		}
		h.Notice = "could not open the conversation: " + oneLineText(e.Err)
		return
	}
	if slices.Contains(h.Ended, e.Session) {
		return
	}
	byRole := slices.IndexFunc(h.Convs, func(x Conv) bool { return x.Role == e.Role && x.Session == "" })
	bySession := r.sessionIndex(e.Session)
	switch {
	case bySession >= 0 && byRole >= 0:
		// The replay got here first and made a conversation of its own:
		// the two are one, and the messages that waited go first.
		h.Convs[bySession].State.Queue = append(slices.Clone(h.Convs[byRole].State.Queue), h.Convs[bySession].State.Queue...)
		h.Convs = slices.Delete(h.Convs, byRole, byRole+1)
		bySession = r.sessionIndex(e.Session)
	case bySession < 0 && byRole >= 0:
		h.Convs[byRole].Session = e.Session
		bySession = byRole
	case bySession < 0:
		h.Convs = append(h.Convs, newConv(e.Session, e.Role))
		bySession = len(h.Convs) - 1
	}
	c := &h.Convs[bySession]
	c.Role, c.Attached = e.Role, true
	if rl := h.RoleByID(e.Role); rl != nil && rl.Conv != nil && rl.Conv.Session == e.Session {
		c.InRoster = true // the roster already lists it
	}
	r.toConv(bySession, ConvAttached{At: e.At}, false)
}

// giveBack puts a message that was not sent back where the operator
// will find it: its pastes in the role's draft, its text (by the shell)
// in the role's input.
func (r *hubReducer) giveBack(role string, f RestoreInput) {
	if role == "" {
		return
	}
	r.draftOf(role).giveBack(f.Pastes)
	r.emit(RestoreInput{Role: role, Text: f.Text})
}

// dropConv removes conversation i; what it still had queued goes back to
// its role. Before the operator has pressed a key, a conversation in
// focus that goes leaves the keys moving: the start may move them (see
// App.Pressed), and a role with no conversation has nothing to type into,
// so the R meant for the dashboard would land in its input. After a key,
// the keys stay where the operator put them (see keeptyping.go).
func (r *hubReducer) dropConv(i int) {
	c := r.h.Convs[i]
	r.h.Convs = slices.Delete(r.h.Convs, i, i+1)
	if len(c.State.Queue) > 0 {
		q := joinQueued(c.State.Queue)
		r.giveBack(c.Role, RestoreInput{Text: q.Text, Pastes: q.Pastes})
	}
	if c.Role == r.h.Focus && r.h.Focused() == nil && !r.h.App.Pressed {
		r.h.App.Moving = true
	}
}

// focusedExited says the conversation in focus has exited, so its input
// takes nothing.
func (r *hubReducer) focusedExited() bool {
	c := r.h.Focused()
	return c != nil && c.State.Phase == Exited
}

func (r *hubReducer) ended(e ConversationEnded) {
	h := &r.h
	h.Ending = false
	if e.Err != "" {
		h.Notice = "could not end the conversation: " + oneLineText(e.Err)
		return
	}
	if i := r.sessionIndex(e.Session); i >= 0 {
		r.dropConv(i)
	}
	h.Ended = h.noteEnded(e.Session)
	h.EndAsk = false
	h.Notice = "conversation ended"
}

// turnIdle says the roster is loaded and lists no running or queued turn
// for the conversation.
func (r *hubReducer) turnIdle(c Conv) bool {
	if !r.h.RosterLoaded {
		return false
	}
	for _, rl := range r.h.Roles {
		if rl.Conv != nil && rl.Conv.Session == c.Session {
			return rl.Conv.Turn != TurnRunning && rl.Conv.Turn != TurnQueued
		}
	}
	return true
}

// roster replaces the roster and settles the conversations against it.
func (r *hubReducer) roster(e RosterUpdate) {
	h := &r.h
	if e.Err != "" {
		h.Notice = "no roster: " + oneLineText(e.Err)
		return
	}
	old := h.Roles
	h.Roles = slices.Clone(e.Roles)
	h.RosterLoaded = true
	// A session the roster no longer lists cannot come back from a stale
	// roster, so it need not be remembered.
	h.Ended = slices.DeleteFunc(slices.Clone(h.Ended), func(s string) bool {
		return !slices.ContainsFunc(e.Roles, func(r Role) bool { return r.Conv != nil && r.Conv.Session == s })
	})
	r.clampCursor()
	r.reconcile(old)
	if h.Focus != "" && h.RoleByID(h.Focus) == nil {
		// The pane keeps the keys if it had them; otherwise the list takes
		// them (settleColumn).
		h.Notice = "no role " + oneLineText(h.Focus)
		h.Focus = ""
	}
}

// reconcile settles the conversations against the roster. old is the
// roster before this update, or nil.
func (r *hubReducer) reconcile(old []Role) {
	h := &r.h
	for i := len(h.Convs) - 1; i >= 0; i-- {
		c := &h.Convs[i]
		if c.Role == "" { // adopt a replay's conversation once a role lists it
			for _, rl := range h.Roles {
				if rl.Conv != nil && rl.Conv.Session == c.Session {
					c.Role = rl.ID
				}
			}
		}
		rl := h.RoleByID(c.Role)
		if rl != nil && rl.Conv != nil && rl.Conv.Session == c.Session && c.Session != "" {
			c.InRoster = true
			continue
		}
		if c.InRoster {
			// Listed before, listed no more: it ended, perhaps on another
			// device.
			if c.Role == h.Focus {
				h.Notice = "the conversation ended"
			}
			r.dropConv(i)
		}
	}
	// What a conversation left open can be closed once relay says no turn
	// runs: after one ran, or after the attach.
	for i := range h.Convs {
		c := &h.Convs[i]
		rl := h.RoleByID(c.Role)
		if rl == nil || rl.Conv == nil || rl.Conv.Session != c.Session || !c.Attached {
			continue
		}
		was := TurnIdle
		for _, o := range old {
			if o.ID == rl.ID && o.Conv != nil && o.Conv.Session == c.Session {
				was = o.Conv.Turn
			}
		}
		if rl.Conv.Turn == TurnIdle && (!c.Closed || was != TurnIdle) {
			c.Closed = true
			r.toConv(i, RemoteIdle{}, false)
		}
	}
	// A conversation opened elsewhere, in the role on screen.
	if h.Focus != "" && !h.List {
		r.ensureAttached(h.Focus, false)
	}
}

// markSeen tells relay the operator has seen the conversation in focus
// through its latest turn, once that turn is on screen: the conversation
// is attached, shown, scrolled to its end, and no turn runs.
func (r *hubReducer) markSeen(time.Time) {
	h := &r.h
	if h.List || h.Focus == "" {
		return
	}
	i := r.convIndex(h.Focus)
	rl := h.RoleByID(h.Focus)
	if i < 0 || rl == nil || rl.Conv == nil {
		return
	}
	c := &h.Convs[i]
	rc := rl.Conv
	if !c.Attached || !c.Loaded || h.Help || h.EndAsk || h.App.PaneFocus ||
		c.Session != rc.Session || c.State.Phase == Exited || c.State.Transcript.Scroll != 0 ||
		!rc.Unread || rc.Turn != TurnIdle || rc.Turns <= c.SeenSent {
		return
	}
	c.SeenSent = rc.Turns
	r.emit(SendSeen{Session: c.Session, Turn: rc.Turns})
}
