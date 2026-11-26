// Package ui is the Bubble Tea program: a thin shell around the core. Its
// Update turns a message into core events, runs core.ReduceHub, and turns
// the effects into commands. It is a client of relay's hub and of nothing
// else, and presents and navigates only: a key becomes an intent (the
// keymap, core.Classify), the core applies the intent, and render draws
// the result.
package ui

import (
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/render"
)

// Conn is the agent, as the UI uses it. None of its methods may block
// except Shutdown.
type Conn interface {
	// The methods that take a session name the conversation they are
	// about.
	Prompt(session, text string)
	Cancel(session string)
	// Items and Resolve call relay's extension methods; their answers
	// come back as events.
	Items(session string)
	Resolve(session, ref string)
	// Cards and CardOp call relay's board methods, which are the
	// connection's and about no conversation; their answers, and relay's
	// notifications of changed cards, come back as events.
	Cards()
	CardOp(card int64, op core.CardOp)
	// Links asks relay for its live links, the connection's too. The
	// answer, and each change relay sends after, come back as events.
	// Link keeps one live, or drops it, as the operator.
	Links()
	Link(address string, keep bool)
	// Ready and Reply are relay's ready view, also the connection's: what
	// is ready for the operator, and an answer to one of the messages in
	// it.
	Ready()
	Reply(message int64, text string)
	Undo(move int64)
	// Act does what item n of a daily note offers, op being what it
	// offered.
	Act(message int64, n int, op string)
	// Attach, End and Seen are relay hub methods. Attach opens a role's
	// conversation (loading Session when it is known); End ends one; Seen
	// says the operator has read it through a turn. Answers come back as
	// events.
	Attach(role, session string)
	// AttachNew opens a conversation of its own with the role, besides any
	// it has.
	AttachNew(role string)
	// Threads asks relay for the threads (and to keep sending them as they
	// change), ReadThread for one's transcript, ReopenThread to bring a
	// retired one back. Answers come back as events.
	Threads()
	ReadThread(id string)
	ReopenThread(id string)
	// DumpThread asks relay to save a thread's whole record, for
	// debugging; the answer says where.
	DumpThread(id string)
	End(session string)
	Seen(session string, turn int)
	// SetupScreen and SetupAnswer are relay's first run: the screen it asks
	// now, and the answer to its question (a secret's value is the secret).
	// Both answer with a screen, as an event.
	SetupScreen()
	SetupAnswer(step, value string)
	// SetupMulti answers a multi question with the ticked values.
	SetupMulti(step string, values []string)
	// SettingsScreen and SettingsAnswer are the same two calls for relay's
	// settings, on a relay that is a hub; a multi answer's value is a
	// []string. Both answer with a screen, as an event.
	SettingsScreen()
	SettingsAnswer(step string, value any)
	Shutdown()
}

// EventMsg carries a core event from the agent into the program.
type EventMsg struct{ Event core.Event }

type tickMsg time.Time

// tickEvery is how often the status line redraws while the agent works.
const tickEvery = 100 * time.Millisecond

type Model struct {
	input textarea.Model
	caps  Caps
	// termBg and termFg are the terminal's own colours, once it says;
	// render blends its tints from them.
	termBg, termFg color.Color
	w, h           int
	conn           Conn
	sized          bool
	ticking        bool
	// quitting is set once the shell begins shutting down, and stopping
	// once the program is told to stop; Died says the agent exited before
	// that, and NotHub that it answered but is not relay's hub.
	quitting, stopping bool
	died               bool
	notHub             string
	isNotHub           bool
	// kind is kindHub once the agent has said it is relay's hub. The
	// screen is then the hub's, drawn whole on the alternate screen.
	// open is the role --open named. Every draft
	// is the core's (core.Draft); the input box shows the one of
	// inputRole, and its text goes back to the core through syncDraft.
	kind agentKind
	hub  core.Hub
	// setup is relay's first run, when the agent said it is asking its
	// first-run questions (kindSetup) and there is no hub.
	setup core.Setup
	open  string
	// inputRole is the role whose draft the input box holds.
	inputRole string
	// onView is told the saved view whenever it changes; seen is the
	// last one it was told.
	onView func(core.View)
	seen   core.View
	// keysTo is the surface the last key was routed to, for tests, and
	// clock the time, which tests set (nil is the real clock). at, when
	// set, is the time of the input being replayed (see connecting).
	keysTo core.Surface
	clock  func() time.Time
	at     time.Time
	// saved is the view loaded at the start, and savedNote what to say
	// about it. Until the agent says what it is, held is the input held
	// back, size and caps the terminal's latest word, dropped how many
	// keys did not fit, and exitWhy why the agent went away, if it did.
	saved     core.View
	savedNote string
	// holding says the kind is known but the screen input lands on is
	// not yet (see connect.go), and replaying that held input is being
	// replayed.
	holding, replaying bool
	held               []heldMsg
	size               *tea.WindowSizeMsg
	caps0              *tea.KeyboardEnhancementsMsg
	dropped            int
	exitWhy            string
}

// now is the time by the model's clock.
func (m Model) now() time.Time {
	if !m.at.IsZero() {
		return m.at
	}
	if m.clock != nil {
		return m.clock()
	}
	return time.Now()
}

// agentKind is what the agent turned out to be.
type agentKind int

const (
	kindUnknown agentKind = iota
	kindHub
	// kindSetup is relay with nothing set up: it asks its first-run
	// questions and has no roles, no pages and no conversations.
	kindSetup
)

// New returns the model for relay's hub through conn.
func New(conn Conn) Model {
	ta := textarea.New()
	ta.SetStyles(textarea.Styles{})
	ta.SetVirtualCursor(false)
	ta.SetPromptFunc(2, func(p textarea.PromptInfo) string {
		if p.LineNumber == 0 {
			return "› "
		}
		return "  "
	})
	ta.ShowLineNumbers = false
	ta.Placeholder = ""
	ta.DynamicHeight = true
	ta.MinHeight = 1
	ta.MaxHeight = 6              // until the first size message
	ta.MaxContentHeight = 1 << 20 // the box scrolls past MaxHeight, without a cap
	ta.KeyMap.InsertNewline.SetEnabled(false)
	ta.Focus()
	return Model{input: ta, conn: conn}
}

// Open makes the model focus the role at the start.
func (m Model) Open(role string) Model {
	m.open = role
	return m
}

// Restore gives the model the view saved when it last closed against
// this agent, and a note to show about it ("" for none). Once the agent
// has said what it is, the core puts it back, for that kind of agent,
// as what it refers to arrives.
func (m Model) Restore(v core.View, note string) Model {
	m.saved, m.savedNote = v, note
	return m
}

// OnView makes the model tell f the saved view whenever it changes. f
// must not block.
func (m Model) OnView(f func(core.View)) Model {
	m.onView = f
	m.seen = m.SavedView()
	return m
}

// SavedView is the view to save: where the operator is now. Before the
// agent has said what it is, nothing has happened, so it is the view
// as loaded (see Known).
func (m Model) SavedView() core.View {
	if m.kind != kindHub || m.holding {
		return m.saved
	}
	m.syncDraft()
	return core.SaveHub(m.hub)
}

// tellView tells onView the saved view if it has changed.
func (m *Model) tellView() {
	if m.onView == nil || m.kind != kindHub || m.holding {
		return
	}
	if v := m.SavedView(); !reflect.DeepEqual(v, m.seen) {
		m.seen = v
		m.onView(v)
	}
}

// Keeps reports whether relay said it keeps the conversations when this
// client goes (known is false when it did not say).
func (m Model) Keeps() (known, keeps bool) {
	if m.kind != kindHub {
		return false, false
	}
	return m.hub.KeepsKnown, m.hub.Keeps
}

// Died reports whether the agent exited on its own, and why.
func (m Model) Died() (bool, string) {
	if m.kind == kindHub {
		return m.died, m.hub.Exit
	}
	return m.died, m.exitWhy
}

// NotHub reports whether the agent answered but is not relay's hub, and
// how it named itself.
func (m Model) NotHub() (bool, string) { return m.isNotHub, m.notHub }

// Known says the screen input lands on is known and the held input has
// been replayed, so the model has a state of its own and a view to save.
// A model closed before then saves nothing: the saved view stays as it
// was.
func (m Model) Known() bool { return m.kind == kindHub && !m.holding }

// Setup says the agent is relay asking its first-run questions, and that
// they are over: the operator went on from the last screen or quit.
func (m Model) Setup() (asked, over bool) { return m.kind == kindSetup, m.setup.Quit }

// Init does nothing: the first size message starts the ticks.
// Init asks the terminal for its colours. A terminal that never answers
// keeps the untinted look.
func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestForegroundColor)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.termBg = msg.Color
		render.SetTerminalColors(m.termBg, m.termFg)
		return m, nil
	case tea.ForegroundColorMsg:
		m.termFg = msg.Color
		render.SetTerminalColors(m.termBg, m.termFg)
		return m, nil
	}
	if m.kind == kindUnknown {
		return m.connecting(msg)
	}
	if m.kind == kindSetup {
		return m.updateSetup(msg)
	}
	if m.holding {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.PasteMsg:
			return m.holdOrQuit(msg, m.now())
		}
		next, cmd := m.update(msg)
		next, cmd2 := next.(Model).settled(msg)
		return next, tea.Batch(cmd, cmd2)
	}
	return m.update(msg)
}

// update handles a message once input is no longer held, and then tells
// the core what the frame shows of the open card.
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.updateMsg(msg)
	nm := next.(Model)
	nm.tellCardDrawn()
	return nm, cmd
}

// tellCardDrawn tells the core what the frame now shows of the open
// card's focused line, after any message that may have changed it (a
// resize, a card arriving, a scroll), for what the core arms from it. It
// does so after every message, whatever the core holds: a frame that
// draws nothing tells it that nothing is on the screen.
func (m *Model) tellCardDrawn() {
	if m.kind != kindHub {
		return
	}
	now := m.now()
	// Keys replayed after connecting are handled with the time they were
	// typed, but the screen still said "connecting" then: no frame showed
	// the card, so the replay's frames are frames that draw nothing.
	var card core.CardScroll
	if !m.replaying {
		card = m.paneCard(now)
	}
	m.hub = core.DrawnHub(m.hub, core.CardDrawn{At: now, Card: card})
}

// updateMsg is update before the core is told what the frame shows.
func (m Model) updateMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	// On a terminal too small to draw in, nothing on the screen can be
	// acted on: no key counts but ctrl+c, which still stops or quits.
	if k, ok := msg.(tea.KeyPressMsg); ok && m.tooSmall() && k.String() != "ctrl+c" {
		return m, nil
	}
	if _, ok := msg.(tea.PasteMsg); ok && m.tooSmall() {
		return m, nil
	}
	// A terminal that sends Esc and the next key close together reports them
	// as one alt chord. relay-tui binds no alt+letter, so it is the two keys
	// pressed, one after the other.
	if k, ok := msg.(tea.KeyPressMsg); ok {
		if keys := EscThenKey(k, m.hub.Typing().Kind); len(keys) > 1 {
			var cmds []tea.Cmd
			for _, key := range keys {
				next, cmd := m.updateMsg(key)
				m, cmds = next.(Model), append(cmds, cmd)
			}
			return m, tea.Batch(cmds...)
		}
	}
	next, cmd := m.updateHub(msg)
	nm := next.(Model)
	nm.tellView()
	return nm, cmd
}

// stop ends the program once it is quitting.
func (m *Model) stop() tea.Cmd {
	if !m.quitting || m.stopping {
		return nil
	}
	m.stopping = true
	conn := m.conn
	return func() tea.Msg {
		conn.Shutdown()
		return tea.Quit()
	}
}

// pasted is the event for a paste: into the input while typing there, into
// the field being edited (as the keys that typed it would, so it is one
// line and capped like them), and a word on how to type otherwise, so
// nothing pasted is lost unseen.
func pasted(surf core.Surface, now time.Time, text string) core.Event {
	switch surf.Kind {
	case core.SurfaceInput:
		return core.Pasted{At: now, Text: text}
	case core.SurfaceEditor:
		return core.PaneKey{At: now, Action: core.PaneChar, Text: text}
	case core.SurfaceSettings:
		return core.SetupType{At: now, Text: text}
	}
	return core.Unbound{At: now}
}

// effect carries out one effect of Reduce.
func (m *Model) effect(f core.Effect, now time.Time) tea.Cmd {
	if m.sessionEffect("", f) {
		return nil
	}
	switch f := f.(type) {
	case core.RequestCards:
		m.conn.Cards()
	case core.RequestLinks:
		m.conn.Links()
	case core.SendLink:
		m.conn.Link(f.Address, f.Keep)
	case core.SendCardOp:
		m.conn.CardOp(f.Card, f.Op)
	case core.InsertInput:
		m.editDraft(f.Role, func(s string) string { return s + f.Text }, func() { m.input.InsertString(f.Text) })
	case core.ShowPaste:
		show := func(s string) string { return strings.Replace(s, f.Token, f.Text, 1) }
		m.editDraft(f.Role, show, func() { m.showPaste(f.Token, f.Text) })
	case core.RestoreInput:
		m.editDraft(f.Role, func(s string) string { return ahead(f.Text, s) }, nil)
	case core.RestoreDraft:
		m.editDraft(f.Role, func(s string) string { return ahead(f.Text, s) }, nil)
	case core.Quit:
		m.quitting = true // stop ends the program
	}
	return nil
}

// syncDraft writes the input box's text back to the core, as the draft
// of the role it shows: the one path by which typed text reaches it.
func (m *Model) syncDraft() {
	text := m.input.Value()
	if m.kind == kindHub && m.inputRole != "" && m.hub.DraftOf(m.inputRole).Text != text {
		m.hub = core.SetDraftText(m.hub, m.inputRole, text)
	}
}

// editDraft applies a change the core asked for to role's draft: in the
// input box when it shows that draft (by box, at the cursor, if given;
// else by edit on the whole text), and in the core otherwise.
func (m *Model) editDraft(role string, edit func(string) string, box func()) {
	if role == m.inputRole {
		if box != nil {
			box()
		} else {
			m.input.SetValue(edit(m.input.Value()))
		}
		m.syncDraft()
		return
	}
	m.hub = core.SetDraftText(m.hub, role, edit(m.hub.DraftOf(role).Text))
}

// showPaste puts text in place of the first token in the input box, with
// the cursor just after the text, where the operator goes on typing.
func (m *Model) showPaste(token, text string) {
	before, after, ok := strings.Cut(m.input.Value(), token)
	if !ok {
		return
	}
	m.input.SetValue(before + text)
	row, col := m.input.Line(), m.input.Column()
	m.input.InsertString(after)
	// The box moves its cursor by screen lines, not lines of text, so walk
	// down from the top to the line, then along it.
	m.input.MoveToBegin()
	for i := 0; m.input.Line() < row && i <= m.input.Length(); i++ {
		m.input.CursorDown()
	}
	m.input.SetCursorColumn(col)
}

// inputCursor is where the cursor is in the input box's text, in runes
// from the start.
func (m Model) inputCursor() int {
	n := 0
	for i, line := range strings.Split(m.input.Value(), "\n") {
		if i == m.input.Line() {
			return n + min(m.input.Column(), utf8.RuneCountInString(line))
		}
		n += utf8.RuneCountInString(line) + 1
	}
	return n
}

// ahead is text put back ahead of what has been typed since.
func ahead(text, typed string) string {
	if typed != "" {
		text += "\n" + typed
	}
	return text
}

// sessionEffect carries out an effect that is about one conversation, and
// says whether it was one.
func (m *Model) sessionEffect(session string, f core.Effect) bool {
	switch f := f.(type) {
	case core.SendPrompt:
		m.conn.Prompt(session, f.Text)
	case core.SendCancel:
		m.conn.Cancel(session)
	case core.RequestItems:
		m.conn.Items(session)
	case core.RequestResolve:
		m.conn.Resolve(session, f.Ref)
	default:
		return false
	}
	return true
}

// MinWidth and MinHeight are the smallest terminal relay-tui draws in,
// the classic default terminal. On a smaller one it says so, draws
// nothing else and takes no key but ctrl+c, rather than draw part of a
// screen whose parts could then be acted on unseen.
const MinWidth, MinHeight = 80, 24

// tooSmall says the terminal is smaller than relay-tui draws in.
func (m Model) tooSmall() bool { return m.sized && (m.w < MinWidth || m.h < MinHeight) }

// frameDrawn says View draws the screen's frame: not the connecting line
// and not the too-small message.
// What the core is told of the frame (tellCardDrawn, paneCard) is decided
// here too, so it cannot say a card is shown when View draws something
// else.
func (m Model) frameDrawn() bool {
	return !m.waiting() && !m.tooSmall()
}

// waiting says View draws the connecting line: the screen is not known
// yet, or the input held while connecting is not yet replayed.
func (m Model) waiting() bool { return m.kind == kindUnknown || m.holding }

// width is the width everything is drawn at: one column narrower than
// the screen, so a wide grapheme measured differently cannot wrap (Bubble
// Tea #1802), and printed boxes line up with the input box.
func (m Model) width() int { return max(m.w-1, 1) }

func (m Model) View() tea.View {
	if m.waiting() {
		// On the alternate screen, so it leaves nothing behind: the hub's
		// screen replaces it.
		v := tea.NewView(connectingLine(len(m.held), m.width()))
		v.AltScreen = true
		return v
	}
	if m.tooSmall() {
		v := tea.NewView(fmt.Sprintf("Terminal too small: relay-tui needs %d×%d.", MinWidth, MinHeight))
		v.AltScreen = true
		return v
	}
	if m.kind == kindSetup {
		return m.setupView()
	}
	return m.hubView(time.Now())
}
