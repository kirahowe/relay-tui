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

// The box with the keys is drawn by shape as well as colour: heavy while the
// keys are in it, double while they type, quiet for the others, so it shows
// in a terminal with no colours at all; and the focused control of a page has
// a marker in front of it.
func TestTheFocusedBoxAndControlAreSeenWithoutColour(t *testing.T) {
	h := hubFixture()
	plain := func(h core.Hub) []string {
		return strings.Split(ansi.Strip(HubView(h, "", "", t0, 100, 24).Content), "\n")
	}
	shapes := func(rows []string) (quiet, heavy, double int) {
		for _, r := range rows {
			quiet += strings.Count(r, "╭")
			heavy += strings.Count(r, "┏")
			double += strings.Count(r, "╔")
		}
		return
	}
	// Typing in the chat box: the sidebar is quiet, the chat is double.
	if q, hv, d := shapes(plain(h)); d != 1 || hv != 0 || q < 2 {
		t.Errorf("typing: quiet %d heavy %d double %d", q, hv, d)
	}
	moving := hubStep(h, core.StopTyping{At: t0})
	if q, hv, d := shapes(plain(moving)); d != 0 || hv != 1 || q < 2 {
		t.Errorf("moving: quiet %d heavy %d double %d", q, hv, d)
	}
	page := pagesHubFixture(t, "Grants")
	opened := openGrants(page)
	if _, hv, _ := shapes(plain(opened)); hv != 1 {
		t.Errorf("an open page: heavy %d", hv)
	}
}
