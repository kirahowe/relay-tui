package core

import (
	"testing"

	"pgregory.net/rapid"
)

var stewardRoster = []Role{{ID: "steward", Title: "Steward", Main: true}}

func homeHub(roles []Role, home Home) Hub {
	h, _ := ReduceHub(NewHub(""), HubConnected{At: t0, Agent: "relay"})
	h, _ = ReduceHub(h, RosterUpdate{At: t0, Roles: roles, Home: home})
	return h
}

// A screen that relay says is only the conversation starts there, typing:
// the first thing a newcomer types goes to the steward.
func TestAloneStartsInTheStewardsConversationTyping(t *testing.T) {
	h := homeHub(stewardRoster, Home{Alone: true, Welcome: []string{"Hi."}})
	if !h.Bare() || h.Focus != "steward" {
		t.Fatalf("bare %v focus %q", h.Bare(), h.Focus)
	}
	if h.ChatRole() != "steward" || HubSurface(h).Kind != SurfaceInput {
		t.Fatalf("not typing: %+v", HubSurface(h))
	}
}

func TestNotAloneStartsOnTheRolesAsBefore(t *testing.T) {
	h := homeHub(stewardRoster, Home{})
	if h.Bare() || h.Focus != "" || !h.List {
		t.Fatalf("%+v", h)
	}
}

func TestAnOpenedRoleIsNotMovedByTheAloneStart(t *testing.T) {
	h, _ := ReduceHub(NewHub("scout"), HubConnected{At: t0, Agent: "relay"})
	h, _ = ReduceHub(h, RosterUpdate{At: t0, Roles: append([]Role{{ID: "scout", Title: "Scout"}}, stewardRoster...), Home: Home{Alone: true}})
	if h.Focus != "scout" {
		t.Fatalf("focus %q", h.Focus)
	}
}

// The sidebar comes the first time relay says there is something to list,
// and stays, even if relay later says it is alone again.
func TestTheSidebarAppearsOnceAndStays(t *testing.T) {
	h := homeHub(stewardRoster, Home{Alone: true})
	h, _ = ReduceHub(h, RosterUpdate{At: t0, Roles: stewardRoster, Home: Home{Alone: false}})
	if h.Bare() {
		t.Fatal("still bare after relay said there is more")
	}
	h, _ = ReduceHub(h, RosterUpdate{At: t0, Roles: stewardRoster, Home: Home{Alone: true}})
	if h.Bare() {
		t.Fatal("the sidebar went away again")
	}
}

// With no sidebar the keys cannot be in a box that is not drawn: whatever
// is pressed, they stay in the conversation.
func TestWhenBareTheKeysNeverGoToTheRolesOrThePages(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		l := Layout{Bare: true, Pages: rapid.Bool().Draw(t, "pages")}
		p := Place{Box: BoxMain, In: rapid.Bool().Draw(t, "in")}
		for range rapid.IntRange(1, 20).Draw(t, "steps") {
			p = Step(l, p, rapid.SampledFrom(allIntents).Draw(t, "intent"))
			if p.Box == BoxRoles || p.Box == BoxPages {
				t.Fatalf("the keys went to %v", p.Box)
			}
		}
	})
}

func TestWhenBareNoKeyLeavesTheConversationForTheRoles(t *testing.T) {
	h := homeHub(stewardRoster, Home{Alone: true})
	h, _ = ReduceHub(h, StopTyping{At: t0})
	for _, in := range allIntents {
		h2, _ := ReduceHub(h, FocusStep{At: t0, Intent: in})
		if h2.List {
			t.Fatalf("intent %v put the keys on the roles list", in)
		}
	}
}

// The conversation attaching does not take the keys from the prompt: the
// first thing typed still goes to the steward.
func TestTheAloneStartKeepsTypingWhenTheConversationAttaches(t *testing.T) {
	h := homeHub(stewardRoster, Home{Alone: true})
	h, _ = ReduceHub(h, Attached{At: t0, Role: "steward", Session: "s1"})
	if HubSurface(h).Kind != SurfaceInput {
		t.Fatalf("not typing after the attach: %+v", HubSurface(h))
	}
}
