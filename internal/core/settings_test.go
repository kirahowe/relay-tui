package core

import (
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func openedSettings(t testing.TB) Hub {
	h, _ := apply(t, typingHub(t), Submit{At: t0, Text: "/setup"})
	return h
}

func listScreen() SetupScreen {
	return SetupScreen{Step: "list", Title: "Settings", Lines: []string{"Calendar: off"}, Ask: AskChoice,
		Options: []SetupOption{{"apple", "Calendar"}, {"close", "Close"}}}
}

func TestSettingsScreenTakesTheKeysAndAnswersGoToSettings(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: listScreen()})
	if !h.Settings.Setup.Loaded {
		t.Fatal("screen not loaded")
	}
	h, fx := apply(t, h, armedEnter()...)
	if len(fx) != 1 || fx[0] != (SendSettingsAnswer{Step: "list", Value: "apple"}) {
		t.Fatalf("effects %v", fx)
	}
	_ = h
}

func TestSettingsMultiAnswerIsAJSONArrayValue(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: multiScreen("b")})
	h, _ = apply(t, h, SetupMove{At: t0, Delta: 1}, SetupToggle{At: t0})
	_, fx := apply(t, h, armedEnter()...)
	got := fx[0].(SendSettingsAnswer)
	vals, ok := got.Value.([]string)
	if !ok || len(vals) != 0 {
		t.Fatalf("value %#v", got.Value)
	}
}

func TestEscClosesSettingsAndSendsNothing(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: listScreen()})
	h, fx := apply(t, h, SetupQuit{At: t0})
	if h.Settings.Open || len(fx) != 0 || HubSurface(h).Kind != SurfaceInput {
		t.Fatalf("open %v fx %v surface %v", h.Settings.Open, fx, HubSurface(h).Kind)
	}
}

func TestSettingsDoneWithNoLinesClosesAtOnceAndWithLinesOnEnter(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: SetupScreen{Step: "end", Ask: AskNone, Done: true}})
	if h.Settings.Open {
		t.Fatal("still open")
	}
	h = openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: SetupScreen{Step: "end", Ask: AskNone, Done: true, Lines: []string{"Saved."}}})
	if !h.Settings.Open {
		t.Fatal("closed before it was read")
	}
	h, _ = apply(t, h, armedEnter()...)
	if h.Settings.Open {
		t.Fatal("Enter did not close it")
	}
}

func TestOlderRelayClosesSettingsWithANote(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Missing: true, Err: "method not found"})
	if h.Settings.Open || h.Notice != NoSettingsNote {
		t.Fatalf("open %v notice %q", h.Settings.Open, h.Notice)
	}
}

func TestRelayRefusalIsShownAndTheOverlayStaysOpen(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Err: "bad\x1b[31m thing"})
	if !h.Settings.Open || h.Settings.Setup.Err == "" {
		t.Fatalf("%+v", h.Settings)
	}
}

func TestAnAnswerAfterTheOverlayClosedIsDropped(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SetupQuit{At: t0})
	h2, fx := apply(t, h, SettingsScreenLoaded{At: t0, Screen: listScreen()})
	if h2.Settings.Open || len(fx) != 0 {
		t.Fatal("a late screen reopened the overlay")
	}
}

// Nothing under the overlay takes a key: whatever the operator's event,
// the hub's other state is as it was.
func TestSettingsOverlayTakesNothingElse(t *testing.T) {
	events := []Event{
		Submit{At: t0, Text: "hi"}, Type{At: t0}, StopTyping{At: t0}, FocusStep{At: t0, Intent: IntentRight},
		ReadyOpen{At: t0}, AskEnd{At: t0}, ToggleHelp{At: t0}, ListMove{At: t0, Delta: 1}, Interrupt{At: t0, InputEmpty: true},
		EOF{At: t0}, Pasted{At: t0, Text: "x"}, FocusIndex{At: t0, Index: 1},
	}
	h := openedSettings(t)
	rapid.Check(t, func(t *rapid.T) {
		e := rapid.SampledFrom(events).Draw(t, "event")
		h2, fx := ReduceHub(h, e)
		if len(fx) != 0 || !h2.Settings.Open || h2.Focus != h.Focus || h2.Ready.Open || h2.Help || h2.EndAsk {
			t.Fatalf("%T acted under the overlay: %v", e, fx)
		}
	})
}

func TestEnterOnTheSettingsLineOpensTheOverlay(t *testing.T) {
	h, _ := apply(t, loadedHub(t), StopTyping{At: t0}, FocusStep{At: t0, Intent: IntentBack}, FocusStep{At: t0, Intent: IntentLeft})
	if h.Place().Box != BoxRoles {
		t.Fatalf("place %+v", h.Place())
	}
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentDown})
	if h.Place().Box != BoxSettings {
		t.Fatalf("place %+v", h.Place())
	}
	h, fx := apply(t, h, FocusStep{At: t0, Intent: IntentEnter})
	if !h.Settings.Open || len(fx) != 1 || fx[0] != (RequestSettings{}) {
		t.Fatalf("open %v fx %v", h.Settings.Open, fx)
	}
	h, _ = apply(t, h, SetupQuit{At: t0})
	if h.Place().Box != BoxSettings {
		t.Fatalf("the keys did not come back to the line: %+v", h.Place())
	}
}

func TestSettingsRetryAsksRelayAgainAndEscCloses(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Err: "refused"})
	h2, fx := apply(t, h, armedEnter()...)
	if !h2.Settings.Open || len(fx) != 1 || fx[0] != (RequestSettings{}) {
		t.Fatalf("open %v fx %v", h2.Settings.Open, fx)
	}
	h, _ = apply(t, h, SetupQuit{At: t0})
	if h.Settings.Open {
		t.Fatal("Esc did not close it")
	}
}

// An event the reducer knows must also be routed to the settings overlay.
// relay#474: "a" ticked all in the reducer's own tests but did nothing in
// /setup, because the hub's two routing lists did not name SetupToggleAll.
func TestSettingsTicksEveryOptionThroughTheHub(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: multiScreen("b")}, SetupToggleAll{At: t0})
	_, fx := apply(t, h, armedEnter()...)
	got := fx[0].(SendSettingsAnswer)
	if vals, _ := got.Value.([]string); !slicesEqual(vals, []string{"a", "b", "c"}) {
		t.Fatalf("value %#v", got.Value)
	}
}

// pressed is an operator's key as the ui sends it: KeyPressed first, then
// the event the key made.
func pressed(at time.Time, replayed bool, e Event) []Event {
	return []Event{KeyPressed{At: at, Replayed: replayed}, e}
}

// An answer to relay's settings is a yes: Apply writes relay.edn and gives
// a role access. A key replayed from connecting, or one pressed before a
// new screen has been up ArmDelay, answers nothing and says why. Each
// screen is a new surface, so Enter twice in a row cannot answer the
// screen the first Enter brought up.
func TestASettingsAnswerWaitsForALiveKeyOnTheScreenItAnswers(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: listScreen()})

	h2, fx := apply(t, h, pressed(t0.Add(ArmDelay/2), false, SetupEnter{At: t0.Add(ArmDelay / 2)})...)
	if len(effectsOf[SendSettingsAnswer](fx)) != 0 || h2.Notice != TooSoonNote {
		t.Fatalf("too soon: %v, %q", fx, h2.Notice)
	}
	h2, fx = apply(t, h, pressed(t0.Add(time.Hour), true, SetupEnter{At: t0.Add(time.Hour)})...)
	if len(effectsOf[SendSettingsAnswer](fx)) != 0 || h2.Notice != ReplayedNote {
		t.Fatalf("replayed: %v, %q", fx, h2.Notice)
	}
	at := t0.Add(ArmDelay)
	h, fx = apply(t, h, pressed(at, false, SetupEnter{At: at})...)
	if len(effectsOf[SendSettingsAnswer](fx)) != 1 {
		t.Fatalf("armed: %v, %q", fx, h.Notice)
	}

	// The next screen, the same step and all, waits afresh.
	next := at.Add(time.Millisecond)
	h, _ = apply(t, h, SettingsScreenLoaded{At: next, Screen: listScreen()})
	soon := next.Add(ArmDelay / 2)
	if _, fx = apply(t, h, pressed(soon, false, SetupEnter{At: soon})...); len(effectsOf[SendSettingsAnswer](fx)) != 0 {
		t.Fatalf("the next screen took a key at once: %v", fx)
	}
	late := next.Add(ArmDelay)
	if _, fx = apply(t, h, pressed(late, false, SetupEnter{At: late})...); len(effectsOf[SendSettingsAnswer](fx)) != 1 {
		t.Fatalf("the next screen never armed: %v", fx)
	}
}

// Moving and ticking are not answers: they need no wait, and a replayed
// key may do them.
func TestMovingAndTickingInSettingsNeedNoWait(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: multiScreen()})
	h, _ = apply(t, h, append(pressed(t0, true, SetupMove{At: t0, Delta: 1}), pressed(t0, true, SetupToggleAll{At: t0})...)...)
	if h.Settings.Setup.Pick != 1 || !slicesEqual(h.Settings.Setup.Ticked, []bool{true, true, true}) || h.Notice != "" {
		t.Fatalf("pick %d ticked %v notice %q", h.Settings.Setup.Pick, h.Settings.Setup.Ticked, h.Notice)
	}
}

// armedEnter is Enter pressed live, ArmDelay after a screen that came at t0.
func armedEnter() []Event { return pressed(t0.Add(ArmDelay), false, SetupEnter{At: t0.Add(ArmDelay)}) }

// Every key of relay's screens is the operator's (relay#474: fromOperator
// listed none of them).
func TestEverySetupKeyIsTheOperators(t *testing.T) {
	for _, e := range []SetupKey{SetupType{}, SetupBackspace{}, SetupClear{}, SetupMove{}, SetupScroll{}, SetupToggle{}, SetupToggleAll{}, SetupEnter{}, SetupQuit{}} {
		if !fromOperator(e) {
			t.Errorf("%T is not the operator's", e)
		}
	}
}

// The hint says what a does: it clears all when all are selected
// (relay#490), and fits in 80 columns with esc.
func TestTheMultiHintSaysWhatADoesAndFits(t *testing.T) {
	s := Setup{Loaded: true, Screen: SetupScreen{Ask: AskMulti}, Ticked: []bool{true, false}}
	if h := SettingsHint(s); !strings.Contains(h, "a selects all") || !strings.HasSuffix(h, "esc closes") || len([]rune(h)) > 78 {
		t.Fatalf("hint %q", h)
	}
	s.Ticked = []bool{true, true}
	if h := SettingsHint(s); !strings.Contains(h, "a clears all") {
		t.Fatalf("hint %q", h)
	}
}
