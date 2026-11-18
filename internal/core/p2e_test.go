package core

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// P2e: a button waits only after a role changes its card (decision 11,
// relay#306). relay sends each card roleRev next to rev, and the client
// keys the wait, and what the operator last saw, on it.

// nameForm is a card with one text field straight above its button, as a
// role left it at roleRev: the last field is the one before the button.
func nameForm(rev, roleRev int64, name string) Card {
	c := formCard(rev, name)
	c.RoleRev = roleRev
	c.Surface.A2UI.Components["root"] = a2ui.Component{ID: "root", Type: "Column",
		Props: map[string]any{"children": []any{"name", "add"}}}
	return c
}

// keyLive is a live key of the pane at at, with the frame showing the
// focused line whole, and then the frame the shell draws after it: every
// button whole.
func keyLive(s Single, at time.Time, a PaneAction) (Single, []Effect) {
	s, fx := feedS(s, KeyPressed{At: at}, PaneKey{At: at, Action: a, Card: onScreen()})
	return framed(s, at), fx
}

// framed is the frame the shell draws at at with every button of card 10
// whole on the screen.
func framed(s Single, at time.Time) Single {
	return DrawnSingle(s, CardDrawn{At: at, Card: *onScreen()})
}

func typeAt(s Single, at time.Time, text string) Single {
	for _, r := range text {
		s, _ = ReduceSingle(s, PaneKey{At: at, Action: PaneChar, Text: string(r)})
	}
	return s
}

func pressOps(fx []Effect) []CardOp {
	var out []CardOp
	for _, o := range effectsOf[SendCardOp](fx) {
		if o.Op.Op == "press" {
			out = append(out, o.Op)
		}
	}
	return out
}

// Save the last field, then press at once: a live key well under ArmDelay
// after the save and after relay's answer to it. The press goes through.
func TestAPressRightAfterSavingTheLastFieldGoesThrough(t *testing.T) {
	s := opened(nameForm(10, 10, ""), 1) // the Name field, the card came at t0
	later := t0.Add(time.Hour)           // she has been filling the page in for a while
	s, _ = keyLive(s, later, PaneEnter)  // starts typing
	s = typeAt(s, later, "Harbor Fund")
	s, fx := keyLive(s, later, PaneEnter) // saves; the focus moves to the button
	if len(effectsOf[SendCardOp](fx)) != 1 {
		t.Fatalf("the save was not sent: %v", fx)
	}
	if c := mustCard(s); !c.Inputs()[BoardLine(s.Board, c)-1].Button {
		t.Fatal("the focus did not land on the button")
	}
	// relay answers: the form with her value, rev 11, roleRev as it was.
	answer := nameForm(11, 10, "Harbor Fund")
	at := later.Add(30 * time.Millisecond)
	s, _ = feedS(s, CardOpDone{At: at, CardID: 10, Card: &answer})
	s, _ = feedS(s, CardsChanged{At: at, Rev: 11, Cards: []Card{answer}})
	s = framed(s, at)
	at = at.Add(20 * time.Millisecond)
	s, fx = keyLive(s, at, PaneMark)
	ops := pressOps(fx)
	if len(ops) != 1 || *ops[0].Seen != 11 || *ops[0].Component != "add" {
		t.Fatalf("a press 50ms after her own save: %+v (notice %q)", ops, s.State.Message.Text)
	}
}

// A role changing the card still starts the wait, whatever the rev did.
func TestARolesChangeStillArmsTheButtonAgain(t *testing.T) {
	s := opened(nameForm(10, 10, "x"), 2) // on the button
	later := t0.Add(time.Hour)
	// Her own save: rev moves, roleRev does not.
	own := nameForm(11, 10, "x")
	s, _ = feedS(s, CardsChanged{At: later, Rev: 11, Cards: []Card{own}})
	s = framed(s, later)
	if _, fx := keyLive(s, later.Add(time.Millisecond), PaneMark); len(pressOps(fx)) != 1 {
		t.Fatal("her own save started the wait")
	}
	// A role's change: both move.
	s = opened(nameForm(10, 10, "x"), 2)
	role := nameForm(12, 12, "x")
	s, _ = feedS(s, CardsChanged{At: later, Rev: 12, Cards: []Card{role}})
	s = framed(s, later)
	s, fx := keyLive(s, later.Add(ArmDelay-time.Millisecond), PaneMark)
	if len(pressOps(fx)) != 0 || s.State.Message.Text != TooSoonNote {
		t.Fatalf("a press right after a role's change was taken: %v %q", fx, s.State.Message.Text)
	}
	if _, fx = keyLive(s, later.Add(ArmDelay), PaneMark); len(pressOps(fx)) != 1 {
		t.Fatal("the press was not armed ArmDelay after the role's change")
	}
}

// Over any run of her own saves (rev moves, roleRev stays) and a role's
// changes (both move), a live key on the focused button whole on screen is
// taken exactly when ArmDelay has passed since the last role's change or the
// card coming on screen, however many saves came between.
func TestOnlyARolesChangeStartsTheWait(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := opened(nameForm(10, 10, ""), 2)
		at := t0
		rev, roleRev := int64(10), int64(10)
		cameAt := t0
		for range rapid.IntRange(1, 40).Draw(t, "steps") {
			at = at.Add(time.Duration(rapid.IntRange(0, 900).Draw(t, "ms")) * time.Millisecond)
			switch rapid.IntRange(0, 3).Draw(t, "what") {
			case 3: // the cursor leaves the button and comes back
				s, _ = keyLive(s, at, PaneBackTab)
				s, _ = keyLive(s, at, PaneTab)
			case 0: // her own save
				rev++
				s, _ = feedS(s, CardsChanged{At: at, Rev: rev, Cards: []Card{nameForm(rev, roleRev, "x")}})
				s = framed(s, at)
			case 1: // a role's change
				rev++
				roleRev = rev
				cameAt = at
				s, _ = feedS(s, CardsChanged{At: at, Rev: rev, Cards: []Card{nameForm(rev, roleRev, "x")}})
				s = framed(s, at)
			default: // a live press
				s.Board.Sending = 0
				_, fx := keyLive(s, at, PaneMark)
				got := len(pressOps(fx)) == 1
				if want := at.Sub(cameAt) >= ArmDelay; got != want {
					t.Fatalf("press %v after the last role change or the card coming: taken %v, want %v", at.Sub(cameAt), got, want)
				}
			}
		}
	})
}

// A role's change while she types is not hers to have seen: what she types
// keeps the rev she read, so relay refuses it. Her own change leaves her
// Seen following the card (relay#238).
func TestARoleChangeWhileTypingKeepsWhatSheSaw(t *testing.T) {
	s := opened(nameForm(10, 10, ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, "x")
	s, _ = boardKeys(s, PaneEnter) // sent against rev 10
	// A role relabelled the field in between.
	role := nameForm(12, 12, "")
	s, _ = feedS(s, CardsChanged{At: t0, Rev: 12, Cards: []Card{role}})
	s, _ = feedS(s, CardOpDone{At: t0, CardID: 10, Err: "Card 10 has changed since rev 10. Read the card again before you change it."})
	in := s.Board.Input
	if in == nil || in.Text != "x" || *in.Op.Seen != 10 {
		t.Fatalf("a role's change was taken as seen: %+v", in)
	}
	// Her own save in between: the rev moved and the role's did not.
	s = opened(nameForm(10, 10, ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, "x")
	s, _ = boardKeys(s, PaneEnter)
	own := nameForm(12, 10, "")
	s, _ = feedS(s, CardsChanged{At: t0, Rev: 12, Cards: []Card{own}})
	s, _ = feedS(s, CardOpDone{At: t0, CardID: 10, Err: "Card 10 has changed since rev 10. Read the card again before you change it."})
	if in := s.Board.Input; in == nil || *in.Op.Seen != 12 {
		t.Fatalf("her own change was not followed: %+v", in)
	}
}

// drawn tells the core what the frame shows, at at: the buttons whole in it.
func drawn(s Single, at time.Time, whole ...string) Single {
	return DrawnSingle(s, CardDrawn{At: at, Card: CardScroll{Card: 10, Max: 5, Page: 3, Shown: true, Whole: whole}})
}

// A button that comes on screen in the same frame the focus reaches it (Tab
// from a field above the fold) is armed from then, not from when its card
// came: its whole label has not been in front of her until now.
func TestAButtonFirstWholeWhenTheFocusReachesItWaits(t *testing.T) {
	s := opened(buttonCard(10), 1) // the card came at t0, the cursor on its box
	s = drawn(s, t0)               // the frame shows no button whole
	later := t0.Add(time.Hour)
	s, _ = feedS(s, KeyPressed{At: later}, PaneKey{At: later, Action: PaneTab,
		Card: &CardScroll{Card: 10, Max: 5, Page: 3, Shown: true}})
	s = drawn(s, later, "set") // the key scrolled the button in
	if on, _ := PressArming(s.App, later); !on {
		t.Fatal("the cursor is not on a button")
	}
	s, fx := keyLive(s, later.Add(10*time.Millisecond), PaneMark)
	if len(pressOps(fx)) != 0 {
		t.Fatal("a button first whole 10ms ago was pressed")
	}
	s.Board.Sending = 0
	if _, fx = keyLive(s, later.Add(ArmDelay), PaneMark); len(pressOps(fx)) != 1 {
		t.Fatal("the press was not armed ArmDelay after the button was first whole")
	}
}

// Her own save never starts a wait, even when the cursor left the button
// and came back: save, move up to the field, relay answers, move down, press.
func TestSaveThenArrowBackToTheButtonStillPressesAtOnce(t *testing.T) {
	s := opened(nameForm(10, 10, ""), 1)
	later := t0.Add(time.Hour)
	s, _ = keyLive(s, later, PaneEnter)
	s = typeAt(s, later, "Harbor Fund")
	s, _ = keyLive(s, later, PaneEnter) // saves; the focus moves to the button
	s, _ = keyLive(s, later, PaneBackTab)
	if c := mustCard(s); BoardLine(s.Board, c) != 1 {
		t.Fatalf("shift+tab left the cursor on line %d", BoardLine(s.Board, c))
	}
	answer := nameForm(11, 10, "Harbor Fund")
	at := later.Add(30 * time.Millisecond)
	s, _ = feedS(s, CardOpDone{At: at, CardID: 10, Card: &answer})
	s, _ = feedS(s, CardsChanged{At: at, Rev: 11, Cards: []Card{answer}})
	s = framed(s, at)
	s, _ = keyLive(s, at, PaneTab)
	s, fx := keyLive(s, at.Add(50*time.Millisecond), PaneMark)
	if ops := pressOps(fx); len(ops) != 1 {
		t.Fatalf("a press after her own save and a move back: %v (notice %q)", ops, s.State.Message.Text)
	}
}

// A role's change between a chained save and relay's answer to it is not
// hers to have seen: the next field keeps the rev it opened at.
func TestARoleChangeBetweenAChainedSaveAndItsAnswerIsNotSeen(t *testing.T) {
	s := opened(twoFieldForm(10, "", ""), 1)
	s, _ = boardKeys(s, PaneEnter)
	s = typeText(s, "Harbor Fund")
	s, _ = boardKeys(s, PaneEnter) // saves; Due date opens, chained
	s = typeText(s, "June")
	role := twoFieldForm(11, "", "")
	role.RoleRev = 11
	s, _ = feedS(s, CardsChanged{At: t0, Rev: 11, Cards: []Card{role}})
	answer := twoFieldForm(12, "Harbor Fund", "")
	answer.RoleRev = 11
	s, _ = feedS(s, CardOpDone{At: t0, CardID: 10, Card: &answer})
	if in := s.Board.Input; in == nil || in.Op.Seen == nil || *in.Op.Seen != 10 {
		t.Fatalf("a role's change was taken as seen: %+v", in)
	}
}

// relay#311: a card open while the terminal is too small to draw it, a
// role changes it, and the first real frame comes an hour later. No frame
// was ever seen showing the new label, so the first one starts the wait: a
// Tab and a press within ArmDelay of it are refused, and a press ArmDelay
// after it goes through.
func TestAButtonFirstDrawnAnHourAfterARoleChangedItWaits(t *testing.T) {
	s := opened(buttonCard(10), 1) // the box; frames at t0 showed every button
	// The terminal shrinks below what can draw anything.
	s = DrawnSingle(s, CardDrawn{At: t0.Add(time.Second)})
	// A role changes the card while nothing is drawn.
	role := buttonCard(11)
	role.RoleRev = 11
	s, _ = feedS(s, CardsChanged{At: t0.Add(time.Minute), Rev: 11, Cards: []Card{role}})
	s = DrawnSingle(s, CardDrawn{At: t0.Add(time.Minute)})
	// An hour later the terminal grows, and the first real frame shows every
	// button whole.
	later := t0.Add(time.Hour)
	s = framed(s, later)
	s, _ = keyLive(s, later.Add(10*time.Millisecond), PaneTab) // onto "set"
	s, fx := keyLive(s, later.Add(20*time.Millisecond), PaneMark)
	if len(pressOps(fx)) != 0 || s.State.Message.Text != TooSoonNote {
		t.Fatalf("a press 20ms after the first frame was taken: %v, note %q", fx, s.State.Message.Text)
	}
	s.Board.Sending = 0
	if s, fx = keyLive(s, later.Add(ArmDelay-time.Millisecond), PaneMark); len(pressOps(fx)) != 0 {
		t.Fatal("a press just under ArmDelay after the first frame was taken")
	}
	s.Board.Sending = 0
	if _, fx = keyLive(s, later.Add(ArmDelay), PaneMark); len(pressOps(fx)) != 1 {
		t.Fatalf("a press ArmDelay after the first frame was refused")
	}
}

// A frame that shows nothing, and a card not on the screen, clear the wait
// of every button: nothing seen is nothing armed.
func TestAFrameThatDrawsNothingClearsEveryButtonsWait(t *testing.T) {
	s := opened(buttonCard(10), 2)
	if _, ops := press(s, t0.Add(ArmDelay)); len(ops) != 1 {
		t.Fatal("not armed after ArmDelay of whole frames")
	}
	s = DrawnSingle(s, CardDrawn{At: t0.Add(ArmDelay)}) // too small
	s = framed(s, t0.Add(ArmDelay+time.Millisecond))
	if _, ops := press(s, t0.Add(ArmDelay+2*time.Millisecond)); len(ops) != 0 {
		t.Fatal("a press right after an undrawn frame was taken")
	}
	if len(s.Board.WholeSince) != 4 {
		t.Fatalf("whole since %v", s.Board.WholeSince)
	}
	s = DrawnSingle(s, CardDrawn{At: t0.Add(time.Hour), Card: CardScroll{Card: 99, Whole: []string{"set"}}}) // another card
	if len(s.Board.WholeSince) != 0 {
		t.Fatalf("another card's frame left %v", s.Board.WholeSince)
	}
}
