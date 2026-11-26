package core

import (
	"testing"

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
	h, fx := apply(t, h, SetupEnter{At: t0})
	if len(fx) != 1 || fx[0] != (SendSettingsAnswer{Step: "list", Value: "apple"}) {
		t.Fatalf("effects %v", fx)
	}
	_ = h
}

func TestSettingsMultiAnswerIsAJSONArrayValue(t *testing.T) {
	h := openedSettings(t)
	h, _ = apply(t, h, SettingsScreenLoaded{At: t0, Screen: multiScreen("b")})
	h, _ = apply(t, h, SetupMove{At: t0, Delta: 1}, SetupToggle{At: t0})
	_, fx := apply(t, h, SetupEnter{At: t0})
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
	h, _ = apply(t, h, SetupEnter{At: t0})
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
	h2, fx := apply(t, h, SetupEnter{At: t0})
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
	_, fx := apply(t, h, SetupEnter{At: t0})
	got := fx[0].(SendSettingsAnswer)
	if vals, _ := got.Value.([]string); !slicesEqual(vals, []string{"a", "b", "c"}) {
		t.Fatalf("value %#v", got.Value)
	}
}
