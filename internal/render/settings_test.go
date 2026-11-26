package render

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/core"
)

func settingsCases() map[string]core.Setup {
	list := core.SetupScreen{Step: "list", Title: "Settings", Lines: []string{"What relay may use. Turn something on to see what changes first."},
		Ask: core.AskChoice, Options: []core.SetupOption{
			{Value: "apple", Label: "Calendar and reminders on this Mac: off"}, {Value: "close", Label: "Close"}}}
	multi := core.SetupScreen{Step: "apple-calendars", Title: "Which calendars?", Lines: []string{"It reads the ones you tick."}, Ask: core.AskMulti,
		Options: []core.SetupOption{{Value: "home", Label: "Home"}, {Value: "work", Label: "Work"}, {Value: "birthdays", Label: "Birthdays"}}}
	review := core.SetupScreen{Step: "review", Title: "Review the change", Ask: core.AskChoice, Options: []core.SetupOption{{Value: "apply", Label: "Apply"}, {Value: "back", Label: "Back"}},
		Lines: []string{"This is what will change in relay.edn:", "- :apple nil", "+ :apple {:role :dev}", "+   :calendar home", "+   :calendar work",
			"+   \"mac-reminders\" {:kind :apple-reminders :lists [\"300 hour YTT\" \"Baby Gifts\" \"Baby Names\" \"Board Games To Buy\" \"Books To Download\" \"Canadian Tire\"] :to \"clerk\"}"}}
	done := core.SetupScreen{Step: "apple-done", Title: "Done", Lines: []string{"Saved. It takes effect now."}, Ask: core.AskContinue}
	return map[string]core.Setup{
		"list":   {Loaded: true, Screen: list},
		"multi":  {Loaded: true, Screen: multi, Pick: 1, Ticked: []bool{true, true, false}},
		"review": {Loaded: true, Screen: review},
		"done":   {Loaded: true, Screen: done},
		"error":  {Err: "relay.edn is read-only"},
	}
}

func TestSettingsGolden(t *testing.T) {
	for name, s := range settingsCases() {
		for _, w := range []int{80, 120} {
			t.Run(fmt.Sprintf("%s_%d", name, w), func(t *testing.T) {
				requireGolden(t, SettingsView(s, "", w, 24).Content)
			})
		}
	}
}

// The overlay is relay's own frame: titled so, with the top bar's mark, and
// nothing of the hub shows through it.
func TestSettingsIsDrawnInRelaysOwnFrame(t *testing.T) {
	h := hubStep(hubFixture(), core.Submit{At: t0, Text: "/setup"}, core.SettingsScreenLoaded{At: t0, Screen: settingsCases()["list"].Screen})
	f := HubView(h, "", "", t0, 80, 24)
	out := ansi.Strip(f.Content)
	if !strings.Contains(out, "relay · settings") || !strings.Contains(out, "◆ relay") {
		t.Errorf("not marked as relay's:\n%s", out)
	}
	for _, not := range []string{"Roles", "Pages", "Dev", "Mail", "Settings      /setup"} {
		if strings.Contains(out, not) {
			t.Errorf("%q shows through the overlay:\n%s", not, out)
		}
	}
	if f.Active != core.SurfaceSettings {
		t.Errorf("active %v", f.Active)
	}
}

func TestSettingsReviewLinesAreTintedBySign(t *testing.T) {
	out := SettingsView(settingsCases()["review"], "", 80, 24).Content
	var removed, added, plain string
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(l, "- :apple nil"):
			removed = l
		case strings.Contains(l, "+ :apple {:role :dev}"):
			added = l
		case strings.Contains(l, "This is what will change"):
			plain = l
		}
	}
	if removed == "" || added == "" || plain == "" {
		t.Fatalf("lines missing:\n%s", out)
	}
	if !strings.Contains(removed, sgr(removedLine)+"- :apple") || !strings.Contains(added, sgr(addedLine)+"+ :apple") {
		t.Errorf("not tinted:\n%q\n%q", removed, added)
	}
	if strings.Contains(plain, sgr(removedLine)+"This") || strings.Contains(plain, sgr(addedLine)+"This") {
		t.Errorf("a plain line is tinted: %q", plain)
	}
}

// Whatever relay says, no control sequence of its reaches the terminal as
// one, and every row fits the screen.
func TestSettingsFramesFitAndEscapeRelaysText(t *testing.T) {
	word := rapid.StringMatching(`[ -~\x1b\x07\x{200b}\x{202e}\n]{0,60}`)
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 12).Draw(t, "n")
		sc := core.SetupScreen{Step: "x", Title: word.Draw(t, "title"), Ask: rapid.SampledFrom([]core.AskKind{core.AskChoice, core.AskMulti, core.AskContinue, core.AskNone, core.AskText}).Draw(t, "ask"),
			Label: word.Draw(t, "label"), Problem: word.Draw(t, "problem")}
		for i := 0; i < rapid.IntRange(0, 6).Draw(t, "lines"); i++ {
			sc.Lines = append(sc.Lines, word.Draw(t, "line"))
		}
		var ticked []bool
		for i := 0; i < n; i++ {
			sc.Options = append(sc.Options, core.SetupOption{Value: fmt.Sprint(i), Label: word.Draw(t, "label")})
			ticked = append(ticked, rapid.Bool().Draw(t, "tick"))
		}
		s := core.Setup{Loaded: true, Screen: sc, Ticked: ticked, Err: word.Draw(t, "err")}
		if n > 0 {
			s.Pick = rapid.IntRange(0, n-1).Draw(t, "pick")
		}
		w, rows := rapid.IntRange(20, 160).Draw(t, "w"), rapid.IntRange(6, 40).Draw(t, "rows")
		out := SettingsView(s, "", w, rows).Content
		lines := strings.Split(out, "\n")
		if len(lines) != rows {
			t.Fatalf("%d rows, want %d", len(lines), rows)
		}
		for i, l := range lines {
			if Width(l) > w {
				t.Fatalf("row %d is %d wide at %d: %q", i, Width(l), w, l)
			}
		}
		// Every escape in the output starts one of relay-tui's own styles.
		for _, seq := range strings.Split(out, "\x1b")[1:] {
			if !strings.HasPrefix(seq, "[") || !strings.Contains(seq[:min(len(seq), 24)], "m") {
				t.Fatalf("a stray control sequence: %q", seq[:min(len(seq), 24)])
			}
		}
		if strings.ContainsAny(out, "\x07\u200b\u202e") {
			t.Fatalf("a hidden character got through: %q", out)
		}
	})
}

// A multi question taller than the screen keeps the highlighted row in
// view, at the smallest supported size.
func TestSettingsLongListKeepsTheHighlightInView(t *testing.T) {
	sc := core.SetupScreen{Step: "x", Title: "Many", Ask: core.AskMulti}
	var ticked []bool
	for i := 0; i < 40; i++ {
		sc.Options = append(sc.Options, core.SetupOption{Value: fmt.Sprint(i), Label: fmt.Sprintf("Calendar number %d", i)})
		ticked = append(ticked, false)
	}
	for _, pick := range []int{0, 1, 17, 38, 39} {
		out := ansi.Strip(SettingsView(core.Setup{Loaded: true, Screen: sc, Pick: pick, Ticked: ticked}, "", 80, 24).Content)
		if !strings.Contains(out, fmt.Sprintf("Calendar number %d\n", pick)) && !strings.Contains(out, fmt.Sprintf("Calendar number %d ", pick)) {
			t.Errorf("pick %d is out of view:\n%s", pick, out)
		}
	}
}

func TestSlashHintShowsMatchesUnderTheInput(t *testing.T) {
	h := core.SetDraftText(hubFixture(), "dev", "/se")
	out := ansi.Strip(HubView(h, "› /se", "", t0, 120, 30).Content)
	if !strings.Contains(out, "/setup") || !strings.Contains(out, "Choose what relay can access") {
		t.Errorf("no hint:\n%s", out)
	}
	h = core.SetDraftText(hubFixture(), "dev", "/setup mail")
	if out := ansi.Strip(HubView(h, "› /setup mail", "", t0, 120, 30).Content); strings.Contains(out, "Choose what relay can access") {
		t.Errorf("a hint after the name:\n%s", out)
	}
}

func TestSidebarEndsWithTheSettingsLine(t *testing.T) {
	out := ansi.Strip(HubView(hubFixture(), "", "", t0, 120, 30).Content)
	if !strings.Contains(out, "Settings") || !strings.Contains(out, "/setup") {
		t.Errorf("no Settings line:\n%s", out)
	}
}

// The note for an unknown command says all of it, on more rows when it
// must, at the least supported size.
func TestUnknownCommandNoteIsNotCutOff(t *testing.T) {
	h := hubFixture()
	h, _ = core.ReduceHub(core.SetDraftText(h, "dev", "/nope"), core.Submit{At: t0, Text: "/nope"})
	out := ansi.Strip(HubView(h, "", "", t0, 80, 24).Content)
	var words []string
	for _, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "║"); i >= 0 {
			l = l[i+len("║"):]
		}
		words = append(words, strings.Fields(strings.NewReplacer("║", " ", "│", " ").Replace(l))...)
	}
	if got := strings.Join(words, " "); !strings.Contains(got, "to send a line that starts with /, type //") {
		t.Errorf("the note is cut:\n%s", out)
	}
}

func longReview() core.Setup {
	lines := []string{"This is what will change in relay.edn:"}
	for i := 1; i <= 19; i++ {
		lines = append(lines, fmt.Sprintf("- :old-%02d nil", i), fmt.Sprintf("+ :new-%02d {:ok true}", i))
	}
	return core.Setup{Loaded: true, Screen: core.SetupScreen{Step: "review", Title: "Review the change", Lines: lines, Ask: core.AskChoice,
		Options: []core.SetupOption{{Value: "apply", Label: "Apply"}, {Value: "back", Label: "Back"}}}}
}

// A 40-line review at 80x24 can be read whole by scrolling, and the
// markers say how much is out of view.
func TestSettingsLongReviewScrollsAndSaysWhatIsHidden(t *testing.T) {
	s := longReview()
	f := SettingsView(s, "", 80, 24)
	if f.Max == 0 || f.Page == 0 {
		t.Fatalf("no scroll offered: %+v", f)
	}
	out := ansi.Strip(f.Content)
	if !strings.Contains(out, "Apply") || !strings.Contains(out, "↑ ") || strings.Contains(out, "↓ ") {
		t.Errorf("the follow view:\n%s", out)
	}
	t.Run("follow", func(t *testing.T) { requireGolden(t, SettingsView(s, "", 80, 24).Content) })
	// Paging up from there reaches every line, each seen at some page.
	seen := map[string]bool{}
	s.Manual, s.Scroll = true, f.Max
	for i := 0; i < 20; i++ {
		fr := SettingsView(s, "", 80, 24)
		for _, l := range strings.Split(ansi.Strip(fr.Content), "\n") {
			for _, w := range strings.Fields(l) {
				if strings.HasPrefix(w, ":old-") || strings.HasPrefix(w, ":new-") {
					seen[w] = true
				}
			}
		}
		if fr.Top == 0 {
			if strings.Contains(ansi.Strip(fr.Content), "↑ ") {
				t.Error("an up marker at the top")
			}
			break
		}
		s.Scroll = max(fr.Top-fr.Page, 0)
	}
	if len(seen) != 38 {
		t.Errorf("saw %d of 38 changed lines", len(seen))
	}
	top := s
	top.Scroll = 0
	t.Run("top", func(t *testing.T) { requireGolden(t, SettingsView(top, "", 80, 24).Content) })
}

// relay's problem with the last answer is on the screen even when a long
// list holds it below the fold: it takes the key hints' row (relay#490).
func TestAProblemBelowALongListIsOnTheBottomRow(t *testing.T) {
	var opts []core.SetupOption
	ticked := make([]bool, 40)
	for i := range 40 {
		opts = append(opts, core.SetupOption{Value: fmt.Sprint(i), Label: fmt.Sprintf("List %02d", i)})
	}
	sc := core.SetupScreen{Step: "apple-lists", Title: "Choose reminder lists", Ask: core.AskMulti, Options: opts, Problem: "Select only reminder lists from the list."}
	out := ansi.Strip(SettingsView(core.Setup{Loaded: true, Screen: sc, Ticked: ticked}, "", 80, 24).Content)
	rows := strings.Split(out, "\n")
	if last := rows[len(rows)-1]; !strings.Contains(last, "! Select only reminder lists from the list.") {
		t.Fatalf("the problem is not on the bottom row:\n%s", out)
	}
	// A screen that fits keeps the problem under its options and the hints below.
	sc.Options = opts[:3]
	out = ansi.Strip(SettingsView(core.Setup{Loaded: true, Screen: sc, Ticked: ticked[:3]}, "", 80, 24).Content)
	rows = strings.Split(out, "\n")
	if !strings.Contains(out, "! Select only") || !strings.Contains(rows[len(rows)-1], "esc closes") {
		t.Fatalf("a screen that fits:\n%s", out)
	}
}
