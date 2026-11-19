package core

import (
	"testing"

	"pgregory.net/rapid"
)

// Decision 12: a role's conversation has no separate Chat box. The input is
// the last thing in the conversation, and the Chat box exists only under a
// page that has an owner to talk to.
func TestTheChatBoxExistsOnlyUnderAPageWithAnOwner(t *testing.T) {
	h := boardHub(t)
	h, _ = apply(t, h, ListOpen{At: t0}) // opens Dev's conversation
	if l := h.Layout(); l.Chat {
		t.Fatalf("a role's conversation has a chat box: %+v", l)
	}
	g := pagesHub(t)
	if g.Layout().Chat {
		t.Fatal("nothing open has a chat box")
	}
	// A page with no owner has no one to talk to; one with an owner has the box.
	grants := surfaceCard(t, 40, 40, box{"/a", "Sent", false})
	pg := page("page-41", "Grants", 40)
	pg.Owner = "mail"
	o, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: []Card{checklist(10, 10), grants}, Pages: []Page{boardPage(10), pg}},
		FocusIndex{At: t0, Index: 0})
	o = openPage(t, o, "page-41")
	if !o.Layout().Chat {
		t.Fatalf("a page with an owner has no chat box: %+v", o.Layout())
	}
	if openPage(t, pagesHub(t), "page-41").Layout().Chat {
		t.Fatal("a page with no owner has a chat box")
	}
}

// With no Chat box, down from a conversation goes nowhere: the keys never
// move with nothing on screen to show it (relay#336).
func TestDownFromAConversationGoesNowhere(t *testing.T) {
	h, _ := apply(t, boardHub(t), ListOpen{At: t0}, FocusStep{At: t0, Intent: IntentBack})
	if p := h.Place(); p != (Place{Box: BoxMain}) {
		t.Fatalf("place %+v", p)
	}
	for _, in := range []Intent{IntentDown, IntentUp, IntentRight} {
		g, fx := apply(t, h, FocusStep{At: t0, Intent: in})
		if g.Place() != h.Place() || len(fx) != 0 {
			t.Fatalf("%v moved the keys from %+v to %+v", in, h.Place(), g.Place())
		}
	}
}

// Esc from typing in a conversation's input stops typing and stays in the
// conversation; the next Esc steps out of it. One level each.
func TestEscFromTheInputIsOneLevel(t *testing.T) {
	h, _ := apply(t, boardHub(t), ListOpen{At: t0}, Type{At: t0})
	if p := h.Place(); p != (Place{Box: BoxMain, In: true}) || !h.chatTyping() {
		t.Fatalf("i: %+v typing %v", p, h.chatTyping())
	}
	if got := HubSurface(h).Kind; got != SurfaceInput {
		t.Fatalf("surface %v", got)
	}
	h, _ = apply(t, h, StopTyping{At: t0})
	if p := h.Place(); p != (Place{Box: BoxMain, In: true}) || h.chatTyping() || !h.OnInput() {
		t.Fatalf("esc: %+v typing %v on input %v", p, h.chatTyping(), h.OnInput())
	}
	h, _ = apply(t, h, FocusStep{At: t0, Intent: IntentBack})
	if p := h.Place(); p != (Place{Box: BoxMain}) || h.OnInput() {
		t.Fatalf("esc again: %+v", p)
	}
}

// The input is the last thing in the conversation: the keys are on it when
// they come in, k leaves it for what is above, and j comes back to it.
func TestTheInputIsTheLastItemOfTheConversation(t *testing.T) {
	h, _ := apply(t, boardHub(t), ListOpen{At: t0})
	if !h.OnInput() {
		t.Fatal("entering a conversation does not put the keys on its input")
	}
	// Enter on the input types; Esc comes back to it.
	g, _ := apply(t, h, OpenReference{At: t0})
	if !g.chatTyping() || g.OnInput() {
		t.Fatalf("enter on the input: typing %v", g.chatTyping())
	}
	// Scrolled up, the keys are on a message, not the input.
	s, _ := apply(t, h, Routed{Session: "s1", Event: TranscriptKey{At: t0, Action: TranscriptUp, Max: 10, Page: 5}})
	if s.OnInput() {
		t.Fatal("scrolled up, the keys are still on the input")
	}
	// i types from anywhere, on the input or not.
	if g, _ = apply(t, s, Type{At: t0}); !g.chatTyping() {
		t.Fatal("i did not type")
	}
	// Outside the box, and in the lists and a page, the input is not the item.
	for _, step := range []Event{FocusStep{At: t0, Intent: IntentBack}, FocusStep{At: t0, Intent: IntentLeft}} {
		h, _ = apply(t, h, step)
		if h.OnInput() {
			t.Fatalf("on the input after %T: %+v", step, h.Place())
		}
	}
}

// For any run of keys, the Chat box is where the layout says: never the
// place of the keys when no page is open, and the place is always a box on
// screen. Esc from anywhere moves at most one level in.
func TestNoChatBoxPlaceWithoutAPage(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := pagesHub(rt)
		steps := []Event{
			FocusStep{At: t0, Intent: IntentLeft}, FocusStep{At: t0, Intent: IntentRight}, FocusStep{At: t0, Intent: IntentUp},
			FocusStep{At: t0, Intent: IntentDown}, FocusStep{At: t0, Intent: IntentEnter}, FocusStep{At: t0, Intent: IntentNext},
			FocusStep{At: t0, Intent: IntentPrev}, FocusStep{At: t0, Intent: IntentBack},
			ListMove{At: t0, Delta: 1}, ListMove{At: t0, Delta: -1}, ListOpen{At: t0}, Type{At: t0}, StopTyping{At: t0},
			FocusIndex{At: t0, Index: 0}, FocusIndex{At: t0, Index: 1}, OpenReference{At: t0},
			PaneKey{At: t0, Action: PaneDown}, PaneKey{At: t0, Action: PaneEnter}, PaneKey{At: t0, Action: PaneEsc},
		}
		for range rapid.IntRange(1, 40).Draw(rt, "steps") {
			h, _ = ReduceHub(h, rapid.SampledFrom(steps).Draw(rt, "step"))
			p, l := h.Place(), h.Layout()
			if !l.Has(p.Box) {
				rt.Fatalf("the keys are in %v, which is not on screen: %+v", p.Box, l)
			}
			if h.App.Board.OpenPage() == nil && (p.Box == BoxChat || l.Chat) {
				rt.Fatalf("a chat box with no page open: %+v %+v", p, l)
			}
			if h.chatTyping() && HubSurface(h).Kind != SurfaceInput {
				rt.Fatalf("typing, but the surface is %v", HubSurface(h).Kind)
			}
		}
	})
}
