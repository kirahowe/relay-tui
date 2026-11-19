package render

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

func rosterFixture() []core.Role {
	return []core.Role{
		{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle, Turns: 3, Unread: true,
			LastActivity: t0.Add(-5 * time.Minute)}},
		{ID: "mail", Title: "Mail", Conv: &core.RosterConv{Session: "s2", Turn: core.TurnQueued, Turns: 1,
			LastActivity: t0.Add(-time.Hour)}},
		{ID: "garden", Title: "Garden planner", Working: true},
		{ID: "news", Title: "News", Conv: &core.RosterConv{Session: "s3", Turn: core.TurnRunning, Turns: 7,
			LastActivity: t0.Add(-10 * time.Second)}},
	}
}

func hubStep(h core.Hub, es ...core.Event) core.Hub {
	for _, e := range es {
		h, _ = core.ReduceHub(h, e)
	}
	return h
}

// hubFixture is a hub with a conversation in focus.
func hubFixture() core.Hub {
	h := hubStep(core.NewHub("dev"),
		core.HubConnected{At: t0, Agent: "relay"},
		core.RosterUpdate{At: t0, Roles: rosterFixture()},
		core.Attached{At: t0, Role: "dev", Session: "s1"},
		core.Routed{Session: "s1", Event: core.UserChunk{At: t0, Text: "What is on today?"}},
		core.Routed{Session: "s1", Event: core.TextChunk{At: t0, Text: "Two **meetings** and a dentist visit."}},
		core.FocusIndex{At: t0, Index: 1},
		core.Attached{At: t0, Role: "mail", Session: "s2"},
		core.FocusIndex{At: t0, Index: 0}, core.Type{At: t0}) // typing starts on i
	return h
}

func TestHubGolden(t *testing.T) {
	now := t0.Add(time.Minute)
	h := hubFixture()
	list := hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft})
	ending := hubStep(h, core.StopTyping{At: t0}, core.AskEnd{At: t0})
	helped := hubStep(h, core.ToggleHelp{At: t0})
	empty := hubStep(h, core.FocusIndex{At: t0, Index: 2})
	for _, c := range []struct {
		name string
		h    core.Hub
	}{{"conversation", h}, {"list", list}, {"ending", ending}, {"help", helped}, {"no_conversation", empty}} {
		for _, w := range []int{79, 99} {
			t.Run(fmt.Sprintf("%s_%d", c.name, w), func(t *testing.T) {
				f := HubView(c.h, strings.Repeat(" ", HubInputWidth(c.h, w)), "ctrl+j for a new line", now, w, 24)
				requireGolden(t, f.Content)
			})
		}
	}
}

// The frame always has exactly the rows asked for, none wider than the
// width, at any size and in any view.
func TestHubFrameFits(t *testing.T) {
	h := hubFixture()
	views := map[string]core.Hub{
		"conversation": h,
		"list":         hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}),
		"request":      hubStep(h, core.FocusIndex{At: t0, Index: 1}),
		"ending":       hubStep(h, core.StopTyping{At: t0}, core.AskEnd{At: t0}),
		"help":         hubStep(h, core.ToggleHelp{At: t0}),
		"none":         hubStep(h, core.FocusIndex{At: t0, Index: 2}),
		"fresh":        core.NewHub(""),
	}
	for name, v := range views {
		for _, w := range []int{1, 8, 20, 40, 71, 72, 99, 160} {
			for _, rows := range []int{2, 5, 10, 24} {
				f := HubView(v, "", "hint", t0, w, rows)
				lines := strings.Split(f.Content, "\n")
				if len(lines) != rows {
					t.Errorf("%s %dx%d: %d rows", name, w, rows, len(lines))
				}
				for i, l := range lines {
					if got := Width(l); got > w {
						t.Errorf("%s %dx%d: row %d is %d wide: %q", name, w, rows, i, got, l)
					}
				}
			}
		}
	}
}

func TestHubMarksStandOut(t *testing.T) {
	h := hubFixture()
	f := HubView(h, "", "", t0, 100, 14).Content
	plain := ansi.Strip(f)
	for _, want := range []string{"●", "▶", "…", "~"} {
		if !strings.Contains(plain, want) {
			t.Errorf("sidebar lacks %q:\n%s", want, plain)
		}
	}
	for _, not := range []string{"?1", "!2"} {
		if strings.Contains(plain, not) {
			t.Errorf("sidebar has the old mark %q:\n%s", not, plain)
		}
	}
}

func TestHubQueuedTurnIsSaid(t *testing.T) {
	h := hubStep(hubFixture(), core.FocusIndex{At: t0, Index: 1}, core.StopTyping{At: t0})
	f := ansi.Strip(HubView(h, "", "", t0, 100, 24).Content)
	if !strings.Contains(f, "waiting for the role's scheduled work") {
		t.Errorf("the queued turn is not said:\n%s", f)
	}
	// The list marks it beside the role, as the list of keys explains.
	list := ansi.Strip(HubView(hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}), "", "", t0, 100, 24).Content)
	marked := false
	for _, l := range strings.Split(list, "\n") {
		marked = marked || strings.Contains(l, "Mail") && strings.Contains(l, "…")
	}
	if !marked {
		t.Errorf("the list does not mark it:\n%s", list)
	}
}

// Hostile role names are shown with their controls made harmless.
func TestHubRoleTitlesAreSanitized(t *testing.T) {
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0},
		core.RosterUpdate{At: t0, Roles: []core.Role{{ID: "x", Title: "bad\x1b[31m\x07\nname"}}})
	f := HubView(h, "", "", t0, 100, 8).Content
	if strings.Contains(f, "\x1b[31m") || strings.Contains(f, "\x07") {
		t.Errorf("escape got through: %q", f)
	}
}

// A conversation can be on screen before the roster has come: --open
// attaches at once.
func TestHubDrawsAConversationBeforeTheRoster(t *testing.T) {
	h := hubStep(core.NewHub("dev"), core.HubConnected{At: t0}, core.Attached{At: t0, Role: "dev", Session: "s1"},
		core.Routed{Session: "s1", Event: core.TextChunk{At: t0, Text: "early"}})
	for _, w := range []int{79, 100} {
		if f := HubView(h, "", "", t0, w, 24).Content; !strings.Contains(ansi.Strip(f), "early") {
			t.Errorf("%d wide:\n%s", w, f)
		}
	}
}

// parityState holds one of every kind of entry, a contaminated session
// and a display in the workspace pane.
func parityState() core.State {
	return core.State{
		Phase: core.Idle, Shared: true, Transcript: core.Transcript{Open: true},
		Labels: core.Labels{Private: true, Contaminated: true},
		Entries: []core.Entry{
			{Kind: core.Banner, Title: "Clerk", Text: "relay 1 · model", Final: true},
			{Kind: core.User, Text: "Find venues near https://example.com/x", Final: true},
			{Kind: core.Thought, Text: "thinking about halls", Final: true},
			{Kind: core.Tool, Calls: []core.Call{{ID: "1", Name: "search", Status: core.OK}, {ID: "2", Name: "fetch", Status: core.Failed, Output: "timed out"}}, Final: true},
			{Kind: core.Agent, Text: "Found **three** at https://example.com/hall", Final: true, Defang: true},
			{Kind: core.Note, Text: "! rate limited", Detail: "retrying", Final: true},
			{Kind: core.Note, Text: "[max tokens]", Final: true},
		},
		Pane: core.Pane{Local: []core.Item{{CallID: "1", Title: "Venues near the hall", Text: "body",
			Labels: core.Labels{Contaminated: true}}}},
	}
}

// parityApp is the connection's state for the hub the tests build.
var parityApp = core.App{Live: true}

func hubOf(st core.State) core.Hub {
	return core.Hub{App: parityApp, Connected: true, Focus: "clerk", RosterLoaded: true,
		Roles: []core.Role{{ID: "clerk", Title: "Clerk"}},
		Convs: []core.Conv{{Role: "clerk", Session: "s", Attached: true, State: st}}}
}

// The conversation in hub mode shows every line of text the inline view
// prints for the same entries, at the same width.
func TestHubConversationShowsWhatTheInlineViewShows(t *testing.T) {
	st := parityState()
	for _, w := range []int{79, 120} {
		// The inline view at the width the hub gives the conversation in
		// its panel.
		cw, _ := hubColumns(hubOf(st), w)
		inline := Entries(nil, st.Entries, framed(cw), t0)
		got := ansi.Strip(HubView(hubOf(st), "", "", t0, w, 80).Content)
		for _, l := range inline {
			l = strings.TrimSpace(ansi.Strip(l))
			if l == "" || strings.Trim(l, "╭╮╰╯─│ ") == "" { // blank rows and box edges are chrome
				continue
			}
			if !strings.Contains(got, l) {
				t.Errorf("%d wide: the inline view prints %q, the hub view does not:\n%s", w, l, got)
			}
		}
	}
}

// What a tool showed is listed under the latest reply in the conversation,
// at any width, with its untrusted mark: there is no pane beside it.
func TestHubShowsTheDisplayUnderTheReply(t *testing.T) {
	st := parityState()
	st.Entries = st.Entries[:5]
	for _, w := range []int{99, 159} {
		hub := ansi.Strip(HubView(hubOf(st), "", "", t0, w, 50).Content)
		for _, want := range []string{"Venues near the hall", "from outside"} {
			if !strings.Contains(hub, want) {
				t.Errorf("%d wide: the hub view lacks %q:\n%s", w, want, hub)
			}
		}
	}
}

// The conversation's text is defanged once the session has seen outside
// text, but nothing on the screen names the label.
func TestHubDefangsWithoutNamingTheLabel(t *testing.T) {
	got := ansi.Strip(HubView(hubOf(parityState()), "", "", t0, 60, 40).Content)
	if !strings.Contains(got, "hxxps://") {
		t.Errorf("no defanged link:\n%s", got)
	}
	for _, not := range []string{"[private]", "contaminated"} {
		if strings.Contains(got, not) {
			t.Errorf("names %q:\n%s", not, got)
		}
	}
}

// The text area is the inside of the box that is drawn, in every layout.
func TestHubInputWidthIsTheBoxDrawn(t *testing.T) {
	h := hubFixture()
	for _, w := range []int{30, 60, 71, 72, 99, 150, 158, 159, 200} {
		iw := HubInputWidth(h, w)
		// The text area draws its own prompt mark, two columns, first.
		line := strings.Repeat("x", iw-2)
		got := ansi.Strip(HubView(h, "› "+line, "", t0, w, 20).Content)
		if !strings.Contains(got, line) {
			t.Errorf("%d wide: a %d wide input line is cut:\n%s", w, iw, got)
		}
		// And no wider than the box: one more would be cut.
		if strings.Contains(got, line+"x") {
			t.Errorf("%d wide: the box is wider than the text area (%d)", w, iw)
		}
	}
}

// The list scrolls to keep the selected role in sight, on the narrow list
// screen and in the sidebar.
func TestHubListScrollsToTheSelectedRole(t *testing.T) {
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0}, core.RosterUpdate{At: t0, Roles: rosterFixture()})
	for i := 0; i < 3; i++ {
		h = hubStep(h, core.ListMove{At: t0, Delta: 1})
	}
	narrow := ansi.Strip(HubView(h, "", "", t0, 39, 7).Content)
	if !strings.Contains(narrow, "News") || strings.Contains(narrow, "Dev") {
		t.Errorf("narrow list at 39x7 with the cursor on News:\n%s", narrow)
	}
	if n := len(strings.Split(narrow, "\n")); n != 7 {
		t.Errorf("%d rows", n)
	}
	// Back at the first, the first shows.
	h = hubStep(h, core.ListMove{At: t0, Delta: -3}) // up to Dev: the list stops at its ends
	if top := ansi.Strip(HubView(h, "", "", t0, 39, 7).Content); !strings.Contains(top, "Dev") {
		t.Errorf("back at Dev, but:\n%s", top)
	}
	// The sidebar, with the conversation in focus on the last role.
	f := hubStep(core.NewHub("news"), core.HubConnected{At: t0}, core.RosterUpdate{At: t0, Roles: rosterFixture()})
	side := ansi.Strip(HubView(f, "", "", t0, 100, 5).Content)
	if !strings.Contains(side, "› News") && !strings.Contains(side, "News") {
		t.Errorf("the sidebar at 100x5 lost the role in focus:\n%s", side)
	}
	if strings.Contains(strings.Split(side, "\n")[1], "Dev") {
		t.Errorf("the sidebar did not scroll:\n%s", side)
	}
}

// --- Independent review

// When relay is not running as a service the view says so all the time,
// in every layout.
func TestHubSaysWhenConversationsEndWithTheClient(t *testing.T) {
	h := hubStep(hubFixture(), core.HubConnected{At: t0, KeepsKnown: true, Keeps: false})
	for _, v := range []struct {
		name string
		h    core.Hub
		w    int
	}{{"conversation", h, 100}, {"narrowest conversation", h, 79}, {"narrowest list", hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}), 79},
		{"list", hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}), 100}} {
		got := ansi.Strip(HubView(v.h, "", "", t0, v.w, 24).Content)
		if !strings.Contains(strings.Join(strings.Fields(got), " "), "Chats end when you close this") {
			t.Errorf("%s:\n%s", v.name, got)
		}
	}
	// With the service, or when relay did not say, nothing.
	for _, ok := range []core.Hub{hubStep(hubFixture(), core.HubConnected{At: t0, KeepsKnown: true, Keeps: true}), hubFixture()} {
		if got := ansi.Strip(HubView(ok, "", "", t0, 100, 20).Content); strings.Contains(got, "Chats end") {
			t.Errorf("a note when there should be none:\n%s", got)
		}
	}
}

// A replay relay cut says so at the top, in the client's words and set
// apart from the agent's text.
func TestHubTruncatedReplayIsSaidAtTheTop(t *testing.T) {
	h := hubStep(hubFixture(), core.Replayed{At: t0, Session: "s1", Truncated: true})
	got := ansi.Strip(HubView(h, "", "", t0, 80, 20).Content)
	i, j := strings.Index(got, "earlier history is not shown"), strings.Index(got, "What is on today?")
	if i < 0 || j < 0 || i > j {
		t.Errorf("the notice is not above the history:\n%s", got)
	}
	if plain := ansi.Strip(HubView(hubStep(hubFixture(), core.Replayed{At: t0, Session: "s1"}), "", "", t0, 80, 20).Content); strings.Contains(plain, "not shown") {
		t.Errorf("a notice for a whole replay:\n%s", plain)
	}
	if styledLine := HubView(h, "", "", t0, 80, 20).Content; !strings.Contains(styledLine, "\x1b[0;2;3m— relay:") {
		t.Errorf("not styled as relay's own line: %q", styledLine)
	}
}

// The cursor goes where the input's first character is drawn, in a panel
// or not, with the pane beside the conversation or not. The input starts
// with the text area's own prompt mark, two columns.
func TestHubCursorIsOnTheInput(t *testing.T) {
	h := hubFixture()
	for _, w := range []int{30, 71, 72, 99, 150, 160, 200} {
		for _, rows := range []int{12, 24} {
			f := HubView(h, "› Q", "", t0, w, rows)
			if !f.Cursor {
				t.Fatalf("%dx%d: no cursor", w, rows)
			}
			lines := strings.Split(ansi.Strip(f.Content), "\n")
			row := []rune(lines[f.InputY])
			if f.InputX+2 >= len(row) || row[f.InputX+2] != 'Q' || row[f.InputX] != '›' {
				t.Errorf("%dx%d: cursor at %d,%d is not on the input: %q", w, rows, f.InputX, f.InputY, lines[f.InputY])
			}
		}
	}
}

// The board is a page: with no conversation open it opens from the pages
// box and fills the main area, at any width.
func TestHubShowsTheBoardPageWithNoConversation(t *testing.T) {
	var ids []int64
	for _, c := range weekBoard() {
		ids = append(ids, c.ID)
	}
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0, Agent: "relay"},
		core.RosterUpdate{At: t0, Roles: rosterFixture()},
		core.CardsLoaded{At: t0, Rev: 15, Cards: weekBoard(), Pages: []core.Page{
			{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}, Cards: ids}}})
	if len(h.Convs) != 0 {
		t.Fatalf("%d conversations", len(h.Convs))
	}
	open := hubStep(h, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentDown},
		core.FocusStep{At: t0, Intent: core.IntentEnter}, core.ListOpen{At: t0}, core.PaneKey{At: t0, Action: core.PaneDown})
	for _, w := range []int{60, 100, 170} {
		got := ansi.Strip(HubView(open, "", "", t0, w, 40).Content)
		for _, want := range []string{"Trip prep"} {
			if !strings.Contains(got, want) {
				t.Errorf("%d wide: the board lacks %q:\n%s", w, want, got)
			}
		}
	}
}

// With no role in focus the conversation's panel has no title, and its
// top border runs unbroken rather than around an empty name.
func TestHubPanelWithNoRoleHasNoEmptyTitle(t *testing.T) {
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0}, core.RosterUpdate{At: t0, Roles: rosterFixture()})
	top := strings.Split(ansi.Strip(HubView(h, "", "", t0, 120, 20).Content), "\n")[1]
	if strings.Contains(top, "╭─  ") || strings.Contains(top, "┏━  ") || topCorners(top) != 2 {
		t.Fatalf("top border %q", top)
	}
}

// Role titles come from the config but are still shown safely: controls
// and invisible characters are made visible, in every layout.
func TestHubRoleTitlesAreShownSafely(t *testing.T) {
	title := "Evil ‮​\x1b[31m end"
	roles := []core.Role{{ID: "evil", Title: title}}
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0}, core.RosterUpdate{At: t0, Roles: roles})
	check := func(name, got string) {
		t.Helper()
		if strings.Contains(got, "‮") || strings.Contains(got, "​") || strings.Contains(got, "\x1b[31m") {
			t.Errorf("%s: an invisible or control character got through: %q", name, got)
		}
	}
	check("sidebar", HubView(hubStep(h, core.ListOpen{At: t0}), "", "", t0, 140, 10).Content)
	check("list", HubView(h, "", "", t0, 121, 10).Content)
	check("narrow list", HubView(h, "", "", t0, 60, 10).Content)
	check("header", HubView(hubStep(h, core.FocusIndex{At: t0, Index: 0}), "", "", t0, 140, 10).Content)
	// A role the roster does not know is the command line's word.
	h2 := hubStep(core.NewHub("https://x.test/‮"), core.HubConnected{At: t0})
	if g := HubView(h2, "", "", t0, 100, 8).Content; strings.Contains(g, "https://x.test") || strings.Contains(g, "‮") {
		t.Errorf("an unlisted name: %q", g)
	}
}

// relay sends a title ready to show (relay#120), so its escapes are shown
// as sent, never doubled, and a link relay broke stays broken.
func TestHubRoleTitleRelaySentIsShownAsSent(t *testing.T) {
	sent := `Help\u{200b}er \\ hxxps://evil[.]test/?d=CANARY`
	if got := roleName(core.Role{ID: "helper", Title: sent}); got != sent {
		t.Fatalf("roleName(%q) = %q", sent, got)
	}
	if got := roleName(core.Role{ID: "helper", Title: "a\nb https://evil.test/x"}); strings.Contains(got, "\n") || strings.Contains(got, "evil.test") {
		t.Fatalf("a newline or a whole link got through: %q", got)
	}
}

// Nothing on the dashboard speaks of labels, holds, trust or approvals,
// whatever the session has seen: Kira is told where a thing came from,
// not how it was marked.
func TestTheDashboardNeverNamesALabelOrAGate(t *testing.T) {
	h := hubFixture()
	h, _ = core.ReduceHub(h, core.Routed{Session: "s1", Event: core.LabelsSeen{At: t0, Labels: core.Labels{Private: true, Contaminated: true}}})
	views := map[string]core.Hub{
		"conversation": h,
		"list":         hubStep(h, core.StopTyping{At: t0}, core.FocusStep{At: t0, Intent: core.IntentBack}, core.FocusStep{At: t0, Intent: core.IntentLeft}),
		"help":         hubStep(h, core.ToggleHelp{At: t0}),
	}
	for name, hv := range views {
		for _, w := range []int{39, 99, 160} {
			plain := strings.ToLower(ansi.Strip(HubView(hv, "", "", t0, w, 24).Content))
			for _, word := range []string{"contaminated", "untrusted", "private", "trust", "approv", "held", "permission"} {
				if strings.Contains(plain, word) {
					t.Errorf("%s at %d: %q on the screen:\n%s", name, w, word, plain)
				}
			}
		}
	}
}

// With no conversation yet and the keys typing, the status line keeps its
// way out (esc) at the least terminal width.
func TestNoConversationStatusKeepsEscAtTheLeastWidth(t *testing.T) {
	h := hubStep(core.NewHub(""), core.HubConnected{At: t0, Agent: "relay"},
		core.RosterUpdate{At: t0, Roles: rosterFixture()}, core.FocusIndex{At: t0, Index: 2}, core.Type{At: t0})
	for _, w := range []int{79, 100} {
		out := ansi.Strip(HubView(h, "", "", t0, w, 24).Content)
		var line string
		for _, l := range strings.Split(out, "\n") {
			if strings.Contains(l, "no conversation") {
				line = l
			}
		}
		if line == "" {
			t.Fatalf("no status line at %d:\n%s", w, out)
		}
		if !strings.Contains(line, "esc") {
			t.Errorf("width %d: %q lacks the esc hint", w, line)
		}
	}
}

// The main role leads the sidebar, marked with ◆ and a line saying it
// leads the others; the rest sit under a "helpers" rule, each with
// the reach relay gave it. All of it is relay's data: the order, which
// role is main, and the reach.
func TestTheMainRoleLeadsTheSidebarAndHelpersShowTheirReach(t *testing.T) {
	h := hubStep(hubFixture(), core.RosterUpdate{At: t0, Roles: []core.Role{
		{ID: "steward", Title: "Steward", Main: true, Reach: "house"},
		{ID: "scout", Title: "Scout", Reach: "web"},
		{ID: "books", Title: "Books", Reach: "house"},
	}})
	plain := ansi.Strip(HubView(h, "", "", t0, 120, 30).Content)
	var side []string
	for _, l := range strings.Split(plain, "\n")[1:] {
		side = append(side, string([]rune(l)[:SidebarWidth(120)]))
	}
	joined := strings.Join(side, "\n")
	at := func(s string) int { return strings.Index(joined, s) }
	for _, want := range []string{"◆ Steward", "leads the others", "── helpers", "Scout", "web", "Books", "private"} {
		if at(want) < 0 {
			t.Fatalf("%q missing from the sidebar:\n%s", want, joined)
		}
	}
	if !(at("◆ Steward") < at("leads the others") && at("leads the others") < at("── helpers") && at("── helpers") < at("Scout")) {
		t.Errorf("the main role does not lead, set apart from the helpers:\n%s", joined)
	}
	if strings.Count(joined, "◆") != 1 {
		t.Errorf("more than one role is marked main:\n%s", joined)
	}
}
