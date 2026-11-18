package core

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// Pages: relay's arrangement of the app. The list holds the roles and
// then the pages; a page opens in the main area with the pane's keys, and
// is named by relay's id for as long as it is open.

func page(id, title string, cards ...int64) Page {
	return Page{ID: id, Kind: PagePage, Title: CardText{Text: title}, Cards: cards}
}

func boardPage(cards ...int64) Page {
	return Page{ID: "board", Kind: PageBoard, Title: CardText{Text: "Board"}, Cards: cards}
}

// pagesHub is a hub with Dev (a live conversation) and Mail, the board
// loaded with two checklists and a surface placed on the page Grants, and
// the list holding the keys.
func pagesHub(t interface {
	Helper()
	Fatal(...any)
}) Hub {
	t.Helper()
	grants := surfaceCard(t, 40, 40, box{"/a", "Sent", false})
	h, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: []Card{checklist(10, 10), grants, checklist(30, 30)},
			Pages: []Page{boardPage(10, 30), page("page-41", "Grants", 40)}})
	return h
}

func TestTheListHoldsTheRolesThenThePages(t *testing.T) {
	h := pagesHub(t)
	var got []string
	for _, r := range h.ListRows() {
		got = append(got, r.ID)
	}
	if want := []string{"dev", "mail", "board", "page-41"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	// Down stops at the last role; it does not land on a page. Tab goes
	// to the pages, down stops at the last of them, and tab comes back.
	h, _ = apply(t, h, ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: 1})
	if h.CursorPage != "" || h.Cursor != "mail" {
		t.Fatalf("down past the last role: %q/%q", h.Cursor, h.CursorPage)
	}
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter})
	if h.CursorPage != "board" {
		t.Fatalf("tab: %q/%q", h.Cursor, h.CursorPage)
	}
	h, _ = apply(t, h, ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: 1})
	if h.CursorPage != "page-41" {
		t.Fatalf("down past the last page: %q/%q", h.Cursor, h.CursorPage)
	}
	h, _ = apply(t, h, ListMove{At: t0, Delta: -1}, ListMove{At: t0, Delta: -1}, ListMove{At: t0, Delta: -1})
	if h.CursorPage != "board" {
		t.Fatalf("up past the first page: %q/%q", h.Cursor, h.CursorPage)
	}
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentBack}, FocusStep{At: t0, Intent: IntentUp}, FocusStep{At: t0, Intent: IntentEnter})
	if h.CursorPage != "" || h.Cursor != "mail" {
		t.Fatalf("up to the roles: %q/%q", h.Cursor, h.CursorPage)
	}
}

func TestNoBoardMeansNoPages(t *testing.T) {
	h, _ := apply(t, NewHub(""), HubConnected{At: t0}, RosterUpdate{At: t0, Roles: []Role{role("dev", "")}},
		CardsLoaded{At: t0, Unavailable: true})
	if rows := h.ListRows(); len(rows) != 1 || rows[0].Page {
		t.Fatalf("rows %v", rows)
	}
}

func TestEnterOnAPageOpensItWithTheKeys(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0})
	b := h.App.Board
	if b.Page != "page-41" || !h.App.PaneFocus || h.List || !b.Detail || b.SelID != 40 || b.Line != 0 {
		t.Fatalf("page %q, pane %v, list %v, detail %v, sel %d", b.Page, h.App.PaneFocus, h.List, b.Detail, b.SelID)
	}
	if s := HubSurface(h); s.Column != ColumnPane || s.Kind != SurfacePane {
		t.Fatalf("surface %+v", s)
	}
}

func TestEscLeavesAPageWhole(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0}, PaneKey{At: t0, Action: PaneEsc})
	b := h.App.Board
	// The keys are out of the page, which stays open beside the sidebar.
	if b.Page != "page-41" || h.App.PaneFocus || !b.Detail {
		t.Fatalf("page %q, pane %v, detail %v", b.Page, h.App.PaneFocus, b.Detail)
	}
}

// Opening a role from the sidebar takes the main area: the page closes.
func TestOpeningARoleClosesThePage(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0}, FocusIndex{At: t0, Index: 0})
	if h.App.Board.Page != "" || h.App.Board.Detail || h.Focus != "dev" {
		t.Fatalf("list %v, cursor %q, page %q, detail %v", h.List, h.CursorPage, h.App.Board.Page, h.App.Board.Detail)
	}
}

func TestTheBoardPageListsOnlyCardsOnNoPage(t *testing.T) {
	h := pagesHub(t)
	if got := len(h.App.Board.Shown(PageBoard)); got != 2 {
		t.Fatalf("listed %d", got)
	}
	// j and k on the board's list skip the card on Grants.
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListOpen{At: t0})
	if h.App.Board.Page != "board" || h.App.Board.Detail {
		t.Fatalf("page %q, detail %v", h.App.Board.Page, h.App.Board.Detail)
	}
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneDown})
	if h.App.Board.SelID != 30 {
		t.Fatalf("selected %d, want 30", h.App.Board.SelID)
	}
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneUp}, PaneKey{At: t0, Action: PaneUp}, PaneKey{At: t0, Action: PaneUp})
	if h.App.Board.SelID != 10 {
		t.Fatalf("selected %d, want 10", h.App.Board.SelID)
	}
}

func TestTheBoardPageStartsOnAListedCard(t *testing.T) {
	h := pagesHub(t)
	// The card on Grants was the one selected.
	h.App.Board.SelID = 40
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListOpen{At: t0})
	if h.App.Board.SelID != 10 {
		t.Fatalf("selected %d, want 10", h.App.Board.SelID)
	}
}

func TestAPageStaysOpenWhenPagesAreReordered(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0})
	// relay sends a new page first: the open one is now at another index,
	// and the key still names it by id.
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 101, HasPages: true, Pages: []Page{boardPage(10, 30), page("page-50", "Trips", 41), page("page-41", "Grants", 40)}})
	if h.App.Board.Page != "page-41" || !h.App.PaneFocus || h.App.Board.OpenPage().Title.Text != "Grants" {
		t.Fatalf("page %q, pane %v", h.App.Board.Page, h.App.PaneFocus)
	}
}

func TestAPageRelayRemovesClosesWhereItWasOpen(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0})
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 101, HasPages: true, Pages: []Page{boardPage(10, 30, 40)}})
	b := h.App.Board
	if b.Page != "" || h.App.PaneFocus || b.Detail {
		t.Fatalf("page %q, pane %v, detail %v", b.Page, h.App.PaneFocus, b.Detail)
	}
}

func TestANotificationWithoutPagesKeepsThem(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 101, Cards: []Card{checklist(10, 101, true)}})
	if len(h.App.Board.Pages) != 2 {
		t.Fatalf("pages %v", h.App.Board.Pages)
	}
}

func TestPickingARoleLeavesThePage(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0}, FocusIndex{At: t0, Index: 0})
	if h.App.Board.Page != "" || h.App.PaneFocus || h.Focus != "dev" {
		t.Fatalf("page %q, pane %v, focus %q", h.App.Board.Page, h.App.PaneFocus, h.Focus)
	}
}

// Whatever the operator does and whatever relay sends, an open page is
// one relay lists and the pane has the keys, and the board's list never
// holds a card on a page.
func TestAnOpenPageIsAlwaysListedAndHasTheKeys(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := pagesHub(rt)
		h, _ = ReduceHub(h, KeyPressed{At: t0})
		cards := []Card{checklist(10, 10), surfaceCard(rt, 40, 40, box{"/a", "Sent", false}), checklist(30, 30), checklist(41, 41)}
		arrangements := [][]Page{
			{boardPage(10, 30), page("page-41", "Grants", 40)},
			{boardPage(10, 30, 40)},
			{boardPage(10), page("page-50", "Trips", 30), page("page-41", "Grants", 40)},
			{boardPage(10, 30), page("page-41", "Grants", 40), page("page-50", "Trips", 41)},
			{boardPage(10, 30, 40), page("page-41", "Grants", 41)},
		}
		for step := range rapid.IntRange(1, 60).Draw(rt, "steps") {
			var e Event
			switch rapid.IntRange(0, 5).Draw(rt, "kind") {
			case 0:
				e = CardsChanged{At: t0, Rev: int64(200 + step), HasPages: true, Pages: rapid.SampledFrom(arrangements).Draw(rt, "pages")}
			case 1:
				e = CardsChanged{At: t0, Rev: int64(200 + step), Cards: []Card{rapid.SampledFrom(cards).Draw(rt, "card")}}
			case 2:
				e = ListMove{At: t0, Delta: rapid.SampledFrom([]int{-1, 1}).Draw(rt, "delta")}
			case 3:
				e = ListOpen{At: t0}
			default:
				h, _ = ReduceHub(h, KeyPressed{At: t0})
				e = genOperator(rt, t0)
			}
			h, _ = ReduceHub(h, e)
			b := h.App.Board
			if b.Page != "" && (b.OpenPage() == nil || !h.App.PaneFocus) {
				rt.Fatalf("step %d after %T: page %q open, listed %v, pane %v", step, e, b.Page, b.OpenPage() != nil, h.App.PaneFocus)
			}
			// the card the pane draws and the keys act on is one the operator sees
			if c, i := BoardCard(b); i >= 0 {
				pool := b.Shown(PageBoard)
				if pg := b.OpenPage(); pg != nil {
					pool = b.Shown(pg.ID)
				}
				if !slices.ContainsFunc(pool, func(x Card) bool { return x.ID == c.ID }) {
					rt.Fatalf("step %d after %T: BoardCard %d is not shown (page %q)", step, e, c.ID, b.Page)
				}
			}
			// an open page's card is the selection, and the keys act on it
			if pg := b.OpenPage(); pg != nil && pg.Kind == PagePage && len(b.Shown(pg.ID)) > 0 {
				if !slices.ContainsFunc(b.Shown(pg.ID), func(x Card) bool { return x.ID == b.SelID }) {
					rt.Fatalf("step %d after %T: page %q is open and SelID %d is not on it", step, e, b.Page, b.SelID)
				}
				if c, _ := BoardCard(b); c.ID != b.SelID {
					rt.Fatalf("step %d after %T: BoardCard %d is not SelID %d", step, e, c.ID, b.SelID)
				}
			}
			// the board lists no card that a page holds
			for _, c := range b.Shown(PageBoard) {
				for _, pg := range b.Pages {
					if pg.Kind == PagePage && slices.Contains(pg.Cards, c.ID) {
						rt.Fatalf("board card %d is on page %q", c.ID, pg.ID)
					}
				}
			}
			if h.CursorPage != "" && h.List && b.PageByID(h.CursorPage) == nil {
				rt.Fatalf("step %d after %T: the list's cursor is on page %q, which is not listed", step, e, h.CursorPage)
			}
		}
	})
}

// After leaving a page, the keys act on a card the board lists, never on
// the one that was on the page.
func TestLeavingAPageLeavesTheBoardOnABoardCard(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0})
	if h.App.Board.Page != "page-41" {
		t.Fatalf("page %q", h.App.Board.Page)
	}
	h, _ = apply(t, h, FocusIndex{At: t0, Index: 0})
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListOpen{At: t0})
	b := h.App.Board
	if c, i := BoardCard(b); i < 0 || !b.onBoard(c.ID) {
		t.Fatalf("selected %d (index %d) is on a page", c.ID, i)
	}
}

// A change to a card on a page does not bring the board up.
func TestAChangeToAPlacedCardDoesNotSelectItOnTheBoard(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 101, Cards: []Card{surfaceCard(t, 40, 101, box{"/a", "Sent", true})}})
	if c, i := BoardCard(h.App.Board); i < 0 || !h.App.Board.onBoard(c.ID) {
		t.Fatalf("selected %d (index %d)", c.ID, i)
	}
}

// relay puts another card on the page that is open, in one notification
// with the card it replaces.
func TestAnOpenPageFollowsItsCardWhenRelayPutsAnotherOnIt(t *testing.T) {
	h := pagesHub(t)
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: 1}, ListOpen{At: t0})
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 102, HasPages: true,
		Cards: []Card{checklist(41, 102)},
		Pages: []Page{boardPage(10, 30, 40), page("page-41", "Grants", 41)}})
	b := h.App.Board
	if c, i := BoardCard(b); i < 0 || c.ID != 41 || b.SelID != 41 {
		t.Fatalf("BoardCard %d (index %d), SelID %d", c.ID, i, b.SelID)
	}
}

// A card on a page does not raise the board's count, in the status
// line's hint or in the pane's head.
func TestAPlacedCardDoesNotRaiseTheBoardCount(t *testing.T) {
	h := pagesHub(t)
	if got := len(h.App.Board.Shown(PageBoard)); got != 2 {
		t.Fatalf("the board holds %d, want 2 (10 and 30; 40 is on Grants)", got)
	}
	l := Status(h.App, State{}, t0)
	if l.PaneView != "board" || l.PaneItems != 2 {
		t.Fatalf("status says %s %d, want board 2", l.PaneView, l.PaneItems)
	}
	// every card on a page: the board is empty, and says so
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 103, HasPages: true,
		Pages: []Page{boardPage(), page("page-41", "Grants", 40), page("page-42", "Trips", 10), page("page-43", "More", 30)}})
	if l := Status(h.App, State{}, t0); l.PaneItems != 0 {
		t.Fatalf("status counts %d on an empty board", l.PaneItems)
	}
}
