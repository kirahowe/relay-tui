package wire

import (
	"encoding/json"
	"encoding/json/jsontext"
	"strconv"
	"time"

	acp "github.com/caelis-labs/acp-go-sdk"

	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/strictjson"
)

// What relay adds for its first run: with nothing set up, `relay acp`
// is no hub. initialize answers _meta["relay/setup"] instead of
// relay/hub, and the client asks for the screen now and answers its
// question. relay owns every question and its checks; this carries them.
const (
	setupKey = "relay/setup"

	MethodSetup       = "_relay/setup"
	MethodSetupAnswer = "_relay/setup/answer"

	// The settings overlay asks the same screens of a relay that is a hub.
	MethodSettings       = "_relay/settings"
	MethodSettingsAnswer = "_relay/settings/answer"
)

// IsSetup says initialize answered with _meta["relay/setup"], a positive
// version number: the agent is relay asking its first-run questions.
func IsSetup(init acp.InitializeResponse) bool {
	v := jsontext.Value(init.Meta[setupKey])
	if v.Kind() != '0' {
		return false
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	return err == nil && n >= 1
}

// SetupConnected is the event for an agent that is relay's first run.
func SetupConnected(at time.Time) core.SetupConnected { return core.SetupConnected{At: at} }

// SetupParams are the parameters of _relay/setup/answer and of
// _relay/settings/answer. The value of a secret question is the secret: it
// goes in this one request, to relay, and nowhere else. Value is a string,
// or a []string for a multi question.
func SetupParams(step string, value any) map[string]any {
	return map[string]any{"step": step, "value": value}
}

type rawSetup struct {
	Step    string   `json:"step"`
	Title   string   `json:"title"`
	N       int      `json:"n"`
	Of      int      `json:"of"`
	Lines   []string `json:"lines"`
	Ask     rawAsk   `json:"ask"`
	Problem string   `json:"problem"`
	Done    bool     `json:"done"`
}

type rawAsk struct {
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Suggestion string `json:"suggestion"`
	Default    string `json:"default"`
	// Defaults are the values a multi question starts ticked.
	Defaults []string `json:"defaults"`
	Options  []struct {
		Value string `json:"value"`
		Label string `json:"label"`
	} `json:"options"`
}

// SetupScreen translates the answer to _relay/setup or to an answer. A
// failed call, or one that cannot be read, gives a SetupScreenLoaded with
// Err.
func SetupScreen(raw json.RawMessage, err error, at time.Time) core.SetupScreenLoaded {
	if err != nil {
		return core.SetupScreenLoaded{At: at, Err: errText(err)}
	}
	sc, ok := parseScreen(raw)
	if !ok {
		return core.SetupScreenLoaded{At: at, Err: "unreadable first-run screen"}
	}
	return core.SetupScreenLoaded{At: at, Screen: sc}
}

// parseScreen reads a screen, as first run and the settings both send it.
func parseScreen(raw json.RawMessage) (core.SetupScreen, bool) {
	var r rawSetup
	if strictjson.Unmarshal(raw, &r) != nil || r.Step == "" {
		return core.SetupScreen{}, false
	}
	s := core.SetupScreen{
		Step: r.Step, Title: r.Title, N: r.N, Of: r.Of, Lines: r.Lines,
		Ask: core.AskKind(r.Ask.Kind), Label: r.Ask.Label, Suggestion: r.Ask.Suggestion,
		Default: r.Ask.Default, Defaults: r.Ask.Defaults, Problem: r.Problem, Done: r.Done,
	}
	switch s.Ask {
	case core.AskSecret, core.AskText, core.AskChoice, core.AskNone, core.AskContinue, core.AskMulti:
	default:
		// A question this client does not know how to ask is a notice, so it
		// is never answered with something it cannot show.
		s.Ask = core.AskNone
	}
	for _, o := range r.Ask.Options {
		s.Options = append(s.Options, core.SetupOption{Value: o.Value, Label: o.Label})
	}
	return s, true
}

// SettingsScreen translates the answer to _relay/settings or to an answer.
// A relay that does not know the method (an older one) is Missing; any
// other failure is Err, relay's own words.
func SettingsScreen(raw json.RawMessage, err error, at time.Time) core.SettingsScreenLoaded {
	if err != nil {
		return core.SettingsScreenLoaded{At: at, Err: errText(err), Missing: notFound(err)}
	}
	sc, ok := parseScreen(raw)
	if !ok {
		return core.SettingsScreenLoaded{At: at, Err: "unreadable settings screen"}
	}
	return core.SettingsScreenLoaded{At: at, Screen: sc}
}
