package core

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// First run. relay's own first-run screens come from relay, one at a time
// (_relay/setup), and the answers go back to it (_relay/setup/answer). The
// client draws a screen and sends what was typed or chosen. Every question,
// its wording, what an answer is checked against and what is written are
// relay's, so the macOS and iOS apps show the same first run from the same
// screens. Nothing here knows what a step asks.
//
// The answer to a secret question (the API key) is typed into Typed and
// leaves it the moment it is sent: it is never kept in the state after
// that, never drawn (the screen shows a dot for each character) and never
// written anywhere by the client.

// AskKind is how a screen asks its question.
type AskKind string

const (
	// AskSecret is typed text that is never shown: the screen draws a dot
	// for each character.
	AskSecret AskKind = "secret"
	// AskText is a line of text. It may have a suggestion, which an empty
	// answer takes: relay applies it, so the client sends the empty answer.
	AskText AskKind = "text"
	// AskChoice is one of a few options, with the one it starts on.
	AskChoice AskKind = "choice"
	// AskNone is a notice: Enter ends first run's screen.
	AskNone AskKind = "none"
	// AskContinue is a notice that relay waits on: Enter sends the answer
	// "ok" and relay goes on to the next step.
	AskContinue AskKind = "continue"
	// AskMulti is a list of options with a box each: Space ticks and unticks
	// the one under the highlight, and Enter sends the ticked values.
	AskMulti AskKind = "multi"
)

// SetupOption is one choice of a choice question.
type SetupOption struct{ Value, Label string }

// SetupScreen is a first-run screen, as relay sent it.
type SetupScreen struct {
	Step, Title string
	// N is this question's number and Of how many there are; the
	// questions' count is relay's to say.
	N, Of int
	Lines []string
	Ask   AskKind
	Label string
	// Suggestion is what an empty answer to a text question takes.
	Suggestion string
	Options    []SetupOption
	// Default is the value a choice starts on.
	Default string
	// Defaults are the values of a multi question that start ticked.
	Defaults []string
	// Problem is why relay refused the last answer, in its words.
	Problem string
	Done    bool
}

// Setup is the state of the first-run screens.
type Setup struct {
	// Loaded says a screen has come.
	Loaded bool
	Screen SetupScreen
	// Typed is what has been typed for the question on screen. It is
	// emptied when it is sent, and whenever a screen arrives.
	Typed string
	// Pick is the option a choice or a multi question has highlighted.
	Pick int
	// Ticked says, for each option of a multi question, whether it is
	// ticked. It is never mutated in place.
	Ticked []bool
	// Scroll is the first row of the screen's body shown when the body is
	// taller than the box and the operator has scrolled it (Manual).
	// Otherwise the body follows the highlight.
	Scroll int
	Manual bool
	// Sending says an answer is out and relay has not answered.
	Sending bool
	// Err is why relay could not be asked, when it could not.
	Err string
	// Quit says the screens are over: the operator pressed Enter on the
	// last notice, or quit.
	Quit bool
	// Finished says relay's last screen said first run is done.
	Finished bool
	// Screens counts the screens that have come, so each one names a new
	// surface and a yes on it waits ArmDelay (HubSurfaceID).
	Screens int
}

// Events of the first-run screens.
type (
	// SetupConnected says initialize answered with relay/setup: relay is
	// asking its first-run questions, and there is no hub.
	SetupConnected struct{ At time.Time }
	// SetupScreenLoaded is relay's answer to _relay/setup or to an answer.
	// Err is set when it could not be had.
	SetupScreenLoaded struct {
		At     time.Time
		Screen SetupScreen
		Err    string
	}
	// SetupType is text typed or pasted into the question.
	SetupType struct {
		At   time.Time
		Text string
	}
	// SetupBackspace deletes the last character typed.
	SetupBackspace struct{ At time.Time }
	// SetupClear empties what was typed.
	SetupClear struct{ At time.Time }
	// SetupMove moves the highlight of a choice by Delta.
	SetupMove struct {
		At    time.Time
		Delta int
	}
	// SetupScroll scrolls the body by Delta rows from From, the first row
	// the frame drew, to at most Max (what the frame says it can).
	SetupScroll struct {
		At               time.Time
		Delta, From, Max int
	}
	// SetupToggle ticks or unticks the highlighted option of a multi
	// question.
	SetupToggle struct{ At time.Time }
	// SetupToggleAll ticks every option of a multi question, or unticks
	// them all when every one is ticked already.
	SetupToggleAll struct{ At time.Time }
	// SetupEnter answers the question with what was typed or highlighted,
	// or ends the screens when the last one is only a notice.
	SetupEnter struct{ At time.Time }
	// SetupQuit ends the screens without answering.
	SetupQuit struct{ At time.Time }
)

func (e SetupConnected) at() time.Time    { return e.At }
func (e SetupScreenLoaded) at() time.Time { return e.At }
func (e SetupType) at() time.Time         { return e.At }
func (e SetupBackspace) at() time.Time    { return e.At }
func (e SetupClear) at() time.Time        { return e.At }
func (e SetupMove) at() time.Time         { return e.At }
func (e SetupScroll) at() time.Time       { return e.At }
func (e SetupToggle) at() time.Time       { return e.At }
func (e SetupToggleAll) at() time.Time    { return e.At }
func (e SetupEnter) at() time.Time        { return e.At }
func (e SetupQuit) at() time.Time         { return e.At }

// SetupKey marks the events a key makes on a relay-driven screen. The hub
// routes them to the settings overlay by this mark, not by a list of names,
// so a new one cannot be left out (relay#474: SetupToggleAll was).
type SetupKey interface {
	Event
	setupKey()
}

func (SetupType) setupKey()      {}
func (SetupBackspace) setupKey() {}
func (SetupClear) setupKey()     {}
func (SetupMove) setupKey()      {}
func (SetupScroll) setupKey()    {}
func (SetupToggle) setupKey()    {}
func (SetupToggleAll) setupKey() {}
func (SetupEnter) setupKey()     {}
func (SetupQuit) setupKey()      {}

// Effects of the first-run screens.
type (
	// RequestSetup asks relay for the screen now.
	RequestSetup struct{}
	// SendSetupAnswer sends relay the answer to the question named Step.
	// Value is the secret itself for a secret question: the shell sends it
	// and keeps nothing.
	SendSetupAnswer struct{ Step, Value string }
	// SendSetupMulti sends relay the ticked values of a multi question, in
	// the order of its options. Values is never nil: nothing ticked is an
	// empty array.
	SendSetupMulti struct {
		Step   string
		Values []string
	}
)

func (RequestSetup) effect()    {}
func (SendSetupAnswer) effect() {}
func (SendSetupMulti) effect()  {}

// maxSetupText bounds what can be typed or pasted into one question.
const maxSetupText = 512

// ReduceSetup applies one event to the first-run screens.
func ReduceSetup(s Setup, e Event) (Setup, []Effect) {
	switch e := e.(type) {
	case SetupConnected:
		return s, []Effect{RequestSetup{}}
	case SetupScreenLoaded:
		s.Sending = false
		s.Screens++
		s.Typed = "" // whatever was typed was sent, or is no longer the question
		if e.Err != "" {
			s.Err = oneLineText(e.Err)
			return s, nil
		}
		s.Err = ""
		s.Loaded, s.Screen, s.Pick, s.Ticked = true, e.Screen, 0, nil
		s.Scroll, s.Manual = 0, false
		for i, o := range e.Screen.Options {
			if o.Value == e.Screen.Default {
				s.Pick = i
			}
		}
		if e.Screen.Ask == AskMulti {
			s.Pick = 0
			s.Ticked = make([]bool, len(e.Screen.Options))
			for i, o := range e.Screen.Options {
				s.Ticked[i] = slices.Contains(e.Screen.Defaults, o.Value)
			}
		}
		if e.Screen.Done {
			s.Finished = true
		}
		return s, nil
	case SetupType:
		if !s.Loaded || s.Sending || !typable(s.Screen.Ask) {
			return s, nil
		}
		s.Typed = appendTyped(s.Typed, e.Text, s.Screen.Ask)
		return s, nil
	case SetupBackspace:
		if s.Loaded && !s.Sending && typable(s.Screen.Ask) {
			if r := []rune(s.Typed); len(r) > 0 {
				s.Typed = string(r[:len(r)-1])
			}
		}
		return s, nil
	case SetupClear:
		if !s.Sending {
			s.Typed = ""
		}
		return s, nil
	case SetupMove:
		if s.Loaded && !s.Sending && (s.Screen.Ask == AskChoice || s.Screen.Ask == AskMulti) && len(s.Screen.Options) > 0 {
			s.Pick = min(max(s.Pick+e.Delta, 0), len(s.Screen.Options)-1)
			s.Manual = false // the body follows the highlight again
		}
		return s, nil
	case SetupScroll:
		if s.Loaded {
			s.Scroll, s.Manual = min(max(e.From+e.Delta, 0), max(e.Max, 0)), true
		}
		return s, nil
	case SetupToggleAll:
		if s.Loaded && !s.Sending && s.Screen.Ask == AskMulti && len(s.Ticked) > 0 {
			all := !slices.Contains(s.Ticked, false)
			s.Ticked = make([]bool, len(s.Ticked))
			for i := range s.Ticked {
				s.Ticked[i] = !all
			}
		}
		return s, nil
	case SetupToggle:
		if s.Loaded && !s.Sending && s.Screen.Ask == AskMulti && s.Pick >= 0 && s.Pick < len(s.Ticked) {
			s.Ticked = slices.Clone(s.Ticked)
			s.Ticked[s.Pick] = !s.Ticked[s.Pick]
		}
		return s, nil
	case SetupEnter:
		return enterSetup(s)
	case SetupQuit:
		s.Quit, s.Typed = true, ""
		return s, nil
	}
	return s, nil
}

func typable(k AskKind) bool { return k == AskSecret || k == AskText }

// appendTyped adds typed or pasted text: one line, without control
// characters. A secret has the whitespace a paste brings left off.
func appendTyped(typed, text string, k AskKind) string {
	var b strings.Builder
	for _, r := range text {
		if unicode.IsControl(r) || (k == AskSecret && unicode.IsSpace(r)) {
			continue
		}
		b.WriteRune(r)
	}
	out := []rune(typed + b.String())
	if len(out) > maxSetupText {
		out = out[:maxSetupText]
	}
	return string(out)
}

func enterSetup(s Setup) (Setup, []Effect) {
	if !s.Loaded && s.Err != "" && !s.Sending {
		// The first screen could not be had: Enter asks again.
		s.Err, s.Sending = "", true
		return s, []Effect{RequestSetup{}}
	}
	if !s.Loaded || s.Sending {
		return s, nil
	}
	sc := s.Screen
	switch sc.Ask {
	case AskNone:
		s.Quit = true
		return s, nil
	case AskContinue:
		s.Sending = true
		return s, []Effect{SendSetupAnswer{Step: sc.Step, Value: "ok"}}
	case AskSecret:
		if s.Typed == "" {
			return s, nil // nothing to send
		}
	case AskMulti:
		values := []string{}
		for i, o := range sc.Options {
			if i < len(s.Ticked) && s.Ticked[i] {
				values = append(values, o.Value)
			}
		}
		s.Sending = true
		return s, []Effect{SendSetupMulti{Step: sc.Step, Values: values}}
	case AskChoice:
		if len(sc.Options) == 0 {
			return s, nil
		}
		s.Sending = true
		return s, []Effect{SendSetupAnswer{Step: sc.Step, Value: sc.Options[s.Pick].Value}}
	}
	value := s.Typed
	s.Typed, s.Sending = "", true // the secret leaves the state as it is sent
	return s, []Effect{SendSetupAnswer{Step: sc.Step, Value: value}}
}

// SetupHint is the keys the first-run screen offers, for its bottom row.
func SetupHint(s Setup) string {
	switch {
	case !s.Loaded:
		return "ctrl+c quits"
	case s.Sending:
		return "working…"
	}
	switch s.Screen.Ask {
	case AskSecret:
		return "paste or type · enter sends · ctrl+u clears · ctrl+c quits"
	case AskText:
		return "enter takes the suggestion, or sends what you typed · ctrl+c quits"
	case AskChoice:
		return "j/k or arrows move · enter or space chooses · ctrl+c quits"
	case AskMulti:
		return "j/k or arrows move · space selects · a selects all · enter continues · ctrl+c quits"
	}
	return "enter continues · ctrl+c quits"
}
