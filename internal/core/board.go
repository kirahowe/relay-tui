package core

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// The board is the workspace pane's second view: the cards relay keeps,
// small structured things the operator works through over days. The
// client holds only what relay last sent. Every key that changes a card
// sends relay an op and waits; the card that comes back, in the answer or
// in a _relay/cards/changed notification, replaces the one held. Nothing
// here works a card's state out for itself, except which op a key means.

// Card kinds this client draws natively. Any other kind shows its text.
const (
	CardChecklist = "checklist"
	CardTracker   = "tracker"
	CardNote      = "note"
	CardSurface   = "surface"
)

// Card statuses and tracker cell states, as relay names them.
const (
	CardActive   = "active"
	CardArchived = "archived"
	CellOpen     = "open"
	CellDone     = "done"
	CellSkip     = "skip"
)

// CardText is a piece of a card's text as relay sent it: already made
// visible, and defanged when Outsider says it came from outside.
type CardText struct {
	Text     string
	Outsider bool
	Rev      int64
}

// CardElem is a checklist item, a tracker row or a tracker column.
type CardElem struct {
	ID int
	CardText
	Done bool // a checklist item's
}

// Cell is a tracker cell that is not open.
type Cell struct {
	Row, Column int
	State       string
}

// RoleSurface is what a card of kind surface carries: the A2UI surface a
// role built, as relay resolved and sent it, and whether an outsider may
// have written any of its strings.
type RoleSurface struct {
	Outsider bool
	A2UI     a2ui.Surface
}

// Card is relay's wire form of a card.
type Card struct {
	ID       int64
	Kind     string
	Status   string
	Complete bool
	Rev      int64
	// RoleRev is the rev of the last change a role made to the card, or the
	// one that added it, as relay sends it next to Rev. The operator's own
	// saves and the clearing after a press move Rev and leave it alone. It
	// is zero from a relay that does not send it (see ArmRev).
	RoleRev int64
	Owner   string
	AddedAt string
	Title   CardText
	Done    int
	Total   int
	Labels  Labels
	Items   []CardElem   // checklist
	Rows    []CardElem   // tracker
	Columns []CardElem   // tracker
	Cells   []Cell       // tracker
	Note    *CardText    // note
	Surface *RoleSurface // surface
	Text    string       // the text form, for a kind the client does not know
	// Links are the live links the card's outside text shows, as relay
	// listed them, and LinksLeftOut how many more it did not list.
	Links        []Link
	LinksLeftOut int
}

// ArmRev is the number a button's wait and what the operator last saw of a
// card are kept against: relay's roleRev, which only a role's change moves
// (relay#306). The operator's own saves never move it, so they never start
// a wait. From a relay that sends none it is Rev, so any change starts one:
// the safe reading.
func (c Card) ArmRev() int64 {
	if c.RoleRev > 0 {
		return c.RoleRev
	}
	return c.Rev
}

// Native says the client draws the card's kind itself.
func (c Card) Native() bool {
	switch c.Kind {
	case CardChecklist, CardTracker, CardNote:
		return true
	case CardSurface:
		return c.Surface != nil
	}
	return false
}

// Inputs are the CheckBoxes of a surface card that the operator can
// change, in drawing order. Any other card has none.
func (c Card) Inputs() []a2ui.Input {
	if c.Kind != CardSurface || c.Surface == nil {
		return nil
	}
	return c.Surface.A2UI.Inputs()
}

// CellState is the state of the tracker cell at row and column.
func (c Card) CellState(row, column int) string {
	for _, x := range c.Cells {
		if x.Row == row && x.Column == column {
			return x.State
		}
	}
	return CellOpen
}

// Lines is how many selectable lines the card's detail has: the title,
// then each item, row or input, and for a card the operator may add to, the
// "+ add" lines that open the editor for a new item, row or column (Enter
// on one is the only way to add). A tracker lists its columns as lines too,
// so Enter renames one. A note and a card of another kind have only the
// title.
func (c Card) Lines() int {
	switch c.Kind {
	case CardChecklist:
		return 1 + len(c.Items) + 1
	case CardTracker:
		return 1 + len(c.Rows) + 1 + len(c.Columns) + 1
	case CardSurface:
		return 1 + len(c.Inputs())
	}
	return 1
}

// LineKind is what a selectable line of a card's detail is.
type LineKind int

const (
	LineTitle     LineKind = iota
	LineItem               // a checklist item, by index
	LineRow                // a tracker row, by index
	LineInput              // a surface's control, by index
	LineAddItem            // "+ add item" at the end of a checklist
	LineAddRow             // "+ add row" at the end of a tracker's rows
	LineColumn             // a tracker column, by index
	LineAddColumn          // "+ add column" at the end of a tracker's columns
)

// LineAt says what line n of the card is, and its index among the items,
// rows, columns or inputs where it is one.
func (c Card) LineAt(n int) (LineKind, int) {
	n = min(max(n, 0), c.Lines()-1)
	if n == 0 {
		return LineTitle, 0
	}
	switch c.Kind {
	case CardChecklist:
		if n <= len(c.Items) {
			return LineItem, n - 1
		}
		return LineAddItem, 0
	case CardTracker:
		switch {
		case n <= len(c.Rows):
			return LineRow, n - 1
		case n == len(c.Rows)+1:
			return LineAddRow, 0
		case n <= len(c.Rows)+1+len(c.Columns):
			return LineColumn, n - len(c.Rows) - 2
		}
		return LineAddColumn, 0
	case CardSurface:
		return LineInput, n - 1
	}
	return LineTitle, 0
}

// Page kinds, as relay names them. The board is a page relay places
// itself; the others are pages the agent placed surfaces on.
const (
	PageBoard = "board"
	PagePage  = "page"
)

// Page is one page of the arrangement relay sent: a place the app shows,
// listed in the sidebar. ID is relay's and stays the same for the page's
// life, so a key names a page by it and not by where it is in the list.
// Cards are the ids of the surface cards on it, in order; the board's are
// the active cards on no page.
type Page struct {
	ID, Kind string
	Title    CardText
	Cards    []int64
	// Owner is the role that keeps the page, as relay says (empty for
	// the board, and for a page whose role is not there to be told).
	// What is typed under the page goes to this role.
	Owner string
	// Presses are the presses of the buttons on this page's cards that
	// relay says their owner has not finished: relay's word, drawn as it
	// is. A client never works one out from what it sent.
	Presses []Press
}

// PressState is where relay says a press stands.
type PressState string

const (
	// PressSent is a press waiting for its owner to take it up.
	PressSent PressState = "sent"
	// PressWorking is a press its owner has taken up.
	PressWorking PressState = "working"
	// PressDone is a press its owner has finished. relay keeps saying so
	// until the button is pressed again.
	PressDone PressState = "done"
)

// Press is the latest press of a button, as relay says it stands: the card
// and button, the role it went to, since when, and its state. relay says it
// is done when the role finishes, and drops it when the button is pressed
// again.
type Press struct {
	Card      int64
	Component string
	To        string
	Since     time.Time
	State     PressState
	// Name is who the press went to, in words, set by whoever draws it on a
	// copy of the board; the wire never carries it.
	Name string
}

// CardOp is an op as relay takes it: one flat shape for every kind. Nil
// fields are left out.
type CardOp struct {
	Op     string
	Item   *int
	Row    *int
	Column *int
	State  *string
	Text   *string
	Path   *string // an input's path in the surface's data model
	// Value is what to set there: a bool for a box, a string for a text
	// field, a list of strings for a choice. Nil is left out.
	Value any
	// Component is the id of the button a press is of, as relay sent it.
	Component *string
	Seen      *int64
}

// BoardInput is the one-line input for a card's text: an op waiting for
// the text the operator types. Seen is the rev the operator was looking
// at when the input opened, so an edit made meanwhile elsewhere is
// refused rather than overwritten. Was is the text it started with,
// empty when it started empty.
type BoardInput struct {
	Card   int64
	Op     CardOp
	Prompt string
	Text   string
	Was    string
	// At is the cursor: the character (not the byte) the next typed text goes
	// before. It is the end of Text when the input opens.
	At int
	// Chained says a field opened for typing while the op that saved the
	// one before it was still on its way (Enter that saves a field moves on
	// to the next one, and opens it). Its Seen is the card's rev once
	// relay answers that op: the only change since is the operator's own.
	Chained bool
	// ArmRev is the card's ArmRev (relay's roleRev) when the input opened.
	// A role's change since then is one the operator has not seen, so what
	// she types is not given the card's newer rev as its Seen (relay#238).
	ArmRev int64
}

// cursor is the input's cursor kept inside its text.
func (in BoardInput) cursor() int { return min(max(in.At, 0), len([]rune(in.Text))) }

// edited is the input with its text and cursor as given.
func (in BoardInput) edited(text string, at int) *BoardInput {
	in.Text, in.At = text, at
	return &in
}

// Board is the board view's state.
type Board struct {
	// Asked says _relay/cards has been called; Loaded, that it answered.
	// Unavailable says the agent has no such method.
	Asked, Loaded, Unavailable bool
	Rev                        int64
	cards                      []Card // every active card, as relay sent them, held by id: read through Card and Shown
	// Pages is the arrangement as relay last sent it, in order, the board
	// first. Page is the id of the page open in the main area, or "": a
	// page is open only while the pane has the keys (see settlePage).
	Pages []Page
	Page  string
	// Fresh holds the ids of pages that appeared while the client was
	// running and have not been opened since: the sidebar marks them, so
	// a page the agent built is noticed. The first arrangement marks
	// nothing, as every page in it was there already.
	Fresh map[string]bool
	// Gone is the rev at which each card left the board, so an older
	// copy that arrives late cannot bring it back.
	Gone map[int64]int64
	// SelID is the selected card; Detail says it fills the pane, with
	// Line the selected line (0 the title, then items or rows) and Col
	// the selected tracker column, by index.
	SelID  int64
	Detail bool
	Line   int
	Col    int
	// Opt is the option of a focused choice that is highlighted. Moving
	// it never changes what is chosen: space or enter chooses it.
	Opt int
	// Box is the copy of a surface card on which a key press put the
	// cursor on a box. A box has no id and a line number is only a
	// position in a copy, so a line means a box only on that copy (see
	// BoardLine); any path that carries Line to another copy or another
	// card leaves the cursor on the title instead.
	Box *RoleSurface
	// Scroll is where the open card's body starts in the window, for
	// card ScrollCard only. With Follow the window moves from there as
	// little as shows the focused line; without it, the operator has
	// scrolled and it stays put.
	Scroll     int
	ScrollCard int64
	Follow     bool
	// WholeSince is, for each button of the open surface card (PressID:
	// card, ArmRev, component), when every frame since began showing it
	// whole on the screen (noteDrawn). A button missing from it has not
	// been seen whole. It is only ever replaced, never changed in place.
	WholeSince map[string]time.Time
	Input      *BoardInput
	// Confirm is the card waiting for y to archive it, at ConfirmRev, the
	// rev the operator was shown. A newer copy of it cancels the question.
	Confirm, ConfirmRev int64
	// Links is the list of the links in a card's outside text, open over
	// the board (L), or nil. Its question, to keep or drop one, waits for
	// y as the archive question does.
	Links *LinkList
	// LinkOut is a keep or a drop that was still on its way to relay
	// when its list closed. relay's answer to it is said on the board.
	LinkOut *LinkAsk
	// Sending is the card an op is on its way for; the op is its name.
	// Sent is the input the op came from, if it carried text, so a
	// refusal can give the operator back what they typed.
	Sending   int64
	SendingOp string
	Sent      *BoardInput
	// Message is the outcome of the last action, and Failure relay's
	// refusal, shown escaped.
	Message string
	Failure string
}

// Events about the board.
type (
	// CardsLoaded is relay's answer to _relay/cards. Unavailable says the
	// agent does not have the method; Err, that the call failed some other
	// way.
	CardsLoaded struct {
		At          time.Time
		Rev         int64
		Cards       []Card
		Pages       []Page
		Unavailable bool
		Err         string
	}
	// CardsChanged is a _relay/cards/changed notification: the cards
	// whose rev moved, archived ones included.
	CardsChanged struct {
		At    time.Time
		Rev   int64
		Cards []Card
		// Pages is the whole arrangement when it changed. HasPages says
		// the notification carried it: without, the pages held stay.
		Pages    []Page
		HasPages bool
	}
	// CardOpDone is relay's answer to _relay/cards/op on card Card: the
	// card as it now stands, or relay's refusal in Err. Unchanged says
	// relay appended nothing because the op would change nothing.
	CardOpDone struct {
		At        time.Time
		CardID    int64
		Card      *Card
		Unchanged bool
		Err       string
	}
)

func (e CardsLoaded) at() time.Time  { return e.At }
func (e CardsChanged) at() time.Time { return e.At }
func (e CardOpDone) at() time.Time   { return e.At }

// Effects asking the shell to call relay about cards.
type (
	RequestCards struct{}
	SendCardOp   struct {
		Card int64
		Op   CardOp
	}
)

func (RequestCards) effect() {}
func (SendCardOp) effect()   {}

// CardScroll is an open card as the pane drew it: its id, the first row
// of its body in the window, the furthest the window can start, how far a
// page moves it, and whether the focused line is on the screen.
type CardScroll struct {
	Card           int64
	Top, Max, Page int
	Shown          bool
	// Whole is the ids of the card's buttons whose rows are all on the
	// screen in this frame, however the focus lies.
	Whole []string
}

// Scrolls says the open card is read like a page, scrolled with the keys
// that move, rather than a list whose lines they select: a note, a card
// shown as its text form, and a surface.
func (c Card) Scrolls() bool { return c.Kind != CardChecklist && c.Kind != CardTracker }

// BoardScroll is where the open card c's body starts in the window, and
// whether the window follows the focus from there.
func BoardScroll(b Board, c Card) (top int, follow bool) {
	if !b.Detail || b.ScrollCard != c.ID {
		return 0, true
	}
	return max(b.Scroll, 0), b.Follow
}

// scrollCard scrolls the open card by a row or a page from where the pane
// drew it. The focus stays where it is, on the screen or not.
func (r *reducer) scrollCard(c Card, e PaneKey) {
	v := e.Card
	if v == nil || v.Card != c.ID {
		return
	}
	d := map[PaneAction]int{PaneUp: -1, PaneDown: 1, PagePrev: -v.Page, PageNext: v.Page}[e.Action]
	b := &r.a.Board
	b.Scroll, b.ScrollCard, b.Follow = min(max(v.Top+d, 0), v.Max), c.ID, false
}

// focusNext moves the focus in the open card to the next line (d 1) or
// the one before, past the last back to the title, and the window follows
// it from where the pane drew it.
func (r *reducer) focusNext(c Card, d int, v *CardScroll) {
	b := &r.a.Board
	n := c.Lines()
	b.Line = ((BoardLine(*b, c)+d)%n + n) % n
	b.Box, b.Opt = nil, 0
	if c.Kind == CardSurface && b.Line > 0 {
		b.Box = c.Surface
	}
	b.ScrollCard, b.Follow = c.ID, true
	if v != nil && v.Card == c.ID {
		b.Scroll = v.Top
	}
}

// moveControl moves the focus through the controls of an open page (a
// surface card): the lines are the title and then each input in drawing
// order. Up and down move one step, and on a choice they first move the
// highlight through its options, so a list of options is walked like any
// other and then left past either end. They stop at the ends of the page
// (the page does not wrap); tab goes round. Moving the highlight never
// changes what is chosen. The window follows the focused line.
func (r *reducer) moveControl(c Card, e PaneKey) {
	b := &r.a.Board
	n := c.Lines()
	line := BoardLine(*b, c)
	opt := b.Opt
	switch e.Action {
	case PaneUp, PaneDown:
		d := 1
		if e.Action == PaneUp {
			d = -1
		}
		if line > 0 {
			if in := c.Inputs()[line-1]; in.Kind == a2ui.KindChoice && len(in.Options) > 0 {
				if next := min(max(opt+d, 0), len(in.Options)-1); next != opt && opt >= 0 && opt < len(in.Options) {
					b.Opt, b.ScrollCard, b.Follow = next, c.ID, true
					if v := e.Card; v != nil && v.Card == c.ID {
						b.Scroll = v.Top
					}
					return
				}
			}
		}
		to := min(max(line+d, 0), n-1)
		if to == line {
			// Past the last control (or with none), up and down scroll
			// the page a row, so what is below the last control, or all
			// of a page of text, can be read with the same keys. A focus
			// scrolled out of sight is brought back first.
			if v := e.Card; v != nil && v.Card == c.ID && !v.Shown && line > 0 {
				b.ScrollCard, b.Follow, b.Scroll = c.ID, true, v.Top
				return
			}
			r.scrollCard(c, e)
			return
		}
		r.focusLine(c, to, d < 0, e.Card)
	case PaneTab, PaneBackTab:
		d := 1
		if e.Action == PaneBackTab {
			d = -1
		}
		r.focusNext(c, d, e.Card)
	case PaneTop:
		r.focusLine(c, 0, false, e.Card)
	case PaneBottom:
		r.focusLine(c, n-1, true, e.Card)
	}
}

// focusLine puts the focus on line to of the open page. Arriving on a
// choice from below puts the highlight on its last option, from above on
// its first, so the options are walked in order either way.
func (r *reducer) focusLine(c Card, to int, fromBelow bool, v *CardScroll) {
	b := &r.a.Board
	b.Line, b.Opt, b.Box = to, 0, nil
	if c.Kind == CardSurface && to > 0 {
		b.Box = c.Surface
		if in := c.Inputs()[to-1]; in.Kind == a2ui.KindChoice && fromBelow && len(in.Options) > 0 {
			b.Opt = len(in.Options) - 1
		}
	}
	b.ScrollCard, b.Follow = c.ID, true
	if v != nil && v.Card == c.ID {
		b.Scroll = v.Top
	}
}

// PageByID is the page with this id, or nil.
func (b Board) PageByID(id string) *Page {
	if id == "" {
		return nil
	}
	for i := range b.Pages {
		if b.Pages[i].ID == id {
			return &b.Pages[i]
		}
	}
	return nil
}

// OpenPage is the page open in the main area, or nil.
func (b Board) OpenPage() *Page { return b.PageByID(b.Page) }

// Card is the card with this id, whichever page relay has put it on.
func (b Board) Card(id int64) (Card, bool) {
	if i := slices.IndexFunc(b.cards, func(c Card) bool { return c.ID == id }); i >= 0 {
		return b.cards[i], true
	}
	return Card{}, false
}

// Shown is the cards relay's arrangement puts on page id, in its order:
// what that page draws and counts, and what a key on it can reach. The
// cards themselves are held by id (Card); nothing else says what a page
// holds. Before relay has sent an arrangement (an agent that predates
// pages) the board holds every card.
func (b Board) Shown(id string) []Card {
	pg := b.PageByID(id)
	if pg == nil {
		if id == PageBoard && len(b.Pages) == 0 {
			return slices.Clone(b.cards)
		}
		return nil
	}
	var out []Card
	for _, cid := range pg.Cards {
		if c, ok := b.Card(cid); ok {
			out = append(out, c)
		}
	}
	return out
}

// shownCards is the cards the pane's keys can reach: the ones on the open
// page, else the ones on the board. A card the operator cannot see is
// never one a key acts on.
func (b Board) shownCards() []Card {
	if pg := b.OpenPage(); pg != nil {
		return b.Shown(pg.ID)
	}
	return b.Shown(PageBoard)
}

// WithCards is the board holding exactly these cards and no arrangement,
// so every one is on the board: for a client that has had no pages from
// relay, and for fixtures.
func (b Board) WithCards(cards ...Card) Board {
	b.cards = slices.Clone(cards)
	b.Pages = nil
	return b
}

// setPages takes relay's arrangement and notes the pages that are new in
// it: ones this client had not been sent, once it had been sent any. A
// mark stays until the page is opened or relay drops the page.
func (b *Board) setPages(pages []Page) {
	fresh := map[string]bool{}
	known := len(b.Pages) > 0
	for _, p := range pages {
		if p.Kind != PagePage {
			continue
		}
		if b.Fresh[p.ID] || (known && b.PageByID(p.ID) == nil && p.ID != b.Page) {
			fresh[p.ID] = true
		}
	}
	b.Pages = pages
	b.Fresh = nil
	if len(fresh) > 0 {
		b.Fresh = fresh
	}
}

// has says relay has sent card id and it is still active.
func (b Board) has(id int64) bool { _, ok := b.Card(id); return ok }

// onBoard says the board draws card id: it is on the board page.
func (b Board) onBoard(id int64) bool {
	return slices.ContainsFunc(b.Shown(PageBoard), func(c Card) bool { return c.ID == id })
}

// BoardCard is the selected card and its index, or -1. It is one the
// operator sees: on the board, a card on a page is not selected even
// when SelID still names it.
func BoardCard(b Board) (Card, int) {
	pool := b.shownCards()
	if len(pool) == 0 {
		return Card{}, -1
	}
	for i, c := range pool {
		if c.ID == b.SelID {
			return c, i
		}
	}
	return pool[0], 0
}

// BoardLine is the selected line of card c, kept in range. On a surface
// card it is 0, the title, unless Box is the surface held: a line is a
// box only on the copy the cursor was put on.
func BoardLine(b Board, c Card) int {
	if c.Kind == CardSurface && (c.Surface == nil || b.Box != c.Surface) {
		return 0
	}
	return min(max(b.Line, 0), c.Lines()-1)
}

// BoardCol is the selected tracker column of card c by index, kept in
// range, or -1 when it has none.
func BoardCol(b Board, c Card) int {
	if len(c.Columns) == 0 {
		return -1
	}
	return min(max(b.Col, 0), len(c.Columns)-1)
}

// put replaces the card with c's id by c, unless the one held is newer.
// An archived card leaves the board; a new active one joins it at the end.
// It says whether an active card was added or changed.
func (b *Board) put(c Card) bool {
	i := slices.IndexFunc(b.cards, func(x Card) bool { return x.ID == c.ID })
	gone, wasGone := b.Gone[c.ID]
	switch {
	case i >= 0 && b.cards[i].Rev > c.Rev:
	case wasGone && gone >= c.Rev:
	case c.Status == CardArchived:
		if i >= 0 {
			b.cards = slices.Delete(b.cards, i, i+1)
		}
		b.leftBy(c.ID, c.Rev)
	case i >= 0:
		changed := b.cards[i].Rev != c.Rev
		b.cards[i] = c
		return changed
	default:
		b.cards = append(b.cards, c)
		return true
	}
	return false
}

// leftBy notes that card id had left the board by rev, so a copy of it
// no newer than that is not taken.
func (b *Board) leftBy(id, rev int64) {
	if b.Gone[id] >= rev {
		return
	}
	b.Gone = maps.Clone(b.Gone) // the old state may share the map
	if b.Gone == nil {
		b.Gone = map[int64]int64{}
	}
	b.Gone[id] = rev
}

// keepBoardSelection keeps the selected card selected, and closes what
// belonged to a card that left the board.
func (r *reducer) keepBoardSelection() {
	b := &r.a.Board
	if slices.ContainsFunc(b.shownCards(), func(c Card) bool { return c.ID == b.SelID }) {
		return
	}
	// The selection is not one the operator sees: it left the board, or
	// is on a page and the board is shown, or the open page now holds
	// another card.
	pool := b.shownCards()
	onPage := b.OpenPage() != nil && b.OpenPage().Kind == PagePage
	// A refusal of an op on the card no longer holds once the card is gone.
	if (b.Detail || b.Input != nil || b.Confirm != 0) && (b.Message == "" || b.Message == refusedNotice) {
		b.Message, b.Failure = "That card has left the board.", ""
	}
	b.Detail, b.Input, b.Confirm, b.Line, b.Col, b.Box = onPage && len(pool) > 0, nil, 0, 0, 0, nil
	if onPage {
		b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
	}
	b.closeLinks()
	if len(pool) > 0 {
		b.SelID = pool[0].ID
	} else {
		b.SelID = 0
	}
}

// boardAnchor is what an open card's cursor is on, by id: the card, the
// item or row (0 for the title) and the tracker column (0 for none),
// with the positions they were at.
type boardAnchor struct {
	card         int64
	line, col    int
	elem, column int
	kind         LineKind // what the cursor's line was, and its index
	at           int
	inputs       []inputKey   // a surface card's inputs, in order
	surface      *RoleSurface // the surface held, when the cursor is on a box
	own          bool         // the event is relay's answer to this client's own input
}

// inputKey is an input as the cursor knows it: no input has an id, and a
// path into a list is a position, so path and label are all there is.
type inputKey struct{ path, label, button string }

// inputKeys lists a surface card's inputs as the cursor knows them.
func (c Card) inputKeys() []inputKey {
	var out []inputKey
	for _, in := range c.Inputs() {
		k := inputKey{path: in.Path, label: in.Label}
		if in.Button {
			k.button = in.ID
		}
		out = append(out, k)
	}
	return out
}

// anchorOf is where the open card's cursor is, or false when no card is
// open.
func anchorOf(b Board) (boardAnchor, bool) {
	c, i := BoardCard(b)
	if !b.Detail || i < 0 {
		return boardAnchor{}, false
	}
	a := boardAnchor{card: c.ID, line: BoardLine(b, c), col: BoardCol(b, c)}
	if c.Kind == CardSurface {
		a.inputs = c.inputKeys()
		if a.line > 0 {
			a.surface = c.Surface
		}
	} else {
		a.kind, a.at = c.LineAt(a.line)
		switch a.kind {
		case LineItem, LineRow:
			a.elem = c.lineElems()[a.at].ID
		case LineColumn:
			a.elem = c.Columns[a.at].ID
		}
	}
	if a.col >= 0 {
		a.column = c.Columns[a.col].ID
	}
	return a, true
}

// lineElems are the elements behind a card's lines after the title.
func (c Card) lineElems() []CardElem {
	switch c.Kind {
	case CardChecklist:
		return c.Items
	case CardTracker:
		return c.Rows
	}
	return nil
}

// reanchor puts the open card's cursor back on the element it was on
// before relay's newer copy of the card replaced the held one, since an
// item or row added or removed above it moves it. On a surface card the
// cursor stays on its box only when the list of boxes is the same; any
// change sends it to the title. When that element has
// gone, the cursor stays at the nearest position, and a note says so
// (over any older note, but not over a refusal and its reason), so that
// x never acts on a line the operator did not choose without them being
// told.
func (r *reducer) reanchor(a boardAnchor, was bool) {
	b := &r.a.Board
	c, i := BoardCard(*b)
	if !b.Detail || i < 0 {
		return
	}
	// Whatever the copy is, a stored line or column it has no room for
	// does not wait to come back when a later copy has one.
	b.Line = min(max(b.Line, 0), c.Lines()-1)
	if c.Kind == CardTracker && len(c.Columns) > 0 {
		b.Col = min(max(b.Col, 0), len(c.Columns)-1)
	}
	if !was || c.ID != a.card {
		return
	}
	gone := ""
	if a.surface != nil && r.cursorStays(a, c) {
		b.Box = c.Surface
	} else if a.surface != nil {
		// A box has no id, and a path into a list is a position, so a
		// copy that is not the same layout cannot say which box the
		// cursor was on. It goes to the title, where no key acts on a
		// box, and the operator chooses again.
		b.Line, b.Box = 0, nil
		if b.Failure == "" {
			b.Message = "The card's boxes changed; select one again."
		}
	}
	// The cursor stays on the element it was on, or on the "+ add" line it
	// was on, wherever that has moved to.
	switch a.kind {
	case LineAddItem, LineAddRow:
		b.Line = len(c.lineElems()) + 1
	case LineAddColumn:
		b.Line = c.Lines() - 1
	case LineColumn:
		if j := slices.IndexFunc(c.Columns, func(x CardElem) bool { return x.ID == a.elem }); j >= 0 {
			b.Line = len(c.Rows) + 2 + j
		} else {
			// The nearest column, never a "+ add" line: Enter there would
			// open an editor for something the operator did not choose.
			b.Line = len(c.Rows)
			if len(c.Columns) > 0 {
				b.Line = min(a.line, len(c.Rows)+1+len(c.Columns))
			}
			gone = "column"
		}
	case LineItem, LineRow:
		elems := c.lineElems()
		if j := slices.IndexFunc(elems, func(x CardElem) bool { return x.ID == a.elem }); j >= 0 {
			b.Line = j + 1
		} else {
			// The nearest item or row, never the "+ add" line after them.
			b.Line = min(a.line, len(elems))
			gone = "item"
			if c.Kind == CardTracker {
				gone = "row"
			}
		}
	}
	if a.column != 0 {
		if j := slices.IndexFunc(c.Columns, func(x CardElem) bool { return x.ID == a.column }); j >= 0 {
			b.Col = j
		} else {
			b.Col = max(min(a.col, len(c.Columns)-1), 0)
			if gone == "" {
				gone = "column"
			}
		}
	}
	if gone != "" && b.Failure == "" {
		b.Message = "The selected " + gone + " is gone; the cursor moved to the nearest one."
	}
}

// cursorStays says the cursor, on a box of the surface held in a, stays
// where it was when card c replaces it. It does in three cases: c is relay's
// answer to the operator's own input or press (which clears the form) and
// the list of boxes is the same; the boxes up to the cursor's are the same
// (more were added after it); or c has the same components as the held
// surface, and only the data model differs.
func (r *reducer) cursorStays(a boardAnchor, c Card) bool {
	if c.Kind != CardSurface || c.Surface == nil {
		return false
	}
	if c.Surface == a.surface {
		return true
	}
	if a.own && slices.Equal(c.inputKeys(), a.inputs) {
		return true
	}
	// Everything drawn down to the box the cursor is on is the same, and
	// only what follows it differs: a row the owner adds to a list below
	// the form, as it takes up a press, moves nothing the cursor stands on,
	// and no text above it changed.
	if a.line > 0 && drawnThrough(a.surface.A2UI, a.line) != nil &&
		reflect.DeepEqual(drawnThrough(a.surface.A2UI, a.line), drawnThrough(c.Surface.A2UI, a.line)) &&
		slices.Equal(c.inputKeys()[:min(a.line, len(c.inputKeys()))], a.inputs[:min(a.line, len(a.inputs))]) {
		return true
	}
	return reflect.DeepEqual(c.Surface.A2UI.Components, a.surface.A2UI.Components)
}

// drawnThrough is the components of a surface in drawing order down to its
// n-th box, with the scope each is drawn in, or nil when it has fewer. A
// container's children are cut after the last one reached, so a child added
// after the box is no change to what is drawn down to it.
func drawnThrough(s a2ui.Surface, n int) []a2ui.Node {
	var out []a2ui.Node
	boxes, done := 0, false
	s.Walk(func(nd a2ui.Node) {
		if done {
			return
		}
		out = append(out, nd)
		switch s.Kind(nd.Component) {
		case "Button", "CheckBox", "TextField", "ChoicePicker":
			if boxes++; boxes == n {
				done = true
			}
		}
	})
	if !done {
		return nil
	}
	seen := map[string]bool{}
	for _, nd := range out {
		seen[nd.Component.ID] = true
	}
	for i, nd := range out {
		kids, ok := nd.Component.Props["children"].([]any)
		if !ok {
			continue
		}
		last := -1
		for j, k := range kids {
			if id, _ := k.(string); seen[id] {
				last = j
			}
		}
		props := maps.Clone(nd.Component.Props)
		props["children"] = kids[:last+1]
		out[i].Component.Props = props
	}
	return out
}

func (r *reducer) board(e Event) {
	b := &r.a.Board
	anchor, anchored := anchorOf(*b)
	if d, ok := e.(CardOpDone); ok && d.Err == "" && b.Sending == d.CardID && (b.SendingOp == "input" || b.SendingOp == "press") {
		anchor.own = true
	}
	defer func() { r.reanchor(anchor, anchored) }()
	defer r.keepConfirm()
	defer r.keepBoardLinks()
	switch e := e.(type) {
	case CardsLoaded:
		switch {
		case e.Unavailable:
			b.Unavailable, b.Loaded, b.cards, b.Pages, b.Fresh = true, false, nil, nil, nil
		case e.Err != "":
			b.Asked = false // reopening the board asks again
			b.Message, b.Failure = "The board did not load.", e.Err
			return
		default:
			held := b.cards
			b.Loaded, b.Unavailable = true, false
			b.cards = nil
			for _, c := range e.Cards {
				b.put(c)
			}
			// A notification that overtook the answer is newer: it may
			// replace a card in the answer or bring one the answer
			// predates. put keeps whichever copy is newer and leaves out a
			// card archived since.
			for _, c := range held {
				if c.Rev > e.Rev || slices.ContainsFunc(b.cards, func(x Card) bool { return x.ID == c.ID }) {
					b.put(c)
				} else {
					// Left out of the board as it stood at e.Rev, a card held
					// from before then has left it, archived by then: no copy
					// as old as that may bring it back.
					b.leftBy(c.ID, e.Rev)
				}
			}
			b.Rev = max(b.Rev, e.Rev)
			b.setPages(e.Pages)
			// relay is answering: a call for the live links that failed
			// is made again.
			r.askLinks()
		}
		r.keepBoardSelection()
	case CardsChanged:
		var changedIDs []int64
		for _, c := range e.Cards {
			if b.put(c) {
				changedIDs = append(changedIDs, c.ID)
			}
		}
		b.Rev = max(b.Rev, e.Rev)
		if e.HasPages {
			b.setPages(e.Pages)
		}
		r.keepBoardSelection()
	case CardOpDone:
		sent := b.Sent
		if b.Sending == e.CardID {
			b.Sending, b.SendingOp, b.Sent = 0, "", nil
		}
		defer r.rebaseChained(e)
		if b.Message == busyNotice {
			b.Message = ""
		}
		if e.Err != "" {
			b.Message, b.Failure = refusedNotice, e.Err
			if sent != nil && sent.Card == e.CardID {
				r.reopen(*sent)
			}
			return
		}
		if b.Message == refusedNotice {
			// relay took the op; the refusal before it no longer holds.
			b.Message, b.Failure = "", ""
		}
		if e.Card != nil {
			b.put(*e.Card)
			if e.Unchanged {
				b.Message = "Nothing to change."
			} else if e.Card.Status == CardArchived {
				b.Message = "Archived card " + strconv.FormatInt(e.CardID, 10) + "."
			}
		}
		r.keepBoardSelection()
	}
}

// rebaseChained gives a field opened by the Enter that saved the one before
// it the card's rev as now held, once relay has answered that op: the only
// change since the field opened is the operator's own, so what they type
// is not refused for it.
func (r *reducer) rebaseChained(e CardOpDone) {
	b := &r.a.Board
	in := b.Input
	if in == nil || !in.Chained || in.Card != e.CardID {
		return
	}
	i := slices.IndexFunc(b.cards, func(c Card) bool { return c.ID == in.Card })
	if i < 0 {
		return
	}
	if b.cards[i].ArmRev() != in.ArmRev {
		// A role changed the card while she typed. Her Seen stays the rev
		// she read, so relay refuses the save and she looks again.
		b.Input = &BoardInput{Card: in.Card, Op: in.Op, Prompt: in.Prompt, Text: in.Text, Was: in.Was, At: in.At, ArmRev: in.ArmRev}
		return
	}
	op := in.Op
	op.Seen = int64p(b.cards[i].Rev)
	b.Input = &BoardInput{Card: in.Card, Op: op, Prompt: in.Prompt, Text: in.Text, Was: in.Was, At: in.At, ArmRev: in.ArmRev}
}

// reopen gives the operator back the text relay refused, in the input
// it was typed in, unless they have since moved on to another input or a
// confirm, or the card has left the board. An edit takes the rev of the
// card as now held, so the operator, who has just read why relay refused,
// can send it again on purpose; Was is cleared so Enter always sends.
//
// The refusal can come after the operator has gone to another card. The
// refused card is then selected again, and the cursor goes to its title:
// the line it was on was chosen on the other card, and names nothing the
// operator chose on this one.
func (r *reducer) reopen(in BoardInput) {
	b := &r.a.Board
	if b.Input != nil || b.Confirm != 0 {
		return
	}
	i := slices.IndexFunc(b.cards, func(c Card) bool { return c.ID == in.Card })
	if i < 0 {
		return
	}
	// She has read why relay refused, so what she typed may be sent again
	// against the card as it is now, unless a role changed it since the
	// input opened: that she has not seen, so her Seen stays what it was
	// and relay refuses again until she looks (relay#238).
	if in.Op.Seen != nil && b.cards[i].ArmRev() == in.ArmRev {
		in.Op.Seen = int64p(b.cards[i].Rev)
	}
	in.Op.Text, in.Was = nil, ""
	in.At = len([]rune(in.Text))
	if b.SelID != in.Card {
		b.Line, b.Col, b.Box = 0, 0, nil
	}
	b.SelID = in.Card
	b.Input = &in
}

// askCards asks relay for the board once the connection can take it,
// whether the pane shows the board or not, so the pane can count the
// cards and relay sends the changes after. It asks again only after a
// failure or a refresh.
func (r *reducer) askCards() {
	b := &r.a.Board
	if !b.Asked && !b.Unavailable && r.a.Live {
		b.Asked = true
		r.emit(RequestCards{})
	}
}

func intp(n int) *int       { return &n }
func strp(s string) *string { return &s }
func int64p(n int64) *int64 { return &n }
func opOn(op string) CardOp { return CardOp{Op: op} }
func nextCell(st string) string {
	switch st {
	case CellOpen:
		return CellDone
	case CellDone:
		return CellSkip
	}
	return CellOpen
}

// boardKey handles a key while the pane shows the board.
func (r *reducer) boardKey(e PaneKey) {
	b := &r.a.Board
	if in := b.Input; in != nil {
		r.inputKey(e, in)
		return
	}
	if b.Confirm != 0 {
		id, rev := b.Confirm, b.ConfirmRev
		b.Confirm, b.ConfirmRev = 0, 0
		if e.Action == PaneYes {
			op := opOn("archive")
			op.Seen = int64p(rev) // relay refuses it if the card has changed since
			r.sendOp(id, op)
		} else {
			b.Message = "Archive cancelled."
		}
		return
	}
	b.Message, b.Failure = "", ""
	if b.Links != nil {
		r.boardLinksKey(e)
		return
	}
	c, i := BoardCard(*b)
	switch e.Action {
	case PaneLinks:
		if i >= 0 && len(CardLinks(c, r.a.Links)) > 0 {
			b.SelID = c.ID
			b.Links = &LinkList{Card: c.ID, Sel: firstBroken(CardLinks(c, r.a.Links)), Sending: b.LinkOut}
			b.LinkOut = nil
		} else {
			b.Message = NoLinksNote
		}
	case PaneRefresh:
		b.Asked = false
		r.askLinks()
		r.askCards()
	case PaneUp, PaneDown, PagePrev, PageNext, PaneTab, PaneBackTab, PaneTop, PaneBottom:
		d := map[PaneAction]int{PaneUp: -1, PaneDown: 1, PagePrev: -scrollPage, PageNext: scrollPage, PaneTab: 1, PaneBackTab: -1}[e.Action]
		tab := e.Action == PaneTab || e.Action == PaneBackTab
		page := e.Action == PagePrev || e.Action == PageNext
		ends := e.Action == PaneTop || e.Action == PaneBottom
		switch {
		case i < 0:
		case b.Detail && c.Kind == CardSurface && (ends || !page):
			// A page of controls: up and down (j and k) move through every
			// control, and the window follows the focused one; tab moves
			// the same way round the ring; home and end go to the ends.
			r.moveControl(c, e)
		case b.Detail && (page || c.Scrolls() && !tab):
			// The page keys scroll every open card, and up and down scroll
			// one read like a page. The focus stays where it is.
			r.scrollCard(c, e)
		case b.Detail && c.Scrolls():
			// Tab moves the focus from box to box, as in a form.
			r.focusNext(c, d, e.Card)
		case b.Detail:
			// A list: up, down and tab move the selection, and the window
			// follows it.
			b.Line = min(max(BoardLine(*b, c)+d, 0), c.Lines()-1)
			if ends {
				b.Line = 0
				if e.Action == PaneBottom {
					b.Line = c.Lines() - 1
				}
			}
			b.Box = nil
			b.ScrollCard, b.Follow = c.ID, true
			if v := e.Card; v != nil && v.Card == c.ID {
				b.Scroll = v.Top
			}
		default:
			// The list holds the cards on no page. The selection may be on
			// one that is on a page (it was open there), and then a key
			// starts from the list's first card.
			l := b.Shown(PageBoard)
			if len(l) > 0 {
				k := max(slices.IndexFunc(l, func(x Card) bool { return x.ID == c.ID }), 0)
				to := min(max(k+d, 0), len(l)-1)
				switch e.Action {
				case PaneTop:
					to = 0
				case PaneBottom:
					to = len(l) - 1
				}
				b.SelID = l[to].ID
			}
		}
	case PaneLeft, PaneRight:
		// Only a tracker's columns move sideways; on a page of controls
		// they do nothing (a choice is a vertical list, picked with
		// space or enter).
		if b.Detail && c.Kind == CardTracker && len(c.Columns) > 0 {
			d := 1
			if e.Action == PaneLeft {
				d = -1
			}
			b.Col = min(max(BoardCol(*b, c)+d, 0), len(c.Columns)-1)
		}
	case PaneEnter:
		switch {
		case i < 0:
		case !b.Detail:
			b.SelID, b.Detail, b.Line, b.Col, b.Box = c.ID, true, 0, 0, nil
			b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
		case c.Kind == CardSurface && BoardLine(*b, c) > 0:
			// On a control, enter does what space does: ticks, chooses the
			// highlighted option, starts typing in a field, presses a button.
			r.lineKey(c, e, 0)
		default:
			// Enter is the only way into text (relay#271, #302): on the title
			// and on an item, a row or a column it edits, and on a "+ add" line
			// it opens the editor for the new one.
			r.startLine(c)
		}
	case PaneEsc:
		if pg := b.OpenPage(); pg != nil && pg.Kind == PagePage {
			// A page is left whole: esc is back to where the operator came from.
			r.a.PaneFocus = false
		} else if b.Detail {
			b.Detail, b.Box = false, nil
			b.Scroll, b.ScrollCard, b.Follow = 0, 0, false
		} else {
			r.a.PaneFocus = false
		}
	case PaneMark:
		// Space ticks a box, chooses the highlighted option and presses a
		// button. It never starts typing: that is Enter on a text field
		// (relay#271).
		if i >= 0 && b.Detail && !onTextField(c, BoardLine(*b, c)) {
			r.lineKey(c, e, 0)
		}
	case PaneArchive:
		if i >= 0 {
			b.SelID = c.ID
			b.Confirm, b.ConfirmRev = c.ID, c.Rev
		}
	}
}

// onTextField says line of surface card c is a text field.
func onTextField(c Card, line int) bool {
	if c.Kind != CardSurface || line <= 0 || line > len(c.Inputs()) {
		return false
	}
	in := c.Inputs()[line-1]
	return in.Kind == a2ui.KindText && !in.Button
}

// lineKey acts on the focused line of the open card (d 0: x or enter; -1
// and 1: left and right on a choice) only while it is on the screen. On
// one scrolled out of sight it brings it back into view instead, so what
// the key acts on is always what the operator sees. It says nothing: a
// notice would take rows from the pane, and on a short one leave no room
// to show the box. A button is pressed only on the word of the pane that
// it is on the screen; no word means no press.
func (r *reducer) lineKey(c Card, e PaneKey, d int) {
	b := &r.a.Board
	if v := e.Card; v != nil && BoardLine(*b, c) > 0 && (v.Card != c.ID || !v.Shown) {
		b.Follow = true
	} else if v == nil && pressing(r.a) != "" {
		// no word of the pane, no press
	} else {
		r.markWith(c, d)
	}
}

// firstBroken is the first broken link's place in a list, or 0: the list
// opens on the link the operator most likely came for.
func firstBroken(links []ShownLink) int {
	return max(slices.IndexFunc(links, func(l ShownLink) bool { return !l.Live }), 0)
}

// BoardLinks is the card the list of links is open for and its links, as
// they stand. ok is false when no list is open or its card has gone.
func BoardLinks(b Board, live Links) (c Card, links []ShownLink, ok bool) {
	if b.Links == nil {
		return Card{}, nil, false
	}
	i := slices.IndexFunc(b.cards, func(c Card) bool { return c.ID == b.Links.Card })
	if i < 0 {
		return Card{}, nil, false
	}
	return b.cards[i], CardLinks(b.cards[i], live), true
}

// boardLinksKey handles a key while the list of a card's links is open:
// it selects, asks to keep a broken link or to drop a live one, takes
// the answer, and closes.
func (r *reducer) boardLinksKey(e PaneKey) {
	b := &r.a.Board
	_, links, ok := BoardLinks(*b, r.a.Links)
	if !ok {
		b.closeLinks()
		return
	}
	act, delta := linkNothing, 0
	asked := b.Links.Ask != nil
	switch e.Action {
	case PaneUp, PaneBackTab:
		act, delta = linkMove, -1
	case PaneDown, PaneTab:
		act, delta = linkMove, 1
	case PagePrev:
		act, delta = linkMove, -scrollPage
	case PageNext:
		act, delta = linkMove, scrollPage
	case PaneEnter:
		act = linkKeep
	case PaneDrop:
		act = linkDrop
	case PaneYes:
		act = linkYes
	case PaneEsc, PaneLinks:
		if !asked {
			b.closeLinks()
			return
		}
	case PaneRefresh:
		if !asked {
			b.Asked = false
			r.askLinks()
			r.askCards()
			return
		}
	}
	if asked && act != linkYes {
		act = linkNo
	}
	next, msg, send := b.Links.step(links, act, delta)
	b.Links = &next
	b.Message = msg
	if send != nil {
		r.emit(SendLink{Address: send.Sends(), Keep: send.Keep})
	}
}

// keepBoardLinks keeps the list of links in step with the board: it
// closes when its card has gone, and its question is dropped when the
// link it was asked about is no longer there as it was.
func (r *reducer) keepBoardLinks() {
	b := &r.a.Board
	if b.Links == nil {
		return
	}
	_, links, ok := BoardLinks(*b, r.a.Links)
	if !ok {
		b.closeLinks()
		return
	}
	next, cancelled := b.Links.kept(links)
	b.Links = &next
	if cancelled {
		b.Message, b.Failure = LinkChangedNote, ""
	}
}

// boardLinkDone takes relay's answer to a keep or drop the board's list
// sent, and says what came of it.
func (r *reducer) boardLinkDone(e LinkDone) {
	b := &r.a.Board
	if b.Links != nil {
		if next, msg, failure, ok := b.Links.done(e); ok {
			b.Links = &next
			b.Message, b.Failure = msg, failure
		}
		return
	}
	// Its list was closed before relay answered: the answer is said all
	// the same.
	if b.LinkOut.sent(e) {
		b.LinkOut = nil
		b.Message, b.Failure = linkOutcome(e)
	}
}

// closeLinks closes the list of links. A keep or a drop still on its way
// to relay is kept, so relay's answer is said when it comes.
func (b *Board) closeLinks() {
	if out := b.Links.closed(); out != nil {
		b.LinkOut = out
	}
	b.Links = nil
}

// keepConfirm cancels the archive question when its card has changed:
// the operator answers about the card they were shown, and only that.
func (r *reducer) keepConfirm() {
	b := &r.a.Board
	if b.Confirm == 0 {
		return
	}
	i := slices.IndexFunc(b.cards, func(c Card) bool { return c.ID == b.Confirm })
	if i >= 0 && b.cards[i].Rev != b.ConfirmRev {
		b.Confirm, b.ConfirmRev = 0, 0
		b.Message, b.Failure = "The card changed, so it was not archived. Look at it again.", ""
	}
}

// refusedNotice heads relay's refusal of an op. It goes when relay takes
// the next op, or when the operator closes the input it reopened.
const refusedNotice = "Refused."

// busyNotice is what a key that came while an op was on its way says.
// It goes when the op is done.
const busyNotice = "Still sending the last change; that key was not sent."

// busy says an op is on its way, and says so.
func (r *reducer) busy() bool {
	b := &r.a.Board
	if b.Sending != 0 {
		b.Message = busyNotice
		return true
	}
	return false
}

func (r *reducer) sendOp(card int64, op CardOp) {
	b := &r.a.Board
	if r.busy() {
		return
	}
	b.Sending, b.SendingOp = card, op.Op
	r.emit(SendCardOp{Card: card, Op: op})
}

// MaxField is the longest text, in characters, relay takes from a text
// field of a surface.
const MaxField = 200

// startField opens the one-line input on a text field of the open
// surface card. The op it sends names the field by its path and the rev
// of the card the operator was looking at, so relay refuses it if the
// card has changed since. A value that came from outside starts empty,
// as an edit's does: what the operator sends is the operator's.
func (r *reducer) startField(c Card, in a2ui.Input) {
	// Opening a field sends nothing, so an op still on its way for the field
	// before it does not hold it back: what is typed waits for relay's answer
	// to that op to name the rev it is sent against (see BoardInput.Chained),
	// and is refused as busy only if Enter comes before the answer.
	r.openField(c, in, r.a.Board.Sending == c.ID)
}

// openField opens the one-line input on a text field. chained says it is
// opened by the Enter that saved the field before it, while that op is
// still on its way, so it is not held back for it (see BoardInput.Chained).
func (r *reducer) openField(c Card, in a2ui.Input, chained bool) {
	b := &r.a.Board
	op := opOn("input")
	op.Path, op.Seen = strp(in.Path), int64p(c.Rev)
	field := &BoardInput{Card: c.ID, Op: op, Prompt: in.Label, Chained: chained, ArmRev: c.ArmRev()}
	if !c.Surface.Outsider {
		field.Text, field.Was = in.Text, in.Text
		field.At = len([]rune(in.Text))
	}
	b.SelID = c.ID
	b.Input = field
}

// pick chooses the highlighted option of a choice of the open surface
// card. relay is asked for it and the card is drawn as relay answers. An
// option that is already the choice changes nothing.
func (r *reducer) pick(c Card, in a2ui.Input) {
	n := len(in.Options)
	if n == 0 {
		return
	}
	opt := min(max(r.a.Board.Opt, 0), n-1)
	if len(in.Picked) == 1 && in.Picked[0] == in.Options[opt].Value {
		return
	}
	op := opOn("input")
	op.Path, op.Value, op.Seen = strp(in.Path), []string{in.Options[opt].Value}, int64p(c.Rev)
	r.sendOp(c.ID, op)
}

// markWith is mark, or for d -1 and 1 the left and right keys on a choice.
func (r *reducer) markWith(c Card, d int) {
	b := &r.a.Board
	line := BoardLine(*b, c)
	switch {
	case c.Kind == CardChecklist && onLine(c, line, LineItem) && d == 0:
		it := c.Items[line-1]
		op := opOn("tick")
		if it.Done {
			op.Op = "untick"
		}
		op.Item = intp(it.ID)
		r.sendOp(c.ID, op)
	case c.Kind == CardSurface && line > 0:
		// The board never writes the value itself: it asks relay for the
		// opposite of what it holds and shows what relay answers.
		in := c.Inputs()[line-1]
		if in.Button {
			// A button is pressed, never run here: relay does what it
			// stands for and sends the card as it then is.
			op := opOn("press")
			op.Component, op.Seen = strp(in.ID), int64p(c.Rev)
			r.sendOp(c.ID, op)
			break
		}
		if in.Kind == a2ui.KindText {
			r.startField(c, in)
			break
		}
		if in.Kind == a2ui.KindChoice {
			r.pick(c, in)
			break
		}
		on := !in.On
		op := opOn("input")
		op.Path, op.Value, op.Seen = &in.Path, on, int64p(c.Rev)
		r.sendOp(c.ID, op)
	case c.Kind == CardTracker && onLine(c, line, LineRow) && len(c.Columns) > 0 && d == 0:
		row, col := c.Rows[line-1], c.Columns[BoardCol(*b, c)]
		op := opOn("set")
		op.Row, op.Column = intp(row.ID), intp(col.ID)
		op.State = strp(nextCell(c.CellState(row.ID, col.ID)))
		r.sendOp(c.ID, op)
	}
}

// onLine says line of card c is a line of kind k.
func onLine(c Card, line int, k LineKind) bool {
	got, _ := c.LineAt(line)
	return got == k
}

// startLine opens the editor for the selected line of the open card, which
// is what Enter does there: a title, an item, a row or a column is edited
// as it stands, and a "+ add" line opens the editor for a new one. It
// starts nothing on a line that has no text of the operator's to write (a
// note, a surface's control).
func (r *reducer) startLine(c Card) bool {
	b := &r.a.Board
	line := BoardLine(*b, c)
	kind, at := c.LineAt(line)
	var op CardOp
	var prompt string
	var t CardText
	switch {
	case kind == LineAddItem:
		op, prompt = opOn("add"), "new item"
	case kind == LineAddRow:
		op, prompt = opOn("add_row"), "new row"
	case kind == LineAddColumn:
		op, prompt = opOn("add_column"), "new column"
	case kind == LineTitle:
		op, prompt, t = opOn("retitle"), "title", c.Title
	case kind == LineColumn:
		col := c.Columns[at]
		op, prompt, t = opOn("rename_column"), "column "+strconv.Itoa(col.ID), col.CardText
		op.Column = intp(col.ID)
	case kind == LineItem:
		it := c.Items[at]
		op, prompt, t = opOn("edit"), "item "+strconv.Itoa(it.ID), it.CardText
		op.Item = intp(it.ID)
	case kind == LineRow:
		row := c.Rows[at]
		op, prompt, t = opOn("rename_row"), "row "+strconv.Itoa(row.ID), row.CardText
		op.Row = intp(row.ID)
	default:
		// A surface's controls are ticked, typed in and pressed, not
		// renamed, and a note has no line but its title.
		return false
	}
	if r.busy() {
		return false
	}
	in := &BoardInput{Card: c.ID, Op: op, Prompt: prompt, ArmRev: c.ArmRev()}
	if kind != LineAddItem && kind != LineAddRow && kind != LineAddColumn {
		// An edit starts with the text as it is, unless that text came from
		// outside: what the operator sends is the operator's, so it starts
		// empty rather than make vouching for outside text one key away.
		op.Seen = int64p(c.Rev)
		in.Op = op
		if !t.Outsider {
			in.Text, in.Was = t.Text, t.Text
			in.At = len([]rune(t.Text))
		}
	}
	b.SelID = c.ID
	b.Input = in
	return true
}

// inputKey types into the one-line input, sends it, or cancels it.
func (r *reducer) inputKey(e PaneKey, in *BoardInput) {
	b := &r.a.Board
	switch e.Action {
	case PaneChar:
		ins := []rune(typed(e.Text))
		rs := []rune(in.Text)
		if in.Op.Op == "input" {
			// A text field takes one line of at most MaxField characters.
			ins = ins[:min(len(ins), max(MaxField-len(rs), 0))]
		}
		at := in.cursor()
		text := string(slices.Concat(rs[:at], ins, rs[at:]))
		b.Input = in.edited(text, at+len(ins))
	case PaneBackspace:
		rs, at := []rune(in.Text), in.cursor()
		if at > 0 {
			rs = slices.Delete(rs, at-1, at)
			at--
		}
		b.Input = in.edited(string(rs), at)
	case PaneDelete:
		rs, at := []rune(in.Text), in.cursor()
		if at < len(rs) {
			rs = slices.Delete(rs, at, at+1)
		}
		b.Input = in.edited(string(rs), at)
	case PaneLeft:
		b.Input = in.edited(in.Text, max(in.cursor()-1, 0))
	case PaneRight:
		b.Input = in.edited(in.Text, min(in.cursor()+1, len([]rune(in.Text))))
	case PaneTop:
		b.Input = in.edited(in.Text, 0)
	case PaneBottom:
		b.Input = in.edited(in.Text, len([]rune(in.Text)))
	case PaneEsc:
		b.Input = nil
		if b.Message == refusedNotice {
			b.Message, b.Failure = "", ""
		}
	case PaneEnter, PaneTab, PaneBackTab:
		if !slices.ContainsFunc(b.cards, func(c Card) bool { return c.ID == in.Card }) {
			b.Message, b.Failure = editorGoneNote(in.Card), "" // nothing to send it to
			return
		}
		// A field is saved and the focus moves on to the next control (tab
		// goes back with shift+tab). Only a field moves on: the board's
		// other one-line inputs end where they are.
		field := in.Op.Op == "input"
		move := func() {
			if !field {
				return
			}
			if c, ok := b.Card(in.Card); ok && c.Kind == CardSurface {
				d := 1
				if e.Action == PaneBackTab {
					d = -1
				}
				was := BoardLine(*b, c)
				r.focusNext(c, d, nil)
				// Enter that saves a field and moves on to another text
				// field opens it for typing, so a form fills in one go.
				// Tab and shift+tab only move, and so does Enter on a
				// choice or a button: typing starts only where the
				// operator asked for it.
				if line := BoardLine(*b, c); e.Action == PaneEnter && line > was {
					if next := c.Inputs()[line-1]; next.Kind == a2ui.KindText && !next.Button {
						r.openField(c, next, true)
					}
				}
			}
		}
		if e.Action != PaneEnter && !field {
			return
		}
		if in.Was != "" && in.Text == in.Was {
			b.Input = nil
			b.Message = "Unchanged."
			move()
			return
		}
		if r.busy() {
			return
		}
		b.Input = nil
		op := in.Op
		if field {
			op.Value = in.Text // a field's text is its value, empty included
		} else {
			op.Text = strp(in.Text)
		}
		r.sendOp(in.Card, op)
		b.Sent = in
		move()
	}
}

// typed is the text a key typed, as the input takes it: one line, and
// only characters that print. Spacing becomes a space.
func typed(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			b.WriteByte(' ')
		case printable(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}
