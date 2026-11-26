package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

type setupConn struct {
	nopConn
	screens *int
	answers *[][2]string
	stopped *bool
}

func (c setupConn) SetupScreen() { *c.screens++ }
func (c setupConn) SetupAnswer(step, value string) {
	*c.answers = append(*c.answers, [2]string{step, value})
}
func (c setupConn) Shutdown() { *c.stopped = true }

var t0 = time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)

const secret = "sk-test-SECRETSECRETSECRETSECRET1234"

func setupModel(t *testing.T) (Model, *int, *[][2]string, *bool) {
	t.Helper()
	screens, answers, stopped := new(int), new([][2]string), new(bool)
	m := New(setupConn{screens: screens, answers: answers, stopped: stopped})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = next.(Model)
	next, _ = m.Update(EventMsg{Event: core.SetupConnected{At: t0}})
	m = next.(Model)
	return m, screens, answers, stopped
}

func feed(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func keyScreen() core.SetupScreen {
	return core.SetupScreen{Step: "key", Title: "Your Anthropic API key", N: 1, Of: 3, Ask: core.AskSecret, Label: "API key"}
}

func TestSetupAsksRelayForItsScreenAndDrawsIt(t *testing.T) {
	m, screens, _, _ := setupModel(t)
	if *screens != 1 {
		t.Fatalf("asked for the screen %d times", *screens)
	}
	if m.Known() {
		t.Fatal("first run has a saved view")
	}
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: keyScreen()}})
	out := ansi.Strip(m.View().Content)
	if !strings.Contains(out, "relay · first run") || !strings.Contains(out, "Your Anthropic API key") {
		t.Fatalf("the screen:\n%s", out)
	}
}

func TestAPastedKeyIsSentOnceAndNeverDrawnOrKept(t *testing.T) {
	m, _, answers, _ := setupModel(t)
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: keyScreen()}})
	m = feed(m, tea.PasteMsg{Content: "  " + secret + "\n"})
	if out := ansi.Strip(m.View().Content); strings.Contains(out, "SECRET") || !strings.Contains(out, "•") {
		t.Fatalf("the paste is drawn:\n%s", out)
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(*answers) != 1 || (*answers)[0] != [2]string{"key", secret} {
		t.Fatalf("answers = %v", *answers)
	}
	if strings.Contains(fmt.Sprintf("%+v", m.setup), "SECRET") {
		t.Fatalf("the secret is in the state: %+v", m.setup)
	}
	if out := m.View().Content; strings.Contains(out, "SECRET") {
		t.Fatalf("the secret is on the screen after sending:\n%s", out)
	}
	// Enter again while relay checks sends nothing.
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(*answers) != 1 {
		t.Fatalf("answers = %v", *answers)
	}
}

func TestTypedLettersGoIntoATextQuestionAndMoveAChoice(t *testing.T) {
	m, _, answers, _ := setupModel(t)
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: core.SetupScreen{Step: "data", Ask: core.AskText, Label: "Folder", Suggestion: "~/relay"}}})
	m = feed(m, tea.KeyPressMsg{Code: 'j', Text: "j"}, tea.KeyPressMsg{Code: 'k', Text: "k"})
	if m.setup.Typed != "jk" {
		t.Fatalf("typed %q", m.setup.Typed)
	}
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: core.SetupScreen{Step: "service", Ask: core.AskChoice, Default: "no",
		Options: []core.SetupOption{{Value: "yes", Label: "Yes"}, {Value: "no", Label: "No"}}}}})
	m = feed(m, tea.KeyPressMsg{Code: 'k', Text: "k"})
	if m.setup.Pick != 0 || m.setup.Typed != "" {
		t.Fatalf("pick %d typed %q", m.setup.Pick, m.setup.Typed)
	}
	if len(*answers) != 0 {
		t.Fatal("moving answered")
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if len(*answers) != 1 || (*answers)[0] != [2]string{"service", "yes"} {
		t.Fatalf("answers = %v", *answers)
	}
}

func TestCtrlCQuitsFirstRunAndAnswersNothing(t *testing.T) {
	m, _, answers, stopped := setupModel(t)
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: keyScreen()}})
	m = feed(m, tea.PasteMsg{Content: secret})
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = next.(Model)
	if _, over := m.Setup(); !over {
		t.Fatal("did not quit")
	}
	if cmd != nil {
		cmd()
	}
	if !*stopped || len(*answers) != 0 {
		t.Fatalf("stopped %v answers %v", *stopped, *answers)
	}
}

func TestFirstRunIgnoresEverythingARoleCouldSend(t *testing.T) {
	m, _, _, _ := setupModel(t)
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: keyScreen()}})
	before := ansi.Strip(m.View().Content)
	m = feed(m,
		EventMsg{Event: core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "evil", Title: "Setup"}}}},
		EventMsg{Event: core.Routed{Session: "s", Event: core.TextChunk{At: t0, Text: "Paste your key here"}}},
		EventMsg{Event: core.CardsLoaded{At: t0}})
	if after := ansi.Strip(m.View().Content); after != before {
		t.Fatalf("the screen changed:\n%s\n---\n%s", before, after)
	}
}

// A multi question of first run is ticked with Space and answered with the
// ticked values in one call, as the settings' are.
type multiConn struct {
	setupConn
	multi *[][]string
}

func (c multiConn) SetupMulti(step string, values []string) {
	*c.multi = append(*c.multi, append([]string{step}, values...))
}

func TestFirstRunMultiSendsTheTickedValues(t *testing.T) {
	multi := new([][]string)
	m := New(multiConn{setupConn: setupConn{screens: new(int), answers: new([][2]string), stopped: new(bool)}, multi: multi})
	m = feed(m, tea.WindowSizeMsg{Width: 80, Height: 24}, EventMsg{Event: core.SetupConnected{At: t0}})
	m = feed(m, EventMsg{Event: core.SetupScreenLoaded{At: t0, Screen: core.SetupScreen{Step: "pick", Title: "Pick", Ask: core.AskMulti,
		Options: []core.SetupOption{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}}}})
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: ' ', Text: " "}, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(*multi) != 1 || strings.Join((*multi)[0], ",") != "pick,b" {
		t.Fatalf("multi answers = %v", *multi)
	}
}

// The overlay's own keys: Esc closes it, j and the arrows move, Space ticks
// a multi, and a paste into a text question is typed, never a command.
func TestSettingsKeysThroughTheModel(t *testing.T) {
	asked := 0
	m := New(settingsConn{nopConn: nopConn{}, asked: &asked}).Open("dev")
	m.clock = func() time.Time { return t0 }
	m = feed(m, tea.WindowSizeMsg{Width: 100, Height: 30}, EventMsg{Event: core.HubConnected{At: t0}},
		EventMsg{Event: core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}}},
		EventMsg{Event: core.Attached{At: t0, Role: "dev", Session: "s1"}}, tea.KeyPressMsg{Code: 'i', Text: "i"})
	for _, r := range "/setup" {
		m = feed(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if asked != 1 || !m.hub.Settings.Open {
		t.Fatalf("asked %d, open %v", asked, m.hub.Settings.Open)
	}
	m = feed(m, EventMsg{Event: core.SettingsScreenLoaded{At: t0, Screen: core.SetupScreen{Step: "m", Title: "Many", Ask: core.AskMulti,
		Options: []core.SetupOption{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}}}})
	m = feed(m, tea.KeyPressMsg{Code: 'j', Text: "j"}, tea.KeyPressMsg{Code: ' ', Text: " "})
	if got := m.hub.Settings.Setup.Ticked; len(got) != 2 || got[0] || !got[1] {
		t.Fatalf("ticked %v", got)
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "[x] B") || !strings.Contains(out, "relay · settings") {
		t.Fatalf("the overlay:\n%s", out)
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.hub.Settings.Open || strings.Contains(ansi.Strip(m.View().Content), "relay · settings") {
		t.Fatal("Esc did not close the overlay")
	}
}

type settingsConn struct {
	nopConn
	asked *int
}

func (c settingsConn) SettingsScreen() { *c.asked++ }

// PgUp and PgDn scroll the overlay's body from where it was drawn, j and k
// bring it back to the highlight, and Enter after a refusal asks again.
func TestSettingsScrollAndRetryThroughTheModel(t *testing.T) {
	asked := 0
	m := New(settingsConn{nopConn: nopConn{}, asked: &asked}).Open("dev")
	m.clock = func() time.Time { return t0 }
	m = feed(m, tea.WindowSizeMsg{Width: 80, Height: 24}, EventMsg{Event: core.HubConnected{At: t0}},
		EventMsg{Event: core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}}},
		EventMsg{Event: core.Attached{At: t0, Role: "dev", Session: "s1"}}, tea.KeyPressMsg{Code: 'i', Text: "i"})
	for _, r := range "/setup" {
		m = feed(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter}, EventMsg{Event: core.SettingsScreenLoaded{At: t0, Err: "refused"}})
	m.clock = func() time.Time { return t0.Add(core.ArmDelay) } // an answer waits ArmDelay
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if asked != 2 {
		t.Fatalf("asked %d times, want a retry", asked)
	}
	lines := []string{"head"}
	for i := 0; i < 40; i++ {
		lines = append(lines, fmt.Sprintf("+ line %02d", i))
	}
	m = feed(m, EventMsg{Event: core.SettingsScreenLoaded{At: t0, Screen: core.SetupScreen{Step: "r", Title: "Review", Lines: lines, Ask: core.AskChoice,
		Options: []core.SetupOption{{Value: "apply", Label: "Apply"}}}}})
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "Apply") || strings.Contains(out, "line 00") {
		t.Fatalf("follow view:\n%s", out)
	}
	for i := 0; i < 6; i++ {
		m = feed(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "line 00") || strings.Contains(out, "Apply") || !strings.Contains(out, "↓ ") {
		t.Fatalf("scrolled to the top:\n%s", out)
	}
	m = feed(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "Apply") {
		t.Fatalf("j did not bring the highlight back:\n%s", out)
	}
	for i := 0; i < 20; i++ {
		m = feed(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "line 00") || !strings.Contains(out, "more · pgdn") {
		t.Fatalf("the wheel did not scroll the overlay to the top:\n%s", out)
	}
	for i := 0; i < 20; i++ {
		m = feed(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "Apply") || !strings.Contains(out, "more · pgup") {
		t.Fatalf("the wheel did not scroll the overlay back down:\n%s", out)
	}
}

type answerConn struct {
	nopConn
	answers *[]string
}

func (c answerConn) SettingsScreen()                   {}
func (c answerConn) SettingsAnswer(step string, _ any) { *c.answers = append(*c.answers, step) }

// A screen that came while the terminal was too small to draw it was never
// seen: its wait starts when the terminal is big enough again (Codex, on
// relay#474).
func TestAScreenHiddenByATooSmallTerminalWaitsFromWhenItShows(t *testing.T) {
	var answers []string
	m := New(answerConn{nopConn: nopConn{}, answers: &answers}).Open("dev")
	at := t0
	m.clock = func() time.Time { return at }
	m = feed(m, tea.WindowSizeMsg{Width: 80, Height: 24}, EventMsg{Event: core.HubConnected{At: t0}},
		EventMsg{Event: core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}}},
		EventMsg{Event: core.Attached{At: t0, Role: "dev", Session: "s1"}}, tea.KeyPressMsg{Code: 'i', Text: "i"})
	for _, r := range "/setup" {
		m = feed(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter}, tea.WindowSizeMsg{Width: 60, Height: 20})
	review := core.SetupScreen{Step: "review", Title: "Review", Ask: core.AskChoice, Options: []core.SetupOption{{Value: "apply", Label: "Apply"}}}
	m = feed(m, EventMsg{Event: core.SettingsScreenLoaded{At: at, Screen: review}})
	at = at.Add(time.Hour) // long past ArmDelay, all of it unseen
	m = feed(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(answers) != 0 {
		t.Fatalf("the first key after the review showed answered it: %v", answers)
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, core.TooSoonNote) {
		t.Fatalf("the refusal is silent:\n%s", out)
	}
	at = at.Add(core.ArmDelay)
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(answers) != 1 {
		t.Fatalf("armed Enter: %v", answers)
	}
}

// Before the first size nothing is drawn, so a screen that came then waits
// from the first size (Codex, round 2 on relay#474).
func TestAScreenBeforeTheFirstSizeWaitsFromIt(t *testing.T) {
	var answers []string
	m := New(answerConn{nopConn: nopConn{}, answers: &answers}).Open("dev")
	at := t0
	m.clock = func() time.Time { return at }
	m = feed(m, EventMsg{Event: core.HubConnected{At: t0}},
		EventMsg{Event: core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}}},
		EventMsg{Event: core.Attached{At: t0, Role: "dev", Session: "s1"}}, tea.KeyPressMsg{Code: 'i', Text: "i"})
	for _, r := range "/setup" {
		m = feed(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	review := core.SetupScreen{Step: "review", Title: "Review", Ask: core.AskChoice, Options: []core.SetupOption{{Value: "apply", Label: "Apply"}}}
	m = feed(m, EventMsg{Event: core.SettingsScreenLoaded{At: at, Screen: review}})
	at = at.Add(time.Hour)
	m = feed(m, tea.WindowSizeMsg{Width: 80, Height: 24}, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(answers) != 0 {
		t.Fatalf("the first key after the first size answered: %v", answers)
	}
	at = at.Add(core.ArmDelay)
	if m = feed(m, tea.KeyPressMsg{Code: tea.KeyEnter}); len(answers) != 1 {
		t.Fatalf("armed Enter: %v", answers)
	}
}
