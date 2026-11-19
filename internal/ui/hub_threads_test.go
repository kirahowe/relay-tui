package ui_test

// Threads end to end, in process: the real ui.Model and internal/agent
// against the fake hub, which plays relay's _relay/threads.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kirahowe/relay-tui/internal/fakehub"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

// withThreads is threeRoles, with Dev's conversation named, and a task of
// Dev's, one of News's, and a retired conversation of Dev's.
func withThreads() fakehub.Config {
	cfg := threeRoles()
	cfg.Roles[0].Live.Name = "Today's plan"
	cfg.Threads = []fakehub.ThreadConfig{
		{ID: "t1", Kind: "task", Role: "dev", Name: "Grant search", State: "done",
			AskedBy: &struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			}{"role", "Steward"},
			Entries: []json.RawMessage{
				raw(`{"kind":"given","text":"Find grants for arts groups."}`),
				raw(`{"kind":"call","id":"c1","tool":"web_search","text":"{\"query\":\"arts grants\"}"}`),
				raw(`{"kind":"result","id":"c1","tool":"web_search","text":"see hxxps://grants[.]example"}`),
				raw(`{"kind":"said","text":"Found the Arts Fund."}`),
			}},
		{ID: "c0", Kind: "conversation", Role: "dev", Name: "Last month", State: "ended", Retired: true,
			Entries: []json.RawMessage{raw(`{"kind":"given","text":"Old question"}`), raw(`{"kind":"said","text":"Old answer"}`)}},
	}
	return cfg
}

func TestThreadsAreListedUnderTheirRoleAndATaskOpensReadOnly(t *testing.T) {
	h := startHub(t, withThreads(), 100, 24, "")
	s := h.waitScreen("the threads", contains("task: Grant"))
	for _, want := range []string{"Today's plan", "older (1)"} {
		if !strings.Contains(s, want) {
			t.Errorf("the sidebar lacks %q:\n%s", want, s)
		}
	}
	h.keys("jj") // Dev, its conversation, its task
	h.keys("\r")
	s = h.waitScreen("the task read", contains("Found the Arts Fund."))
	for _, want := range []string{"task: Grant search, asked by Steward", "Find grants for arts groups.", "task, read-only"} {
		if !strings.Contains(s, want) {
			t.Errorf("the task view lacks %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "https://") {
		t.Errorf("a live link in a task:\n%s", s)
	}
	h.waitLog("read-thread t1")
	t.Run("nothing can be sent into it", func(t *testing.T) {
		h.keys("i")
		s := h.waitScreen("the note", contains("nothing can be sent into it"))
		h.keys("hello\r")
		if len(h.logged("prompt ")) != 0 || strings.Contains(s, "TYPING") {
			t.Errorf("typed into a task:\n%s\n%v", s, h.logged("prompt "))
		}
	})
}

func TestNStartsAnotherConversationAndTheRoleOpensItsLatest(t *testing.T) {
	h := startHub(t, withThreads(), 100, 24, "")
	h.waitScreen("the roster", contains("task: Grant"))
	h.keys("n") // on Dev
	h.waitLog("new dev fresh")
	h.waitScreen("a conversation of its own", func(s string) bool {
		return strings.Contains(s, "new conversation") || strings.Contains(s, "MOVING Conversation")
	})
	h.keys("i")
	h.waitScreen("typing", contains("TYPING"))
	h.keys("hello\r")
	prompt := h.waitLog("prompt fh-dev-2 ")
	if !strings.Contains(prompt, "hello") {
		t.Errorf("the prompt: %q", prompt)
	}
	if got := h.logged("prompt fh-dev-1"); len(got) != 0 {
		t.Errorf("the older conversation was prompted: %v", got)
	}
	t.Run("the older conversation opens from its row", func(t *testing.T) {
		h.escape()
		h.keys("\x1b") // out of the conversation
		h.keys("h")
		h.keys("\r") // into the list
		h.keys("gj") // dev's first thread: the latest (fh-dev-2)
		h.keys("j")  // the older conversation
		h.keys("\r")
		h.waitLog("load fh-dev-1")
		h.waitScreen("its history", contains("hello from dev"))
	})
}

func TestARetiredThreadIsOpenedFromOlderAndBroughtBack(t *testing.T) {
	h := startHub(t, withThreads(), 100, 24, "")
	h.waitScreen("older", contains("older (1)"))
	h.keys("jjj\r") // Dev, its conversation, its task, the older line: open it
	h.waitScreen("the retired one", contains("Last month"))
	h.keys("j\r")
	h.waitLog("reopen-thread c0")
	h.waitLog("read-thread c0")
	s := h.waitScreen("what was said", contains("Old answer"))
	if !strings.Contains(s, "ended, read-only") {
		t.Errorf("an ended conversation is read, not carried on:\n%s", s)
	}
	h.waitScreen("it is listed under Dev now", func(s string) bool { return !strings.Contains(s, "older (1)") })
}

func TestCtrlTShowsEachCallInATaskViewWithItsOwnResult(t *testing.T) {
	cfg := withThreads()
	cfg.Threads[0].Entries = []json.RawMessage{
		raw(`{"kind":"given","text":"Close the memo and write the journal."}`),
		raw(`{"kind":"call","id":"a","tool":"memo_close","text":"{\"memo\":20}"}`),
		raw(`{"kind":"call","id":"b","tool":"journal_write","text":"{\"text\":\"Done the sweep\"}"}`),
		raw(`{"kind":"result","id":"a","tool":"memo_close","text":"Closed memo 20."}`),
		raw(`{"kind":"result","id":"b","tool":"journal_write","text":"Written."}`),
		raw(`{"kind":"said","text":"All done."}`),
	}
	h := startHub(t, cfg, 100, 30, "")
	h.waitScreen("the threads", contains("task: Grant"))
	h.keys("jj")
	h.keys("\r")
	s := h.waitScreen("the task read", contains("All done."))
	if strings.Contains(s, "Done the sweep") {
		t.Fatalf("the calls start folded:\n%s", s)
	}
	if !strings.Contains(s, "ctrl+t details") {
		t.Errorf("the hint row says nothing of ctrl+t:\n%s", s)
	}
	h.keys("\x14") // ctrl+t
	s = h.waitScreen("the calls in full", contains("Done the sweep"))
	for _, want := range []string{"memo_close", "journal_write", "Closed memo 20.", "Written."} {
		if !strings.Contains(s, want) {
			t.Errorf("the calls lack %q:\n%s", want, s)
		}
	}
	if n := strings.Count(s, "Written."); n != 1 {
		t.Errorf("a result is drawn once, on its own call (%d):\n%s", n, s)
	}
	// Each result sits after its own call's input, never another's.
	i, j, k := strings.Index(s, "memo: 20"), strings.Index(s, "Closed memo 20."), strings.Index(s, "Done the sweep")
	if !(i >= 0 && i < j && j < k) {
		t.Errorf("memo_close's result is not on memo_close (%d %d %d):\n%s", i, j, k, s)
	}
}
