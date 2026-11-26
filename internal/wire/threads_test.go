package wire

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

func TestThreadsAreReadFromRelaysAnswer(t *testing.T) {
	raw := json.RawMessage(`{"threads": [
	  {"id": "7", "kind": "conversation", "role": "dev", "name": "Today's plan", "state": "live", "sessionId": "s1",
	   "turn": "running", "turns": 2, "unread": true, "retired": false,
	   "startedAt": "2026-10-15T09:00:00Z", "lastActivity": "2026-10-15T09:05:00Z"},
	  {"id": "9", "kind": "task", "role": "scout", "name": "Grant search", "state": "running",
	   "askedBy": {"kind": "role", "name": "Steward"}, "retired": true,
	   "startedAt": "2026-10-15T09:00:00Z", "lastActivity": "2026-10-15T09:00:00Z"},
	  {"id": "9", "kind": "task", "role": "scout", "name": "again"},
	  {"id": "10", "kind": "future-kind", "role": "scout"},
	  {"id": "", "kind": "task", "role": "scout"},
	  {"id": "11", "kind": "task", "role": "scout", "name": "two\nlines"}
	]}`)
	u := ThreadsAnswer(raw, nil, time.Time{})
	if u.Err != "" || len(u.Threads) != 3 {
		t.Fatalf("%+v", u)
	}
	c, task, lines := u.Threads[0], u.Threads[1], u.Threads[2]
	if c.Kind != core.ThreadConversation || c.SessionID != "s1" || c.Turn != core.TurnRunning || c.Turns != 2 || !c.Unread || c.Name != "Today's plan" {
		t.Errorf("conversation %+v", c)
	}
	if c.LastActivity.Sub(c.StartedAt) != 5*time.Minute {
		t.Errorf("times %v %v", c.StartedAt, c.LastActivity)
	}
	if task.Kind != core.ThreadTask || task.AskedBy != (core.Asker{Kind: "role", Name: "Steward"}) || !task.Retired {
		t.Errorf("task %+v", task)
	}
	if lines.Name != "two lines" {
		t.Errorf("a name is one line: %q", lines.Name)
	}
}

func TestAThreadsAnswerThatIsNotStrictJSONIsRefused(t *testing.T) {
	for _, raw := range []string{`{"threads": [], "threads": []}`, `{"threads": "x"}`, `[`, ``} {
		if u := ThreadsAnswer(json.RawMessage(raw), nil, time.Time{}); u.Err == "" {
			t.Errorf("%q was taken: %+v", raw, u)
		}
	}
	if u := ThreadsAnswer(nil, errors.New("Method not found"), time.Time{}); u.Err == "" {
		t.Error("an error is an error")
	}
	if _, ok := ThreadsChanged(json.RawMessage(`{"threads": 3}`), time.Time{}); ok {
		t.Error("a change that cannot be read is dropped")
	}
}

func TestAThreadsTranscriptIsReadFromRelaysAnswer(t *testing.T) {
	r := ThreadRead("9", json.RawMessage(`{"thread": {"id": "9"}, "entries": [
	  {"kind": "given", "text": "a"}, {"kind": "result", "id": "c1", "tool": "web_search", "text": "b", "error": true},
	  {"kind": "gap", "skipped": 12}]}`), nil, time.Time{})
	if r.Err != "" || r.ID != "9" || len(r.Entries) != 3 {
		t.Fatalf("%+v", r)
	}
	if r.Entries[1].ID != "c1" || !r.Entries[1].Error || r.Entries[1].Tool != "web_search" || r.Entries[2].Skipped != 12 {
		t.Errorf("%+v", r.Entries)
	}
	if r := ThreadRead("9", json.RawMessage(`{"entries": 1}`), nil, time.Time{}); r.Err == "" {
		t.Error("unreadable entries are refused")
	}
	if r := ThreadRead("9", nil, errors.New("no such thread"), time.Time{}); r.Err == "" {
		t.Error("an error is an error")
	}
	if e := ThreadReopened("9", errors.New("nope"), time.Time{}); e.Err == "" || e.ID != "9" {
		t.Errorf("%+v", e)
	}
}

func TestANewConversationAsksForOneOfItsOwn(t *testing.T) {
	m := NewMeta("dev")
	if string(m["relay/role"]) != `"dev"` || string(m["relay/new"]) != `true` {
		t.Errorf("%v", m)
	}
	if _, ok := RoleMeta("dev")["relay/new"]; ok {
		t.Error("the role's own meta asks for its latest")
	}
}

func TestADumpAnswerSaysTheFolderOrWhyNot(t *testing.T) {
	if r := ThreadDumped("9", json.RawMessage(`{"dir": "/d/runs/_dumps/dev-9-x"}`), nil, time.Time{}); r.Dir != "/d/runs/_dumps/dev-9-x" || r.Err != "" || r.ID != "9" {
		t.Fatalf("%+v", r)
	}
	for _, raw := range []string{`{}`, `{"dir": 1}`, `{"dir": ""}`, `[]`} {
		if r := ThreadDumped("9", json.RawMessage(raw), nil, time.Time{}); r.Err == "" || r.Dir != "" {
			t.Fatalf("%s: %+v", raw, r)
		}
	}
	if r := ThreadDumped("9", nil, errors.New("There is no thread"), time.Time{}); r.Err == "" {
		t.Fatalf("%+v", r)
	}
}
