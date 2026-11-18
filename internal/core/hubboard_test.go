package core

import (
	"slices"
	"testing"
)

// The board in hub mode is the app's: one copy for the connection, there
// before any conversation opens.

// boardHub is a hub connection with the roster in and the board loaded,
// on the list, with no conversation attached: Dev has a live one in
// relay, Mail none.
func boardHub(t testing.TB, cards ...Card) Hub {
	t.Helper()
	if len(cards) == 0 {
		cards = []Card{checklist(10, 10, false, false), tracker(20, 20), checklist(30, 30)}
	}
	var ids []int64
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	h, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: cards, Pages: []Page{boardPage(ids...)}})
	return h
}

// openPage drives the keys, as a person would, to the pages box and opens
// page id: the keys are then inside it.
func openPage(t testing.TB, h Hub, id string) Hub {
	t.Helper()
	h, _ = apply(t, h, StopTyping{At: t0})
	for i := 0; i < len(Boxes) && h.Place().Box != BoxPages; i++ {
		h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentNext})
	}
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentEnter})
	for i := 0; i < 20 && h.CursorPage != id; i++ {
		h, _ = apply(t, h, ListMove{At: t0, Delta: 1})
	}
	h, _ = apply(t, h, ListOpen{At: t0})
	if h.App.Board.Page != id || !h.App.PaneFocus {
		t.Fatalf("page %q not open with the keys inside: %q pane %v", id, h.App.Board.Page, h.App.PaneFocus)
	}
	return h
}

// focusMail puts Mail in focus, a role with no conversation, and gives
// the pane the keys.
func focusMail(t testing.TB, h Hub) Hub {
	t.Helper()
	h, fx := apply(t, h, FocusIndex{At: t0, Index: 1})
	h = openPage(t, h, "board")
	if len(attachesIn(fx)) != 0 || h.Focused() != nil {
		t.Fatalf("focus %q, conversation %v, pane %v, effects %v", h.Focus, h.Focused(), h.App.PaneFocus, fx)
	}
	return h
}

// The bug: the board was asked for, and held, only by an attached
// conversation, so a client with no conversation open had none.
func TestHubAsksForTheBoardOnceConnectedWithNoConversation(t *testing.T) {
	h, fx := apply(t, NewHub(""), HubConnected{At: t0})
	if got := effectsOf[RequestCards](fx); len(got) != 1 || len(effectsOf[ForSession](fx)) != 0 {
		t.Fatalf("effects %v", fx)
	}
	h, fx = apply(t, h, RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: []Card{checklist(10, 10)}})
	if len(h.Convs) != 0 || !h.App.Board.Loaded || len(h.App.Board.cards) != 1 || h.App.Board.SelID != 10 {
		t.Fatalf("convs %d, board %+v", len(h.Convs), h.App.Board)
	}
	if len(effectsOf[RequestCards](fx)) != 0 {
		t.Fatalf("asked again: %v", fx)
	}
	// Attaching a conversation does not ask again: the board is not its.
	_, fx = apply(t, h, FocusIndex{At: t0, Index: 0}, Attached{At: t0, Role: "dev", Session: "s1"},
		Replayed{At: t0, Session: "s1"})
	if len(effectsOf[RequestCards](fx)) != 0 || slices.ContainsFunc(fx, func(f Effect) bool {
		fs, ok := f.(ForSession)
		_, cards := fs.Effect.(RequestCards)
		return ok && cards
	}) {
		t.Fatalf("a conversation asked for the board: %v", fx)
	}
}

func TestHubBoardIsTheSameWhicheverRoleIsInFocus(t *testing.T) {
	h := focusMail(t, boardHub(t))
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneEnter})
	want := h.App.Board
	if want.SelID != 30 || !want.Detail {
		t.Fatalf("selection %d, detail %v", want.SelID, want.Detail)
	}
	// Dev, with its conversation attached and talking, then back.
	h, _ = apply(t, h, FocusIndex{At: t0, Index: 0}, Attached{At: t0, Role: "dev", Session: "s1"},
		routed("s1", TextChunk{At: t0, Text: "hello"}), Replayed{At: t0, Session: "s1"})
	if h.Focused() == nil || h.App.Board.SelID != 30 || !h.App.Board.Detail {
		t.Fatalf("on dev: %+v", h.App.Board)
	}
	if h.App.PaneFocus {
		t.Fatal("the pane kept the keys on another role")
	}
	h, _ = apply(t, h, FocusIndex{At: t0, Index: 1}, FocusStep{At: t0, Intent: IntentLeft}, FocusStep{At: t0, Intent: IntentEnter}, ListMove{At: t0, Delta: -1})
	if h.App.Board.SelID != 30 || !h.App.Board.Detail || len(h.App.Board.cards) != 3 {
		t.Fatalf("on the list: %+v", h.App.Board)
	}
}

func TestHubCardsChangedWithNoConversationOpen(t *testing.T) {
	h := boardHub(t)
	gone := tracker(20, 101)
	gone.Status = CardArchived
	h, _ = apply(t, h, CardsChanged{At: t0, Rev: 102, Cards: []Card{checklist(10, 102, true, false), gone, checklist(40, 102)}})
	b := h.App.Board
	if len(h.Convs) != 0 || len(b.cards) != 3 || b.Rev != 102 {
		t.Fatalf("board %+v", b)
	}
	if !b.cards[0].Items[0].Done || slices.ContainsFunc(b.cards, func(c Card) bool { return c.ID == 20 }) ||
		b.cards[2].ID != 40 {
		t.Fatalf("cards %+v", b.cards)
	}
}

func TestHubCardOpWithNoConversationOpen(t *testing.T) {
	h := focusMail(t, boardHub(t))
	h, fx := apply(t, h, PaneKey{At: t0, Action: PaneEnter}, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneMark})
	ops := effectsOf[SendCardOp](fx)
	if len(ops) != 1 || ops[0].Card != 10 || ops[0].Op.Op != "tick" || *ops[0].Op.Item != 1 {
		t.Fatalf("effects %v", fx)
	}
	if len(effectsOf[ForSession](fx)) != 0 || len(attachesIn(fx)) != 0 || len(h.Convs) != 0 {
		t.Fatalf("an op opened or named a conversation: %v", fx)
	}
	done := checklist(10, 101, true, false)
	h, _ = apply(t, h, CardOpDone{At: t0, CardID: 10, Card: &done})
	if b := h.App.Board; b.Sending != 0 || !b.cards[0].Items[0].Done {
		t.Fatalf("after: %+v", b)
	}
	// The stale-edit check holds here as anywhere: an edit carries the rev
	// it started from.
	h, fx = apply(t, h, PaneKey{At: t0, Action: PaneEdit}, PaneKey{At: t0, Action: PaneChar, Text: "!"},
		PaneKey{At: t0, Action: PaneEnter})
	if ops := effectsOf[SendCardOp](fx); len(ops) != 1 || ops[0].Op.Seen == nil || *ops[0].Op.Seen != 101 {
		t.Fatalf("edit %v", fx)
	}
	_ = h
}

// What a conversation shows brings the workspace items into view only
// when it is the conversation on screen: another's display does not take
// the pane from the board.
func TestHubOnlyTheConversationOnScreenMovesThePane(t *testing.T) {
	h, _ := apply(t, boardHub(t), FocusIndex{At: t0, Index: 0}, Attached{At: t0, Role: "dev", Session: "s1"},
		Replayed{At: t0, Session: "s1"}, routed("s9", TextChunk{At: t0, Text: "elsewhere"}))
	h, _ = apply(t, h, routed("s9", displayEvent("d", "Venues", Labels{})))
	if h.App.Board.Items {
		t.Fatal("a conversation off screen took the pane")
	}
	h, _ = apply(t, h, routed("s1", displayEvent("d", "Venues", Labels{})))
	if !h.App.Board.Items {
		t.Fatal("the conversation on screen did not bring its items into view")
	}
}

// With no role in focus the board page still opens: card ops work with no
// role focused at all, and esc steps back out, one level at a time.
func TestHubBoardPageWorksWithNoRoleInFocus(t *testing.T) {
	h, _ := apply(t, boardHub(t), ListMove{At: t0, Delta: 1})
	h = openPage(t, h, "board")
	if h.Focus != "" || !h.App.PaneFocus || h.List {
		t.Fatalf("open: focus %q pane %v list %v", h.Focus, h.App.PaneFocus, h.List)
	}
	h, fx := apply(t, h, PaneKey{At: t0, Action: PaneEnter}, PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneMark})
	ops := effectsOf[SendCardOp](fx)
	if len(ops) != 1 || ops[0].Card != 10 || ops[0].Op.Op != "tick" || *ops[0].Op.Item != 1 {
		t.Fatalf("tick: %v", fx)
	}
	if len(attachesIn(fx)) != 0 || len(h.Convs) != 0 || len(effectsOf[ForSession](fx)) != 0 {
		t.Fatalf("an op opened or named a conversation: %v", fx)
	}
	// esc closes the card, then steps out of the page, which stays open.
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneEsc})
	if !h.App.PaneFocus {
		t.Fatal("the first esc left the page")
	}
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneEsc})
	if h.App.PaneFocus || h.App.Board.Page != "board" || h.Place() != (Place{Box: BoxMain}) {
		t.Fatalf("esc: pane %v page %q place %+v", h.App.PaneFocus, h.App.Board.Page, h.Place())
	}
	// A role from the sidebar takes the main area and closes the page.
	g, _ := apply(t, h, FocusIndex{At: t0, Index: 1})
	if g.App.PaneFocus || g.App.Board.Page != "" || g.Focus != "mail" || !g.App.Moving {
		t.Errorf("2: pane %v page %q focus %q moving %v", g.App.PaneFocus, g.App.Board.Page, g.Focus, g.App.Moving)
	}
}

// With no board and no conversation there is nothing to the right of
// the list, so it keeps the keys.
func TestHubListKeepsTheKeysWithNoPaneToShow(t *testing.T) {
	h, _ := apply(t, NewHub(""), HubConnected{At: t0}, RosterUpdate{At: t0, Roles: []Role{role("dev", "s1")}},
		CardsLoaded{At: t0, Unavailable: true})
	h, _ = apply(t, h, Move{At: t0, Delta: 1})
	if !h.List || h.App.PaneFocus {
		t.Fatalf("list %v pane %v", h.List, h.App.PaneFocus)
	}
}
