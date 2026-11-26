package fakehub

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"
)

// The hub plays relay's threads (_relay/threads). Each conversation the
// hub holds is listed as a live conversation thread, latest first, under
// its role. The config adds the rest, in the order given: tasks, and
// conversations that have ended or retired. Reading a thread answers its
// "entries" as the config gave them; reopening one clears its "retired".
//
//	{"threads": [{"id": "t1", "kind": "task", "role": "scout",
//	  "name": "Grant search", "state": "running",
//	  "askedBy": {"kind": "role", "name": "Steward"},
//	  "entries": [{"kind": "given", "text": "Find grants."}]}]}
//
// Everything the client does here is logged: "threads", "read-thread <id>"
// and "reopen-thread <id>".

// ThreadConfig is one thread of the config, as the wire has it.
type ThreadConfig struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Role    string `json:"role"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Retired bool   `json:"retired"`
	AskedBy *struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"askedBy"`
	Turns        int               `json:"turns"`
	StartedAt    string            `json:"startedAt"`
	LastActivity string            `json:"lastActivity"`
	Entries      []json.RawMessage `json:"entries"`
}

type threadState struct{ ThreadConfig }

// threadsJSON is the threads as the client sees them. The caller holds mu.
func (h *Hub) threadsJSON() map[string]any {
	out := []map[string]any{}
	for _, r := range h.roles {
		for i := len(r.convs) - 1; i >= 0; i-- {
			c := r.convs[i]
			t := map[string]any{"id": c.id, "kind": "conversation", "role": r.ID, "state": "live", "retired": false,
				"startedAt": iso(c.openedAt), "lastActivity": iso(c.activity), "sessionId": c.session,
				"turn": c.turn, "turns": c.turns, "unread": c.turns > c.seen}
			if c.name != "" {
				t["name"] = c.name
			} else {
				t["name"] = nil
			}
			out = append(out, t)
		}
		for _, ts := range h.threads {
			if ts.Role != r.ID {
				continue
			}
			t := map[string]any{"id": ts.ID, "kind": ts.Kind, "role": ts.Role, "name": ts.Name, "state": ts.State,
				"retired": ts.Retired, "startedAt": orNow(ts.StartedAt, h.now()), "lastActivity": orNow(ts.LastActivity, h.now())}
			if ts.Kind == "task" && ts.AskedBy != nil {
				t["askedBy"] = map[string]any{"kind": ts.AskedBy.Kind, "name": ts.AskedBy.Name}
			}
			if ts.Kind == "conversation" {
				t["sessionId"], t["turn"], t["turns"], t["unread"] = nil, "idle", ts.Turns, false
			}
			out = append(out, t)
		}
	}
	return map[string]any{"threads": out}
}

func orNow(s string, now time.Time) string {
	if s != "" {
		return s
	}
	return iso(now)
}

func (h *Hub) threadMethod(method string, params json.RawMessage) (any, error) {
	var p struct {
		Thread string `json:"thread"`
	}
	_ = json.Unmarshal(params, &p)
	switch method {
	case "_relay/threads":
		h.logf("threads")
		h.mu.Lock()
		h.subThreads = true
		body := h.threadsJSON()
		h.mu.Unlock()
		return body, nil
	case "_relay/threads/read":
		h.logf("read-thread %s", p.Thread)
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, ts := range h.threads {
			if ts.ID == p.Thread {
				entries := ts.Entries
				if entries == nil {
					entries = []json.RawMessage{}
				}
				return map[string]any{"entries": entries}, nil
			}
		}
		return nil, &acp.RequestError{Code: -32602, Message: fmt.Sprintf("There is no thread %q.", p.Thread)}
	case "_relay/threads/dump":
		h.logf("dump-thread %s", p.Thread)
		h.mu.Lock()
		defer h.mu.Unlock()
		if !slices.ContainsFunc(h.threads, func(ts *threadState) bool { return ts.ID == p.Thread }) {
			return nil, &acp.RequestError{Code: -32602, Message: fmt.Sprintf("There is no thread %q.", p.Thread)}
		}
		return map[string]any{"dir": "/data/runs/_dumps/thread-" + p.Thread}, nil
	case "_relay/threads/reopen":
		h.logf("reopen-thread %s", p.Thread)
		h.mu.Lock()
		i := slices.IndexFunc(h.threads, func(ts *threadState) bool { return ts.ID == p.Thread })
		if i < 0 {
			h.mu.Unlock()
			return nil, &acp.RequestError{Code: -32602, Message: fmt.Sprintf("There is no thread %q.", p.Thread)}
		}
		h.threads[i].Retired = false
		h.threads[i].LastActivity = iso(h.now())
		h.mu.Unlock()
		h.notifyRoster()
		return map[string]any{}, nil
	}
	return nil, acp.NewMethodNotFound(method)
}
