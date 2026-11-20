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

// SetupParams are the parameters of _relay/setup/answer. The value of a
// secret question is the secret: it goes in this one request, to relay, and
// nowhere else.
func SetupParams(step, value string) map[string]string {
	return map[string]string{"step": step, "value": value}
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
	Options    []struct {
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
	var r rawSetup
	if strictjson.Unmarshal(raw, &r) != nil || r.Step == "" {
		return core.SetupScreenLoaded{At: at, Err: "unreadable first-run screen"}
	}
	s := core.SetupScreen{
		Step: r.Step, Title: r.Title, N: r.N, Of: r.Of, Lines: r.Lines,
		Ask: core.AskKind(r.Ask.Kind), Label: r.Ask.Label, Suggestion: r.Ask.Suggestion,
		Default: r.Ask.Default, Problem: r.Problem, Done: r.Done,
	}
	switch s.Ask {
	case core.AskSecret, core.AskText, core.AskChoice, core.AskNone, core.AskContinue:
	default:
		// A question this client does not know how to ask is a notice, so it
		// is never answered with something it cannot show.
		s.Ask = core.AskNone
	}
	for _, o := range r.Ask.Options {
		s.Options = append(s.Options, core.SetupOption{Value: o.Value, Label: o.Label})
	}
	return core.SetupScreenLoaded{At: at, Screen: s}
}
