package core

// Where the keys are, as a client that only presents and navigates. The
// screen is boxes placed on a grid, and which are there depends on what is
// open. Under a page:
//
//	Roles | Page
//	Pages | Chat
//
// On a role's conversation:
//
//	Roles | Conversation
//	Pages |
//
// Main is the open page, or the conversation when no page is open. Chat is
// the small box under a page that talks to the page's owner; it exists
// only there. On a role's conversation there is no Chat box (decision 12):
// the input is the last item inside the conversation's box, after its
// messages, so j and k reach it and Enter or i types in it, and Esc stops
// typing and then steps out. The keys are at one of two levels. Outside, they
// move between boxes by position, and Enter goes into one. Inside, they
// work on what the box holds, and Esc steps back out. Nothing here knows
// what a box holds: a key becomes an intent (see package ui), an intent
// moves the focus (Step), and the reducers apply the rest. No fact about
// relay's data is worked out from this file.

// Box is one of the boxes on screen.
type Box int

const (
	BoxRoles Box = iota
	BoxPages
	// BoxSettings is the Settings line at the foot of the sidebar: Enter on
	// it opens the settings overlay.
	BoxSettings
	BoxMain
	BoxChat
)

// Boxes lists the boxes in reading order: left to right, top to bottom
// in each column. Tab goes round them in this order.
var Boxes = []Box{BoxRoles, BoxPages, BoxSettings, BoxMain, BoxChat}

func (b Box) String() string {
	switch b {
	case BoxRoles:
		return "roles"
	case BoxPages:
		return "pages"
	case BoxSettings:
		return "settings"
	case BoxMain:
		return "main"
	case BoxChat:
		return "chat"
	}
	return "?"
}

// Dir is a direction on the grid.
type Dir int

const (
	DirLeft Dir = iota
	DirRight
	DirUp
	DirDown
)

// Layout says which boxes are on screen. Roles and Main always are, unless
// the screen is bare.
type Layout struct {
	// Bare says there is no sidebar: relay said there is nothing to list
	// beside the conversation, so the Roles and Pages boxes are not on
	// screen and the keys cannot go to them (see Hub.Bare).
	Bare bool
	// Pages says the Pages box is there: relay listed pages.
	Pages bool
	// Chat says the Chat box is there: a page is open and has an owner to
	// talk to. A role's conversation has no Chat box; its input is part of
	// it.
	Chat bool
	// ChatBeside says the Chat box is at the right of the open page rather
	// than under it. Where it is drawn is the client's to say (it depends on
	// the screen), so the shell sets it on the hub (Hub.ChatBeside).
	ChatBeside bool
}

// Has says box b is on screen.
func (l Layout) Has(b Box) bool {
	switch b {
	case BoxRoles, BoxSettings:
		return !l.Bare
	case BoxPages:
		return l.Pages && !l.Bare
	case BoxChat:
		return l.Chat
	}
	return true
}

// Neighbor is the box next to from in direction d, by position, or false
// at the edge. The sidebar is the left column (Roles over Pages) and the
// conversation the right (Main over Chat); left from Chat is the Pages box
// beside it, or Roles when there are no pages. With the chat beside the page
// it is a third column: right from Main, and left back to it.
func (l Layout) Neighbor(from Box, d Dir) (Box, bool) {
	var to Box
	switch from {
	case BoxRoles:
		switch d {
		case DirRight:
			to = BoxMain
		case DirDown:
			to = BoxPages
			if !l.Pages {
				to = BoxSettings
			}
		default:
			return from, false
		}
	case BoxPages:
		switch d {
		case DirRight:
			to = BoxMain
		case DirUp:
			to = BoxRoles
		case DirDown:
			to = BoxSettings
		default:
			return from, false
		}
	case BoxSettings:
		switch d {
		case DirRight:
			to = BoxMain
		case DirUp:
			to = BoxPages
			if !l.Pages {
				to = BoxRoles
			}
		default:
			return from, false
		}
	case BoxMain:
		switch {
		case d == DirLeft:
			to = BoxRoles
		case d == DirDown && !l.ChatBeside, d == DirRight && l.ChatBeside:
			to = BoxChat
		default:
			return from, false
		}
	case BoxChat:
		switch {
		case d == DirLeft && l.ChatBeside, d == DirUp && !l.ChatBeside:
			to = BoxMain
		case d == DirLeft:
			to = BoxPages
			if !l.Pages {
				to = BoxRoles
			}
		default:
			return from, false
		}
	}
	if !l.Has(to) {
		return from, false
	}
	return to, true
}

// Place is where the keys are: a box, and whether they are inside it.
type Place struct {
	Box Box
	In  bool
}

// Intent is what a key means for the focus. The shell turns a key into
// one with a pure classifier of (the place, the key); Step applies it.
type Intent int

const (
	IntentNone  Intent = iota
	IntentLeft         // h, left
	IntentRight        // l, right
	IntentUp           // k, up
	IntentDown         // j, down
	IntentEnter        // enter: go into the box
	IntentBack         // esc: out one level
	IntentNext         // tab: the next box
	IntentPrev         // shift+tab: the one before
)

// Step is where the focus goes for an intent. Outside a box, the
// directions move between boxes and stay outside; at the edge they do
// nothing. Enter goes in. Back goes out, and does nothing at the top
// (outside). Tab goes round the boxes, outside. Directions inside a box
// are not the focus's: they act on what the box holds, so Step leaves the
// place as it is.
func Step(l Layout, p Place, i Intent) Place {
	switch i {
	case IntentEnter:
		if l.Has(p.Box) {
			return Place{Box: p.Box, In: true}
		}
	case IntentBack:
		return Place{Box: p.Box}
	case IntentNext, IntentPrev:
		step := 1
		if i == IntentPrev {
			step = len(Boxes) - 1
		}
		at := int(p.Box)
		for n := 0; n < len(Boxes); n++ {
			at = (at + step) % len(Boxes)
			if l.Has(Boxes[at]) {
				return Place{Box: Boxes[at]}
			}
		}
	case IntentLeft, IntentRight, IntentUp, IntentDown:
		if p.In {
			return p
		}
		d := map[Intent]Dir{IntentLeft: DirLeft, IntentRight: DirRight, IntentUp: DirUp, IntentDown: DirDown}[i]
		if to, ok := l.Neighbor(p.Box, d); ok {
			return Place{Box: to}
		}
	}
	return p
}
