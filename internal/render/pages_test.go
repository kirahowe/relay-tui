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
