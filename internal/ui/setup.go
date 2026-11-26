package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/render"
)

// First run: relay asks its own questions (core.Setup), and this is the
// shell for them. A key becomes an intent (setupIntent, the one place the
// keys of these screens are chosen), core.ReduceSetup applies it, and
// render.SetupView draws the result. Which questions there are, their
// words and their checks are relay's; this knows none of them.

// setupIntent turns a key press into the event for it, given the question
// on screen. Letters type into a text or a secret question and move in a
// choice. It never decides what an answer means.
func setupIntent(k tea.KeyPressMsg, s core.Setup, now time.Time) core.SetupKey {
	return setupKey(k, s, now, render.SetupFrame{})
}

func setupKey(k tea.KeyPressMsg, s core.Setup, now time.Time, f render.SetupFrame) core.SetupKey {
	switch k.String() {
	case "pgup":
		return core.SetupScroll{At: now, Delta: -f.Page, From: f.Start, Max: f.Max}
	case "pgdown":
		return core.SetupScroll{At: now, Delta: f.Page, From: f.Start, Max: f.Max}
	case "ctrl+c":
		return core.SetupQuit{At: now}
	case "ctrl+u":
		return core.SetupClear{At: now}
	case "enter":
		return core.SetupEnter{At: now}
	case "backspace":
		return core.SetupBackspace{At: now}
	}
	switch s.Screen.Ask {
	case core.AskChoice:
		switch k.String() {
		case "up", "k", "shift+tab":
			return core.SetupMove{At: now, Delta: -1}
		case "down", "j", "tab":
			return core.SetupMove{At: now, Delta: 1}
		case "space", " ":
			return core.SetupEnter{At: now}
		}
	case core.AskMulti:
		switch k.String() {
		case "up", "k", "shift+tab":
			return core.SetupMove{At: now, Delta: -1}
		case "down", "j", "tab":
			return core.SetupMove{At: now, Delta: 1}
		case "space", " ":
			return core.SetupToggle{At: now}
		case "a":
			return core.SetupToggleAll{At: now}
		}
	case core.AskSecret, core.AskText:
		if t := typedText(k); t != "" {
			return core.SetupType{At: now, Text: t}
		}
	}
	return nil
}

// updateSetup handles a message while relay asks its first-run questions.
func (m Model) updateSetup(msg tea.Msg) (tea.Model, tea.Cmd) {
	now := m.now()
	var ev core.Event
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.sized = true
	case tea.KeyboardEnhancementsMsg:
		m.caps.Disambiguation = msg.SupportsKeyDisambiguation()
	case tea.KeyPressMsg:
		if m.tooSmall() && msg.String() != "ctrl+c" {
			return m, nil
		}
		ev = setupKey(msg, m.setup, now, render.SetupView(m.setup, now, m.width(), max(m.h, 2)))
	case tea.PasteMsg:
		if !m.tooSmall() {
			ev = core.SetupType{At: now, Text: msg.Content}
		}
	case EventMsg:
		switch e := msg.Event.(type) {
		case core.AgentExited:
			if !m.quitting {
				m.died, m.exitWhy = true, e.Err
			}
			m.quitting = true
		default:
			ev = msg.Event
		}
	}
	if ev != nil {
		var fx []core.Effect
		m.setup, fx = core.ReduceSetup(m.setup, ev)
		for _, f := range fx {
			switch f := f.(type) {
			case core.RequestSetup:
				m.conn.SetupScreen()
			case core.SendSetupAnswer:
				m.conn.SetupAnswer(f.Step, f.Value)
			case core.SendSetupMulti:
				m.conn.SetupMulti(f.Step, f.Values)
			}
		}
		if m.setup.Quit {
			m.quitting = true
		}
	}
	return m, m.stop()
}

// setupView is the screen while relay asks its first-run questions.
func (m Model) setupView() tea.View {
	f := render.SetupView(m.setup, m.now(), m.width(), max(m.h, 2))
	v := tea.NewView(f.Content)
	v.AltScreen = true
	if f.Cursor {
		c := tea.NewCursor(f.CursorX, f.CursorY)
		v.Cursor = c
	}
	return v
}

// settingsIntent is the event for a key pressed while the settings overlay
// has the keys: the same keys as first run's screens, and Esc, which
// closes it and sends nothing. The overlay has no key that quits relay-tui;
// Ctrl-C closes it like Esc.
func settingsIntent(k tea.KeyPressMsg, s core.Setup, now time.Time, f render.HubFrame) core.SetupKey {
	switch k.String() {
	case "esc":
		return core.SetupQuit{At: now}
	case "pgup":
		return core.SetupScroll{At: now, Delta: -f.Page, From: f.Top, Max: f.Max}
	case "pgdown":
		return core.SetupScroll{At: now, Delta: f.Page, From: f.Top, Max: f.Max}
	}
	return setupIntent(k, s, now)
}
