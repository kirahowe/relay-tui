package render

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

var welcome = []string{
	"Hi. I'm your steward. Tell me what you want in your own words, and I'll set it up.",
	"You could start with one of these:",
	"Keep track of something on a page, like job applications or books to read.",
	"Get a morning briefing from your calendar.",
}

// aloneHub is the hub of a new setup: the steward alone, which relay says
// with a welcome, attached and typing.
func aloneHub(alone bool) core.Hub {
	return hubStep(core.NewHub(""),
		core.HubConnected{At: t0, Agent: "relay"},
		core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "steward", Title: "Steward", Main: true}},
			Home: core.Home{Alone: alone, Welcome: welcome}},
		core.Attached{At: t0, Role: "steward", Session: "s1"})
}

func TestWelcomeGolden(t *testing.T) {
	h := aloneHub(true)
	for _, w := range []int{80, 120} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			f := HubView(h, strings.Repeat(" ", HubInputWidth(h, w)), "ctrl+j for a new line", t0, w, 24)
			requireGolden(t, f.Content)
		})
	}
}

func TestSetupGolden(t *testing.T) {
	key := core.SetupScreen{Step: "key", Title: "Your Anthropic API key", N: 1, Of: 3, Ask: core.AskSecret, Label: "API key",
		Lines: []string{"relay talks to Claude through your own Anthropic account, so it needs your API key.",
			"Paste it below. relay checks that it works, then keeps it in your Mac's login keychain."}}
	for name, s := range map[string]core.Setup{
		"secret":  {Loaded: true, Screen: key, Typed: "sk-ant-api03-abcdef"},
		"refused": {Loaded: true, Screen: core.SetupScreen{Step: "key", Title: "Your Anthropic API key", N: 1, Of: 3, Ask: core.AskSecret, Label: "API key", Problem: "Anthropic did not accept that key. Check it, and paste it again."}},
		"text":    {Loaded: true, Screen: core.SetupScreen{Step: "data", Title: "Where to keep your data", N: 2, Of: 3, Ask: core.AskText, Label: "Folder", Suggestion: "~/relay", Lines: []string{"relay keeps everything in one folder."}}},
		"choice": {Loaded: true, Pick: 1, Screen: core.SetupScreen{Step: "service", Title: "Keep relay running?", N: 3, Of: 3, Ask: core.AskChoice, Label: "Background",
			Options: []core.SetupOption{{Value: "yes", Label: "Yes, keep relay running"}, {Value: "no", Label: "No, only while relay-tui is open"}}}},
		"done": {Loaded: true, Screen: core.SetupScreen{Step: "done", Title: "relay is ready", Ask: core.AskNone, Done: true, Lines: []string{"Your steward is set up.", "Press Enter to start."}}},
	} {
		t.Run(name, func(t *testing.T) {
			requireGolden(t, SetupView(s, t0, 80, 24).Content)
		})
	}
}

// What was typed for a secret is never drawn, only a dot for each
// character, whatever it is and however narrow the screen.
func TestASecretIsNeverDrawn(t *testing.T) {
	const secret = "sk-ant-api03-SECRETSECRETSECRET"
	s := core.Setup{Loaded: true, Typed: secret, Screen: core.SetupScreen{Step: "key", Title: "Key", Ask: core.AskSecret, Label: "API key"}}
	for _, w := range []int{20, 40, 80, 200} {
		out := ansi.Strip(SetupView(s, t0, w, 24).Content)
		if strings.Contains(out, "SECRET") || strings.Contains(out, "sk-") {
			t.Errorf("width %d draws the secret:\n%s", w, out)
		}
		if !strings.Contains(out, "•") {
			t.Errorf("width %d draws no dots:\n%s", w, out)
		}
	}
}

func TestEveryFirstRunFrameFits(t *testing.T) {
	s := core.Setup{Loaded: true, Typed: strings.Repeat("x", 400), Screen: core.SetupScreen{Step: "data", Title: strings.Repeat("Title ", 20),
		N: 1, Of: 2, Ask: core.AskText, Label: "Folder", Lines: []string{strings.Repeat("words ", 80)}, Problem: strings.Repeat("no ", 60)}}
	for _, w := range []int{1, 8, 20, 40, 80, 160} {
		for _, rows := range []int{2, 5, 10, 24} {
			lines := strings.Split(SetupView(s, t0, w, rows).Content, "\n")
			if len(lines) != rows {
				t.Errorf("%dx%d: %d rows", w, rows, len(lines))
			}
			for i, l := range lines {
				if got := Width(l); got > w {
					t.Errorf("%dx%d: row %d is %d wide", w, rows, i, got)
				}
			}
		}
	}
}

// The first-run frame is relay's own: it is titled so, and the screen
// carries no sidebar.
func TestFirstRunIsDrawnInRelaysOwnFrame(t *testing.T) {
	out := ansi.Strip(SetupView(core.Setup{Loaded: true, Screen: core.SetupScreen{Step: "key", Title: "Key", Ask: core.AskSecret}}, t0, 80, 24).Content)
	if !strings.Contains(out, "relay · first run") || !strings.Contains(out, "◆ relay") {
		t.Errorf("not marked as relay's:\n%s", out)
	}
	if strings.Contains(out, "Roles") || strings.Contains(out, "Pages") {
		t.Errorf("a sidebar in first run:\n%s", out)
	}
}

func TestAloneDrawsOnlyTheConversation(t *testing.T) {
	plain := func(h core.Hub) string {
		return ansi.Strip(HubView(h, strings.Repeat(" ", HubInputWidth(h, 80)), "", t0, 80, 24).Content)
	}
	alone := plain(aloneHub(true))
	for _, not := range []string{"Roles", "Pages", "╭", "╔"} {
		if strings.Contains(alone, not) {
			t.Errorf("a first screen with %q:\n%s", not, alone)
		}
	}
	if !strings.Contains(alone, "Hi. I'm your steward") || !strings.Contains(alone, "›") {
		t.Errorf("no welcome or prompt:\n%s", alone)
	}
	notAlone := plain(aloneHub(false))
	if !strings.Contains(notAlone, "Roles") {
		t.Errorf("relay said there is more, and there is no sidebar:\n%s", notAlone)
	}
	if strings.Contains(notAlone, "Hi. I'm your steward") {
		t.Errorf("the welcome is shown beside a sidebar:\n%s", notAlone)
	}
}

// The prompt of the first screen is where the cursor says.
func TestTheWelcomePromptKeepsTheCursorOnTheInput(t *testing.T) {
	h := aloneHub(true)
	f := HubView(h, "› typed", "", t0, 80, 24)
	lines := strings.Split(ansi.Strip(f.Content), "\n")
	if f.InputY < 0 || f.InputY >= len(lines) {
		t.Fatalf("InputY %d is off the screen", f.InputY)
	}
	if !strings.Contains(lines[f.InputY], "typed") {
		t.Errorf("row %d (the input's) is %q", f.InputY, lines[f.InputY])
	}
}
