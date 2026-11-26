package wire

import (
	"encoding/json"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/strictjson"
)

// Threads are relay's list of what each role has been doing (see
// core.Thread). The wire form is relay's _relay/threads: {"threads":
// [Thread]}, each with string keys, names ready to show.

type rawThread struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Role         string `json:"role"`
	Name         string `json:"name"`
	State        string `json:"state"`
	StartedAt    string `json:"startedAt"`
	LastActivity string `json:"lastActivity"`
	Retired      bool   `json:"retired"`
	SessionID    string `json:"sessionId"`
	Turn         string `json:"turn"`
	Turns        int    `json:"turns"`
	Unread       bool   `json:"unread"`
	AskedBy      *struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"askedBy"`
}

// ThreadsAnswer translates the answer to _relay/threads. A failed call
// gives a ThreadsUpdate with Err.
func ThreadsAnswer(raw json.RawMessage, err error, at time.Time) core.ThreadsUpdate {
	if err != nil {
		return core.ThreadsUpdate{At: at, Err: errText(err)}
	}
	return threads(raw, at)
}

// ThreadsChanged translates _relay/threads/changed. ok is false when it
// cannot be read.
func ThreadsChanged(params json.RawMessage, at time.Time) (core.ThreadsUpdate, bool) {
	u := threads(params, at)
	return u, u.Err == ""
}

func threads(raw json.RawMessage, at time.Time) core.ThreadsUpdate {
	var r struct {
		Threads []rawThread `json:"threads"`
	}
	if strictjson.Unmarshal(raw, &r) != nil {
		return core.ThreadsUpdate{At: at, Err: "unreadable threads"}
	}
	u := core.ThreadsUpdate{At: at, Threads: []core.Thread{}}
	seen := map[string]bool{}
	for _, x := range r.Threads {
		var kind core.ThreadKind
		switch x.Kind {
		case string(core.ThreadConversation):
			kind = core.ThreadConversation
		case string(core.ThreadTask):
			kind = core.ThreadTask
		default:
			continue // a kind this client does not know is not drawn
		}
		if x.ID == "" || x.Role == "" || seen[x.ID] {
			continue // a thread is named once
		}
		seen[x.ID] = true
		t := core.Thread{ID: x.ID, Role: x.Role, Name: oneLine(x.Name), Kind: kind, State: x.State,
			SessionID: x.SessionID, Turn: core.TurnState(x.Turn), Turns: max(x.Turns, 0), Unread: x.Unread,
			Retired: x.Retired}
		t.StartedAt, _ = time.Parse(time.RFC3339Nano, x.StartedAt)
		t.LastActivity, _ = time.Parse(time.RFC3339Nano, x.LastActivity)
		if x.AskedBy != nil {
			t.AskedBy = core.Asker{Kind: x.AskedBy.Kind, Name: oneLine(x.AskedBy.Name)}
		}
		u.Threads = append(u.Threads, t)
	}
	return u
}

// ThreadParams are the parameters of _relay/threads/read and reopen.
func ThreadParams(id string) map[string]any { return map[string]any{"thread": id} }

// ThreadRead translates the answer to _relay/threads/read.
func ThreadRead(id string, raw json.RawMessage, err error, at time.Time) core.ThreadRead {
	if err != nil {
		return core.ThreadRead{At: at, ID: id, Err: errText(err)}
	}
	var r struct {
		Entries []struct {
			Kind    string `json:"kind"`
			ID      string `json:"id"`
			Tool    string `json:"tool"`
			Text    string `json:"text"`
			Error   bool   `json:"error"`
			Skipped int    `json:"skipped"`
		} `json:"entries"`
	}
	if strictjson.Unmarshal(raw, &r) != nil {
		return core.ThreadRead{At: at, ID: id, Err: "unreadable thread"}
	}
	out := core.ThreadRead{At: at, ID: id, Entries: []core.ThreadEntry{}}
	for _, e := range r.Entries {
		out.Entries = append(out.Entries, core.ThreadEntry{Kind: e.Kind, ID: e.ID, Tool: e.Tool, Text: e.Text, Error: e.Error, Skipped: e.Skipped})
	}
	return out
}

// ThreadReopened translates the answer to _relay/threads/reopen.
func ThreadReopened(id string, err error, at time.Time) core.ThreadReopened {
	e := core.ThreadReopened{At: at, ID: id}
	if err != nil {
		e.Err = errText(err)
	}
	return e
}

// ThreadDumped translates the answer to _relay/threads/dump: the folder
// relay saved the thread's record to.
func ThreadDumped(id string, raw json.RawMessage, err error, at time.Time) core.ThreadDumped {
	if err != nil {
		return core.ThreadDumped{At: at, ID: id, Err: errText(err)}
	}
	var r struct {
		Dir string `json:"dir"`
	}
	if strictjson.Unmarshal(raw, &r) != nil || r.Dir == "" {
		return core.ThreadDumped{At: at, ID: id, Err: "relay did not say where"}
	}
	return core.ThreadDumped{At: at, ID: id, Dir: r.Dir}
}
