// Package agent runs the ACP agent as a child process and turns what it
// says into core events. It is part of the shell: it starts goroutines,
// reads the clock and talks to the SDK.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"
	"github.com/caelis-labs/acp-go-sdk/transport/stdio"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/wire"
)

// ShutdownGrace is how long the agent gets to exit after its stdin closes
// before its process tree is killed.
const ShutdownGrace = 3 * time.Second

// Agent is one agent process, relay's hub (initialize carries
// _meta["relay/hub"]). It has as many sessions as the client attaches to,
// and every event it emits for one is wrapped in core.Routed with its
// session id. Any other agent is refused at the handshake (core.NotHub):
// relay-tui is a client of relay's hub and of nothing else.
type Agent struct {
	proc *stdio.ClientProcess
	emit func(core.Event)
	dir  string
	hub  bool // set before HubConnected is emitted

	mu sync.Mutex

	// Calls to relay's extension methods run one at a time, in the order
	// they were asked, so an older answer cannot overwrite a newer one.
	extQueue   []func()
	extRunning bool
}

// Start launches command in dir and begins the handshake in the
// background. emit receives every event, from any goroutine, in order for
// each source; it may block (it does: Bubble Tea's Send). Against relay's
// hub HubConnected follows initialize's answer; against any other agent,
// NotHub does. AgentExited follows a failed handshake or the process
// ending.
func Start(command []string, dir string, stderr io.Writer, emit func(core.Event)) (*Agent, error) {
	if len(command) == 0 {
		return nil, errors.New("no agent command")
	}
	a := &Agent{emit: emit, dir: dir}
	if stderr == nil {
		stderr = io.Discard
	}
	// relay-tui's notes about the agent go where its stderr goes, never to
	// the screen.
	log := &lockedWriter{w: stderr}
	process, err := stdio.Start(context.Background(), stdio.Command{
		Executable: command[0], Args: command[1:], Dir: dir, Stderr: log,
	})
	if err != nil {
		return nil, err
	}
	// As stdio.StartClient, but the SDK reads the agent's output only
	// through the screen.
	conn, err := acp.NewClientSideConnectionWithOptions(client{a}, process.Input(),
		newScreened(process.Output(), log), acp.ConnectionOptions{Logger: slog.New(slog.NewTextHandler(log, nil))})
	if err != nil {
		_ = process.Close()
		return nil, err
	}
	proc := &stdio.ClientProcess{Connection: conn, Process: process}
	a.proc = proc
	var once sync.Once
	exited := func(err error) {
		once.Do(func() {
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			emit(core.AgentExited{At: time.Now(), Err: msg})
		})
	}
	go func() {
		if err := a.handshake(); err != nil {
			exited(fmt.Errorf("handshake: %w", err))
			_ = proc.Close()
		}
	}()
	go func() { exited(proc.Wait(context.Background())) }()
	return a, nil
}

func (a *Agent) handshake() error {
	ctx := context.Background()
	init, err := a.proc.Connection.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersion(acp.ProtocolVersionNumber),
		ClientCapabilities: wire.Capabilities(),
		ClientInfo:         &acp.Implementation{Name: "relay-tui", Version: "0"},
	})
	if err != nil {
		return err
	}
	if wire.IsSetup(init) {
		// relay's first run: no hub, no roster. The shell asks for the
		// screen when it has the event.
		a.emit(wire.SetupConnected(time.Now()))
		return nil
	}
	if !wire.IsHub(init) {
		a.emit(wire.NotHub(init, time.Now()))
		return nil
	}
	a.hub = true
	a.emit(wire.HubConnected(init, time.Now()))
	raw, err := a.call(wire.MethodRoles, struct{}{})
	a.emit(wire.Roster(raw, err, time.Now()))
	return nil
}

// SetupScreen asks relay for its first-run screen as it is now and emits
// SetupScreenLoaded. It does not block.
func (a *Agent) SetupScreen() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodSetup, struct{}{})
		a.emit(wire.SetupScreen(raw, err, time.Now()))
	})
}

// setupAnswerTimeout is how long an answer may take: relay checks an API
// key with a call to Anthropic, and may start the background service.
const setupAnswerTimeout = 180 * time.Second

// SetupAnswer sends relay the answer to the first-run question named step
// and emits SetupScreenLoaded with the screen that follows, or the same
// one with relay's reason when it refused. For a secret the value is the
// secret: it goes in this request and is kept nowhere here. It does not
// block.
func (a *Agent) SetupAnswer(step, value string) {
	a.enqueue(func() {
		ctx, cancel := context.WithTimeout(context.Background(), setupAnswerTimeout)
		defer cancel()
		raw, err := a.proc.Connection.CallExtension(ctx, wire.MethodSetupAnswer, wire.SetupParams(step, value))
		a.emit(wire.SetupScreen(raw, err, time.Now()))
	})
}

// SetupMulti answers a multi question of first run with the ticked values.
func (a *Agent) SetupMulti(step string, values []string) {
	a.enqueue(func() {
		ctx, cancel := context.WithTimeout(context.Background(), setupAnswerTimeout)
		defer cancel()
		raw, err := a.proc.Connection.CallExtension(ctx, wire.MethodSetupAnswer, wire.SetupParams(step, values))
		a.emit(wire.SetupScreen(raw, err, time.Now()))
	})
}

// SettingsScreen asks relay for the settings screen from the start and
// emits SettingsScreenLoaded. It does not block.
func (a *Agent) SettingsScreen() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodSettings, struct{}{})
		a.emit(wire.SettingsScreen(raw, err, time.Now()))
	})
}

// SettingsAnswer sends relay the answer to the settings question named
// step (value is a string, or a []string for a multi question) and emits
// SettingsScreenLoaded with the screen that follows. Applying a change may
// take relay a while, so it has as long as first run's answers. It does not
// block.
func (a *Agent) SettingsAnswer(step string, value any) {
	a.enqueue(func() {
		ctx, cancel := context.WithTimeout(context.Background(), setupAnswerTimeout)
		defer cancel()
		raw, err := a.proc.Connection.CallExtension(ctx, wire.MethodSettingsAnswer, wire.SetupParams(step, value))
		a.emit(wire.SettingsScreen(raw, err, time.Now()))
	})
}

// Threads asks relay for what each role has been doing and emits
// ThreadsUpdate; relay then sends each change. A relay that does not know
// the method answers an error, which is a ThreadsUpdate with Err. It does
// not block.
func (a *Agent) Threads() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodThreads, struct{}{})
		a.emit(wire.ThreadsAnswer(raw, err, time.Now()))
	})
}

// ReadThread asks relay for a thread's transcript and emits ThreadRead. It
// does not block.
func (a *Agent) ReadThread(id string) {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodThreadRead, wire.ThreadParams(id))
		a.emit(wire.ThreadRead(id, raw, err, time.Now()))
	})
}

// ReopenThread asks relay to bring a retired thread back and emits
// ThreadReopened. It does not block.
func (a *Agent) ReopenThread(id string) {
	a.enqueue(func() {
		_, err := a.call(wire.MethodThreadReopen, wire.ThreadParams(id))
		a.emit(wire.ThreadReopened(id, err, time.Now()))
	})
}

// dumpTimeout is how long saving a thread's record may take: relay replays
// its log and copies the run files.
const dumpTimeout = 120 * time.Second

// DumpThread asks relay to save a thread's whole record and emits
// ThreadDumped. It does not block, and does not wait behind the other
// extension calls, nor hold them up.
func (a *Agent) DumpThread(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), dumpTimeout)
		defer cancel()
		raw, err := a.proc.Connection.CallExtension(ctx, wire.MethodThreadDump, wire.ThreadParams(id))
		a.emit(wire.ThreadDumped(id, raw, err, time.Now()))
	}()
}

// Prompt sends text and, when the agent answers, emits PromptDone or
// PromptFailed. It does not block.
func (a *Agent) Prompt(session, text string) {
	id := a.sid(session)
	go func() {
		resp, err := a.proc.Connection.Prompt(context.Background(), acp.PromptRequest{
			SessionId: id,
			Prompt:    wire.PromptBlocks(text),
		})
		a.emit(a.route(id, wire.Response(resp, err, time.Now())))
	}()
}

// sid is the session a call is about.
func (a *Agent) sid(session string) acp.SessionId { return acp.SessionId(session) }

// route marks an event as belonging to a session.
func (a *Agent) route(id acp.SessionId, e core.Event) core.Event {
	return core.Routed{Session: string(id), Event: e}
}

// Cancel asks the agent to stop the current turn. It does not block.
func (a *Agent) Cancel(session string) {
	id := a.sid(session)
	go func() {
		_ = a.proc.Connection.Cancel(context.Background(), acp.CancelNotification{SessionId: id})
	}()
}

// Shutdown closes the agent's stdin and waits for it to exit, killing its
// process tree after ShutdownGrace.
func (a *Agent) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), ShutdownGrace)
	defer cancel()
	_ = a.proc.Shutdown(ctx)
}

// client answers the agent's calls.
type client struct{ a *Agent }

// SessionUpdate emits synchronously: the SDK runs a turn's notification
// handlers before that turn's Prompt returns, so every update reaches the
// core before its PromptDone.
func (c client) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	now := time.Now()
	if l, ok := wire.Labels(n, now); ok {
		c.a.emit(c.a.route(n.SessionId, l))
	}
	c.a.emit(c.a.route(n.SessionId, wire.Update(n, now)))
	return nil
}

// RequestPermission refuses the request, as a plain cancelled. relay-tui
// advertises no approvals and shows no dialog: an agent that still asks
// (relay before it dropped its holds) is answered at once, and nothing
// reaches the screen.
func (c client) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return wire.Cancelled(), nil
}

// methodSettled is relay's notice that another client answered a
// permission request. This client asks none, so it has nothing to close.
const methodSettled = "_relay/permission/settled"

// extTimeout is how long a call to relay's extension methods may take.
const extTimeout = 15 * time.Second

// enqueue runs f after the calls queued before it.
func (a *Agent) enqueue(f func()) {
	a.mu.Lock()
	a.extQueue = append(a.extQueue, f)
	start := !a.extRunning
	a.extRunning = true
	a.mu.Unlock()
	if start {
		go a.extLoop()
	}
}

func (a *Agent) extLoop() {
	for {
		a.mu.Lock()
		if len(a.extQueue) == 0 {
			a.extRunning = false
			a.mu.Unlock()
			return
		}
		f := a.extQueue[0]
		a.extQueue = a.extQueue[1:]
		a.mu.Unlock()
		f()
	}
}

// call sends an extension method to the agent and waits for the answer.
func (a *Agent) call(method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), extTimeout)
	defer cancel()
	return a.proc.Connection.CallExtension(ctx, method, params)
}

// Items asks relay for the workspace's items and emits ItemsLoaded. A
// plain agent answers method-not-found. It does not block.
func (a *Agent) Items(session string) {
	id := a.sid(session)
	a.enqueue(func() {
		raw, err := a.call(wire.MethodItems, wire.ItemsParams(id))
		a.emit(a.route(id, wire.Items(raw, err, time.Now())))
	})
}

// Resolve asks relay about a reference and emits CitationResolved. It
// does not block.
func (a *Agent) Resolve(session, ref string) {
	id := a.sid(session)
	a.enqueue(func() {
		raw, err := a.call(wire.MethodResolve, wire.ResolveParams(id, ref))
		a.emit(a.route(id, wire.Resolution(ref, raw, err, time.Now())))
	})
}

// Cards asks relay for the board and emits CardsLoaded. The board is the
// connection's, so the answer is about no conversation. It does not
// block.
func (a *Agent) Cards() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodCards, wire.CardsParams())
		a.emit(wire.Cards(raw, err, time.Now()))
	})
}

// CardOp sends relay an op on a card and emits CardOpDone. It does not
// block.
func (a *Agent) CardOp(card int64, op core.CardOp) {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodCardOp, wire.CardOpParams(card, op))
		a.emit(wire.CardOpOutcome(card, raw, err, time.Now()))
	})
}

// Links asks relay for its live links and emits LinksLoaded. The set is
// the connection's, about no conversation. It does not block.
func (a *Agent) Links() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodLinks, wire.LinksParams())
		a.emit(wire.Links(raw, err, time.Now()))
	})
}

// Link asks relay to keep a link live, or to drop it, as relay link
// does, and emits LinkDone. It does not block.
func (a *Agent) Link(address string, keep bool) {
	a.enqueue(func() {
		raw, err := a.call(wire.LinkMethod(keep), wire.LinkParams(address))
		a.emit(wire.LinkOutcome(address, keep, raw, err, time.Now()))
	})
}

// Ready asks relay for what is ready for the operator and emits
// ReadyLoaded. It is the connection's, about no conversation. It does not
// block.
func (a *Agent) Ready() {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodReady, wire.ReadyParams())
		a.emit(wire.Ready(raw, err, time.Now()))
	})
}

// Reply sends relay the operator's answer to a message and emits
// ReplyDone. It does not block.
func (a *Agent) Reply(message int64, text string) {
	a.enqueue(func() {
		_, err := a.call(wire.MethodReply, wire.ReplyParams(message, text))
		a.emit(wire.ReplyOutcome(message, err, time.Now()))
	})
}

// Undo asks relay to undo a file move, as relay undo does, and emits
// UndoDone. It does not block.
func (a *Agent) Undo(move int64) {
	a.enqueue(func() {
		raw, err := a.call(wire.MethodUndo, wire.UndoParams(move))
		a.emit(wire.UndoOutcome(move, raw, err, time.Now()))
	})
}

// Act asks relay to act on item n of a daily note (revert a change, drop
// a suggestion, or say no to its offer, as op says) and emits ActDone. It
// does not block.
func (a *Agent) Act(message int64, n int, op string) {
	a.enqueue(func() {
		_, err := a.call(wire.MethodMessagesAct, wire.ActParams(message, n, op))
		a.emit(wire.ActOutcome(message, n, op, err, time.Now()))
	})
}

// HandleExtensionMethod takes relay's notifications about the board, the
// roster and replays. It ignores _relay/permission/settled, which a relay
// that still holds calls sends: this client was never asked. The client
// answers no extension request.
func (c client) HandleExtensionMethod(_ context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case wire.MethodCardsChanged:
		if e, ok := wire.CardsChanged(params, time.Now()); ok {
			c.a.emit(e)
		}
		return nil, nil
	case wire.MethodReadyChanged:
		if e, ok := wire.ReadyChanged(params, time.Now()); ok {
			c.a.emit(e)
		}
		return nil, nil
	case wire.MethodLinksChanged:
		if e, ok := wire.LinksChanged(params, time.Now()); ok {
			c.a.emit(e)
		}
		return nil, nil
	case wire.MethodRolesChanged:
		if e, ok := wire.RosterChanged(params, time.Now()); ok && c.a.hub {
			c.a.emit(e)
		}
		return nil, nil
	case wire.MethodThreadsChanged:
		if e, ok := wire.ThreadsChanged(params, time.Now()); ok && c.a.hub {
			c.a.emit(e)
		}
		return nil, nil
	case wire.MethodReplayed:
		if e, ok := wire.Replayed(params, time.Now()); ok && c.a.hub {
			c.a.emit(e)
		}
		return nil, nil
	case methodSettled:
		return nil, nil
	}
	return nil, acp.NewMethodNotFound(method)
}

// AttachNew asks relay for a conversation of its own with the role, besides
// any it has, and emits Attached when relay answers. It does not block.
func (a *Agent) AttachNew(role string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), extTimeout)
		defer cancel()
		resp, err := a.proc.Connection.NewSession(ctx, acp.NewSessionRequest{
			Cwd: a.dir, McpServers: []acp.McpServer{}, Meta: wire.NewMeta(role)})
		a.emit(wire.Attached(role, string(resp.SessionId), err, time.Now()))
	}()
}

// Attach opens a role's conversation and emits Attached when relay
// answers. With a session it loads that live conversation, and the
// replay follows as updates; without one it asks for a new session for
// the role, and relay attaches to the role's conversation if it has one.
// It does not block.
func (a *Agent) Attach(role, session string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), extTimeout)
		defer cancel()
		var err error
		if session != "" {
			_, err = a.proc.Connection.LoadSession(ctx, acp.LoadSessionRequest{
				SessionId: acp.SessionId(session), Cwd: a.dir, McpServers: []acp.McpServer{}})
		} else {
			var resp acp.NewSessionResponse
			resp, err = a.proc.Connection.NewSession(ctx, acp.NewSessionRequest{
				Cwd: a.dir, McpServers: []acp.McpServer{}, Meta: wire.RoleMeta(role)})
			session = string(resp.SessionId)
		}
		a.emit(wire.Attached(role, session, err, time.Now()))
	}()
}

// endTimeout is how long ending a conversation may take: relay cancels a
// running turn first.
const endTimeout = 60 * time.Second

// End asks relay to end a conversation and emits ConversationEnded. It
// does not block, and does not wait behind the other extension calls.
func (a *Agent) End(session string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), endTimeout)
		defer cancel()
		_, err := a.proc.Connection.CallExtension(ctx, wire.MethodEnd, wire.SessionParams(session))
		a.emit(wire.Ended(session, err, time.Now()))
	}()
}

// Seen tells relay the operator has seen a conversation through a turn.
// The answer is not used. It does not block.
func (a *Agent) Seen(session string, turn int) {
	go func() {
		_, _ = a.call(wire.MethodSeen, wire.SeenParams(session, turn))
	}()
}
