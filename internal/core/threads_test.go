package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// conversationThread is a live conversation thread of relay's.
func conversationThread(id, roleID, session, name string) Thread {
	return Thread{ID: id, Role: roleID, Kind: ThreadConversation, State: ThreadLive, SessionID: session, Name: name,
		Turn: TurnIdle, StartedAt: t0, LastActivity: t0}
}

func taskThread(id, roleID, name, state string, by Asker) Thread {
	return Thread{ID: id, Role: roleID, Kind: ThreadTask, State: state, Name: name, AskedBy: by, StartedAt: t0, LastActivity: t0}
}

// threadsHub is a hub with three roles, the dev role holding two live
// conversations (s1 older, s2 latest) and a task and, retired, an ended
// conversation; the scout holds one task.
func threadsHub(t interface{ Helper() }) Hub {
	t.Helper()
	ended := Thread{ID: "c0", Role: "dev", Kind: ThreadConversation, State: ThreadEnded, Name: "Old plan", Retired: true, StartedAt: t0, LastActivity: t0}
	h, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s2"), role("mail", ""), role("scout", "")}},
		ThreadsUpdate{At: t0, Threads: []Thread{
			conversationThread("c2", "dev", "s2", "Grant tracking"),
			conversationThread("c1", "dev", "s1", ""),
			taskThread("t1", "dev", "Quarterly sweep", ThreadDone, Asker{Kind: "routine", Name: "sweep"}),
			ended,
			taskThread("t2", "scout", "Grant search", ThreadRunning, Asker{Kind: "role", Name: "Dev"}),
		}})
	return h
}

func rowsOf(h Hub) []string {
	var out []string
	for _, r := range h.SidebarRows() {
		switch {
		case r.Thread != nil:
			out = append(out, r.Role+"/"+r.Thread.ID)
		case r.Older:
			out = append(out, r.Role+"/older")
		default:
			out = append(out, r.Role)
		}
	}
	return out
}

func TestTheSidebarListsEachRolesThreadsUnderIt(t *testing.T) {
	h := threadsHub(t)
	want := []string{"dev", "dev/c2", "dev/c1", "dev/t1", "dev/older", "mail", "scout", "scout/t2"}
	if got := rowsOf(h); !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	t.Run("the older line opens and closes the retired ones", func(t *testing.T) {
		h, _ := apply(t, h, ListMove{At: t0, Delta: 4}) // on dev/older
		if !h.CursorOlder || h.Cursor != "dev" {
			t.Fatalf("cursor %+v", h)
		}
		h, _ = apply(t, h, ListOpen{At: t0})
		if got := rowsOf(h); !slices.Equal(got, []string{"dev", "dev/c2", "dev/c1", "dev/t1", "dev/older", "dev/c0", "mail", "scout", "scout/t2"}) {
			t.Fatalf("open: %v", got)
		}
		h, _ = apply(t, h, ListOpen{At: t0})
		if got := rowsOf(h); len(got) != 8 {
			t.Fatalf("closed again: %v", got)
		}
	})
	t.Run("j and k walk every row and stop at the ends, g and G jump", func(t *testing.T) {
		h := h
		var seen []string
		for i := 0; i < 12; i++ {
			seen = append(seen, h.Cursor+"/"+h.CursorThread)
			h, _ = apply(t, h, ListMove{At: t0, Delta: 1})
		}
		if h.Cursor != "scout" || h.CursorThread != "t2" {
			t.Fatalf("stops on the last row: %q %q", h.Cursor, h.CursorThread)
		}
		h, _ = apply(t, h, ListJump{At: t0})
		if h.Cursor != "dev" || h.CursorThread != "" || h.CursorOlder {
			t.Fatalf("g: %+v", h)
		}
		h, _ = apply(t, h, ListMove{At: t0, Delta: -1})
		if h.Cursor != "dev" || h.CursorThread != "" {
			t.Fatalf("k at the top stays: %+v", h)
		}
		h, _ = apply(t, h, ListJump{At: t0, Bottom: true})
		if h.CursorThread != "t2" {
			t.Fatalf("G: %+v", h)
		}
		_ = seen
	})
}

func TestChoosingARoleOpensItsLatestConversationAndAThreadOpensThatOne(t *testing.T) {
	h := threadsHub(t)
	h, fx := apply(t, h, ListOpen{At: t0}) // on dev
	if got := attachesIn(fx); len(got) != 1 || got[0].Session != "s2" || got[0].New {
		t.Fatalf("the latest: %v", got)
	}
	h, _ = apply(t, h, Attached{At: t0, Role: "dev", Session: "s2"}, Replayed{At: t0, Session: "s2"})
	if c := h.Focused(); c == nil || c.Session != "s2" {
		t.Fatalf("focused %+v", c)
	}
	t.Run("another conversation of the role, by its row", func(t *testing.T) {
		h, _ := apply(t, h, toList()...)
		h, _ = apply(t, h, ListMove{At: t0, Delta: 2}) // dev/c1
		if h.CursorThread != "c1" {
			t.Fatalf("cursor %q", h.CursorThread)
		}
		h, fx := apply(t, h, ListOpen{At: t0})
		if got := attachesIn(fx); len(got) != 1 || got[0].Session != "s1" {
			t.Fatalf("attach %v", got)
		}
		h, _ = apply(t, h, Attached{At: t0, Role: "dev", Session: "s1"}, Replayed{At: t0, Session: "s1"})
		if c := h.Focused(); c == nil || c.Session != "s1" {
			t.Fatalf("focused %+v", c)
		}
		if len(h.Convs) != 2 {
			t.Fatalf("both are kept: %d", len(h.Convs))
		}
		// The role's own row opens its latest again, whichever was open.
		h, _ = apply(t, h, toList()...)
		h, _ = apply(t, h, ListJump{At: t0}, ListOpen{At: t0})
		if c := h.Focused(); c == nil || c.Session != "s2" {
			t.Fatalf("latest: %+v", c)
		}
	})
}

// Esc steps out of the box the keys are in. toList is the keys' way back to
// the list: out of the box, left to the roles, and in.
func Esc() Event { return FocusStep{At: t0, Intent: IntentBack} }

func toList() []Event {
	return []Event{FocusStep{At: t0, Intent: IntentBack}, FocusStep{At: t0, Intent: IntentLeft}, FocusStep{At: t0, Intent: IntentEnter}}
}

func TestNStartsAnotherConversationWithTheRoleUnderTheCursor(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListOpen{At: t0})
	h, _ = apply(t, h, Attached{At: t0, Role: "dev", Session: "s2"}, Replayed{At: t0, Session: "s2"})
	h, _ = apply(t, h, toList()...)
	if !h.List {
		t.Fatalf("on the list: %+v", h.Place())
	}
	h, fx := apply(t, h, StartNew{At: t0})
	if got := attachesIn(fx); len(got) != 1 || !got[0].New || got[0].Role != "dev" {
		t.Fatalf("attach %v", got)
	}
	h, _ = apply(t, h, Attached{At: t0, Role: "dev", Session: "s3"}, Replayed{At: t0, Session: "s3"})
	if c := h.Focused(); c == nil || c.Session != "s3" || !c.Attached {
		t.Fatalf("the new conversation is the one open: %+v", c)
	}
	if h.ConvBySession("s2") == nil {
		t.Fatal("the other conversation is kept")
	}
	t.Run("its text goes to it, and to no other", func(t *testing.T) {
		h, _ := apply(t, h, Type{At: t0})
		_, fx := apply(t, h, Submit{At: t0, Text: "hello"})
		if got := sentTexts(fx); len(got) != 1 {
			t.Fatalf("sent %v", got)
		}
		for _, f := range fx {
			if fs, ok := f.(ForSession); ok && fs.Session != "s3" {
				t.Fatalf("went to %q", fs.Session)
			}
		}
	})
	t.Run("n does nothing outside the list, or on a page's row", func(t *testing.T) {
		h2, fx := apply(t, h, Type{At: t0}, StartNew{At: t0})
		if len(attachesIn(fx)) != 0 || h2.Focused().Session != "s3" {
			t.Fatalf("typing: %v", fx)
		}
	})
}

func TestATaskOpensToBeReadAndNothingCanBeSentIntoIt(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListMove{At: t0, Delta: 3}) // dev/t1
	h, fx := apply(t, h, ListOpen{At: t0})
	if len(attachesIn(fx)) != 0 {
		t.Fatalf("a task is never attached: %v", attachesIn(fx))
	}
	if got := effectsOf[ReadThread](fx); len(got) != 1 || got[0].ID != "t1" {
		t.Fatalf("read %v", fx)
	}
	c := h.Focused()
	if c == nil || c.Thread == nil || c.Session != ThreadSession("t1") || c.Loaded {
		t.Fatalf("conv %+v", c)
	}
	if h.ChatRole() != "" {
		t.Fatalf("no one to talk to in a task: %q", h.ChatRole())
	}
	h, _ = apply(t, h, ThreadRead{At: t0, ID: "t1", Entries: []ThreadEntry{
		{Kind: "given", Text: "Sweep the drafts."},
		{Kind: "call", ID: "c1", Tool: "web_search", Text: `{"query":"drafts"}`},
		{Kind: "result", ID: "c1", Tool: "web_search", Text: "see hxxp://x[.]example"},
		{Kind: "said", Text: "Swept."},
	}})
	c = h.Focused()
	if !c.Loaded || len(c.State.Entries) != 3 {
		t.Fatalf("entries %+v", c.State.Entries)
	}
	if c.State.Entries[0].Kind != User || c.State.Entries[1].Kind != Tool || c.State.Entries[2].Kind != Agent {
		t.Fatalf("kinds %+v", c.State.Entries)
	}
	call := c.State.Entries[1].Calls[0]
	if call.Name != "web_search" || call.Input != `{"query":"drafts"}` || call.Output != "see hxxp://x[.]example" {
		t.Fatalf("the result belongs to the call: %+v", call)
	}
	for _, e := range c.State.Entries {
		if !e.Defang || !e.Final {
			t.Fatalf("outside text is drawn as outside text: %+v", e)
		}
	}
	t.Run("typing, sending and pasting do nothing, and say why", func(t *testing.T) {
		h2, fx := apply(t, h, Type{At: t0})
		if h2.Notice != ReadOnlyNote(*c.Thread) || h2.Place().Box == BoxChat && h2.Chat {
			t.Fatalf("notice %q chat %v", h2.Notice, h2.Chat)
		}
		h2, fx = apply(t, h, Submit{At: t0, Text: "do it"}, Pasted{At: t0, Text: "x"}, OpenReference{At: t0})
		for _, f := range fx {
			switch f := f.(type) {
			case ForSession:
				t.Fatalf("something went to a session: %v", f)
			case InsertInput, Attach:
				t.Fatalf("effect %v", f)
			}
		}
		_ = h2
	})
	t.Run("a task that moves on is read again", func(t *testing.T) {
		moved := taskThread("t1", "dev", "Quarterly sweep", ThreadRunning, Asker{Kind: "routine", Name: "sweep"})
		moved.LastActivity = t0.Add(time.Minute)
		_, fx := apply(t, h, ThreadsUpdate{At: t0, Threads: append(slices.Clone(h.Threads[:2]), moved)})
		if got := effectsOf[ReadThread](fx); len(got) != 1 || got[0].ID != "t1" {
			t.Fatalf("read again: %v", fx)
		}
	})
	t.Run("a read that failed says so", func(t *testing.T) {
		h2, _ := apply(t, h, ThreadRead{At: t0, ID: "t1", Err: "relay is gone"})
		if c := h2.Focused(); c.ReadErr == "" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("choosing the role again opens its latest conversation, not the task", func(t *testing.T) {
		h2, _ := apply(t, h, toList()...)
		h2, _ = apply(t, h2, ListJump{At: t0}, ListOpen{At: t0})
		if c := h2.Focused(); c == nil || c.Thread != nil || c.Session != "s2" {
			t.Fatalf("%+v", c)
		}
	})
}

func TestAnEndedOrRetiredConversationIsReadNotAttached(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListMove{At: t0, Delta: 4}, ListOpen{At: t0}, ListMove{At: t0, Delta: 1}) // dev/c0
	if h.CursorThread != "c0" {
		t.Fatalf("cursor %q", h.CursorThread)
	}
	h, fx := apply(t, h, ListOpen{At: t0})
	if got := effectsOf[ReopenThread](fx); len(got) != 1 || got[0].ID != "c0" {
		t.Fatalf("a retired thread is brought back by relay: %v", fx)
	}
	if got := effectsOf[ReadThread](fx); len(got) != 1 || len(attachesIn(fx)) != 0 {
		t.Fatalf("read, not attached: %v", fx)
	}
	if c := h.Focused(); c == nil || c.Thread == nil || h.ChatRole() != "" {
		t.Fatalf("%+v", c)
	}
	if note := ReadOnlyNote(*h.Focused().Thread); !strings.Contains(note, "ended") {
		t.Fatalf("%q", note)
	}
}

func TestRetiredThreadsAreNotInTheListUntilOlderIsOpened(t *testing.T) {
	h := threadsHub(t)
	for _, r := range h.SidebarRows() {
		if r.Thread != nil && r.Thread.Retired {
			t.Fatalf("a retired thread is listed: %+v", r.Thread)
		}
	}
	// Relay brings it back: it is listed in its place.
	back := slices.Clone(h.Threads)
	for i := range back {
		back[i].Retired = false
	}
	h, _ = apply(t, h, ThreadsUpdate{At: t0, Threads: back})
	if got := rowsOf(h); !slices.Contains(got, "dev/c0") || slices.Contains(got, "dev/older") {
		t.Fatalf("%v", got)
	}
}

func TestACursorOnARowThatGoesIsPutBackOnItsRole(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListMove{At: t0, Delta: 2}) // dev/c1
	h, _ = apply(t, h, ThreadsUpdate{At: t0, Threads: h.Threads[:1]})
	if h.Cursor != "dev" || h.CursorThread != "" {
		t.Fatalf("%q %q", h.Cursor, h.CursorThread)
	}
}

// A live conversation that relay lists under its threads, and not (yet)
// under its role's roster entry, is still live: the conversation is kept,
// and it is not taken for one that ended.
func TestAConversationOnlyTheThreadsListIsNotTakenForEnded(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListMove{At: t0, Delta: 2}, ListOpen{At: t0},
		Attached{At: t0, Role: "dev", Session: "s1"}, Replayed{At: t0, Session: "s1"})
	// The roster lists the role's latest, s2, only.
	h, _ = apply(t, h, RosterUpdate{At: t0, Roles: []Role{role("dev", "s2"), role("mail", ""), role("scout", "")}})
	if h.ConvBySession("s1") == nil {
		t.Fatal("s1 is live in the threads")
	}
	// Once neither lists it, it ended.
	h, _ = apply(t, h, ThreadsUpdate{At: t0, Threads: []Thread{conversationThread("c2", "dev", "s2", "Grant tracking")}})
	if h.ConvBySession("s1") != nil {
		t.Fatal("s1 ended")
	}
}

func TestARelayWithNoThreadsDrawsTheRolesAlone(t *testing.T) {
	h, _ := apply(t, NewHub(""), HubConnected{At: t0}, RosterUpdate{At: t0, Roles: []Role{role("dev", "s1")}},
		ThreadsUpdate{At: t0, Err: "Method not found"})
	if h.Notice != "" || h.ThreadsLoaded {
		t.Fatalf("quiet: %q", h.Notice)
	}
	if got := rowsOf(h); !slices.Equal(got, []string{"dev"}) {
		t.Fatalf("%v", got)
	}
	_, fx := apply(t, NewHub(""), HubConnected{At: t0})
	if len(effectsOf[RequestThreads](fx)) != 1 {
		t.Fatalf("asked for the threads: %v", fx)
	}
}

// Whatever the operator does in the list, nothing is ever sent to a thread
// that is read-only, and a task or an ended conversation is never attached
// (property).
func TestNothingIsEverSentIntoAReadOnlyThread(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		h := threadsHub(t)
		evs := []func() Event{
			func() Event { return ListMove{At: t0, Delta: 1} },
			func() Event { return ListMove{At: t0, Delta: -1} },
			func() Event { return ListOpen{At: t0} },
			func() Event { return ListJump{At: t0, Bottom: rapid.Bool().Draw(t, "bottom")} },
			func() Event { return Esc() },
			func() Event { return Type{At: t0} },
			func() Event { return StartNew{At: t0} },
			func() Event { return FocusStep{At: t0, Intent: IntentEnter} },
			func() Event { return OpenReference{At: t0} },
			func() Event { return Submit{At: t0, Text: "hi"} },
			func() Event { return Pasted{At: t0, Text: "x"} },
			func() Event { return FocusIndex{At: t0, Index: rapid.IntRange(0, 2).Draw(t, "i")} },
			func() Event {
				return ThreadRead{At: t0, ID: fmt.Sprintf("t%d", rapid.IntRange(1, 2).Draw(t, "t")), Entries: []ThreadEntry{{Kind: "said", Text: "x"}}}
			},
		}
		for i := 0; i < 40; i++ {
			e := rapid.SampledFrom(evs).Draw(t, "event")()
			var fx []Effect
			h, fx = ReduceHub(h, e)
			for _, f := range fx {
				switch f := f.(type) {
				case ForSession:
					if strings.HasPrefix(f.Session, "thread:") {
						t.Fatalf("%T sent %v into a read-only thread", e, f)
					}
				case Attach:
					if f.Session != "" && !slices.Contains([]string{"s1", "s2"}, f.Session) {
						t.Fatalf("attached %q", f.Session)
					}
				}
			}
			// What can be typed into is never a thread read-only.
			if h.ReadOnly() != nil && h.ChatRole() != "" && h.App.Board.OpenPage() == nil {
				t.Fatalf("a read-only thread has a chat role %q", h.ChatRole())
			}
			if c := h.Focused(); c != nil && c.Thread != nil && c.State.Phase == Busy {
				t.Fatalf("a read-only thread is busy")
			}
			// A cursor is always on a row that is listed.
			if len(h.SidebarRows()) > 0 && !slices.ContainsFunc(h.SidebarRows(), h.OnRow) && h.CursorPage == "" {
				t.Fatalf("the cursor is on no row: %q %q %v", h.Cursor, h.CursorThread, h.CursorOlder)
			}
		}
	})
}

func TestEntriesFromRelayBecomeATranscriptThatCannotBeChanged(t *testing.T) {
	es := ThreadEntries([]ThreadEntry{
		{Kind: "given", Text: "a"}, {Kind: "gap", Skipped: 5}, {Kind: "refused", Tool: "fetch", Text: "not allowed"},
		{Kind: "result", Tool: "x", Text: "orphan", Error: true}, {Kind: "unknown", Text: "?"},
	})
	if len(es) != 4 {
		t.Fatalf("an unknown kind is left out: %+v", es)
	}
	if es[2].Calls[0].Status != Failed || !strings.Contains(es[2].Calls[0].Output, "refused: not allowed") {
		t.Fatalf("%+v", es[2])
	}
	if es[3].Calls[0].Status != Failed || es[3].Calls[0].Output != "orphan" {
		t.Fatalf("%+v", es[3])
	}
	for _, e := range es {
		if !e.Final {
			t.Fatalf("%+v", e)
		}
	}
}

func TestNIsTheListsKeyForANewConversationAndNoOtherBoxs(t *testing.T) {
	if c, _ := Classify(KeysList, "n"); c != CmdNew {
		t.Fatalf("n in a list is %v", c)
	}
	for _, st := range KeyStates {
		if st == KeysList {
			continue
		}
		if c, _ := Classify(st, "n"); c == CmdNew {
			t.Errorf("n starts a conversation in %v", st)
		}
	}
	h := threadsHub(t)
	if hints := h.Hints(KeysList); !slices.Contains(hints, "n new") {
		t.Errorf("the hints do not say it: %v", hints)
	}
}

func TestResultsGoToTheCallTheyNameWhateverTheOrder(t *testing.T) {
	es := ThreadEntries([]ThreadEntry{
		{Kind: "call", ID: "a", Tool: "memo_close", Text: `{"id":20}`},
		{Kind: "call", ID: "b", Tool: "journal_write", Text: `{"text":"x"}`},
		{Kind: "result", ID: "a", Tool: "memo_close", Text: "Closed memo 20."},
		{Kind: "result", ID: "b", Tool: "journal_write", Text: "Written.", Error: true},
	})
	if len(es) != 2 {
		t.Fatalf("two calls, two entries, no orphan: %+v", es)
	}
	if c := es[0].Calls[0]; c.Name != "memo_close" || c.Output != "Closed memo 20." || c.Status != OK {
		t.Fatalf("memo_close: %+v", c)
	}
	if c := es[1].Calls[0]; c.Name != "journal_write" || c.Output != "Written." || c.Status != Failed {
		t.Fatalf("journal_write: %+v", c)
	}
	t.Run("answered in the other order", func(t *testing.T) {
		es := ThreadEntries([]ThreadEntry{
			{Kind: "call", ID: "a", Tool: "t1", Text: "1"}, {Kind: "call", ID: "b", Tool: "t2", Text: "2"},
			{Kind: "result", ID: "b", Tool: "t2", Text: "two"}, {Kind: "result", ID: "a", Tool: "t1", Text: "one"},
		})
		if len(es) != 2 || es[0].Calls[0].Output != "one" || es[1].Calls[0].Output != "two" {
			t.Fatalf("%+v", es)
		}
	})
	t.Run("a result with no id, or one no call has, stands alone and is never put on a call", func(t *testing.T) {
		es := ThreadEntries([]ThreadEntry{
			{Kind: "call", ID: "a", Tool: "t1", Text: "1"},
			{Kind: "result", Tool: "t1", Text: "no id"}, {Kind: "result", ID: "zzz", Tool: "t9", Text: "unknown"},
		})
		if len(es) != 3 || es[0].Calls[0].Output != "" {
			t.Fatalf("%+v", es)
		}
	})
}

func TestToolsShowInATaskViewAsInAConversation(t *testing.T) {
	h := threadsHub(t)
	h, _ = apply(t, h, ListMove{At: t0, Delta: 3})
	h, _ = apply(t, h, ListOpen{At: t0})
	h, _ = apply(t, h, ThreadRead{At: t0, ID: "t1", Entries: []ThreadEntry{
		{Kind: "call", ID: "c1", Tool: "web_search", Text: `{"query":"drafts"}`}}})
	if c := h.Focused(); c == nil || c.Thread == nil || c.State.Transcript.Tools {
		t.Fatalf("a task view starts with the calls folded: %+v", c)
	}
	h, _ = apply(t, h, ShowTools{At: t0})
	if !h.Focused().State.Transcript.Tools {
		t.Fatal("ctrl+t in a task shows the tool calls")
	}
	h, _ = apply(t, h, ShowThinking{At: t0})
	if !h.Focused().State.Transcript.Thinking {
		t.Fatal("ctrl+o in a task shows the thinking")
	}
	h, _ = apply(t, h, ShowTools{At: t0})
	if h.Focused().State.Transcript.Tools {
		t.Fatal("and hides them again")
	}
}

func TestCtrlXAsksRelayToSaveTheShownThreadAndSaysWhere(t *testing.T) {
	open := func(t *testing.T, delta int) Hub {
		t.Helper()
		h := threadsHub(t)
		h, _ = apply(t, h, ListMove{At: t0, Delta: delta}, ListOpen{At: t0})
		return h
	}
	for _, c := range []struct {
		name  string
		delta int
		id    string
	}{{"a task", 3, "t1"}, {"a live conversation, by its session", 2, "c1"}, {"the latest conversation", 1, "c2"}} {
		t.Run(c.name, func(t *testing.T) {
			h, fx := apply(t, open(t, c.delta), DumpShown{At: t0})
			if got := effectsOf[DumpThread](fx); len(got) != 1 || got[0].ID != c.id {
				t.Fatalf("dump %v", fx)
			}
			if !strings.Contains(h.Notice, "saving") {
				t.Fatalf("notice %q", h.Notice)
			}
			h2, _ := apply(t, h, ThreadDumped{At: t0, ID: c.id, Dir: "/d/runs/_dumps/dev-1-x"})
			if h2.Notice != "saved to _dumps/dev-1-x" {
				t.Fatalf("notice %q", h2.Notice)
			}
			h2, _ = apply(t, h, ThreadDumped{At: t0, ID: c.id, Err: "There is no thread"})
			if !strings.HasPrefix(h2.Notice, "could not save the thread: ") {
				t.Fatalf("notice %q", h2.Notice)
			}
		})
	}
	t.Run("what relay says is one line (render's said makes it safe to draw)", func(t *testing.T) {
		h, _ := apply(t, open(t, 3), ThreadDumped{At: t0, ID: "t1", Dir: "/d/x\n/y"})
		if h.Notice != "saved to /d/x /y" {
			t.Fatalf("notice %q", h.Notice)
		}
	})
	t.Run("a conversation before its first turn has no thread, and nothing is asked", func(t *testing.T) {
		h, _ := apply(t, NewHub(""), HubConnected{At: t0},
			RosterUpdate{At: t0, Roles: []Role{role("dev", "s9")}}, ThreadsUpdate{At: t0})
		h, fx := apply(t, h, DumpShown{At: t0})
		if len(effectsOf[DumpThread](fx)) != 0 || h.Notice != "no thread to save here yet" {
			t.Fatalf("notice %q fx %v", h.Notice, fx)
		}
	})
}
