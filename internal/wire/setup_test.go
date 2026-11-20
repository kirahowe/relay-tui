package wire

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"

	"github.com/kirahowe/relay-tui/internal/core"
)

var at = time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)

func meta(k, v string) acp.InitializeResponse {
	return acp.InitializeResponse{Meta: map[string]json.RawMessage{k: json.RawMessage(v)}}
}

func TestSetupIsAnAgentThatSaysRelaySetupAndNothingElse(t *testing.T) {
	if !IsSetup(meta("relay/setup", "1")) {
		t.Error("relay/setup 1 is first run")
	}
	for _, v := range []string{"0", "true", `"1"`, "null"} {
		if IsSetup(meta("relay/setup", v)) {
			t.Errorf("relay/setup %s is not first run", v)
		}
	}
	if IsSetup(meta("relay/hub", "1")) || IsHub(meta("relay/setup", "1")) {
		t.Error("a hub is not first run, nor first run a hub")
	}
}

func TestSetupScreenReadsRelaysScreen(t *testing.T) {
	raw := json.RawMessage(`{"step":"service","title":"Keep relay running?","n":3,"of":3,"lines":["a","b"],
		"ask":{"kind":"choice","label":"Background","default":"no","options":[{"value":"yes","label":"Yes"},{"value":"no","label":"No"}]},
		"problem":"Choose yes or no.","done":false}`)
	e := SetupScreen(raw, nil, at)
	want := core.SetupScreen{Step: "service", Title: "Keep relay running?", N: 3, Of: 3, Lines: []string{"a", "b"},
		Ask: core.AskChoice, Label: "Background", Default: "no", Problem: "Choose yes or no.",
		Options: []core.SetupOption{{Value: "yes", Label: "Yes"}, {Value: "no", Label: "No"}}}
	if e.Err != "" || !equalScreens(e.Screen, want) {
		t.Fatalf("%+v", e)
	}
}

func equalScreens(a, b core.SetupScreen) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestAQuestionThisClientCannotAskIsANotice(t *testing.T) {
	e := SetupScreen(json.RawMessage(`{"step":"x","ask":{"kind":"camera"}}`), nil, at)
	if e.Screen.Ask != core.AskNone {
		t.Fatalf("ask = %q", e.Screen.Ask)
	}
}

func TestASetupScreenThatCannotBeReadOrWasRefusedIsAnError(t *testing.T) {
	for _, raw := range []string{`{}`, `not json`, `{"step":"a","step":"b"}`} {
		if e := SetupScreen(json.RawMessage(raw), nil, at); e.Err == "" {
			t.Errorf("%s was read: %+v", raw, e)
		}
	}
	if e := SetupScreen(nil, errors.New("gone"), at); e.Err == "" {
		t.Error("a failed call is not an error")
	}
}

func TestTheRosterCarriesHome(t *testing.T) {
	u, ok := RosterChanged(json.RawMessage(`{"roles":[{"id":"steward","title":"Steward","main":true}],"home":{"alone":true,"welcome":["Hi."]}}`), at)
	if !ok || !u.Home.Alone || len(u.Home.Welcome) != 1 || u.Home.Welcome[0] != "Hi." {
		t.Fatalf("%+v", u)
	}
	u, ok = RosterChanged(json.RawMessage(`{"roles":[]}`), at)
	if !ok || u.Home.Alone {
		t.Fatalf("an older relay without home must not be alone: %+v", u)
	}
}
