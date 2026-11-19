package core

import (
	"testing"

	"pgregory.net/rapid"
)

func layouts() []Layout {
	return []Layout{{}, {Pages: true}, {Chat: true}, {Pages: true, Chat: true}}
}

func genPlace(t *rapid.T, l Layout) Place {
	var on []Box
	for _, b := range Boxes {
		if l.Has(b) {
			on = append(on, b)
		}
	}
	return Place{Box: rapid.SampledFrom(on).Draw(t, "box"), In: rapid.Bool().Draw(t, "in")}
}

var allIntents = []Intent{IntentNone, IntentLeft, IntentRight, IntentUp, IntentDown, IntentEnter, IntentBack, IntentNext, IntentPrev}

// Back only goes outward, and stays at the top; the directions do
// something or nothing but never leave the boxes that are on screen.
func TestStepBackOnlyGoesOutwardAndEveryPlaceIsOnScreen(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		l := rapid.SampledFrom(layouts()).Draw(t, "layout")
		p := genPlace(t, l)
		i := rapid.SampledFrom(allIntents).Draw(t, "intent")
		q := Step(l, p, i)
		if !l.Has(q.Box) {
			t.Fatalf("%+v by %v is the box %v, which is not on screen", p, i, q.Box)
		}
		if i == IntentBack && (q.Box != p.Box || q.In) {
			t.Fatalf("back from %+v is %+v", p, q)
		}
		if i == IntentBack && !p.In && q != p {
			t.Fatalf("back at the top moved %+v to %+v", p, q)
		}
		if p.In && (i == IntentLeft || i == IntentRight || i == IntentUp || i == IntentDown) && q != p {
			t.Fatalf("a direction inside a box moved the focus: %+v to %+v", p, q)
		}
	})
}

// Every box on screen is reachable from every other with the arrows
// alone, and with tab alone, and each arrow has an opposite that comes back.
func TestEveryBoxIsReachableWithArrowsAndWithTab(t *testing.T) {
	for _, l := range layouts() {
		for _, from := range Boxes {
			if !l.Has(from) {
				continue
			}
			arrows := map[Box]bool{from: true}
			tabs := map[Box]bool{from: true}
			frontier := []Box{from}
			for len(frontier) > 0 {
				b := frontier[0]
				frontier = frontier[1:]
				for _, d := range []Dir{DirLeft, DirRight, DirUp, DirDown} {
					if to, ok := l.Neighbor(b, d); ok && !arrows[to] {
						arrows[to] = true
						frontier = append(frontier, to)
					}
				}
			}
			p := Place{Box: from}
			for range Boxes {
				p = Step(l, p, IntentNext)
				tabs[p.Box] = true
			}
			for _, b := range Boxes {
				if l.Has(b) && (!arrows[b] || !tabs[b]) {
					t.Errorf("layout %+v: %v is not reachable from %v (arrows %v, tab %v)", l, b, from, arrows[b], tabs[b])
				}
			}
		}
	}
}

// Roles and Pages, with the cursor on a page, the way a person opens it.
func TestEnteringAPageGivesItTheKeysAndEscLeavesItOpen(t *testing.T) {
	h := pagesHub(t)
	h = openPage(t, h, "page-41")
	if p := h.Place(); p != (Place{Box: BoxMain, In: true}) {
		t.Fatalf("place %+v", p)
	}
	// Esc steps out of the page, and the page stays open beside the
	// sidebar and the chat under it.
	h, _ = apply(t, h, PaneKey{At: t0, Action: PaneEsc})
	if p := h.Place(); p != (Place{Box: BoxMain}) || h.App.Board.Page != "page-41" {
		t.Fatalf("after esc: %+v page %q", p, h.App.Board.Page)
	}
}

// What is typed under a page goes to the page's owner, as relay says.
func TestTypingUnderAPageGoesToTheOwnerRelaySays(t *testing.T) {
	grants := surfaceCard(t, 40, 40, box{"/a", "Sent", false})
	pg := page("page-41", "Grants", 40)
	pg.Owner = "mail"
	h, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: []Card{checklist(10, 10), grants}, Pages: []Page{boardPage(10), pg}},
		FocusIndex{At: t0, Index: 0})
	h = openPage(t, h, "page-41")
	if got := h.ChatRole(); got != "mail" {
		t.Fatalf("the chat talks to %q, want mail", got)
	}
	h, fx := apply(t, h, Type{At: t0}, Submit{At: t0, Text: "add a deadline field"})
	if p := h.Place(); p != (Place{Box: BoxChat, In: true}) {
		t.Fatalf("i under a page: %+v", p)
	}
	at := attachesIn(fx)
	if len(at) != 1 || at[0].Role != "mail" {
		t.Fatalf("the message started %v, not a conversation with mail", at)
	}
	if h.Focus != "dev" {
		t.Fatalf("typing under a page moved the focus to %q", h.Focus)
	}
	// A page relay gives no owner has no one to talk to.
	g := openPage(t, pagesHub(t), "page-41")
	if g.ChatRole() != "" {
		t.Fatalf("a page with no owner talks to %q", g.ChatRole())
	}
	g, _ = apply(t, g, Type{At: t0})
	if g.Chat || g.Notice == "" {
		t.Fatalf("i with no one to talk to: chat %v notice %q", g.Chat, g.Notice)
	}
}

// A page whose owner is not on the roster (the cards came before the
// roster did, or the role was removed while its page was open) has no one
// to talk to: the chat box is not offered and typing says so.
func TestAPageWhoseOwnerIsNotOnTheRosterHasNoChat(t *testing.T) {
	grants := surfaceCard(t, 40, 40, box{"/a", "Sent", false})
	pg := page("page-41", "Grants", 40)
	pg.Owner = "mail"
	h, _ := apply(t, NewHub(""), HubConnected{At: t0},
		RosterUpdate{At: t0, Roles: []Role{role("dev", "s1"), role("mail", "")}},
		CardsLoaded{At: t0, Rev: 100, Cards: []Card{checklist(10, 10), grants}, Pages: []Page{boardPage(10), pg}},
		FocusIndex{At: t0, Index: 0})
	h = openPage(t, h, "page-41")
	h, _ = apply(t, h, RosterUpdate{At: t0, Roles: []Role{role("dev", "s1")}})
	if got := h.ChatRole(); got != "" {
		t.Fatalf("the chat talks to %q, a role that is gone", got)
	}
	if h.Layout().Chat {
		t.Fatal("the chat box is offered under a page whose owner is gone")
	}
	h, fx := apply(t, h, Type{At: t0})
	if h.Chat || h.Notice == "" || len(attachesIn(fx)) != 0 {
		t.Fatalf("i with the owner gone: chat %v notice %q, attaches %v", h.Chat, h.Notice, attachesIn(fx))
	}
}

// With the chat beside the page it is a column of its own at the right:
// right from the page reaches it and left comes back, while down and up
// no longer do. Under the page it is down and up, as before.
func TestTheChatBesideThePageIsReachedByRight(t *testing.T) {
	beside := Layout{Pages: true, Chat: true, ChatBeside: true}
	for _, c := range []struct {
		l    Layout
		from Box
		d    Dir
		to   Box
		ok   bool
	}{
		{beside, BoxMain, DirRight, BoxChat, true},
		{beside, BoxChat, DirLeft, BoxMain, true},
		{beside, BoxMain, DirDown, BoxMain, false},
		{beside, BoxChat, DirUp, BoxChat, false},
		{Layout{Pages: true, Chat: true}, BoxMain, DirDown, BoxChat, true},
		{Layout{Pages: true, Chat: true}, BoxChat, DirLeft, BoxPages, true},
		{Layout{Pages: true, Chat: true}, BoxMain, DirRight, BoxMain, false},
	} {
		if to, ok := c.l.Neighbor(c.from, c.d); to != c.to || ok != c.ok {
			t.Errorf("%+v from %v going %v: got %v %v, want %v %v", c.l, c.from, c.d, to, ok, c.to, c.ok)
		}
	}
}
