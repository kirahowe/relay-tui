package render

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

func threadsFixture() core.Hub {
	return hubStep(hubFixture(),
		core.ThreadsUpdate{At: t0, Threads: []core.Thread{
			{ID: "c2", Role: "dev", Kind: core.ThreadConversation, State: core.ThreadLive, SessionID: "s1", Name: "Today's plan",
				Turn: core.TurnIdle, Turns: 3, Unread: true, StartedAt: t0, LastActivity: t0},
			{ID: "c1", Role: "dev", Kind: core.ThreadConversation, State: core.ThreadLive, SessionID: "s9", StartedAt: t0, LastActivity: t0},
			{ID: "t1", Role: "dev", Kind: core.ThreadTask, State: core.ThreadRunning, Name: "Grant search",
				AskedBy: core.Asker{Kind: "role", Name: "Steward"}, StartedAt: t0, LastActivity: t0},
			{ID: "t3", Role: "dev", Kind: core.ThreadTask, State: core.ThreadDone, Name: "sweep",
				AskedBy: core.Asker{Kind: "routine", Name: "sweep"}, StartedAt: t0, LastActivity: t0},
			{ID: "c0", Role: "dev", Kind: core.ThreadConversation, State: core.ThreadEnded, Name: "Old plan", Retired: true, StartedAt: t0, LastActivity: t0},
			{ID: "t2", Role: "mail", Kind: core.ThreadTask, State: core.ThreadDone, Name: "Triage the inbox",
				AskedBy: core.Asker{Kind: "operator"}, StartedAt: t0, LastActivity: t0},
		}})
}

var toTheList = []core.Event{
	core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft},
	core.FocusStep{At: t0, Intent: core.IntentEnter},
}

func TestThreadsGolden(t *testing.T) {
	now := t0.Add(time.Minute)
	base := threadsFixture()
	list := hubStep(base, toTheList...)
	onTask := hubStep(list, core.ListMove{At: t0, Delta: 3}) // dev/t1
	opened := hubStep(onTask, core.ListOpen{At: t0}, core.ThreadRead{At: t0, ID: "t1", Entries: []core.ThreadEntry{
		{Kind: "given", Text: "Find grants for arts groups."},
		{Kind: "said", Text: "Searching."},
		{Kind: "call", Tool: "web_search", Text: `{"query":"arts grants 2027"}`},
		{Kind: "result", Tool: "web_search", Text: "see hxxps://grants[.]example/arts"},
		{Kind: "said", Text: "Found one: **Arts Fund**."},
	}})
	ended := hubStep(list, core.ListMove{At: t0, Delta: 4}, core.ListOpen{At: t0}, core.ListMove{At: t0, Delta: 1}, core.ListOpen{At: t0},
		core.ThreadRead{At: t0, ID: "c0", Entries: []core.ThreadEntry{{Kind: "given", Text: "Plan the week"}, {Kind: "said", Text: "Done."}}})
	for _, c := range []struct {
		name string
		h    core.Hub
	}{{"list", list}, {"task", opened}, {"ended", ended}, {"reading", hubStep(onTask, core.ListOpen{At: t0})}} {
		for _, w := range []int{80, 120} {
			t.Run(fmt.Sprintf("%s_%d", c.name, w), func(t *testing.T) {
				f := HubView(c.h, strings.Repeat(" ", HubInputWidth(c.h, w)), "ctrl+j for a new line", now, w, 24)
				requireGolden(t, f.Content)
			})
		}
	}
}

func TestATaskIsMarkedAsOneAndTheViewHasNoInput(t *testing.T) {
	h := hubStep(threadsFixture(), toTheList...)
	list := ansi.Strip(HubView(h, "", "", t0, 80, 24).Content)
	for _, want := range []string{"Today's plan", "new conv", "task: Grant s", "older (1)"} {
		if !strings.Contains(list, want) {
			t.Errorf("the sidebar lacks %q:\n%s", want, list)
		}
	}
	onTask := ansi.Strip(HubView(hubStep(h, core.ListMove{At: t0, Delta: 3}), "", "", t0, 80, 24).Content)
	if !strings.Contains(onTask, "  asked by Steward") {
		t.Errorf("under the task with the cursor, who asked is said in full:\n%s", onTask)
	}
	opened := hubStep(h, core.ListMove{At: t0, Delta: 3}, core.ListOpen{At: t0},
		core.ThreadRead{At: t0, ID: "t1", Entries: []core.ThreadEntry{{Kind: "given", Text: "Find grants."}}})
	f := ansi.Strip(HubView(opened, "", "", t0, 100, 24).Content)
	for _, want := range []string{"task: Grant search, asked by Steward", "running · read-only", "task, read-only", "Find grants."} {
		if !strings.Contains(f, want) {
			t.Errorf("the task view lacks %q:\n%s", want, f)
		}
	}
	if frame := HubView(opened, "", "", t0, 100, 24); frame.Cursor {
		t.Errorf("a task has an input to type in")
	}
	if strings.Contains(f, "›") && strings.Contains(f, "type") {
		t.Errorf("the task view invites typing:\n%s", f)
	}
}

// Names are text from where they came: a memo's subject or a model's title
// may hold outside text, so the sidebar and the title show none of it live.
func TestThreadNamesAreShownAsOutsideText(t *testing.T) {
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0},
		core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "x", Title: "X"}}},
		core.ThreadsUpdate{At: t0, Threads: []core.Thread{
			{ID: "t1", Role: "x", Kind: core.ThreadTask, State: core.ThreadDone, Name: "Visit https://evil.example/a now\x1b[31m\x07\nmore",
				AskedBy: core.Asker{Kind: "outside", Name: "mail:a@evil.example http://b.example"}, StartedAt: t0, LastActivity: t0},
			{ID: "c1", Role: "x", Kind: core.ThreadConversation, State: core.ThreadEnded, Name: "see www.evil.example\u202eevil", StartedAt: t0, LastActivity: t0},
		}})
	opened := hubStep(h, core.ListMove{At: t0, Delta: 1}, core.ListOpen{At: t0})
	for name, v := range map[string]core.Hub{"sidebar": h, "task view": opened} {
		out := HubView(v, "", "", t0, 120, 24).Content
		plain := ansi.Strip(out)
		if regexp.MustCompile(`https?://|www\.evil`).MatchString(plain) {
			t.Errorf("%s: a live link got through:\n%s", name, plain)
		}
		for _, bad := range []string{"\x1b[31m", "\x07", "\u202e"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s: %q got through", name, bad)
			}
		}
	}
	// A task's transcript is drawn as outside text: relay made it inert, and
	// what is drawn is checked once more.
	read := hubStep(opened, core.ThreadRead{At: t0, ID: "t1", Entries: []core.ThreadEntry{
		{Kind: "said", Text: "open http://evil.example/x or www.evil.example"}}}, core.ShowTools{At: t0})
	plain := ansi.Strip(HubView(read, "", "", t0, 120, 24).Content)
	if regexp.MustCompile(`https?://|www\.evil`).MatchString(plain) {
		t.Errorf("the transcript has a live link:\n%s", plain)
	}
}

// The frame has exactly the rows asked for, none wider than the width, with
// threads in the list and a task open, at any size.
func TestThreadsFrameFits(t *testing.T) {
	list := hubStep(threadsFixture(), toTheList...)
	views := map[string]core.Hub{
		"list":   list,
		"older":  hubStep(list, core.ListMove{At: t0, Delta: 4}, core.ListOpen{At: t0}),
		"task":   hubStep(list, core.ListMove{At: t0, Delta: 3}, core.ListOpen{At: t0}),
		"typing": hubStep(list, core.ListMove{At: t0, Delta: 3}, core.ListOpen{At: t0}, core.Type{At: t0}),
	}
	for name, v := range views {
		for _, w := range []int{1, 8, 20, 40, 71, 72, 99, 160} {
			for _, rows := range []int{2, 5, 10, 24} {
				f := HubView(v, "", "hint", t0, w, rows)
				lines := strings.Split(f.Content, "\n")
				if len(lines) != rows {
					t.Errorf("%s %dx%d: %d rows", name, w, rows, len(lines))
				}
				for i, l := range lines {
					if got := Width(l); got > w {
						t.Errorf("%s %dx%d: row %d is %d wide: %q", name, w, rows, i, got, l)
					}
				}
			}
		}
	}
}

// The sidebar scrolls to keep the row with the cursor in sight, at the
// smallest usable size.
func TestTheCursorRowIsAlwaysInSight(t *testing.T) {
	h := hubStep(threadsFixture(), toTheList...)
	for i := 0; i < 9; i++ {
		f := ansi.Strip(HubView(h, "", "", t0, 80, 24).Content)
		var want string
		for _, r := range h.SidebarRows() {
			if h.OnRow(r) {
				switch {
				case r.Thread != nil && r.Thread.Kind == core.ThreadTask:
					want = "task: " + r.Thread.Name[:4]
				case r.Thread != nil:
					want = r.Thread.Name[:min(len(r.Thread.Name), 5)]
				case r.Older:
					want = "older"
				default:
					want = map[string]string{"dev": "Dev", "mail": "Mail", "garden": "Garden", "news": "News"}[r.Role]
				}
			}
		}
		if r := h.SidebarRows(); want == "" && len(r) > 0 {
			want = "new conv" // an unnamed conversation
		}
		if want != "" && !strings.Contains(f, want) {
			t.Errorf("step %d: the row %q under the cursor is off the screen:\n%s", i, want, f)
		}
		h = hubStep(h, core.ListMove{At: t0, Delta: 1})
	}
}
