package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/render"
)

// Hub mode: the agent is relay's hub, and the program is the hub's whole
// screen. This file is the shell for it. As in the single-session mode,
// Update turns a message into core events, runs core.ReduceHub, and turns
// the effects into commands; everything drawn comes from render.HubView.

func (m Model) updateHub(msg tea.Msg) (tea.Model, tea.Cmd) {
	now := m.now()
	var evs []core.Event
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.input.MaxHeight = max(m.h/2-2, 1)
		m.sized = true
	case tea.KeyboardEnhancementsMsg:
		m.caps.Disambiguation = msg.SupportsKeyDisambiguation()
	case tea.KeyPressMsg:
		var cmd tea.Cmd
		evs, cmd = m.hubKey(msg, now)
		// Every key is the operator's, even one only the input box sees.
		evs = append([]core.Event{core.KeyPressed{At: now, Replayed: m.replaying}}, evs...)
		cmds = append(cmds, cmd)
	case tea.MouseWheelMsg:
		evs = m.hubWheel(msg, now)
	case tea.PasteMsg:
		evs = []core.Event{core.KeyPressed{At: now, Replayed: m.replaying}, pasted(core.HubSurface(m.hub), now, msg.Content)}
	case EventMsg:
		evs = []core.Event{msg.Event}
		if _, ok := msg.Event.(core.AgentExited); ok && !m.quitting {
			m.died = true
		}
	case tickMsg:
		m.ticking = false
		evs = []core.Event{core.Tick{At: time.Time(msg)}}
	}
	m.syncDraft()
	for _, e := range evs {
		if e == nil {
			continue
		}
		var fx []core.Effect
		m.hub, fx = core.ReduceHub(m.hub, e)
		for _, f := range fx {
			m.hubEffect(f)
		}
	}
	m.syncDraft()
	m.swapDraft()
	// The text area is the inside of the box drawn, whatever the layout is
	// now: the pane beside it, the sidebar, a narrow screen.
	m.input.SetWidth(render.HubInputWidth(m.hub, m.width()))
	cmds = append(cmds, m.hubTick(now), m.stop())
	return m, tea.Batch(cmds...)
}

// swapDraft has the input box show the draft of the role in focus, once
// what it showed is back in the core.
func (m *Model) swapDraft() {
	after := m.hub.ChatRole()
	if m.inputRole == after {
		return
	}
	m.syncDraft()
	m.input.SetValue(m.hub.DraftOf(after).Text)
	m.inputRole = after
}

// hubEffect carries out one effect of ReduceHub.
func (m *Model) hubEffect(f core.Effect) {
	switch f := f.(type) {
	case core.ForSession:
		m.sessionEffect(f.Session, f.Effect)
	case core.Attach:
		m.conn.Attach(f.Role, f.Session)
	case core.EndConversation:
		m.conn.End(f.Session)
	case core.SendSeen:
		m.conn.Seen(f.Session, f.Turn)
	case core.RequestReady:
		m.conn.Ready()
	case core.SendReply:
		m.conn.Reply(f.Message, f.Text)
	case core.SendUndo:
		m.conn.Undo(f.Move)
	case core.SendAct:
		m.conn.Act(f.Message, f.N, f.Op)
	default:
		m.effect(f, m.now())
	}
}

// focusedState is the conversation in focus, or the zero State.
func (m Model) focusedState() core.State {
	if c := m.hub.Focused(); c != nil && !m.hub.List {
		return c.State
	}
	return core.State{}
}

// hubKey turns a key press into events.
func (m *Model) hubKey(k tea.KeyPressMsg, now time.Time) ([]core.Event, tea.Cmd) {
	return m.routeKey(core.HubSurface(m.hub), k, now)
}

// routeKey turns a key press into events for the surface that has the
// keys, in either mode, classifying it against that surface's keys and
// no other. The core decides the surface (core.HubSurface,
// core.SingleSurface), and drops whatever event it does not take, so a
// key can only act where it is drawn to.
func (m *Model) routeKey(surf core.Surface, k tea.KeyPressMsg, now time.Time) ([]core.Event, tea.Cmd) {
	m.keysTo = surf
	one := func(e core.Event) ([]core.Event, tea.Cmd) { return []core.Event{e}, nil }
	a, index := ClassifyMoving(k)
	switch surf.Kind {
	case core.SurfaceHelp:
		// Any key closes the list of keys, and does only that: the list
		// covers what the key would act on.
		return one(core.ToggleHelp{At: now})
	case core.SurfaceEnd:
		if answered, yes := ClassifyEnd(k); answered {
			return one(core.ConfirmEnd{At: now, Yes: yes})
		}
		return nil, nil
	case core.SurfaceTranscript:
		return one(m.transcriptKey(k, m.input.Value() == "", now))
	case core.SurfaceArchive, core.SurfaceLinkAsk:
		// The pane's two questions answer alike: y is yes.
		return one(m.archiveKey(k, now))
	case core.SurfaceReadyLinkAsk:
		a := ClassifyReadyAsk(k)
		return one(core.ReadyKey{At: now, Action: a, Hidden: a == core.ReadyYes && !m.hubFrame(now).AskShown})
	case core.SurfaceReady:
		if k.String() == "R" && !m.hub.Ready.Help {
			return one(core.ReadyOpen{At: now})
		}
		a, text := ClassifyReady(k)
		f := m.hubFrame(now)
		return one(core.ReadyKey{At: now, Action: a, Text: text, Top: f.Top, Max: f.Max, Page: f.Page})
	case core.SurfaceReadyInput:
		a, text := ClassifyReadyInput(k)
		return one(core.ReadyKey{At: now, Action: a, Text: text})
	case core.SurfaceInput:
		return m.typingKey(k, now)
	case core.SurfaceEditor:
		return one(m.editorKey(k, now))
	case core.SurfacePane:
		if m.kind == kindHub {
			return m.pageKey(k, now)
		}
		return m.paneMoving(k, a, index, now)
	case core.SurfaceList:
		return one(m.boxKey(core.KeysList, k, now))
	case core.SurfaceOuter:
		return one(m.boxKey(core.KeysOuter, k, now))
	}
	if m.kind == kindHub {
		return one(m.boxKey(core.KeysConversation, k, now))
	}
	return one(m.singleConvKey(k, a, now))
}

// archiveKey is the event for a key pressed while the pane asks whether
// to archive a card, or to keep or drop a link: y says yes, Ctrl-C stops
// a running turn, and any other key says no.
func (m *Model) archiveKey(k tea.KeyPressMsg, now time.Time) core.Event {
	switch k.String() {
	case "y", "Y":
		// A yes to a link's question counts only when the frame on screen
		// shows the link's whole host.
		kind := core.HubSurface(m.hub).Kind
		if m.kind != kindHub {
			kind = core.SingleSurface(m.one).Kind
		}
		hidden := kind == core.SurfaceLinkAsk && !m.paneAskShown(now)
		return core.PaneKey{At: now, Action: core.PaneYes, Hidden: hidden}
	case "ctrl+c":
		return m.paneCtrlC(now)
	}
	return core.PaneKey{At: now, Action: core.PaneEsc}
}

// boxKey is the event for a key pressed at the outer level or inside a
// box that is not a page, in hub mode: the keymap says what the key
// means in the state (core.Classify, a pure function of the state and the
// key), and this turns the command into the event for it. Nothing here
// reads relay's data.
func (m *Model) boxKey(st core.KeyState, k tea.KeyPressMsg, now time.Time) core.Event {
	cmd, index := core.Classify(st, k.String())
	underPage := m.hub.App.Board.OpenPage() != nil
	if st == core.KeysConversation && m.focusedState().Pane.Detail {
		// An item opened under a reply fills the main area: the keys
		// read it, and esc closes it.
		f := m.hubFrame(now)
		switch cmd {
		case core.CmdUp, core.CmdDown:
			return core.ItemScroll{At: now, Delta: map[core.Cmd]int{core.CmdUp: -1, core.CmdDown: 1}[cmd], Max: f.DetailMax}
		case core.CmdPageUp, core.CmdPageDown:
			return core.ItemScroll{At: now, Delta: map[core.Cmd]int{core.CmdPageUp: -f.Page, core.CmdPageDown: f.Page}[cmd], Max: f.DetailMax}
		case core.CmdTop, core.CmdBottom:
			return core.ItemScroll{At: now, Top: cmd == core.CmdTop, Bottom: cmd == core.CmdBottom, Max: f.DetailMax}
		case core.CmdBack:
			return core.ItemClose{At: now}
		}
	}
	switch cmd {
	case core.CmdLeft, core.CmdRight, core.CmdBack, core.CmdNext, core.CmdPrev, core.CmdEnter:
		if st == core.KeysConversation && cmd == core.CmdEnter {
			return core.OpenReference{At: now}
		}
		if st == core.KeysList && cmd == core.CmdEnter {
			return core.ListOpen{At: now}
		}
		return core.FocusStep{At: now, Intent: cmd.Intent()}
	case core.CmdUp, core.CmdDown:
		switch st {
		case core.KeysList:
			return core.ListMove{At: now, Delta: map[core.Cmd]int{core.CmdUp: -1, core.CmdDown: 1}[cmd]}
		case core.KeysConversation:
			d := map[core.Cmd]int{core.CmdUp: -1, core.CmdDown: 1}[cmd]
			return core.ConvMove{At: now, Delta: d, Key: m.scroll(map[core.Cmd]core.TranscriptAction{core.CmdUp: core.TranscriptUp, core.CmdDown: core.TranscriptDown}[cmd], now).(core.TranscriptKey)}
		}
		return core.FocusStep{At: now, Intent: cmd.Intent()}
	case core.CmdTop, core.CmdBottom:
		if st == core.KeysList {
			return core.ListJump{At: now, Bottom: cmd == core.CmdBottom}
		}
		return m.scroll(map[core.Cmd]core.TranscriptAction{core.CmdTop: core.TranscriptTop, core.CmdBottom: core.TranscriptBottom}[cmd], now)
	case core.CmdPageUp, core.CmdPageDown:
		if underPage && cmd == core.CmdPageUp {
			return core.OpenConversation{At: now}
		}
		return m.scroll(map[core.Cmd]core.TranscriptAction{core.CmdPageUp: core.TranscriptPageUp, core.CmdPageDown: core.TranscriptPageDown}[cmd], now)
	case core.CmdType:
		return core.Type{At: now}
	case core.CmdJump:
		return core.FocusIndex{At: now, Index: index}
	case core.CmdEnd:
		return core.AskEnd{At: now}
	case core.CmdReady:
		return core.ReadyOpen{At: now}
	case core.CmdHelp:
		return core.ToggleHelp{At: now}
	case core.CmdTools:
		return core.ShowTools{At: now}
	case core.CmdThinking:
		return core.ShowThinking{At: now}
	case core.CmdInterrupt:
		return core.Interrupt{At: now, InputEmpty: true}
	case core.CmdEOF:
		if m.input.Value() == "" {
			return core.EOF{At: now}
		}
	case core.CmdNone:
		if printable(k) {
			return core.Unbound{At: now}
		}
	}
	return nil
}

// pageKey turns a key pressed inside an open page into events. A few keys
// mean the same wherever the keys are (to the chat box, to a role, the
// ready view, the help); the rest are the page's own, and go to it as
// the intent they classify to. A key that classifies to nothing does
// nothing, and a letter says how to type.
func (m *Model) pageKey(k tea.KeyPressMsg, now time.Time) ([]core.Event, tea.Cmd) {
	one := func(e core.Event) ([]core.Event, tea.Cmd) { return []core.Event{e}, nil }
	cmd, index := core.Classify(core.KeysPage, k.String())
	switch cmd {
	case core.CmdType:
		return one(core.Type{At: now})
	case core.CmdJump:
		return one(core.FocusIndex{At: now, Index: index})
	case core.CmdReady:
		return one(core.ReadyOpen{At: now})
	case core.CmdHelp:
		return one(core.ToggleHelp{At: now})
	case core.CmdTools:
		return one(core.ShowTools{At: now})
	case core.CmdThinking:
		return one(core.ShowThinking{At: now})
	case core.CmdInterrupt:
		return one(core.Interrupt{At: now, InputEmpty: true})
	case core.CmdEOF:
		if m.input.Value() == "" {
			return one(core.EOF{At: now})
		}
		return nil, nil
	}
	app := m.app()
	e := core.PaneKey{At: now, Action: cmd.PaneAction()}
	if app.Board.Detail {
		c := m.paneCard(now)
		e.Card = &c
	}
	if e.Action == core.PaneYes && app.Board.Links != nil && app.Board.Links.Ask != nil {
		e.Hidden = !m.paneAskShown(now)
	}
	if e.Action == core.PaneOther && printable(k) {
		return []core.Event{e, core.Unbound{At: now}}, nil
	}
	return one(e)
}

// singleConvKey is the event for a key pressed while moving in the
// conversation against a single agent. The conversation is printed into
// the terminal's scrollback, so the terminal scrolls it, and ctrl+t or
// ctrl+o opens the transcript.
func (m *Model) singleConvKey(k tea.KeyPressMsg, a MoveAction, now time.Time) core.Event {
	switch a {
	case MoveLeft:
		return core.Move{At: now, Delta: -1} // the edge: nothing
	case MoveRight:
		return core.Move{At: now, Delta: 1}
	case MoveEnter, MoveType:
		return core.Type{At: now}
	case MoveTools:
		return core.ShowTools{At: now}
	case MoveThinking:
		return core.ShowThinking{At: now}
	case MoveHelp:
		return core.ToggleHelp{At: now}
	case MoveInterrupt:
		return core.Interrupt{At: now, InputEmpty: true}
	case MoveEOF:
		if m.input.Value() == "" {
			return core.EOF{At: now}
		}
	default:
		if printable(k) {
			return core.Unbound{At: now}
		}
	}
	return nil
}

// editorKey is the event for a key pressed while the board's one-line
// editor is open: it types, deletes, sends or cancels, and nothing else.
// Ctrl-C stops a running turn, and otherwise cancels the editor.
func (m *Model) editorKey(k tea.KeyPressMsg, now time.Time) core.Event {
	if k.String() == "ctrl+c" {
		return m.paneCtrlC(now)
	}
	a, text := ClassifyBoardInput(k)
	return core.PaneKey{At: now, Action: a, Text: text}
}

// paneCtrlC is Ctrl-C while the pane's editor or question is open: it
// stops a running turn, else cancels what is open.
func (m *Model) paneCtrlC(now time.Time) core.Event {
	if m.paneState().Phase == core.Busy {
		return core.Interrupt{At: now, InputEmpty: true}
	}
	return core.PaneKey{At: now, Action: core.PaneEsc}
}

// paneState is the conversation the pane is drawn with: the one on
// screen, or none.
func (m Model) paneState() core.State {
	if m.kind == kindHub {
		return m.focusedState()
	}
	return m.one.State
}

// hubScroll is the event for a page key, which scrolls the conversation
// whatever has the keys in it, or nil for any other key.
func (m *Model) hubScroll(k tea.KeyPressMsg, now time.Time) core.Event {
	switch k.String() {
	case "pgup":
		if m.hub.App.Board.OpenPage() != nil {
			return core.OpenConversation{At: now}
		}
		return m.scroll(core.TranscriptPageUp, now)
	case "pgdown":
		return m.scroll(core.TranscriptPageDown, now)
	}
	return nil
}

// typingKey turns a key pressed while typing into events, or gives it to
// the input box. It serves both modes: against a single agent there is
// no role to jump to and no conversation to start.
func (m *Model) typingKey(k tea.KeyPressMsg, now time.Time) ([]core.Event, tea.Cmd) {
	one := func(e core.Event) ([]core.Event, tea.Cmd) { return []core.Event{e}, nil }
	empty := m.input.Value() == ""
	a, index := Classify(k, empty)
	switch a {
	case Send:
		text := m.input.Value()
		if isBlank(text) {
			if m.kind == kindHub && m.hub.ChatRole() != "" && m.hub.ConvOf(m.hub.ChatRole()) == nil {
				return one(core.StartConversation{At: now})
			}
			return nil, nil
		}
		m.input.Reset()
		return one(core.Submit{At: now, Text: text})
	case Newline:
		m.input.InsertString("\n")
		return nil, nil
	case Interrupt:
		idle := m.one.State.Phase == core.Idle
		if m.kind == kindHub {
			c := m.hub.ConvOf(m.hub.ChatRole())
			idle = c == nil || c.State.Phase == core.Idle
		}
		if idle && !empty {
			m.input.Reset() // like a shell: Ctrl-C clears the line
		}
		return one(core.Interrupt{At: now, InputEmpty: empty})
	case EOF:
		return one(core.EOF{At: now})
	case ShowTools:
		return one(core.ShowTools{At: now})
	case ShowThinking:
		return one(core.ShowThinking{At: now})
	case Help:
		return one(core.ToggleHelp{At: now})
	case StopTyping:
		return one(core.StopTyping{At: now})
	case Jump:
		if m.kind == kindHub {
			return one(core.FocusIndex{At: now, Index: index})
		}
		return nil, nil
	}
	if m.kind == kindHub {
		if e := m.hubScroll(k, now); e != nil {
			return one(e)
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(k)
	return nil, cmd
}

// paneMoving turns a key pressed while moving in the pane into events:
// the keys that move between columns and roles, then the pane's own. Its
// editor and its question are surfaces of their own (editorKey,
// archiveKey).
func (m *Model) paneMoving(k tea.KeyPressMsg, a MoveAction, index int, now time.Time) ([]core.Event, tea.Cmd) {
	one := func(e core.Event) ([]core.Event, tea.Cmd) { return []core.Event{e}, nil }
	app := m.app()
	if a.Global() && !((a == MoveLeft || a == MoveRight) && core.PaneSideKeys(app)) {
		switch a {
		case MoveLeft:
			return one(core.Move{At: now, Delta: -1})
		case MoveRight:
			return one(core.Move{At: now, Delta: 1})
		case MoveType:
			return one(core.Type{At: now})
		case MoveJump:
			if m.kind == kindHub {
				return one(core.FocusIndex{At: now, Index: index})
			}
			return nil, nil
		case MoveHelp:
			return one(core.ToggleHelp{At: now})
		case MoveReady:
			if m.kind == kindHub {
				return one(core.ReadyOpen{At: now})
			}
			return nil, nil
		case MoveInterrupt:
			return one(core.Interrupt{At: now, InputEmpty: true})
		case MoveEOF:
			if m.input.Value() == "" {
				return one(core.EOF{At: now})
			}
			return nil, nil
		}
	}
	e := paneEvent(app, m.paneState(), k, now, func() int { return m.paneDetailMax(now) }, func() bool { return m.paneAskShown(now) }, func() core.CardScroll { return m.paneCard(now) })
	if e.Action == core.PaneOther && printable(k) {
		return []core.Event{e, core.Unbound{At: now}}, nil
	}
	return one(e)
}

// app is the connection's state, in either mode.
func (m Model) app() core.App {
	if m.kind == kindHub {
		return m.hub.App
	}
	return m.one.App
}

// paneDetailMax is how far the pane's detail view scrolls, as drawn.
// paneCard is the open card in the pane as drawn.
func (m Model) paneCard(now time.Time) core.CardScroll {
	if !m.frameDrawn() {
		return core.CardScroll{} // nothing of the card is on the screen
	}
	if m.kind == kindHub {
		return m.hubFrame(now).Card
	}
	return m.frame(now).Card
}

// paneAskShown says the frame on screen shows the whole host of the link
// the board's question is about.
func (m Model) paneAskShown(now time.Time) bool {
	if m.kind == kindHub {
		return m.hubFrame(now).AskShown
	}
	return m.frame(now).AskShown
}

func (m Model) paneDetailMax(now time.Time) int {
	if m.kind == kindHub {
		return m.hubFrame(now).DetailMax
	}
	return m.frame(now).DetailMax
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}

// scroll is the event that moves the conversation as drawn.
func (m *Model) scroll(a core.TranscriptAction, now time.Time) core.Event {
	f := m.hubFrame(now)
	page := f.Page
	return core.TranscriptKey{At: now, Action: a, Max: f.Max, Page: page}
}

// hubWheel scrolls the conversation three lines at a time.
func (m *Model) hubWheel(w tea.MouseWheelMsg, now time.Time) []core.Event {
	a := core.TranscriptPageUp
	switch w.Button {
	case tea.MouseWheelUp:
	case tea.MouseWheelDown:
		a = core.TranscriptPageDown
	default:
		return nil
	}
	return []core.Event{core.TranscriptKey{At: now, Action: a, Max: m.hubFrame(now).Max, Page: 3}}
}

// hubTick keeps the status line moving while a turn runs in the
// conversation on screen, and is quiet otherwise.
func (m *Model) hubTick(now time.Time) tea.Cmd {
	if m.ticking || m.hub.Gone {
		return nil
	}
	busy := false
	st := m.focusedState()
	if c := m.hub.Focused(); c != nil && !m.hub.List {
		busy = st.Phase == core.Busy || st.Phase == core.Starting
		if r := m.hub.RoleByID(m.hub.Focus); r != nil && r.Conv != nil && r.Conv.Turn == core.TurnRunning {
			busy = true
		}
	}
	if !busy {
		return nil
	}
	m.ticking = true
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) hubFrame(now time.Time) render.HubFrame {
	return render.HubView(m.hub, m.input.View(), NewlineHint(m.caps), now, m.width(), max(m.h, 2))
}

func (m Model) hubView(now time.Time) tea.View {
	f := m.hubFrame(now)
	v := tea.NewView(f.Content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if f.Cursor && core.HubSurface(m.hub).Kind == core.SurfaceInput {
		if c := m.input.Cursor(); c != nil {
			c.Position.X += f.InputX
			c.Position.Y += f.InputY
			v.Cursor = c
		}
	}
	return v
}
