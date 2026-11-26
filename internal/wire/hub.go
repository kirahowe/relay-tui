package wire

import (
	"encoding/json"
	"encoding/json/jsontext"
	"strconv"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/strictjson"
)

// What relay's hub adds to ACP (see relay's wire contract, section 4).
const (
	hubKey = "relay/hub"
	// roleKey is the _meta key on session/new that names the role.
	roleKey = "relay/role"
	// keepsKey says whether the service holds conversations after this
	// client goes.
	keepsKey = "relay/keeps"
	// inertTextKey says relay makes conversation text inert before it
	// sends it (relay#104).
	inertTextKey = "relay/inertText"

	// newKey is the _meta key on session/new that asks for a conversation
	// of its own, besides any the role has.
	newKey = "relay/new"

	MethodRoles          = "_relay/roles"
	MethodRolesChanged   = "_relay/roles/changed"
	MethodThreads        = "_relay/threads"
	MethodThreadsChanged = "_relay/threads/changed"
	MethodThreadRead     = "_relay/threads/read"
	MethodThreadReopen   = "_relay/threads/reopen"
	MethodThreadDump     = "_relay/threads/dump"
	MethodEnd            = "_relay/conversations/end"
	MethodReplayed       = "_relay/replayed"
	MethodSeen           = "_relay/seen"
)

// IsHub says initialize answered with _meta["relay/hub"], a positive
// version number: the agent is relay's hub and may be asked for the
// roster. Anything else is plain ACP.
func IsHub(init acp.InitializeResponse) bool {
	v := jsontext.Value(init.Meta[hubKey])
	if v.Kind() != '0' {
		return false
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	return err == nil && n >= 1
}

// InertText says initialize answered with _meta["relay/inertText"], a
// positive version number, as relay/hub is one: relay makes the text of
// a contaminated session inert before any client sees it. Anything else,
// true or "1" included, is a relay from before it or plain ACP.
func InertText(init acp.InitializeResponse) bool {
	raw := init.Meta[inertTextKey]
	var n int64
	return len(raw) > 0 && jsontext.Value(raw).Kind() == '0' && strictjson.Unmarshal(raw, &n) == nil && n >= 1
}

// HubConnected describes the hub once initialize has answered.
func HubConnected(init acp.InitializeResponse, at time.Time) core.HubConnected {
	c := core.HubConnected{At: at, InertText: InertText(init)}
	var keeps bool
	if strictjson.Unmarshal(init.Meta[keepsKey], &keeps) == nil && len(init.Meta[keepsKey]) > 0 {
		c.KeepsKnown, c.Keeps = true, keeps
	}
	if info := init.AgentInfo; info != nil {
		c.Agent, c.Version = oneLine(info.Name), oneLine(info.Version)
		if info.Title != nil {
			c.Title = oneLine(*info.Title)
		}
	}
	return c
}

// RoleMeta is the _meta of a session/new that names the role.
func RoleMeta(role string) map[string]json.RawMessage {
	b, _ := json.Marshal(role)
	return map[string]json.RawMessage{roleKey: b}
}

// NewMeta is the _meta of a session/new that asks for a conversation of its
// own with the role.
func NewMeta(role string) map[string]json.RawMessage {
	m := RoleMeta(role)
	m[newKey] = json.RawMessage("true")
	return m
}

type rawRole struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Main         bool   `json:"main"`
	Reach        string `json:"reach"`
	Working      bool   `json:"working"`
	Conversation *struct {
		SessionID    string `json:"sessionId"`
		OpenedAt     string `json:"openedAt"`
		LastActivity string `json:"lastActivity"`
		Turn         string `json:"turn"`
		Turns        int    `json:"turns"`
		Unread       bool   `json:"unread"`
	} `json:"conversation"`
}

// Roster translates the answer to _relay/roles. A failed call gives a
// RosterUpdate with Err.
func Roster(raw json.RawMessage, err error, at time.Time) core.RosterUpdate {
	if err != nil {
		return core.RosterUpdate{At: at, Err: errText(err)}
	}
	return roster(raw, at)
}

// RosterChanged translates _relay/roles/changed. ok is false when it
// cannot be read.
func RosterChanged(params json.RawMessage, at time.Time) (core.RosterUpdate, bool) {
	u := roster(params, at)
	return u, u.Err == ""
}

func roster(raw json.RawMessage, at time.Time) core.RosterUpdate {
	var r struct {
		Roles []rawRole `json:"roles"`
		Home  *struct {
			Alone   bool     `json:"alone"`
			Welcome []string `json:"welcome"`
		} `json:"home"`
	}
	if strictjson.Unmarshal(raw, &r) != nil {
		return core.RosterUpdate{At: at, Err: "unreadable roster"}
	}
	u := core.RosterUpdate{At: at, Roles: []core.Role{}}
	if r.Home != nil {
		u.Home = core.Home{Alone: r.Home.Alone, Welcome: r.Home.Welcome}
	}
	seen := map[string]bool{}
	for _, x := range r.Roles {
		if x.ID == "" || seen[x.ID] {
			continue // a role is named once
		}
		seen[x.ID] = true
		role := core.Role{ID: x.ID, Title: x.Title, Main: x.Main, Reach: knownReach(x.Reach), Working: x.Working}
		if role.Title == "" {
			role.Title = x.ID
		}
		if c := x.Conversation; c != nil && c.SessionID != "" {
			rc := &core.RosterConv{Session: c.SessionID, Turn: core.TurnState(c.Turn), Turns: max(c.Turns, 0),
				Unread: c.Unread}
			rc.OpenedAt, _ = time.Parse(time.RFC3339Nano, c.OpenedAt)
			rc.LastActivity, _ = time.Parse(time.RFC3339Nano, c.LastActivity)
			role.Conv = rc
		}
		u.Roles = append(u.Roles, role)
	}
	return u
}

// knownReach is a role's reach as relay sent it, or "" for a word this
// client doesn't know, which it then doesn't show.
func knownReach(r string) string {
	switch r {
	case "house", "public", "web":
		return r
	}
	return ""
}

// Attached translates the answer to an attach.
func Attached(role, session string, err error, at time.Time) core.Attached {
	if err != nil {
		return core.Attached{At: at, Role: role, Session: session, Err: errText(err)}
	}
	return core.Attached{At: at, Role: role, Session: session}
}

// Ended translates the answer to _relay/conversations/end.
func Ended(session string, err error, at time.Time) core.ConversationEnded {
	e := core.ConversationEnded{At: at, Session: session}
	if err != nil {
		e.Err = errText(err)
	}
	return e
}

// SessionParams are the parameters of _relay/conversations/end.
func SessionParams(session string) map[string]any { return map[string]any{"sessionId": session} }

// SeenParams are the parameters of _relay/seen.
func SeenParams(session string, turn int) map[string]any {
	return map[string]any{"sessionId": session, "turn": turn}
}

// Replayed translates _relay/replayed. ok is false when it cannot be
// read.
func Replayed(params json.RawMessage, at time.Time) (core.Replayed, bool) {
	var r struct {
		SessionID string `json:"sessionId"`
		Truncated bool   `json:"truncated"`
	}
	if strictjson.Unmarshal(params, &r) != nil || r.SessionID == "" {
		return core.Replayed{}, false
	}
	return core.Replayed{At: at, Session: r.SessionID, Truncated: r.Truncated}, true
}
