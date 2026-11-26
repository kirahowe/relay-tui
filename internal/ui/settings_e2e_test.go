package ui_test

// The settings overlay, end to end in process: the real ui.Model and
// internal/agent against the fake hub's settings screens, from /setup (or
// the Settings line of the sidebar) through Apply and back to the list.

import (
	"strings"
	"testing"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"

	"github.com/kirahowe/relay-tui/internal/fakehub"
)

func settingsHub(refuses bool) fakehub.Config {
	c := threeRoles()
	c.Settings, c.SettingsRefuses = true, refuses
	return c
}

// answer presses Enter once the screen has been up ArmDelay: an answer to
// relay's settings is a yes, and a key sooner than that answers nothing.
func (h *hubHarness) answer() {
	time.Sleep(core.ArmDelay + 100*time.Millisecond)
	h.keys("\r")
}

// Enter twice in a row answers the screen the first Enter left, not the
// one it brought up: the review is never applied by a key meant for the
// lists before it.
func TestADoubleEnterNeverAppliesTheReviewItBroughtUp(t *testing.T) {
	h := startHub(t, settingsHub(false), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/setup\r")
	h.waitScreen("relay's settings frame", contains("relay · settings"))
	h.answer() // apple
	h.waitScreen("the apple screen", contains("Turn on"))
	h.answer() // on
	h.waitScreen("the role question", contains("Which role holds it?"))
	h.answer()
	h.waitScreen("the calendars", contains("[x] Home"))
	h.answer()
	h.waitScreen("the lists", contains("[x] Todo"))
	time.Sleep(core.ArmDelay + 100*time.Millisecond)
	h.keys("\r")
	h.waitScreen("the review", contains("Review the change"))
	h.keys("\r") // at once, as a second press of a double Enter
	h.waitScreen("refused", contains(core.TooSoonNote))
	for _, l := range h.logged("settings-answer ") {
		if strings.Contains(l, `"review"`) {
			t.Fatalf("a key pressed as the review came up answered it: %s", l)
		}
	}
}

func TestSlashSetupWalksTheSettingsToApplyAndBackToTheList(t *testing.T) {
	h := startHub(t, settingsHub(false), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))

	h.keys("/setup\r")
	s := h.waitScreen("relay's settings frame", func(s string) bool {
		return strings.Contains(s, "relay · settings") && strings.Contains(s, "Calendar and reminders on this Mac: off")
	})
	if strings.Contains(s, "Roles") || strings.Contains(s, "hello from dev") {
		t.Fatalf("a role's screen shows through relay's own:\n%s", s)
	}
	h.answer() // apple
	h.waitScreen("the apple screen", contains("Turn on"))
	h.answer() // on
	h.waitScreen("the role question", contains("Which role holds it?"))
	h.answer() // the first role, Dev
	h.waitScreen("the calendars", func(s string) bool {
		return strings.Contains(s, "[x] Home") && strings.Contains(s, "[ ] Work")
	})
	h.keys("j ") // down to Work, tick it
	h.waitScreen("work ticked", contains("[x] Work"))
	h.answer()
	h.waitScreen("the lists", contains("[x] Todo"))
	h.keys("a") // tick every list
	h.waitScreen("every list ticked", contains("[x] Groceries"))
	h.answer()
	s = h.waitScreen("the review", contains("Review the change"))
	for _, want := range []string{"- :apple nil", "+ :apple {:role :dev}", "+   :calendar home", "+   :calendar work", "+   :list groceries", "+   :list todo"} {
		if !strings.Contains(s, want) {
			t.Errorf("the review lacks %q:\n%s", want, s)
		}
	}
	h.answer() // apply
	h.waitScreen("saved", contains("Saved. It takes effect now."))
	h.waitLog("settings-applied role=dev calendars=home,work lists=groceries,todo")
	h.answer()
	h.waitScreen("the list again", contains("Calendar and reminders on this Mac: on for dev"))

	// What went out: a string for choices, a list of strings for multis.
	var answers []string
	for _, l := range h.logged("settings-answer ") {
		answers = append(answers, strings.TrimPrefix(l, "settings-answer "))
	}
	want := []string{
		`{"step":"list","value":"apple"}`, `{"step":"apple","value":"on"}`, `{"step":"apple-role","value":"dev"}`,
		`{"step":"apple-calendars","value":["home","work"]}`, `{"step":"apple-lists","value":["groceries","todo"]}`,
		`{"step":"review","value":"apply"}`, `{"step":"apple-done","value":"ok"}`,
	}
	if strings.Join(answers, "\n") != strings.Join(want, "\n") {
		t.Errorf("answers:\n%s\nwant:\n%s", strings.Join(answers, "\n"), strings.Join(want, "\n"))
	}

	// Close, and the role's conversation is back; nothing went to the role.
	h.keys("j")
	h.answer()
	h.waitScreen("the conversation", func(s string) bool {
		return !strings.Contains(s, "relay · settings") && strings.Contains(s, "hello from dev")
	})
	if p := h.logged("prompt "); len(p) != 0 {
		t.Errorf("a command reached the role: %v", p)
	}
}

func TestSettingsOpensFromTheSidebarLineByKeysAlone(t *testing.T) {
	h := startHubOpen(t, settingsHub(false), 100, 30, "dev")
	s := h.waitScreen("the sidebar", contains("hello from dev"))
	if !strings.Contains(s, "Settings") {
		t.Fatalf("no Settings line:\n%s", s)
	}
	h.keys("\x1b") // out of the conversation
	h.waitScreen("outside it", contains("enter in"))
	h.keys("h") // left, to the roles
	h.waitScreen("the roles", contains("MOVING Roles"))
	h.keys("\x1b[B") // the arrows work too: down to the box below
	h.waitScreen("on the line", contains("MOVING Settings"))
	h.keys("\r")
	h.waitScreen("the settings", contains("Calendar and reminders on this Mac: off"))
	// Esc closes it and sends nothing; the keys are back on the line.
	h.keys("\x1b")
	h.waitScreen("closed", func(s string) bool {
		return !strings.Contains(s, "relay · settings") && strings.Contains(s, "hello from dev")
	})
	if n := len(h.logged("settings-answer ")); n != 0 {
		t.Errorf("Esc answered something: %v", h.logged("settings-answer "))
	}
	h.keys("\r")
	h.waitScreen("opened again from the same line", contains("relay · settings"))
}

func TestSettingsAtTheLeastSupportedSize(t *testing.T) {
	h := startHub(t, settingsHub(false), 80, 24, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/setup\r")
	h.waitScreen("the settings", contains("Calendar and reminders on this Mac: off"))
	h.answer() // apple
	h.waitScreen("the apple screen", contains("Turn on"))
	h.answer() // on
	h.waitScreen("the role question", contains("Which role holds it?"))
	h.answer()
	h.waitScreen("the calendars", contains("[x] Home"))
	h.answer()
	h.waitScreen("the lists", contains("[x] Todo"))
	h.keys("a") // tick every list
	h.waitScreen("every list ticked", contains("[x] Groceries"))
	h.answer()
	s := h.waitScreen("the review with its choices", func(s string) bool { return strings.Contains(s, "Apply") && strings.Contains(s, "Back") })
	if !strings.Contains(s, "+ :apple {:role :dev}") {
		t.Errorf("the review is cut:\n%s", s)
	}
}

func TestUnknownCommandKeepsTheLineAndSaysSo(t *testing.T) {
	h := startHub(t, settingsHub(false), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/nope\r")
	s := h.waitScreen("the note", contains("unknown command /nope"))
	for _, want := range []string{"/setup", "to send a line that", "› /nope"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q:\n%s", want, s)
		}
	}
	if p := h.logged("prompt "); len(p) != 0 {
		t.Errorf("sent: %v", p)
	}
}

func TestDoubleSlashSendsTheRestToTheRole(t *testing.T) {
	h := startHub(t, settingsHub(false), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("//setup now\r")
	h.waitScreen("the echo", contains("echo: /setup now"))
	if got := h.waitLog("prompt fh-dev-1"); got != `prompt fh-dev-1 "/setup now"` {
		t.Errorf("%q", got)
	}
}

func TestSlashHintListsMatchesAndTabCompletes(t *testing.T) {
	h := startHub(t, settingsHub(false), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/s")
	h.waitScreen("the hint", func(s string) bool {
		return strings.Contains(s, "/setup") && strings.Contains(s, "Choose what relay can access")
	})
	h.keys("\t")
	h.waitScreen("completed", contains("› /setup "))
	h.keys("\r")
	h.waitScreen("the settings", contains("relay · settings"))
}

func TestARelayWithoutSettingsSaysToUpgrade(t *testing.T) {
	c := threeRoles() // no settings
	h := startHub(t, c, 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/setup\r")
	h.waitScreen("the note", contains("this version of relay doesn't support /setup · upgrade relay"))
	if s := h.screen(); strings.Contains(s, "relay · settings") {
		t.Errorf("the overlay stayed open:\n%s", s)
	}
}

func TestARefusalFromRelayIsShownEscaped(t *testing.T) {
	h := startHub(t, settingsHub(true), 100, 30, "dev")
	h.waitScreen("the roster", contains("hello from dev"))
	h.keys("/setup\r")
	s := h.waitScreen("the refusal", contains("read-only"))
	if strings.Contains(s, "\x1b") {
		t.Errorf("a raw escape reached the screen:\n%q", s)
	}
	if !strings.Contains(s, `\x1b`) && !strings.Contains(s, `\u001b`) && !strings.Contains(s, `\e`) {
		t.Errorf("the escape character is not shown escaped:\n%s", s)
	}
	h.keys("\x1b")
	h.waitScreen("closed", func(s string) bool { return !strings.Contains(s, "relay · settings") })
}
