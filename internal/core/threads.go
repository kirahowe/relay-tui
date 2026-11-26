package core

import (
	"slices"
	"strings"
	"time"
)

// Threads are relay's, and this client only shows and navigates them. relay
// lists what each role has been doing that the operator can open: its
// conversations (the operator talks with the role in them) and its tasks
// (work it did from a memo or a routine, that nobody talks in). relay
// names them, says which have retired (no new turn for 14 days) and who
// asked for each task. Nothing here works any of that out: it draws the
// list as it came and opens the one the operator picks.
//
// A conversation that is live is attached like any other. A task, or a
// conversation that has ended, opens as a read-only view: its transcript,
// read from relay (_relay/threads/read), drawn as a conversation is, with
// no input. Nothing can be sent into it.

// ThreadKind says what a thread is.
type ThreadKind string

const (
	ThreadConversation ThreadKind = "conversation"
	ThreadTask         ThreadKind = "task"
)

// Thread states, as relay says them: a conversation is live or ended, a
// task is running or done.
const (
	ThreadLive    = "live"
	ThreadEnded   = "ended"
	ThreadRunning = "running"
	ThreadDone    = "done"
)

// Asker is who asked for a task, as relay says it: a routine's name, a
// role's title, the operator, or an outside sender. Name is ready to show.
type Asker struct {
	// Kind is "role", "routine", "operator" or "outside".
	Kind, Name string
}

// Thread is one row of relay's threads. Names are ready to show, as a
// card's text is: relay has escaped hidden characters and broken the links
// of any that an outsider may have shaped.
type Thread struct {
	ID, Role, Name string
	Kind           ThreadKind
	State          string
	// SessionID, Turn, Turns and Unread are a conversation's. SessionID is
	// empty before its first turn, and for one that has ended.
	SessionID string
	Turn      TurnState
	Turns     int
	Unread    bool
	// AskedBy is a task's.
	AskedBy                 Asker
	StartedAt, LastActivity time.Time
	// Retired says relay has retired it: it has had no new turn for 14
	// days. It stays in the log, and opening it brings it back.
	Retired bool
}

// Live says the thread is a conversation relay holds open.
func (t Thread) Live() bool { return t.Kind == ThreadConversation && t.State == ThreadLive }

// ThreadEntry is one thing that happened in a thread, as relay says it:
// what the role was given ("given"), what it sent back ("said"), a tool
// call ("call", with its tool and input as the text), what a call returned
// ("result") or was refused ("refused"), or entries left out ("gap",
// Skipped of them). Every text is ready to show. A call and its result
// carry the call's ID, which is how they are paired: calls made together
// are answered in any order, so the entry before a result is no clue.
type ThreadEntry struct {
	Kind, ID, Tool, Text string
	Error                bool
	Skipped              int
}

type (
	// ThreadsUpdate is the whole list of threads, from _relay/threads or
	// _relay/threads/changed. Err is set when it could not be had.
	ThreadsUpdate struct {
		At      time.Time
		Threads []Thread
		Err     string
	}
	// ThreadRead is the answer to reading a thread's transcript.
	ThreadRead struct {
		At      time.Time
		ID      string
		Entries []ThreadEntry
		Err     string
	}
	// ThreadReopened is the answer to reopening a retired thread.
	ThreadReopened struct {
		At  time.Time
		ID  string
		Err string
	}
	// StartNew is n on the list: a new conversation with the role the
	// cursor is under.
	StartNew struct{ At time.Time }
	// DumpShown is ctrl+x: save the shown thread's whole record.
	DumpShown struct{ At time.Time }
	// ThreadDumped is the answer to dumping a thread: the folder relay
	// wrote it to, or why it could not.
	ThreadDumped struct {
		At      time.Time
		ID, Dir string
		Err     string
	}
)

func (e ThreadsUpdate) at() time.Time  { return e.At }
func (e ThreadRead) at() time.Time     { return e.At }
func (e ThreadReopened) at() time.Time { return e.At }
func (e StartNew) at() time.Time       { return e.At }
func (e DumpShown) at() time.Time      { return e.At }
func (e ThreadDumped) at() time.Time   { return e.At }

// Effects for the shell.
type (
	// RequestThreads asks relay for the threads, and to keep sending them
	// as they change.
	RequestThreads struct{}
	// ReadThread asks relay for a thread's transcript.
	ReadThread struct{ ID string }
	// ReopenThread asks relay to bring a retired thread back.
	ReopenThread struct{ ID string }
	// DumpThread asks relay to save a thread's whole record, raw, in a
	// folder relay picks (_relay/threads/dump).
	DumpThread struct{ ID string }
)

func (RequestThreads) effect() {}
func (ReadThread) effect()     {}
func (ReopenThread) effect()   {}
func (DumpThread) effect()     {}

// RoleSession is the session of a role's conversation that the operator
// has open, or "" for the role's latest.
type RoleSession struct{ Role, Session string }

// ThreadSession is the session name a read-only view of a thread is held
// under: no ACP session is behind it, and it can never be one relay's.
func ThreadSession(id string) string { return "thread:" + id }

// ThreadByID is the thread relay lists with this id, or nil.
func (h Hub) ThreadByID(id string) *Thread {
	for i := range h.Threads {
		if h.Threads[i].ID == id {
			return &h.Threads[i]
		}
	}
	return nil
}

// ThreadsOf are a role's threads in relay's order: its conversations, then
// its tasks, each latest first.
func (h Hub) ThreadsOf(role string) []Thread {
	var out []Thread
	for _, t := range h.Threads {
		if t.Role == role {
			out = append(out, t)
		}
	}
	return out
}

// OlderOpen says the role's retired threads are listed.
func (h Hub) OlderOpen(role string) bool { return slices.Contains(h.Older, role) }

// SidebarRow is a row of the Roles box: a role, one of its threads under
// it, or the line that lists its retired ones.
type SidebarRow struct {
	Role string
	// Thread is set for a thread's row.
	Thread *Thread
	// Older is the role's "older" line, which holds the count of its
	// retired threads.
	Older      bool
	OlderCount int
}

// SidebarRows are the rows of the Roles box, top to bottom: each role, its
// threads that have not retired, and, when it has retired ones, an "older"
// line, followed by them when it is open.
func (h Hub) SidebarRows() []SidebarRow {
	var rows []SidebarRow
	for _, r := range h.Roles {
		rows = append(rows, SidebarRow{Role: r.ID})
		var old []Thread
		for _, t := range h.ThreadsOf(r.ID) {
			if t.Retired {
				old = append(old, t)
				continue
			}
			t := t
			rows = append(rows, SidebarRow{Role: r.ID, Thread: &t})
		}
		if len(old) == 0 {
			continue
		}
		rows = append(rows, SidebarRow{Role: r.ID, Older: true, OlderCount: len(old)})
		if h.OlderOpen(r.ID) {
			for _, t := range old {
				t := t
				rows = append(rows, SidebarRow{Role: r.ID, Thread: &t})
			}
		}
	}
	return rows
}

// onRow says the row is where the roles' cursor is.
func (h Hub) onRow(row SidebarRow) bool {
	switch {
	case row.Role != h.Cursor:
		return false
	case row.Thread != nil:
		return row.Thread.ID == h.CursorThread
	case row.Older:
		return h.CursorOlder
	}
	return h.CursorThread == "" && !h.CursorOlder
}

// OnRow says the roles' cursor is on this row.
func (h Hub) OnRow(row SidebarRow) bool { return h.onRow(row) }

// LiveConv is what relay lists of a live conversation by its session: its
// thread's, or else its role's roster entry. Nil when relay lists none, so
// the conversation has ended.
func (h Hub) LiveConv(session string) *RosterConv {
	if session == "" {
		return nil
	}
	for _, t := range h.Threads {
		if t.Live() && t.SessionID == session {
			return &RosterConv{Session: session, OpenedAt: t.StartedAt, LastActivity: t.LastActivity,
				Turn: t.Turn, Turns: t.Turns, Unread: t.Unread}
		}
	}
	for _, r := range h.Roles {
		if r.Conv != nil && r.Conv.Session == session {
			return r.Conv
		}
	}
	return nil
}

// currentSession is the session of the role's conversation the operator
// has open, or "".
func (h Hub) currentSession(role string) string {
	for _, c := range h.Current {
		if c.Role == role {
			return c.Session
		}
	}
	return ""
}

// ShownThread is the id of the thread the conversation in focus is, or ""
// when it is none yet: a read-only view is its thread, and a live
// conversation is the thread relay lists with its session, which it has
// from its first turn.
func (h Hub) ShownThread() string {
	c := h.Focused()
	switch {
	case c == nil:
		return ""
	case c.Thread != nil:
		return c.Thread.ID
	case c.Session == "":
		return ""
	}
	for _, t := range h.Threads {
		if t.SessionID == c.Session {
			return t.ID
		}
	}
	return ""
}

// dumpShown is ctrl+x: relay saves the shown thread's record, and the
// status line says where once it has.
func (r *hubReducer) dumpShown() {
	h := &r.h
	id := h.ShownThread()
	if id == "" {
		h.Notice = "no thread to save here yet"
		return
	}
	h.Notice = "saving the thread's record…"
	r.emit(DumpThread{ID: id})
}

// threadDumped says where relay saved a thread, or why it could not.
func (r *hubReducer) threadDumped(e ThreadDumped) {
	if e.Err != "" {
		r.h.Notice = "could not save the thread: " + oneLineText(e.Err)
		return
	}
	r.h.Notice = "saved to " + dumpShort(oneLineText(e.Dir))
}

// dumpShort is where a dump went, from relay's _dumps folder on, so the
// part that names it fits the status line; the README says where _dumps
// is, and relay dump prints the whole path.
func dumpShort(dir string) string {
	if i := strings.LastIndex(dir, "/_dumps/"); i >= 0 {
		return dir[i+1:]
	}
	return dir
}

// ReadOnly says the conversation in focus is a thread that cannot be
// written into: a task, or a conversation that has ended.
func (h Hub) ReadOnly() *Thread {
	if c := h.Focused(); c != nil {
		return c.Thread
	}
	return nil
}

// setCurrent records which of a role's conversations is open, "" for the
// latest.
func (r *hubReducer) setCurrent(role, session string) {
	h := &r.h
	out := slices.DeleteFunc(slices.Clone(h.Current), func(c RoleSession) bool { return c.Role == role })
	if session != "" {
		out = append(out, RoleSession{Role: role, Session: session})
	}
	h.Current = out
}

// threads replaces the list and settles what hangs on it: the cursor, and
// a thread view that is open, which is read again when the thread has moved
// on.
func (r *hubReducer) threads(e ThreadsUpdate) {
	h := &r.h
	if e.Err != "" {
		// A relay from before threads answers method-not-found: the roles
		// are drawn as they were, with no threads under them.
		return
	}
	h.Threads = slices.Clone(e.Threads)
	h.ThreadsLoaded = true
	h.Older = slices.DeleteFunc(slices.Clone(h.Older), func(role string) bool {
		return !slices.ContainsFunc(h.Threads, func(t Thread) bool { return t.Role == role && t.Retired })
	})
	r.clampThreadCursor()
	r.reconcile(h.Roles)
	// A thread open for reading is read again when it has moved on: a task
	// that runs shows what it has done so far.
	for i := range h.Convs {
		c := &h.Convs[i]
		if c.Thread == nil {
			continue
		}
		now := h.ThreadByID(c.Thread.ID)
		if now == nil {
			continue
		}
		was := *c.Thread
		t := *now
		c.Thread = &t
		if t.LastActivity != was.LastActivity || t.State != was.State {
			r.emit(ReadThread{ID: t.ID})
		}
	}
}

// clampThreadCursor puts the cursor back on its role when the row it was on
// is no longer listed.
func (r *hubReducer) clampThreadCursor() {
	h := &r.h
	if h.CursorThread == "" && !h.CursorOlder {
		return
	}
	for _, row := range h.SidebarRows() {
		if h.onRow(row) {
			return
		}
	}
	h.CursorThread, h.CursorOlder = "", false
}

// moveRoles moves the cursor within the Roles box by delta rows, stopping
// at the ends.
func (r *hubReducer) moveRoles(delta int, jump, bottom bool) {
	h := &r.h
	rows := h.SidebarRows()
	if len(rows) == 0 {
		return
	}
	from := slices.IndexFunc(rows, h.onRow)
	var to int
	switch {
	case jump && bottom:
		to = len(rows) - 1
	case jump:
		to = 0
	case from < 0:
		to = 0
	default:
		to = min(max(from+delta, 0), len(rows)-1)
	}
	r.setRow(rows[to])
}

func (r *hubReducer) setRow(row SidebarRow) {
	h := &r.h
	h.Cursor, h.CursorPage = row.Role, ""
	h.CursorThread, h.CursorOlder = "", row.Older
	if row.Thread != nil {
		h.CursorThread = row.Thread.ID
	}
}

// openRow is enter on a row of the Roles box other than a role's: a thread
// opens, the older line opens or closes the retired ones.
func (r *hubReducer) openRow(at time.Time) bool {
	h := &r.h
	switch {
	case h.CursorOlder:
		role := h.Cursor
		if h.OlderOpen(role) {
			h.Older = slices.DeleteFunc(slices.Clone(h.Older), func(x string) bool { return x == role })
		} else {
			h.Older = append(slices.Clone(h.Older), role)
		}
		return true
	case h.CursorThread != "":
		if t := h.ThreadByID(h.CursorThread); t != nil {
			r.openThread(*t, at)
		}
		return true
	}
	return false
}

// openThread brings a thread on screen. A live conversation is attached
// like the role's own. Anything else opens to be read: a retired thread is
// first brought back (relay's to do), and its transcript is read from relay.
func (r *hubReducer) openThread(t Thread, at time.Time) {
	h := &r.h
	r.closePage()
	h.Focus, h.Cursor, h.CursorPage = t.Role, t.Role, ""
	h.EndAsk, h.Ending = false, false
	if t.Retired {
		r.emit(ReopenThread{ID: t.ID})
	}
	if t.Live() && t.SessionID != "" && !slices.Contains(h.Ended, t.SessionID) {
		r.setCurrent(t.Role, t.SessionID)
		if r.sessionIndex(t.SessionID) < 0 {
			c := newConv(t.SessionID, t.Role)
			c.InRoster = true
			h.Convs = append(h.Convs, c)
			r.emit(Attach{Role: t.Role, Session: t.SessionID})
		}
		r.goTo(Place{Box: BoxMain, In: true}, at)
		return
	}
	session := ThreadSession(t.ID)
	c := newConv(session, t.Role)
	c.Thread = &t
	if i := r.sessionIndex(session); i >= 0 {
		h.Convs[i].Thread = &t
	} else {
		h.Convs = append(h.Convs, c)
	}
	r.setCurrent(t.Role, session)
	r.emit(ReadThread{ID: t.ID})
	r.goTo(Place{Box: BoxMain, In: true}, at)
}

// threadRead fills a read-only view with what relay said happened in it.
func (r *hubReducer) threadRead(e ThreadRead) {
	h := &r.h
	i := r.sessionIndex(ThreadSession(e.ID))
	if i < 0 {
		return
	}
	c := &h.Convs[i]
	if e.Err != "" {
		c.ReadErr = oneLineText(e.Err)
		c.Loaded = true
		return
	}
	c.ReadErr = ""
	c.State.Entries = ThreadEntries(e.Entries)
	c.State.Phase = Idle
	c.Loaded, c.Attached = true, true
}

// ThreadEntries are the transcript entries a read-only view draws, from
// what relay said happened. Each entry is final, and its text is relay's:
// ready to show, with its links broken and its hidden characters escaped
// when an outsider may have written it, so it is drawn as outside text is
// everywhere else (Defang).
func ThreadEntries(es []ThreadEntry) []Entry {
	var out []Entry
	call := func(e ThreadEntry, status ToolStatus) Call {
		return Call{ID: e.ID, Name: e.Tool, Title: e.Tool, Status: status, Input: e.Text}
	}
	// Where each call is, by its id: the entry and its place in it. A
	// result goes to the call it names and to no other.
	type at struct{ entry, call int }
	calls := map[string]at{}
	for _, e := range es {
		switch e.Kind {
		case "given":
			out = append(out, Entry{Kind: User, Text: e.Text, Final: true, Defang: true})
		case "said":
			out = append(out, Entry{Kind: Agent, Text: e.Text, Final: true, Defang: true})
		case "call":
			if e.ID != "" {
				calls[e.ID] = at{len(out), 0}
			}
			out = append(out, Entry{Kind: Tool, Calls: []Call{call(e, OK)}, Final: true, Defang: true})
		case "result":
			st := OK
			if e.Error {
				st = Failed
			}
			if pos, ok := calls[e.ID]; ok && e.ID != "" && out[pos.entry].Calls[pos.call].Output == "" {
				c := &out[pos.entry].Calls[pos.call]
				c.Output, c.Status = e.Text, st
			} else {
				// A result with no call to go to (its call was left out, or
				// it has no id) stands alone.
				c := call(e, st)
				c.Input, c.Output = "", e.Text
				out = append(out, Entry{Kind: Tool, Calls: []Call{c}, Final: true, Defang: true})
			}
		case "refused":
			c := call(e, Failed)
			c.Input, c.Output = "", "refused: "+e.Text
			out = append(out, Entry{Kind: Tool, Calls: []Call{c}, Final: true, Defang: true})
		case "gap":
			out = append(out, Entry{Kind: Note, Text: "· earlier entries are not shown ·", Final: true})
		}
	}
	return out
}

// startNew is n on the list: a new conversation with the role the cursor
// is under, which takes the main area.
func (r *hubReducer) startNew(at time.Time) {
	h := &r.h
	role := h.Cursor
	if h.CursorPage != "" || h.RoleByID(role) == nil {
		return
	}
	r.closePage()
	h.Focus, h.CursorPage = role, ""
	h.CursorThread, h.CursorOlder = "", false
	h.EndAsk, h.Ending = false, false
	r.setCurrent(role, "")
	h.Convs = append(h.Convs, newConv("", role))
	r.emit(Attach{Role: role, New: true})
	r.goTo(Place{Box: BoxMain, In: true}, at)
}

// ReadOnlyNote is what the status line says when the operator tries to write
// into a thread that cannot be written into.
func ReadOnlyNote(t Thread) string {
	if t.Kind == ThreadTask {
		return "this is a task: nothing can be sent into it"
	}
	return "this conversation has ended: nothing can be sent into it"
}
