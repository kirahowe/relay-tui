// Package fakehub is a stand-in for relay's hub, for tests: it speaks the
// protocol of the design brief's section 4 (the roster, attach with
// replay, several sessions on one connection, queued turns) over one
// connection, without relay. It also plays a relay from before it dropped
// its holds, which still asks permission for a call and tells the client
// when another device settled it: relay-tui answers every such request
// with a plain cancel and ignores the notice. It plays one client; a second device is played from a control
// file that the test appends lines to.
//
// The config is JSON:
//
//	{"roles": [{"id": "dev", "title": "Dev", "labels": ["private"],
//	  "working": false, "busy": false,
//	  "live": {"unread": true, "history": [{"user": "hi"}, {"agent": "hello"}]}}]}
//
// A role with "live" starts with a conversation holding that history. A
// role with "busy" queues the prompts it gets until it is told otherwise.
//
// A prompt is answered with "echo: " and its text, in two chunks. A
// prompt starting with "ask" first sends a permission request for a tool
// "send_mail"; its answer is logged as "permission <session> <outcome>"
// and said in the reply (relay-tui's is always cancelled). A prompt "slow" runs until it is cancelled or
// the control file says "finish <role>".
//
// The control file takes one command per line:
//
//	other-prompt <role> <text>   another device prompted: the user text
//	                             and an echo arrive as live updates
//	ask <role> [name]            a permission request, from a prompt run
//	                             elsewhere
//	settle <role>                another device answered that request
//	busy <role>, unbusy <role>   queue prompts, or let them through
//	working <role> on|off        a scheduled wake runs, or ends
//	start <role>                 a conversation opens from elsewhere
//	end <role>                   the conversation ends elsewhere
//	finish <role>                a "slow" turn ends
//	archive-card <id>            another process archived the card
//	bump-card <id>               the card's rev moves on, and the client is not told
//	set-pages <json>             the pages beside the board change to this list (wire forms)
//	take-up <id>                 the card's owner read the memos of its event buttons
//
// Everything the client does is logged, one line each: "new <role>
// attached=<bool>", "load <session>", "prompt <session> <json text>",
// "cancel <session>", "seen <session> <turn>", "end <session>",
// "permission <session> <outcome json>", "roles", and the board's calls
// (see board.go).
package fakehub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"
)

// Config is the hub's starting state.
type Config struct {
	Roles []RoleConfig `json:"roles"`
	// Embedded plays relay with no service running: initialize says
	// "relay/keeps": false.
	Embedded bool `json:"embedded"`
	// Cards is the board, as wire forms (see board.go). Without it the
	// board's methods are not found.
	Cards []json.RawMessage `json:"cards"`
	// Pages are the pages beside the board, as wire forms: relay places
	// the board itself and sends it first in the arrangement.
	Pages []json.RawMessage `json:"pages"`
	// Ready is what is ready for the operator, as wire items (see
	// ready.go). Without it the view's methods are not found.
	Ready []json.RawMessage `json:"ready"`
	// Links is relay's live links (see links.go). Without it their
	// methods are not found, and the client breaks every link.
	Links []string `json:"links"`
	// InertText plays a relay that makes conversation text inert itself
	// (relay#104): initialize says "relay/inertText": 1, an agent message
	// chunk lists the live links its text shows under "relay/links", and
	// a replay starts with the role's labels, as agentloop sends them.
	// The text itself is sent as configured: a test writes it inert.
	InertText bool `json:"inertText"`
	// Settings gives the hub relay's settings screens (see settings.go);
	// SettingsRefuses makes every call of them answer a refusal.
	Settings        bool `json:"settings"`
	SettingsRefuses bool `json:"settings_refuses"`
	// Threads are what each role has been doing besides the conversations
	// the hub holds (those are listed from the sessions themselves): tasks,
	// and conversations that ended or retired. See threads.go.
	Threads []ThreadConfig `json:"threads"`
}

// RoleConfig is one role.
type RoleConfig struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Labels  []string `json:"labels"`
	Working bool     `json:"working"`
	Busy    bool     `json:"busy"`
	Live    *Live    `json:"live"`
}

// Live is a conversation the role already has.
type Live struct {
	// Truncated makes the replay end with "truncated": true.
	Truncated bool   `json:"truncated"`
	Unread    bool   `json:"unread"`
	History   []Said `json:"history"`
	// Name is the conversation's name, as relay names it from its opening.
	Name string `json:"name"`
}

// Said is one entry of a conversation's history.
type Said struct {
	User  string `json:"user,omitempty"`
	Agent string `json:"agent,omitempty"`
}

type conv struct {
	id         string
	name       string
	session    string
	history    []Said
	turns      int
	seen       int
	turn       string
	openedAt   time.Time
	activity   time.Time
	attached   bool
	truncated  bool
	busy       bool // a turn is running or queued: the next prompt is refused
	cancel     chan struct{}
	finish     chan struct{}
	pendingAsk *ask
}

type ask struct {
	callID string
	done   chan struct{}
}

type role struct {
	RoleConfig
	// conv is the role's latest conversation; convs are all it holds open,
	// oldest first.
	conv  *conv
	convs []*conv
}

// Hub plays the hub.
type Hub struct {
	// busy, when set, is told each session that takes a prompt, once it
	// is busy and a second would be refused. Tests set it.
	busy chan string
	// gone is closed once the connection has ended. A "slow" turn ends
	// with it, not with its request's context: the ACP SDK cancels that
	// context when another prompt for the session arrives, and relay's hub
	// refuses that prompt rather than ending the turn.
	gone      chan struct{}
	goneOnce  sync.Once
	mu        sync.Mutex
	conn      *acp.AgentSideConnection
	log       io.Writer
	roles     []*role
	sessions  int
	calls     int
	subscribe bool
	unbusy    chan struct{} // closed and replaced when a role stops being busy
	now       func() time.Time
	keeps     bool
	// lag is how long after a prompt's answer the roster says the turn
	// ended, as relay's does.
	lag time.Duration
	// board is relay's board, or nil for none; ready is the view of what
	// is ready, or nil for none.
	board *board
	ready *readyView
	// links is relay's live links, or nil for a relay without them.
	links *links
	// inert says the hub plays a relay that makes text inert (Config).
	inert bool
	// threads are the tasks and ended conversations of the config; subThreads
	// says the client asked for the threads (see threads.go).
	threads    []*threadState
	subThreads bool
	// settings is the flow of relay's settings, or nil for a relay from
	// before them.
	settings *settingsFlow
}

// New returns a hub with the config's roles. log receives one line per
// client action.
func New(cfg Config, log io.Writer) *Hub {
	h := &Hub{log: log, unbusy: make(chan struct{}), gone: make(chan struct{}), now: time.Now, keeps: !cfg.Embedded, lag: 30 * time.Millisecond, inert: cfg.InertText}
	b, err := newBoard(cfg.Cards, cfg.Pages)
	if err != nil {
		fmt.Fprintf(log, "config: cards: %v\n", err)
	}
	h.board = b
	rv, err := newReady(cfg.Ready)
	if err != nil {
		fmt.Fprintf(log, "config: ready: %v\n", err)
	}
	h.ready = rv
	if cfg.Settings {
		h.settings = &settingsFlow{refuses: cfg.SettingsRefuses}
	}
	h.links = newLinks(cfg.Links)
	h.relink()
	for _, tc := range cfg.Threads {
		h.threads = append(h.threads, &threadState{ThreadConfig: tc})
	}
	for _, rc := range cfg.Roles {
		r := &role{RoleConfig: rc}
		if rc.Live != nil {
			c := h.newConv(r)
			c.name = rc.Live.Name
			c.history = append(c.history, rc.Live.History...)
			c.truncated = rc.Live.Truncated
			c.turns = len(rc.Live.History) / 2
			if rc.Live.Unread {
				c.seen = c.turns - 1
			} else {
				c.seen = c.turns
			}
		}
		h.roles = append(h.roles, r)
	}
	return h
}

// Load reads a config file.
func Load(path string) (Config, error) {
	var cfg Config
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(b, &cfg)
}

func (h *Hub) logf(format string, args ...any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fmt.Fprintf(h.log, format+"\n", args...)
}

func (h *Hub) newConv(r *role) *conv {
	h.sessions++
	c := &conv{id: fmt.Sprintf("c%d", h.sessions), session: fmt.Sprintf("fh-%s-%d", r.ID, h.sessions), turn: "idle", openedAt: h.now(), activity: h.now()}
	r.conv = c
	r.convs = append(r.convs, c)
	return c
}

// dropConv forgets a conversation that ended; the role's latest is the
// newest of what is left. The caller holds mu.
func (h *Hub) dropConv(r *role, c *conv) {
	r.convs = slices.DeleteFunc(r.convs, func(x *conv) bool { return x == c })
	r.conv = nil
	if n := len(r.convs); n > 0 {
		r.conv = r.convs[n-1]
	}
}

func (h *Hub) role(id string) *role {
	for _, r := range h.roles {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (h *Hub) byRole(session string) (*role, *conv) {
	for _, r := range h.roles {
		for _, c := range r.convs {
			if c.session == session {
				return r, c
			}
		}
	}
	return nil, nil
}

func iso(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// rosterJSON is the roster as the client sees it. The caller holds mu.
func (h *Hub) rosterJSON() map[string]any {
	var roles []map[string]any
	for _, r := range h.roles {
		labels := r.Labels
		if labels == nil {
			labels = []string{}
		}
		m := map[string]any{"id": r.ID, "title": r.Title, "labels": labels, "working": r.Working, "conversation": nil}
		if c := r.conv; c != nil {
			m["conversation"] = map[string]any{"sessionId": c.session, "openedAt": iso(c.openedAt), "lastActivity": iso(c.activity),
				"turn": c.turn, "turns": c.turns, "unread": c.turns > c.seen}
		}
		roles = append(roles, m)
	}
	return map[string]any{"roles": roles}
}

// notifyRoster sends _relay/roles/changed to a client that asked for the
// roster. The caller does not hold mu.
func (h *Hub) notifyRoster() {
	h.mu.Lock()
	sub, conn, body := h.subscribe, h.conn, h.rosterJSON()
	subT, threads := h.subThreads, h.threadsJSON()
	h.mu.Unlock()
	if sub && conn != nil {
		_ = conn.NotifyExtension(context.Background(), "_relay/roles/changed", body)
	}
	if subT && conn != nil {
		_ = conn.NotifyExtension(context.Background(), "_relay/threads/changed", threads)
	}
}

func (h *Hub) update(session string, u acp.SessionUpdate) {
	h.mu.Lock()
	conn := h.conn
	h.mu.Unlock()
	if conn != nil {
		_ = conn.SessionUpdate(context.Background(), acp.SessionNotification{SessionId: acp.SessionId(session), Update: u})
	}
}

func (h *Hub) Initialize(_ context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	_, review := req.ClientCapabilities.Meta["relay/review"]
	h.logf("initialize review=%v", review)
	title := "relay"
	meta := map[string]json.RawMessage{"relay/hub": json.RawMessage("1"), "relay/keeps": json.RawMessage(fmt.Sprint(h.keeps))}
	if h.inert {
		meta["relay/inertText"] = json.RawMessage("1")
	}
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersion(acp.ProtocolVersionNumber),
		AgentInfo:       &acp.Implementation{Name: "relay", Version: "fake", Title: &title},
		AgentCapabilities: acp.AgentCapabilities{
			LoadSession: true,

			SessionCapabilities: acp.SessionCapabilities{List: &acp.SessionListCapabilities{}},
		},
		Meta: meta,
	}, nil
}

// replay sends a conversation's history as updates.
func (h *Hub) replay(c *conv) {
	h.mu.Lock()
	hist := append([]Said(nil), c.history...)
	var labels []string
	if r, _ := h.byRole(c.session); r != nil {
		labels = r.Labels
	}
	h.mu.Unlock()
	if h.inert && len(labels) > 0 {
		raw, _ := json.Marshal(labels)
		h.update(c.session, acp.SessionUpdate{SessionInfoUpdate: &acp.SessionSessionInfoUpdate{
			SessionUpdate: "session_info_update", Meta: map[string]json.RawMessage{"agentloop/labels": raw}}})
	}
	for _, s := range hist {
		if s.User != "" {
			h.update(c.session, acp.UpdateUserMessageText(s.User))
		}
		if s.Agent != "" {
			h.update(c.session, h.agentChunk(s.Agent))
		}
	}
}

// agentChunk is a chunk of the agent's reply. A hub that plays an inert
// relay lists each live link whose broken form the text shows, as relay
// lists them beside a card.
func (h *Hub) agentChunk(text string) acp.SessionUpdate {
	u := acp.UpdateAgentMessageText(text)
	if !h.inert {
		return u
	}
	h.mu.Lock()
	var live []string
	if h.links != nil {
		live = slices.Clone(h.links.live)
	}
	h.mu.Unlock()
	var listed []map[string]string
	for _, l := range live {
		if strings.Contains(text, broken(l)) {
			listed = append(listed, map[string]string{"address": l, "shown": broken(l)})
		}
	}
	if len(listed) > 0 {
		raw, _ := json.Marshal(listed)
		u.AgentMessageChunk.Meta = map[string]json.RawMessage{"relay/links": raw, "relay/linksLeftOut": json.RawMessage("0")}
	}
	return u
}

// replayed tells the client the replay is over.
func (h *Hub) replayed(c *conv) {
	h.mu.Lock()
	conn := h.conn
	h.mu.Unlock()
	h.mu.Lock()
	trunc := c.truncated
	h.mu.Unlock()
	if conn != nil {
		_ = conn.NotifyExtension(context.Background(), "_relay/replayed", map[string]any{"sessionId": c.session, "truncated": trunc})
	}
}

func (h *Hub) NewSession(_ context.Context, req acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	var id string
	if raw, ok := req.Meta["relay/role"]; ok {
		_ = json.Unmarshal(raw, &id)
	}
	fresh := false
	if raw, ok := req.Meta["relay/new"]; ok {
		_ = json.Unmarshal(raw, &fresh)
	}
	h.mu.Lock()
	r := h.role(id)
	if r == nil {
		h.mu.Unlock()
		return acp.NewSessionResponse{}, &acp.RequestError{Code: -32602, Message: "no such role: " + id}
	}
	if c := r.conv; c != nil && !fresh {
		c.attached = true
		h.mu.Unlock()
		h.logf("new %s attached=true", id)
		// The replay follows the answer.
		time.AfterFunc(30*time.Millisecond, func() { h.replay(c); h.replayed(c) })
		return acp.NewSessionResponse{SessionId: acp.SessionId(c.session),
			Meta: map[string]json.RawMessage{"relay/attached": json.RawMessage("true")}}, nil
	}
	c := h.newConv(r)
	c.attached = true
	h.mu.Unlock()
	if fresh {
		h.logf("new %s fresh", id)
	} else {
		h.logf("new %s attached=false", id)
	}
	// A fresh conversation has an empty replay, and it ends with the marker
	// too.
	time.AfterFunc(30*time.Millisecond, func() { h.replayed(c); h.notifyRoster() })
	return acp.NewSessionResponse{SessionId: acp.SessionId(c.session)}, nil
}

func (h *Hub) LoadSession(_ context.Context, req acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	h.mu.Lock()
	_, c := h.byRole(string(req.SessionId))
	if c == nil {
		h.mu.Unlock()
		return acp.LoadSessionResponse{}, &acp.RequestError{Code: -32602, Message: "not a live conversation: " + string(req.SessionId)}
	}
	c.attached = true
	h.mu.Unlock()
	h.logf("load %s", req.SessionId)
	h.replay(c)
	h.replayed(c)
	return acp.LoadSessionResponse{}, nil
}

func (h *Hub) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := acp.ListSessionsResponse{Sessions: []acp.SessionInfo{}}
	for _, r := range h.roles {
		if r.conv != nil {
			t, u := r.Title, iso(r.conv.activity)
			out.Sessions = append(out.Sessions, acp.SessionInfo{SessionId: acp.SessionId(r.conv.session), Cwd: "/", Title: &t, UpdatedAt: &u,
				Meta: map[string]json.RawMessage{"relay/role": json.RawMessage(fmt.Sprintf("%q", r.ID))}})
		}
	}
	return out, nil
}

func (h *Hub) Cancel(_ context.Context, req acp.CancelNotification) error {
	h.logf("cancel %s", req.SessionId)
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, c := h.byRole(string(req.SessionId)); c != nil && c.cancel != nil {
		close(c.cancel)
		c.cancel = nil
	}
	return nil
}

func (h *Hub) setTurn(c *conv, turn string) {
	h.mu.Lock()
	c.turn = turn
	c.activity = h.now()
	h.mu.Unlock()
	h.notifyRoster()
}

func (h *Hub) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	var parts []string
	for _, b := range req.Prompt {
		if b.Text != nil {
			parts = append(parts, b.Text.Text)
		}
	}
	text := strings.Join(parts, "")
	enc, _ := json.Marshal(text)
	h.logf("prompt %s %s", req.SessionId, enc)

	h.mu.Lock()
	r, c := h.byRole(string(req.SessionId))
	if c == nil {
		h.mu.Unlock()
		return acp.PromptResponse{}, &acp.RequestError{Code: -32602, Message: "no such session"}
	}
	if c.busy {
		h.mu.Unlock()
		h.logf("refused %s", req.SessionId)
		return acp.PromptResponse{}, &acp.RequestError{Code: -32000, Message: "a turn is already running or queued"}
	}
	c.busy = true
	cancel := make(chan struct{})
	c.cancel = cancel
	c.finish = make(chan struct{})
	finish := c.finish
	h.mu.Unlock()
	if h.busy != nil {
		h.busy <- string(req.SessionId)
	}

	// A role that is busy holds the prompt until it is not.
	for {
		h.mu.Lock()
		busy, wake := r.Busy, h.unbusy
		h.mu.Unlock()
		if !busy {
			break
		}
		h.setTurn(c, "queued")
		select {
		case <-wake:
		case <-cancel:
			h.endTurn(c)
			return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
		}
	}
	h.mu.Lock()
	c.history = append(c.history, Said{User: text})
	h.mu.Unlock()
	h.setTurn(c, "running")

	reply := "echo: " + text
	if strings.HasPrefix(text, "ask") {
		outcome, err := h.askPermission(ctx, c, "send_mail")
		if err != nil {
			h.endTurn(c)
			return acp.PromptResponse{}, err
		}
		reply = "permission " + outcome
	}
	stop := acp.StopReasonEndTurn
	if text == "slow" {
		select {
		case <-cancel:
			stop = acp.StopReasonCancelled
		case <-finish:
		case <-h.gone:
			stop = acp.StopReasonCancelled
		}
	}
	if stop != acp.StopReasonCancelled {
		half := len(reply) / 2
		if h.inert {
			// relay sends whole words only.
			if i := strings.LastIndex(reply[:half], " "); i >= 0 {
				half = i + 1
			}
		}
		for _, chunk := range []string{reply[:half], reply[half:]} {
			h.update(string(req.SessionId), h.agentChunk(chunk))
		}
		h.mu.Lock()
		c.history = append(c.history, Said{Agent: reply})
		h.mu.Unlock()
	}
	h.mu.Lock()
	c.turns++
	c.cancel = nil
	h.mu.Unlock()
	h.endTurn(c)
	return acp.PromptResponse{StopReason: stop}, nil
}

// endTurn frees the conversation for the next prompt at once and tells the
// roster a moment later, after the prompt's answer, as relay does.
func (h *Hub) endTurn(c *conv) {
	h.mu.Lock()
	c.busy = false
	h.mu.Unlock()
	time.AfterFunc(h.lag, func() { h.setTurn(c, "idle") })
}

// askPermission sends a permission request for c and waits for an answer,
// or for the control file to settle it.
func (h *Hub) askPermission(ctx context.Context, c *conv, name string) (string, error) {
	h.mu.Lock()
	h.calls++
	a := &ask{callID: fmt.Sprintf("call-%d", h.calls), done: make(chan struct{})}
	c.pendingAsk = a
	conn := h.conn
	h.mu.Unlock()
	resp, err := conn.RequestPermission(context.WithoutCancel(ctx), acp.RequestPermissionRequest{
		SessionId: acp.SessionId(c.session),
		Options: []acp.PermissionOption{
			{Kind: acp.PermissionOptionKindAllowOnce, Name: "Allow once", OptionId: "allow"},
			{Kind: acp.PermissionOptionKindRejectOnce, Name: "Reject", OptionId: "reject"},
		},
		ToolCall: acp.ToolCallUpdate{ToolCallId: acp.ToolCallId(a.callID), Name: &name, RawInput: map[string]any{"to": "a@example.com"}},
	})
	h.mu.Lock()
	settled := c.pendingAsk != a // another device answered first
	if c.pendingAsk == a {
		c.pendingAsk = nil
	}
	h.mu.Unlock()
	if err != nil {
		return "", err
	}
	out, _ := json.Marshal(resp.Outcome)
	if settled {
		h.logf("permission-late %s %s", c.session, out)
		return "settled elsewhere", nil
	}
	h.logf("permission %s %s", c.session, out)
	if resp.Outcome.Selected != nil {
		return string(resp.Outcome.Selected.OptionId), nil
	}
	return "cancelled", nil
}

// HandleExtensionMethod answers the hub's extension methods.
func (h *Hub) HandleExtensionMethod(ctx context.Context, method string, params json.RawMessage) (any, error) {
	if slices.Contains(boardMethods, method) {
		return h.boardMethod(method, params)
	}
	if slices.Contains(readyMethods, method) {
		return h.readyMethod(ctx, method, params)
	}
	if slices.Contains(settingsMethods, method) {
		return h.settingsMethod(method, params)
	}
	if slices.Contains(linkMethods, method) {
		return h.linkMethod(ctx, method, params)
	}
	var p struct {
		SessionID string `json:"sessionId"`
		Turn      int    `json:"turn"`
	}
	_ = json.Unmarshal(params, &p)
	switch method {
	case "_relay/roles":
		h.logf("roles")
		h.mu.Lock()
		h.subscribe = true
		body := h.rosterJSON()
		h.mu.Unlock()
		return body, nil
	case "_relay/seen":
		h.logf("seen %s %d", p.SessionID, p.Turn)
		h.mu.Lock()
		if _, c := h.byRole(p.SessionID); c != nil && p.Turn > c.seen {
			c.seen = min(p.Turn, c.turns)
		}
		h.mu.Unlock()
		h.notifyRoster()
		return map[string]any{}, nil
	case "_relay/conversations/end":
		h.logf("end %s", p.SessionID)
		h.mu.Lock()
		if r, c := h.byRole(p.SessionID); c != nil {
			if c.cancel != nil {
				close(c.cancel)
				c.cancel = nil
			}
			h.dropConv(r, c)
		}
		h.mu.Unlock()
		h.notifyRoster()
		return map[string]any{}, nil
	case "_relay/threads", "_relay/threads/read", "_relay/threads/reopen", "_relay/threads/dump":
		return h.threadMethod(method, params)
	}
	return nil, acp.NewMethodNotFound(method)
}

// Serve runs h over the connection until the peer goes away. A control
// file, when given, is read for commands while it runs.
func Serve(ctx context.Context, h *Hub, conn *acp.AgentSideConnection, control string) error {
	h.mu.Lock()
	h.conn = conn
	h.mu.Unlock()
	if control != "" {
		cctx, stop := context.WithCancel(ctx)
		defer stop()
		go h.watch(cctx, control)
	}
	err := conn.Wait(ctx)
	h.goneOnce.Do(func() { close(h.gone) })
	if errors.Is(err, acp.ErrPeerClosed) || errors.Is(err, acp.ErrConnectionClosed) {
		return nil
	}
	return err
}

// watch applies the control file's lines as they are appended.
func (h *Hub) watch(ctx context.Context, path string) {
	done := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// The last piece is empty, or a line still being written.
		lines := strings.Split(string(b), "\n")
		lines = lines[:len(lines)-1]
		for ; done < len(lines); done++ {
			if line := strings.TrimSpace(lines[done]); line != "" {
				h.control(ctx, line)
			}
		}
	}
}

func (h *Hub) control(ctx context.Context, line string) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return
	}
	cmd, id := fields[0], fields[1]
	if cmd == "set-pages" {
		h.setPages(ctx, strings.TrimSpace(strings.TrimPrefix(line, cmd)))
		return
	}
	if cmd == "archive-card" {
		h.archiveCard(ctx, id)
		return
	}
	if cmd == "take-up" {
		h.takeUp(id)
		return
	}
	if cmd == "bump-card" {
		h.bumpCard(id)
		return
	}
	if cmd == "keep-link" || cmd == "drop-link" {
		if _, err := h.setLink(ctx, id, cmd == "keep-link"); err != nil {
			h.logf("control: %s %s: %v", cmd, id, err)
		}
		return
	}
	h.mu.Lock()
	r := h.role(id)
	h.mu.Unlock()
	if r == nil {
		h.logf("control: no role %q", id)
		return
	}
	switch cmd {
	case "other-prompt":
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(line, cmd)), id))
		h.mu.Lock()
		c := r.conv
		if c == nil {
			h.mu.Unlock()
			return
		}
		c.history = append(c.history, Said{User: text}, Said{Agent: "echo: " + text})
		c.turns++
		c.activity = h.now()
		attached, session := c.attached, c.session
		h.mu.Unlock()
		if attached {
			h.update(session, acp.UpdateUserMessageText(text))
			h.update(session, acp.UpdateAgentMessageText("echo: "+text))
		}
		h.notifyRoster()
	case "ask":
		name := "send_mail"
		if len(fields) > 2 {
			name = fields[2]
		}
		h.mu.Lock()
		c := r.conv
		h.mu.Unlock()
		if c != nil {
			go func() { _, _ = h.askPermission(ctx, c, name) }()
		}
	case "settle":
		h.mu.Lock()
		c := r.conv
		var a *ask
		if c != nil {
			a = c.pendingAsk
			if a != nil {
				c.pendingAsk = nil
			}
		}
		conn := h.conn
		h.mu.Unlock()
		if a != nil {
			_ = conn.NotifyExtension(ctx, "_relay/permission/settled", map[string]any{
				"sessionId": c.session, "toolCallId": a.callID, "outcome": map[string]any{"outcome": "selected", "optionId": "allow"}})
			h.notifyRoster()
		}
	case "busy", "unbusy":
		h.mu.Lock()
		r.Busy = cmd == "busy"
		if cmd == "unbusy" {
			close(h.unbusy)
			h.unbusy = make(chan struct{})
		}
		h.mu.Unlock()
	case "working":
		h.mu.Lock()
		r.Working = len(fields) > 2 && fields[2] == "on"
		h.mu.Unlock()
		h.notifyRoster()
	case "start":
		h.mu.Lock()
		if r.conv == nil {
			h.newConv(r)
		}
		h.mu.Unlock()
		h.notifyRoster()
	case "end":
		h.mu.Lock()
		if r.conv != nil {
			h.dropConv(r, r.conv)
		}
		h.mu.Unlock()
		h.notifyRoster()
	case "finish":
		h.mu.Lock()
		if c := r.conv; c != nil && c.finish != nil {
			select {
			case <-c.finish:
			default:
				close(c.finish)
			}
		}
		h.mu.Unlock()
	}
}
