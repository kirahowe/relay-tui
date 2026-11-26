package wire

import (
	"encoding/json"
	"errors"
	"testing"

	acp "github.com/caelis-labs/acp-go-sdk"

	"github.com/kirahowe/relay-tui/internal/core"
)

func TestSettingsScreenReadsAMultiScreenWithNoCount(t *testing.T) {
	raw := json.RawMessage(`{"step":"apple-calendars","title":"Calendars","lines":["Pick some."],
		"ask":{"kind":"multi","options":[{"value":"a","label":"Home"},{"value":"b","label":"Work"}],"defaults":["b"]},"done":false}`)
	e := SettingsScreen(raw, nil, at)
	want := core.SetupScreen{Step: "apple-calendars", Title: "Calendars", Lines: []string{"Pick some."}, Ask: core.AskMulti,
		Defaults: []string{"b"}, Options: []core.SetupOption{{Value: "a", Label: "Home"}, {Value: "b", Label: "Work"}}}
	if e.Err != "" || e.Missing || !equalScreens(e.Screen, want) || e.Screen.Of != 0 {
		t.Fatalf("%+v", e)
	}
}

func TestSettingsErrorsKeepTheirKind(t *testing.T) {
	if e := SettingsScreen(nil, &acp.RequestError{Code: -32601, Message: "Method not found"}, at); !e.Missing || e.Err == "" {
		t.Errorf("an older relay: %+v", e)
	}
	e := SettingsScreen(nil, &acp.RequestError{Code: -32000, Message: "refused", Data: map[string]any{"message": "no such step"}}, at)
	if e.Missing || e.Err != "refused: no such step" {
		t.Errorf("a refusal: %+v", e)
	}
	if e := SettingsScreen(nil, errors.New("gone"), at); e.Missing || e.Err == "" {
		t.Errorf("a lost connection: %+v", e)
	}
	if e := SettingsScreen(json.RawMessage(`{}`), nil, at); e.Err == "" {
		t.Errorf("an unreadable screen: %+v", e)
	}
}

func TestSetupParamsCarryAStringOrAList(t *testing.T) {
	b, _ := json.Marshal(SetupParams("s", "apple"))
	if string(b) != `{"step":"s","value":"apple"}` {
		t.Errorf("%s", b)
	}
	b, _ = json.Marshal(SetupParams("s", []string{"a", "b"}))
	if string(b) != `{"step":"s","value":["a","b"]}` {
		t.Errorf("%s", b)
	}
	b, _ = json.Marshal(SetupParams("s", []string{}))
	if string(b) != `{"step":"s","value":[]}` {
		t.Errorf("%s", b)
	}
}
