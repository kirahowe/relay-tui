package core

import (
	"fmt"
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
	// Main says relay names it the main role, the one that coordinates the
	// others; relay sends it first. Reach is what relay says the role can
	// touch: "house" (the operator's things, nothing sent out), "public"
	// (nothing private) or "web" (public, and reaches the internet).
	Main  bool
	Reach string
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
	// Thread is set when this is a read-only view of a thread (a task, or a
	// conversation that has ended) rather than a session: its Session is
	// ThreadSession, no ACP session is behind it, and nothing can be sent.
	// ReadErr says why its transcript could not be read.
	Thread  *Thread
	ReadErr string
	State   State
}

// Hub is the whole client state in hub mode: the app, which holds the
// board, beside the roster and the conversations.
type Hub struct {
	// ChatBeside says the client draws the chat at the right of an open page
	// rather than under it, which decides where the arrow keys move between
	// them (Layout). The shell sets it from the screen before each event.
	ChatBeside bool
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
	// Home is how relay says the main screen starts, as of the last roster;
	// Grew says relay once said there was something to list beside the
	// conversation, which the sidebar then keeps showing (see Bare).
	Home Home
	Grew bool
	// Threads are what relay says each role has been doing: its
	// conversations and its tasks (see threads.go).
	Threads       []Thread
	ThreadsLoaded bool
	// Older are the roles whose retired threads are listed.
	Older []string
	// Current are the roles' conversations that are open, when it is not
	// the role's latest.
	Current []RoleSession
	Convs   []Conv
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
	// CursorThread is the thread under the cursor, when it is on a thread
	// under Cursor's role; CursorOlder, that role's "older" line.
	CursorThread string
	CursorOlder  bool
	List         bool
	// Into says the keys are inside the box they are on (the roles, the
	// pages, the conversation) rather than choosing between boxes; Chat
	// says the chat box has them, and typing is the chat box entered
	// (App.Moving false). A page open has its own flag, App.PaneFocus,
	// for the keys inside it. See Place, which reads them as one.
	Into, Chat bool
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
	// Settings is relay's settings overlay (see settings.go).
	Settings Settings
	// CursorSettings says the list's cursor is on the Settings line at the
	// foot of the sidebar (BoxSettings).
	CursorSettings bool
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

// Home is how relay says the main screen starts (_relay/roles, "home"):
// Alone says the steward is alone, with nothing on the board or a page, no
// helper and at most one conversation, so there is nothing to list beside
// the conversation. Welcome is relay's words for a conversation that has
// not begun, one paragraph a line. The client decides none of it.
type Home struct {
	Alone   bool
	Welcome []string
}

// Bare says the screen is just the conversation with the steward, with no
// sidebar: relay said there is nothing to list, and has not said otherwise
// since. The sidebar comes the first time there is something in it, and
// stays.
func (h Hub) Bare() bool { return h.Home.Alone && !h.Grew }

// MainRole is the id of the role relay marks as the main one, or "".
func (h Hub) MainRole() string {
	for _, r := range h.Roles {
		if r.Main {
			return r.ID
		}
	}
	return ""
}

// NewHub is the state at start: open names the role to focus, or "".
func NewHub(open string) Hub {
	return Hub{Open: open, List: open == "", Into: open == "", App: App{Moving: true}}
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

// ConvOf is the conversation attached for a role, or nil: the one the
// operator has open when it is not the latest (Current), else the latest
// attached. A thread opened to be read counts only when it is the one open.
// A conversation whose role is not yet known counts when the roster lists
// its session under the role.
func (h Hub) ConvOf(role string) *Conv {
	if cur := h.currentSession(role); cur != "" {
		for i := range h.Convs {
			if h.Convs[i].Session == cur && h.Convs[i].Role == role {
				return &h.Convs[i]
			}
		}
	}
	for i := len(h.Convs) - 1; i >= 0; i-- {
		if h.Convs[i].Role == role && h.Convs[i].Thread == nil {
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
		// Home is how relay says the main screen starts (see Home).
		Home Home
		Err  string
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
	// ListJump is g or G inside the roles or the pages: the first row, or
	// the last.
	ListJump struct {
		At     time.Time
		Bottom bool
	}
	// ConvMove is k or j inside the conversation: the cursor walks the
	// items under the latest reply, then the lines scroll (Key).
	ConvMove struct {
		At    time.Time
		Delta int
		Key   TranscriptKey
	}
	// OpenReference is enter inside the conversation: the item the cursor
	// is on opens in the main area.
	OpenReference struct{ At time.Time }
	// ItemScroll scrolls the open item: by Delta lines, or to the top or
	// the bottom. Max is how far it can go, as drawn.
	ItemScroll struct {
		At          time.Time
		Delta       int
		Top, Bottom bool
		Max         int
	}
	// ItemClose is esc on an open item.
	ItemClose struct{ At time.Time }
	// Copy is y or Y inside the conversation: Text, as drawn (render.Copied),
	// goes to the clipboard. All says it is the whole conversation rather
	// than the reply in view. An empty Text says there was nothing to copy.
	Copy struct {
		At   time.Time
		Text string
		All  bool
		// Replayed says the key was pressed while relay-tui was
		// connecting, before the conversation was on screen: it copies
		// nothing.
		Replayed bool
	}
	// FocusStep is a key that moves the focus between the boxes, goes
	// into one, or comes back out (see Step).
	FocusStep struct {
		At     time.Time
		Intent Intent
	}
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
func (e ListJump) at() time.Time          { return e.At }
func (e FocusStep) at() time.Time         { return e.At }
func (e ConvMove) at() time.Time          { return e.At }
func (e OpenReference) at() time.Time     { return e.At }
func (e ItemScroll) at() time.Time        { return e.At }
func (e ItemClose) at() time.Time         { return e.At }
func (e Copy) at() time.Time              { return e.At }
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
	// relay listed one, else session/new for Role (relay opens the role's
	// latest, or with New a conversation of its own).
	Attach struct {
		Role, Session string
		// New asks for a conversation of its own, besides any the role has.
		New bool
	}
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
	case Tick, TerminalReady, Printed, HubConnected, RosterUpdate, ThreadsUpdate, ThreadRead, ThreadReopened, ThreadDumped, Routed, Attached, Replayed,
		ConversationEnded, CardsLoaded, CardsChanged, CardOpDone, AgentExited,
		ReadyLoaded, ReadyChanged, ReplyDone, UndoDone, ActDone, LinksLoaded, LinksChanged, LinkDone, SettingsScreenLoaded:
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
		r.emit(RequestThreads{})
		if h.Open != "" {
			// Opened on its conversation, not typing: typing starts
			// only when the operator asks (Enter, or i).
			r.focus(h.Open, true, e.At)
			r.goTo(Place{Box: BoxMain, In: true}, e.At)
		}
	case RosterUpdate:
		r.roster(e)
	case ThreadsUpdate:
		r.threads(e)
	case ThreadRead:
		r.threadRead(e)
	case DumpShown:
		r.dumpShown()
	case ThreadDumped:
		r.threadDumped(e)
	case ThreadReopened:
		if e.Err != "" {
			h.Notice = "could not bring it back: " + oneLineText(e.Err)
		}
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
			typing := h.chatTyping()
			r.focus(h.Roles[e.Index].ID, false, e.At)
			if typing {
				r.goTo(Place{Box: BoxChat, In: true}, e.At) // alt+N: still typing
			}
		}
	case FocusStep:
		r.focusStep(e)
	case SetupKey, SettingsScreenLoaded:
		var fx []Effect
		r.h, fx = reduceSettings(r.h, e)
		for _, f := range fx {
			r.emit(f)
		}
	case ConvMove:
		r.convMove(e)
	case OpenReference:
		// Enter in the conversation opens the reference chosen under a
		// reply, or, with none chosen, starts typing in the chat box.
		if st := r.focusedState(); st != nil && st.Pane.OnItem && SelectedIndex(*st) >= 0 {
			st.Pane.Detail, st.Pane.Scroll = true, 0
		} else {
			r.startTyping(e.At)
		}
	case ItemScroll:
		if st := r.focusedState(); st != nil && st.Pane.Detail {
			p := &st.Pane
			switch {
			case e.Top:
				p.Scroll = 0
			case e.Bottom:
				p.Scroll = max(e.Max, 0)
			default:
				p.Scroll = min(max(p.Scroll+e.Delta, 0), max(e.Max, 0))
			}
		}
	case Copy:
		r.copy(e)
	case ItemClose:
		if st := r.focusedState(); st != nil {
			st.Pane.Detail, st.Pane.Scroll = false, 0
		}
	case Type:
		r.startTyping(e.At)
	case StopTyping:
		if h.Chat {
			r.goTo(Place{Box: BoxChat}, e.At)
		}
	case Unbound:
		h.Notice = UnboundNote
	case ListMove:
		if h.List {
			r.moveCursor(e.Delta)
		}
	case ListJump:
		if h.List {
			r.jumpCursor(e.Bottom)
		}
	case StartNew:
		if h.List {
			r.startNew(e.At)
		}
	case ListOpen:
		switch {
		case h.List && h.CursorPage != "":
			r.openPage(h.CursorPage, e.At)
		case h.List && r.openRow(e.At):
		case h.List && h.RoleByID(h.Cursor) != nil:
			// Enter on a role opens its conversation, and the keys are
			// inside it: they move, they do not type. Enter again, or i,
			// starts typing (relay#261, relay#271).
			r.focus(h.Cursor, false, e.At)
			r.goTo(Place{Box: BoxMain, In: true}, e.At)
		}
	case StartConversation:
		if role := h.ChatRole(); role != "" && h.ConvOf(role) == nil && !h.List {
			r.ensureAttached(role, true)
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
		role := h.ChatRole()
		if role == "" || e.Text == "" || r.chatExited() {
			return // not at the input
		}
		f, note := r.draftOf(role).pasted(role, e.Text)
		h.Notice = note
		r.emit(f)
	case RevealPaste:
		role := h.ChatRole()
		if role == "" || r.chatExited() {
			return
		}
		f, note := r.draftOf(role).reveal(role, e.Cursor)
		h.Notice = note
		if f != nil {
			r.emit(f)
		}
	case Submit:
		role := h.ChatRole()
		if strings.TrimSpace(e.Text) == "" || role == "" || h.List {
			return
		}
		switch sl := ParseSlash(e.Text); sl.Kind {
		case SlashEscaped:
			e.Text = sl.Text // "//rest" is the line "/rest", sent as it is
		case SlashCommand:
			// Relay-tui's own: nothing goes to the role. The line's pastes
			// are released with it.
			r.draftOf(role).take(e.Text)
			var fx []Effect
			r.h, fx = FindCommand(sl.Name).Run(r.h, sl.Args)
			for _, f := range fx {
				r.emit(f)
			}
			return
		case SlashUnknown:
			h.Notice = UnknownCommandNote(sl.Name)
			r.emit(RestoreInput{Role: role, Text: e.Text})
			return
		}
		if h.RosterLoaded && h.RoleByID(role) == nil {
			// The role has gone: nothing to send to. The text goes back.
			h.Notice = "no role " + oneLineText(role) + ": nothing was sent"
			r.emit(RestoreInput{Role: role, Text: e.Text})
			return
		}
		if h.ConvOf(role) == nil {
			r.ensureAttached(role, true)
		}
		e.Pastes = r.draftOf(role).take(e.Text) // the message carries its pastes
		r.toChat(e)
	case ShowTools, ShowThinking:
		if h.App.Board.OpenPage() == nil && h.ReadOnly() != nil {
			// A task, or a conversation that has ended, is read in the
			// transcript like any other: its calls and their inputs show.
			r.toFocused(e)
		} else {
			r.toChat(e)
		}
	case Interrupt:
		r.interrupt(e)
	case EOF:
		r.emit(Quit{}) // detach only; see interrupt
	case TranscriptKey:
		// Under a page the conversation on screen is the page owner's, in
		// the chat: scrolling scrolls it there, and the page stays
		// (decision 13).
		if h.App.Board.OpenPage() != nil {
			r.toChat(e)
		} else {
			r.toFocused(e)
		}
	default:
		r.toFocused(e)
	}
}

// ChatRole is the role the chat box talks to: while a page is open, the
// role relay says keeps the page (a page with no owner, the board, has
// no one to talk to under it); otherwise the role in focus. Where a
// message typed under a page goes is relay's to say, never worked out
// from what is drawn.
func (h Hub) ChatRole() string {
	if pg := h.App.Board.OpenPage(); pg != nil {
		if pg.Owner != "" && h.RoleByID(pg.Owner) != nil {
			return pg.Owner
		}
		return ""
	}
	if h.ReadOnly() != nil {
		return "" // a task, or a conversation that has ended: nothing can be sent into it
	}
	return h.Focus
}

// Layout is which boxes are on screen.
func (h Hub) Layout() Layout {
	return Layout{
		Bare:  h.Bare(),
		Pages: h.App.Board.Loaded && !h.App.Board.Unavailable && len(h.App.Board.Pages) > 0,
		// Only under a page: on a role's conversation the input is the
		// last thing in the conversation, not a box of its own.
		Chat:       h.App.Board.OpenPage() != nil && h.ChatRole() != "",
		ChatBeside: h.ChatBeside,
	}
}

// OnInput says the keys are on a role's conversation's input, not typing in
// it yet: the last item in the conversation, after its messages. The keys
// get there by moving down past the last line or reference, and Enter or i
// types in it. It is derived from where the keys are, and is false while a
// message is scrolled to, a reference is chosen or opened, or a page is
// open (the chat under a page is a box of its own).
func (h Hub) OnInput() bool {
	if h.List || h.App.PaneFocus || h.App.Board.OpenPage() != nil || h.chatTyping() || h.Place() != (Place{Box: BoxMain, In: true}) {
		return false
	}
	if h.ChatRole() == "" {
		return false
	}
	if c := h.Focused(); c != nil {
		p := c.State.Pane
		return !p.Detail && !(p.OnItem && SelectedIndex(c.State) >= 0) && c.State.Transcript.Scroll == 0
	}
	return true
}

// chatTyping says the input takes the keys: the chat box under a page, or
// the input at the end of a role's conversation, entered.
func (h Hub) chatTyping() bool { return h.Chat && !h.App.Moving && !h.List }

// Place is where the keys are, read from the flags the reducers keep.
func (h Hub) Place() Place {
	switch {
	case h.List && h.CursorSettings:
		return Place{Box: BoxSettings}
	case h.List && h.CursorPage != "":
		return Place{Box: BoxPages, In: h.Into}
	case h.List:
		return Place{Box: BoxRoles, In: h.Into}
	case h.Chat && h.App.Board.OpenPage() == nil:
		// Typing in the input is the keys inside the conversation: it is
		// the last thing in it, so there is no box to step into.
		return Place{Box: BoxMain, In: true}
	case h.Chat:
		return Place{Box: BoxChat, In: !h.App.Moving}
	case h.App.PaneFocus:
		return Place{Box: BoxMain, In: true}
	}
	return Place{Box: BoxMain, In: h.Into}
}

// col is the column with the keys, for the parts of the screen that still
// ask where the keys are by column.
func (h Hub) col() Column {
	switch {
	case h.List || h.Focus == "" && h.App.Board.OpenPage() == nil:
		return ColumnList
	case h.App.PaneFocus:
		return ColumnPane
	}
	return ColumnConversation
}

// pageRows are the pages listed, as list rows.
func (h Hub) pageRows() []ListRow {
	var out []ListRow
	for _, row := range h.ListRows() {
		if row.Page {
			out = append(out, row)
		}
	}
	return out
}

// goTo puts the keys at p. A box that is not on screen is skipped to the
// one that is, and everything but the chat box is moving. On a role's
// conversation there is no chat box: asking for it, entered, is typing in
// the conversation's input, and asking for it outside is the keys inside
// the conversation.
func (r *hubReducer) goTo(p Place, at time.Time) {
	h := &r.h
	l := h.Layout()
	inConv := false
	if p.Box == BoxChat && !l.Chat && h.App.Board.OpenPage() == nil {
		switch {
		case h.ChatRole() == "":
			p = Place{Box: BoxMain}
		case p.In:
			inConv = true
		default:
			p = Place{Box: BoxMain, In: true}
		}
	}
	if !inConv && !l.Has(p.Box) {
		if p.Box == BoxPages || p.Box == BoxSettings {
			p = Place{Box: BoxRoles, In: p.In}
		} else {
			p = Place{Box: BoxMain}
		}
	}
	wasPane := h.App.PaneFocus
	h.Into, h.Chat, h.CursorSettings = false, false, false
	h.App.PaneFocus = false
	h.App.Moving = true
	switch p.Box {
	case BoxSettings:
		h.List, h.CursorSettings, h.Into = true, true, false // Enter opens the overlay; the keys are never inside
	case BoxRoles:
		h.List, h.CursorPage, h.Into = true, "", p.In
		r.clampCursor()
	case BoxPages:
		h.List, h.Into = true, p.In
		if h.CursorPage == "" || h.App.Board.PageByID(h.CursorPage) == nil {
			h.CursorPage = h.App.Board.Page
			if h.App.Board.PageByID(h.CursorPage) == nil {
				h.CursorPage = h.pageRows()[0].ID
			}
		}
	case BoxMain:
		h.List = false
		if h.App.Board.OpenPage() != nil {
			h.App.PaneFocus = p.In
		} else {
			h.Into = p.In
		}
	case BoxChat:
		h.List, h.Chat = false, true
		h.App.Moving = !p.In
	}
	if wasPane && !h.App.PaneFocus {
		b := &h.App.Board
		b.Confirm, b.ConfirmRev, b.Message, b.Failure = 0, 0, "", ""
		if b.Links != nil && b.Links.Ask != nil {
			ll := *b.Links
			ll.Ask = nil
			b.Links = &ll
		}
	}
}

// focusStep applies an intent to the focus.
func (r *hubReducer) focusStep(e FocusStep) {
	h := &r.h
	p, l := h.Place(), h.Layout()
	if h.EndAsk && e.Intent != IntentNone {
		return
	}
	if e.Intent == IntentEnter && p.Box == BoxSettings {
		var fx []Effect
		r.h, fx = openSettings(r.h)
		for _, f := range fx {
			r.emit(f)
		}
		return
	}
	r.goTo(Step(l, p, e.Intent), e.At)
	if e.Intent == IntentEnter && h.Place().Box == BoxChat && h.Place().In {
		r.ensureAttached(h.ChatRole(), false)
	}
}

// startTyping is i: the keys go to the chat box, to type, from anywhere.
// With no one to talk to there is nothing to type into, and the status
// line says so.
func (r *hubReducer) startTyping(at time.Time) {
	h := &r.h
	if h.ChatRole() == "" {
		if h.App.Board.OpenPage() != nil {
			h.Notice = "this page has no role to talk to: pick a role"
		} else if t := h.ReadOnly(); t != nil {
			h.Notice = ReadOnlyNote(*t)
		} else {
			h.Notice = "no role in focus: pick one first"
		}
		return
	}
	r.goTo(Place{Box: BoxChat, In: true}, at)
	r.ensureAttached(h.ChatRole(), false)
}

// settleColumn keeps the keys somewhere they can be: with nothing in the
// main area and no one to type to, the roles have them; the chat box
// goes when there is no one to talk to; and anywhere but the typing chat
// box is moving.
func (r *hubReducer) settleColumn() {
	h := &r.h
	if h.Chat && h.ChatRole() == "" {
		h.Chat = false
		h.App.Moving = true
	}
	if !h.List && !h.Chat && h.Focus == "" && h.App.Board.OpenPage() == nil {
		r.goTo(Place{Box: BoxRoles, In: true}, time.Time{})
	}
	if h.List {
		h.App.PaneFocus, h.Chat = false, false // one box has the keys
	}
	if h.App.PaneFocus && h.App.Board.OpenPage() == nil {
		h.App.PaneFocus = false
	}
	if !h.Chat {
		h.App.Moving = true
	}
}

// focusedState is the state of the conversation in focus, to change in
// place, or nil.
func (r *hubReducer) focusedState() *State {
	if i := r.convIndex(r.h.Focus); i >= 0 {
		return &r.h.Convs[i].State
	}
	return nil
}

// convMove is k or j inside the conversation. The items listed under the
// latest reply are reached first: k from the bottom puts the cursor on
// the last of them, and k and j walk them; past the first, k scrolls
// the conversation up, and past the last, j returns to the lines. With
// no items, they only scroll.
func (r *hubReducer) convMove(e ConvMove) {
	st := r.focusedState()
	if st == nil || r.h.App.Board.OpenPage() != nil {
		return
	}
	p := &st.Pane
	n := len(PaneItems(*st))
	switch {
	case p.Detail:
		return
	case p.OnItem && n > 0:
		sel := SelectedIndex(*st) + e.Delta
		switch {
		case sel < 0:
			p.OnItem = false
			r.toChat2(e.Key)
		case sel >= n:
			p.OnItem = false
		default:
			p.Sel, p.SelKey = sel, PaneItems(*st)[sel].Key()
		}
	case e.Delta < 0 && n > 0 && st.Transcript.Scroll == 0:
		p.OnItem, p.Sel = true, n-1
		p.SelKey = PaneItems(*st)[n-1].Key()
	default:
		r.toChat2(e.Key)
	}
}

// toChat2 scrolls the conversation in focus.
func (r *hubReducer) toChat2(e Event) {
	if i := r.convIndex(r.h.Focus); i >= 0 {
		r.toConv(i, e, true)
	}
}

// toChat applies a single-session event to the conversation the chat box
// talks to: the page owner's under an open page, else the one in focus.
func (r *hubReducer) toChat(e Event) {
	if r.h.List {
		return
	}
	if i := r.convIndex(r.h.ChatRole()); i >= 0 {
		r.toConv(i, e, true)
	}
}

// chatExited says the conversation the chat box talks to has exited.
func (r *hubReducer) chatExited() bool {
	c := r.h.ConvOf(r.h.ChatRole())
	return c != nil && c.State.Phase == Exited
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
	c := h.ConvOf(h.ChatRole())
	if c == nil && !h.List && !e.InputEmpty {
		return // Ctrl-C clears the line; there is nothing else to stop
	}
	if c == nil || h.List {
		r.emit(Quit{}) // detach
		return
	}
	if lc := h.LiveConv(c.Session); c.State.Phase == Idle && e.InputEmpty && lc != nil &&
		lc.Turn != TurnIdle && lc.Turn != "" {
		// A turn another device started, or a prompt waiting its turn.
		r.emit(ForSession{Session: c.Session, Effect: SendCancel{}})
		return
	}
	st := c.State
	if (st.Phase == Busy && !st.Turn.Cancelling) || (st.Phase == Idle && !e.InputEmpty) {
		// A turn of ours is stopped, on purpose and in view (its own
		// requests are cancelled with it), or the line is cleared.
		r.toChat(e)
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

// moveCursor moves the cursor within its own panel and stops at the
// ends: the roles and the pages are two lists, and a key that goes past
// the last role does not land on a page. Tab (a step to the next box) moves between them.
func (r *hubReducer) moveCursor(delta int) {
	h := &r.h
	if h.CursorPage == "" {
		r.moveRoles(delta, false, false) // the roles, and the threads under them
		return
	}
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

// jumpCursor puts the cursor on the first or the last row of its own
// panel.
func (r *hubReducer) jumpCursor(bottom bool) {
	h := &r.h
	if h.CursorPage == "" {
		r.moveRoles(0, true, bottom)
		return
	}
	var group []ListRow
	for _, row := range h.ListRows() {
		if row.Page == (h.CursorPage != "") {
			group = append(group, row)
		}
	}
	if len(group) == 0 {
		return
	}
	to := group[0]
	if bottom {
		to = group[len(group)-1]
	}
	if to.Page {
		h.CursorPage = to.ID
	} else {
		h.Cursor = to.ID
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
	r.goTo(Place{Box: BoxMain, In: true}, at)
	// The chat under the page shows its owner's latest reply, so the
	// owner's live conversation, if relay lists one, is attached.
	if owner := h.ChatRole(); owner != "" {
		r.ensureAttached(owner, false)
	}
}

// clampPageCursor puts the list's cursor back on a role when the page it
// was on is no longer listed.
func (r *hubReducer) clampPageCursor() {
	h := &r.h
	if h.CursorPage != "" && h.App.Board.PageByID(h.CursorPage) == nil {
		h.CursorPage = ""
	}
}

// settlePage keeps the open page true to what relay lists: a page stays
// open, under the keys or beside them, until another role or page takes
// the main area or relay stops listing it.
func (r *hubReducer) settlePage() {
	b := &r.h.App.Board
	if b.Page == "" || b.OpenPage() != nil {
		return
	}
	r.closePage()
}

// closePage closes the open page: the main area shows the conversation
// again, and a page's surface no longer fills the board's pane.
func (r *hubReducer) closePage() {
	h := &r.h
	b := &h.App.Board
	if b.Page == "" {
		return
	}
	pg := b.OpenPage()
	if h.App.PaneFocus {
		r.goTo(Place{Box: BoxMain}, time.Time{})
	}
	if pg == nil || pg.Kind == PagePage {
		b.Detail, b.Box = false, nil
		b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
	}
	b.Page = ""
	b.Input, b.Confirm = nil, 0
	// The board is drawn again: what a key acts on is a card it lists.
	if !b.onBoard(b.SelID) {
		b.SelID = 0
		if l := b.Shown(PageBoard); len(l) > 0 {
			b.SelID = l[0].ID
		}
	}
}

func (r *hubReducer) clampCursor() {
	h := &r.h
	r.clampPageCursor()
	if h.RoleByID(h.Cursor) == nil {
		h.Cursor, h.CursorThread, h.CursorOlder = "", "", false
		if len(h.Roles) > 0 {
			h.Cursor = h.Roles[0].ID
		}
	}
	r.clampThreadCursor()
}

// focus brings a role's conversation on screen, attaching to it when
// relay lists one. force opens one when there is none.
func (r *hubReducer) focus(role string, force bool, at time.Time) {
	h := &r.h
	// The operator came to the role for its conversation: it takes the
	// main area, and a page that was open there closes. The board keeps
	// its place.
	r.closePage()
	h.Focus, h.Cursor, h.CursorPage = role, role, ""
	h.CursorThread, h.CursorOlder = "", false
	h.EndAsk, h.Ending = false, false
	r.latestCurrent(role)
	r.ensureAttached(role, force)
	r.goTo(Place{Box: BoxMain}, at)
}

// latestCurrent makes the role's latest conversation, as relay lists it,
// the one that is open: choosing a role opens its latest, whichever the
// operator had open before.
func (r *hubReducer) latestCurrent(role string) {
	h := &r.h
	r.setCurrent(role, "")
	rl := h.RoleByID(role)
	if rl == nil || rl.Conv == nil || slices.Contains(h.Ended, rl.Conv.Session) {
		return
	}
	s := rl.Conv.Session
	if r.sessionIndex(s) < 0 {
		c := newConv(s, role)
		c.InRoster = true // the roster is where the session came from
		h.Convs = append(h.Convs, c)
		r.emit(Attach{Role: role, Session: s})
	}
	r.setCurrent(role, s)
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
		if h.Focus == e.Role {
			r.setCurrent(e.Role, e.Session) // the one that was asked for is the one open
		}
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
	if c.Role == r.h.Focus && r.h.Focused() == nil && !r.h.App.Pressed && r.h.Chat {
		r.goTo(Place{Box: BoxChat}, time.Time{})
	}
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
	if lc := r.h.LiveConv(c.Session); lc != nil {
		return lc.Turn != TurnRunning && lc.Turn != TurnQueued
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
	first := !h.RosterLoaded
	h.Roles = slices.Clone(e.Roles)
	h.RosterLoaded = true
	h.Home = e.Home
	if !e.Home.Alone {
		h.Grew = true
	}
	// A session the roster no longer lists cannot come back from a stale
	// roster, so it need not be remembered.
	h.Ended = slices.DeleteFunc(slices.Clone(h.Ended), func(s string) bool {
		return h.LiveConv(s) == nil
	})
	r.clampCursor()
	r.reconcile(old)
	// A screen that is only the conversation starts in it, typing: there is
	// nothing else to do there, so the first thing a newcomer types goes to
	// the steward. Only at the start, and never over a view that was saved
	// or a role named with --open.
	if first && e.Home.Alone && h.Open == "" && (h.Restore == nil || !h.Restore.Layout) {
		if id := h.MainRole(); id != "" {
			r.focus(id, true, e.At)
			r.startTyping(e.At)
		}
	}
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
		if c.Thread != nil {
			continue // a thread opened to be read is not a session relay lists
		}
		if c.Role == "" { // adopt a replay's conversation once a role lists it
			for _, rl := range h.Roles {
				if rl.Conv != nil && rl.Conv.Session == c.Session {
					c.Role = rl.ID
				}
			}
			for _, t := range h.Threads {
				if t.Live() && t.SessionID == c.Session {
					c.Role = t.Role
				}
			}
		}
		if h.LiveConv(c.Session) != nil && c.Session != "" {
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
		lc := h.LiveConv(c.Session)
		if c.Thread != nil || lc == nil || !c.Attached {
			continue
		}
		was := TurnIdle
		for _, o := range old {
			if o.Conv != nil && o.Conv.Session == c.Session {
				was = o.Conv.Turn
			}
		}
		if lc.Turn == TurnIdle && (!c.Closed || was != TurnIdle) {
			c.Closed = true
			r.toConv(i, RemoteIdle{}, false)
		}
	}
	// A conversation opened elsewhere, in the role on screen.
	if h.Focus != "" && !h.List {
		r.ensureAttached(h.Focus, false)
	}
	if owner := h.ChatRole(); owner != "" && owner != h.Focus {
		r.ensureAttached(owner, false)
	}
}

// markSeen tells relay the operator has seen the conversation in focus
// through its latest turn, once that turn is on screen: the conversation
// is attached, shown, scrolled to its end, and no turn runs.
func (r *hubReducer) markSeen(time.Time) {
	h := &r.h
	if h.List || h.Focus == "" || h.App.Board.OpenPage() != nil {
		return
	}
	i := r.convIndex(h.Focus)
	if i < 0 {
		return
	}
	c := &h.Convs[i]
	rc := h.LiveConv(c.Session)
	if rc == nil || c.Thread != nil {
		return
	}
	if !c.Attached || !c.Loaded || h.Help || h.EndAsk || h.App.PaneFocus ||
		c.State.Phase == Exited || c.State.Transcript.Scroll != 0 ||
		!rc.Unread || rc.Turn != TurnIdle || rc.Turns <= c.SeenSent {
		return
	}
	c.SeenSent = rc.Turns
	r.emit(SendSeen{Session: c.Session, Turn: rc.Turns})
}

// SetClipboard asks the shell to put Text on the terminal's clipboard.
type SetClipboard struct{ Text string }

func (SetClipboard) effect() {}

// copy puts what y or Y chose on the clipboard and says so in the status
// line, or says there was nothing to copy.
func (r *hubReducer) copy(e Copy) {
	what := "the reply"
	if e.All {
		what = "the conversation"
	}
	if e.Replayed {
		r.h.Notice = "a key typed while connecting copies nothing"
		return
	}
	if strings.TrimSpace(e.Text) == "" {
		r.h.Notice = "no reply in view to copy"
		if e.All {
			r.h.Notice = "nothing in the conversation to copy"
		}
		return
	}
	r.emit(SetClipboard{Text: e.Text})
	lines := "1 line"
	if n := strings.Count(e.Text, "\n") + 1; n != 1 {
		lines = fmt.Sprintf("%d lines", n)
	}
	r.h.Notice = "copied " + what + " · " + lines
}
