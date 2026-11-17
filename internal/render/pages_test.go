package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

// pagesHubFixture is the hub fixture with the board loaded: a checklist
// on the board and a surface card on the page Grants.
func pagesHubFixture(t testing.TB, title string) core.Hub {
	t.Helper()
	grants, _ := surfaceCard(t, "checklist", 41)
	grants.Title = core.CardText{Text: "Grant applications"}
	list := core.Card{ID: 10, Kind: core.CardChecklist, Status: core.CardActive, Rev: 10, Title: core.CardText{Text: "On the board"},
		Items: []core.CardElem{{ID: 1, CardText: core.CardText{Text: "Ring the bank"}}}}
	return hubStep(hubFixture(), core.CardsLoaded{At: t0, Rev: 100, Cards: []core.Card{list, grants}, Pages: []core.Page{
		{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}, Cards: []int64{10}},
		{ID: "page-40", Kind: core.PagePage, Title: core.CardText{Text: title}, Cards: []int64{41}},
	}})
}

func openGrants(h core.Hub) core.Hub {
	return hubStep(h, core.StopTyping{At: t0}, core.Move{At: t0, Delta: -1}, core.ListMove{At: t0, Delta: -1}, core.ListOpen{At: t0})
}

func TestThePagesAreListedInTheSidebar(t *testing.T) {
	h := pagesHubFixture(t, "Grants")
	for _, w := range []int{80, 99, 160} {
		plain := ansi.Strip(HubView(h, "", "", t0, w, 24).Content)
		for _, want := range []string{"Roles", "Pages", "Board", "Grants"} {
			if !strings.Contains(plain, want) {
				t.Errorf("width %d lacks %q:\n%s", w, want, plain)
			}
		}
	}
}

func TestAnOpenPageFillsTheMainAreaWithItsSurface(t *testing.T) {
	h := openGrants(pagesHubFixture(t, "Grants"))
	if h.App.Board.OpenPage() == nil {
		t.Fatal("the page did not open")
	}
	for _, w := range []int{80, 99, 160} {
		f := HubView(h, "", "", t0, w, 24)
		plain := ansi.Strip(f.Content)
		lines := strings.Split(plain, "\n")
		if len(lines) != 24 {
			t.Fatalf("width %d: %d rows", w, len(lines))
		}
		for i, l := range lines {
			if Width(l) > w {
				t.Errorf("width %d row %d is %d wide", w, i, Width(l))
			}
		}
		if strings.Contains(plain, "Two meetings") {
			t.Errorf("width %d: the conversation is still drawn:\n%s", w, plain)
		}
		// One main panel from the sidebar to the edge: the page's name is
		// in its border, and no second panel is beside it.
		top := lines[1]
		if !strings.Contains(top, "Grants") || strings.Count(top, "╭") != 2 {
			t.Errorf("width %d: top border %q", w, top)
		}
		if f.Active != core.SurfacePane {
			t.Errorf("width %d: active %v", w, f.Active)
		}
	}
	// The surface's own text is there.
	if plain := ansi.Strip(HubView(h, "", "", t0, 100, 24).Content); !strings.Contains(plain, "Tent") && !strings.Contains(plain, "[") {
		t.Errorf("the surface is not drawn:\n%s", plain)
	}
}

func TestTheBoardPageDrawsTheBoardAtFullWidthWithoutPlacedCards(t *testing.T) {
	h := pagesHubFixture(t, "Grants")
	h = hubStep(h, core.StopTyping{At: t0}, core.Move{At: t0, Delta: -1}, core.ListMove{At: t0, Delta: -2}, core.ListOpen{At: t0})
	if pg := h.App.Board.OpenPage(); pg == nil || pg.Kind != core.PageBoard {
		t.Fatalf("page %+v", pg)
	}
	plain := ansi.Strip(HubView(h, "", "", t0, 100, 24).Content)
	if !strings.Contains(plain, "On the board") || strings.Contains(plain, "Grant applications") {
		t.Errorf("the board lists the wrong cards:\n%s", plain)
	}
}

func TestAPageTitleIsDefanged(t *testing.T) {
	h := pagesHubFixture(t, "Grants\x1b[31m\nhttps://evil.example/x")
	plain := HubView(h, "", "", t0, 100, 24).Content
	if strings.Contains(plain, "\x1b[31m") || strings.Contains(ansi.Strip(plain), "https://evil.example") {
		t.Errorf("a page title got through:\n%s", plain)
	}
}

// The frame fits at every size and in every view with pages in the
// sidebar and a page open, as it does without.
func TestPagesFitTheFrame(t *testing.T) {
	views := map[string]core.Hub{
		"sidebar": pagesHubFixture(t, "Grants"),
		"open":    openGrants(pagesHubFixture(t, "Grants")),
		"list":    hubStep(pagesHubFixture(t, "Grants"), core.StopTyping{At: t0}, core.Move{At: t0, Delta: -1}, core.ListMove{At: t0, Delta: -1}),
	}
	for name, v := range views {
		for _, w := range []int{1, 8, 20, 40, 71, 72, 80, 99, 160} {
			for _, rows := range []int{2, 5, 10, 24} {
				lines := strings.Split(HubView(v, "", "hint", t0, w, rows).Content, "\n")
				if len(lines) != rows {
					t.Errorf("%s %dx%d: %d rows", name, w, rows, len(lines))
				}
				for i, l := range lines {
					if got := Width(l); got > w {
						t.Errorf("%s %dx%d: row %d is %d wide", name, w, rows, i, got)
					}
				}
			}
		}
	}
}

// onePage is the hub with one card of any kind on a page of its own and
// the page open.
func onePage(t testing.TB, title string, c core.Card) core.Hub {
	t.Helper()
	h := hubStep(hubFixture(), core.CardsLoaded{At: t0, Rev: 100, Cards: []core.Card{c}, Pages: []core.Page{
		{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}},
		{ID: "page-40", Kind: core.PagePage, Title: core.CardText{Text: title}, Cards: []int64{c.ID}},
	}})
	return openGrants(h)
}

// A checklist or a note placed on a page is drawn there at full width, as
// the board would draw it, not only a surface.
func TestAPlacedChecklistOrNoteFillsThePage(t *testing.T) {
	list := core.Card{ID: 10, Kind: core.CardChecklist, Status: core.CardActive, Rev: 10, Title: core.CardText{Text: "Grant applications"},
		Items: []core.CardElem{{ID: 1, CardText: core.CardText{Text: "Ring the bank"}}, {ID: 2, CardText: core.CardText{Text: "Draft the budget"}}}}
	note := core.Card{ID: 11, Kind: core.CardNote, Status: core.CardActive, Rev: 11, Title: core.CardText{Text: "Reading"},
		Note: &core.CardText{Text: "Finish the long book by March"}}
	for name, c := range map[string]core.Card{"checklist": list, "note": note} {
		h := onePage(t, "Tracking", c)
		if h.App.Board.OpenPage() == nil {
			t.Fatalf("%s: the page did not open", name)
		}
		for _, w := range []int{80, 120} {
			plain := ansi.Strip(HubView(h, "", "", t0, w, 24).Content)
			want := "Ring the bank"
			if name == "note" {
				want = "Finish the long book"
			}
			if !strings.Contains(plain, want) || !strings.Contains(plain, "Tracking") {
				t.Errorf("%s at %d lacks %q or the page's name:\n%s", name, w, want, plain)
			}
			if strings.Contains(plain, "Two meetings") {
				t.Errorf("%s at %d: the conversation is still drawn", name, w)
			}
		}
	}
}

// The agent's [[card:N]] is drawn as a name, never as markup: the page's
// title when the card is on a page, else the card's own title.
func TestACardRefInAReplyIsDrawnAsItsName(t *testing.T) {
	h := pagesHubFixture(t, "Grants")
	h = hubStep(h, core.Routed{Session: "s1", Event: core.TextChunk{At: t0,
		Text: "\n\nI set up [[card:41]] and left [[card:10]] on the board; [[card:99]] is gone."}})
	plain := ansi.Strip(HubView(h, "", "", t0, 120, 30).Content)
	if strings.Contains(plain, "[[card") {
		t.Fatalf("raw card markup is drawn:\n%s", plain)
	}
	for _, want := range []string{"I set up Grants", "left On the board", "a card is gone"} {
		if !strings.Contains(plain, want) {
			t.Errorf("lacks %q:\n%s", want, plain)
		}
	}
}

// A page that appears while the client runs is marked new in the PAGES
// list until it is opened; the pages there from the start are not.
func TestANewPageIsMarkedUntilItIsOpened(t *testing.T) {
	h := pagesHubFixture(t, "Grants")
	plain := ansi.Strip(HubView(h, "", "", t0, 120, 24).Content)
	if strings.Contains(plain, "new") {
		t.Fatalf("a page that was there from the start is marked:\n%s", plain)
	}
	trips, _ := surfaceCard(t, "checklist", 51)
	h = hubStep(h, core.CardsChanged{At: t0, Rev: 101, HasPages: true, Cards: []core.Card{trips}, Pages: []core.Page{
		{ID: "board", Kind: core.PageBoard, Title: core.CardText{Text: "Board"}, Cards: []int64{10}},
		{ID: "page-40", Kind: core.PagePage, Title: core.CardText{Text: "Grants"}, Cards: []int64{41}},
		{ID: "page-50", Kind: core.PagePage, Title: core.CardText{Text: "Trips"}, Cards: []int64{51}},
	}})
	plain = ansi.Strip(HubView(h, "", "", t0, 120, 24).Content)
	if !strings.Contains(plain, "Trips new") || strings.Contains(plain, "Grants new") {
		t.Fatalf("only the new page is marked:\n%s", plain)
	}
	h = openGrants(h) // the last page, Trips
	plain = ansi.Strip(HubView(h, "", "", t0, 120, 24).Content)
	if strings.Contains(plain, "Trips new") {
		t.Fatalf("an opened page is still marked:\n%s", plain)
	}
}
