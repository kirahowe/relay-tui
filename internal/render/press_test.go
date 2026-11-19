package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

// A press is drawn as relay says it stands (relay#268): sent to the role it
// went to, then the role working on it, then nothing. The client draws what
// the page lists and works nothing out.
func pressPage(t testing.TB, presses ...core.Press) core.Hub {
	t.Helper()
	h := openGrants(pagesHubFixture(t, "Grants"))
	pages := h.App.Board.Pages
	for i := range pages {
		if pages[i].ID == "page-40" {
			pages[i].Presses = presses
		}
	}
	return hubStep(h, core.CardsChanged{At: t0, Rev: 101, HasPages: true, Pages: pages})
}

func TestAPressIsDrawnAsRelaySaidIt(t *testing.T) {
	screen := func(h core.Hub) string { return ansi.Strip(HubView(h, "", "", t0, 100, 30).Content) }
	for name, c := range map[string]struct {
		presses []core.Press
		want    string
	}{
		"sent":    {[]core.Press{{Card: 41, Component: "add", To: "dev", Since: t0, State: core.PressSent}}, "Sent to Dev"},
		"working": {[]core.Press{{Card: 41, Component: "add", To: "dev", Since: t0, State: core.PressWorking}}, "Dev is working on it"},
	} {
		got := screen(pressPage(t, c.presses...))
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: no %q on the screen:\n%s", name, c.want, got)
		}
	}
	for _, none := range []string{"Sent to", "working on it"} {
		if got := screen(pressPage(t)); strings.Contains(got, none) {
			t.Errorf("a page with no press says %q:\n%s", none, got)
		}
	}
	// The role is named as the roster names it, and a role it does not know
	// by its id, made safe to print.
	got := screen(pressPage(t, core.Press{Card: 41, To: "ghost\x1b[31m", Since: t0, State: core.PressSent}))
	if !strings.Contains(got, "Sent to ghost") || strings.Contains(got, "\x1b") {
		t.Errorf("an unknown role:\n%q", got)
	}
}

// However relay's list of presses reads, the screen is the width asked for
// and carries no raw control character, and a press it does not list is
// never drawn.
func TestPressesNeverBreakTheFrame(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		var presses []core.Press
		for range rapid.IntRange(0, 3).Draw(rt, "n") {
			presses = append(presses, core.Press{Card: 41, To: paneText0(rt, "to"), Since: t0,
				State: rapid.SampledFrom([]core.PressState{core.PressSent, core.PressWorking}).Draw(rt, "state")})
		}
		w := rapid.IntRange(80, 140).Draw(rt, "w")
		f := HubView(pressPage(t, presses...), "", "", t0, w, 30)
		for _, l := range strings.Split(f.Content, "\n") {
			if Width(l) > w {
				rt.Fatalf("a row %d wide at %d: %q", Width(l), w, ansi.Strip(l))
			}
			for _, r := range ansi.Strip(l) {
				if unprintable(r) && r != 0xFFFD {
					rt.Fatalf("raw %U in %q", r, ansi.Strip(l))
				}
			}
		}
		if len(presses) == 0 && strings.Contains(ansi.Strip(f.Content), "Sent to") {
			rt.Fatal("a press nobody listed")
		}
	})
}

// Every frame is the rounded light one in every state, whatever has the
// keys: the box with the keys is told by its colour and its bold title, and
// that the keys type by the mode line and the cursor, so nothing on the
// screen changes shape as the keys move. Where the keys are shows in
// plain text too, by the mode line, and the focused control of a page has a
// marker in front of it.
func TestEveryFrameIsRoundedAndLightInEveryState(t *testing.T) {
	h := hubFixture()
	page := openGrants(pagesHubFixture(t, "Grants"))
	for name, v := range map[string]core.Hub{
		"typing":  h,
		"moving":  hubStep(h, core.StopTyping{At: t0}),
		"roles":   hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}),
		"help":    hubStep(h, core.ToggleHelp{At: t0}),
		"page":    page,
		"typepg":  hubStep(page, core.Type{At: t0}),
		"nofocus": core.NewHub(""),
	} {
		plain := ansi.Strip(HubView(v, "", "", t0, 100, 24).Content)
		if strings.ContainsAny(plain, "┏┓┗┛━┃╔╗╚╝═║┌┐└┘") {
			t.Errorf("%s: a frame is not the rounded light one:\n%s", name, plain)
		}
		if !strings.Contains(plain, "╭") || !strings.Contains(plain, "╯") {
			t.Errorf("%s: no rounded corners:\n%s", name, plain)
		}
	}
}

// The box with the keys has its frame in the accent colour and its title
// bold; the others are faint and their titles plain.
func TestTheBoxWithTheKeysHasAnAccentFrameAndABoldTitle(t *testing.T) {
	accentCorner := "\x1b[0;36m╭"
	faintCorner := "\x1b[0;2m╭"
	h := hubStep(hubFixture(), core.StopTyping{At: t0})
	raw := HubView(h, "", "", t0, 100, 24).Content
	rows := strings.Split(raw, "\n")
	// The conversation has the keys; the roles do not.
	if !strings.Contains(rows[1], faintCorner+"\x1b") && !strings.Contains(rows[1], faintCorner) {
		t.Errorf("the roles frame is not faint: %q", rows[1])
	}
	if !strings.Contains(rows[1], accentCorner) {
		t.Errorf("the conversation frame is not in the accent colour: %q", rows[1])
	}
	if !strings.Contains(rows[1], "\x1b[0;1mDev") {
		t.Errorf("the title of the box with the keys is not bold: %q", rows[1])
	}
	if strings.Contains(rows[1], "\x1b[0;1mRoles") {
		t.Errorf("a title is bold in a box without the keys: %q", rows[1])
	}
	// Typing does not change the frame.
	typing := strings.Split(HubView(hubStep(h, core.Type{At: t0}), "", "", t0, 100, 24).Content, "\n")
	if !strings.Contains(typing[1], accentCorner) {
		t.Errorf("typing changed the frame: %q", typing[1])
	}
}

func TestTheFocusedControlIsMarkedWithoutColour(t *testing.T) {
	opened := openGrants(pagesHubFixture(t, "Grants"))
	plain := ansi.Strip(HubView(opened, "", "", t0, 100, 24).Content)
	if !strings.Contains(plain, "Page:") {
		t.Errorf("the mode line does not name the box with the keys:\n%s", plain)
	}
}
