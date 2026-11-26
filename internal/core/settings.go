package core

import (
	"slices"
	"time"
)

// Settings is relay's own screen for turning on what roles may use. relay
// asks the questions (_relay/settings) and takes the answers
// (_relay/settings/answer); this reuses first run's screens (Setup and
// ReduceSetup), so the two differ only in the methods their effects call.
// The overlay covers the whole hub screen and has the keys while it is open
// (SurfaceSettings), and Esc closes it with nothing sent.

// Settings is the state of the overlay.
type Settings struct {
	Open  bool
	Setup Setup
}

// NoSettingsNote is what the status line says when relay has no settings
// to ask about.
const NoSettingsNote = "this version of relay doesn't support /setup · upgrade relay"

type (
	// SettingsScreenLoaded is relay's answer to _relay/settings or to an
	// answer. Err is set when it could not be had, and Missing says relay
	// does not know the method (an older relay).
	SettingsScreenLoaded struct {
		At      time.Time
		Screen  SetupScreen
		Err     string
		Missing bool
	}
)

func (e SettingsScreenLoaded) at() time.Time { return e.At }

type (
	// RequestSettings asks relay for the settings screen, from the start.
	RequestSettings struct{}
	// SendSettingsAnswer sends relay the answer to the question named
	// Step: Value is a string, or a []string for a multi question.
	SendSettingsAnswer struct {
		Step  string
		Value any
	}
)

func (RequestSettings) effect()    {}
func (SendSettingsAnswer) effect() {}

// openSettings opens the overlay on a fresh state and asks relay for the
// first screen.
func openSettings(h Hub) (Hub, []Effect) {
	h.Settings = Settings{Open: true}
	h.Help, h.EndAsk = false, false
	return h, []Effect{RequestSettings{}}
}

// closeSettings puts the overlay away.
func closeSettings(h Hub) Hub {
	h.Settings = Settings{}
	return h
}

// reduceSettings applies an event of the overlay: the first-run screens'
// own events, and relay's answer.
func reduceSettings(h Hub, e Event) (Hub, []Effect) {
	if !h.Settings.Open {
		return h, nil // an answer that came after the overlay closed
	}
	if l, ok := e.(SettingsScreenLoaded); ok {
		if l.Missing {
			h = closeSettings(h)
			h.Notice = NoSettingsNote
			return h, nil
		}
		e = SetupScreenLoaded{At: l.At, Screen: l.Screen, Err: l.Err}
	}
	s, fx := ReduceSetup(h.Settings.Setup, e)
	h.Settings.Setup = s
	var out []Effect
	for _, f := range fx {
		switch f := f.(type) {
		case RequestSetup:
			out = append(out, RequestSettings{})
		case SendSetupAnswer:
			out = append(out, SendSettingsAnswer{Step: f.Step, Value: f.Value})
		case SendSetupMulti:
			out = append(out, SendSettingsAnswer{Step: f.Step, Value: f.Values})
		}
	}
	// A last screen with nothing to read closes at once; one with lines
	// stays until Enter, so what relay said is read.
	if s.Quit || (s.Loaded && s.Screen.Done && s.Screen.Ask == AskNone && len(s.Screen.Lines) == 0) {
		h = closeSettings(h)
	}
	return h, out
}

// allKey says what a does on a multi question: it clears every option
// when all are selected, and selects them all otherwise.
func allKey(s Setup) string {
	if len(s.Ticked) > 0 && !slices.Contains(s.Ticked, false) {
		return "a clears all"
	}
	return "a selects all"
}

// SettingsHint is the keys the overlay offers, for its bottom row.
func SettingsHint(s Setup) string {
	switch {
	case !s.Loaded && s.Err != "" && !s.Sending:
		return "enter tries again · esc closes"
	case !s.Loaded, s.Sending:
		return "working… · esc closes"
	}
	// Short enough for 80 columns: the scroll keys are named on the
	// markers of a body that scrolls, not here.
	keys := map[AskKind]string{
		AskSecret:   "paste or type · enter sends · ctrl+u clears",
		AskText:     "type · enter sends",
		AskChoice:   "j/k move · enter chooses",
		AskMulti:    "j/k move · space selects · " + allKey(s) + " · enter continues",
		AskContinue: "enter continues",
		AskNone:     "enter closes",
	}[s.Screen.Ask]
	return keys + " · esc closes"
}
