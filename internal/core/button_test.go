package core

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
)

// buttonSurface is a resolved surface of a box, a button that sets it, an
// event button in a list item (remove__1) and a primary event button, in
// that drawing order.
func buttonSurface() a2ui.Surface {
	text := func(id, s string) a2ui.Component {
		return a2ui.Component{ID: id, Type: "Text", Props: map[string]any{"text": s}}
	}
	event := func(id, child string, extra map[string]any) a2ui.Component {
		p := map[string]any{"child": child, "action": map[string]any{"event": map[string]any{"name": "remove_item"}}}
		for k, v := range extra {
			p[k] = v
		}
		return a2ui.Component{ID: id, Type: "Button", Props: p}
	}
	comps := []a2ui.Component{
		{ID: "root", Type: "Column", Props: map[string]any{"children": []any{"box", "set", "remove__1", "go"}}},
		{ID: "box", Type: "CheckBox", Props: map[string]any{"label": "Boots", "value": map[string]any{"@path": "/done"}}},
		{ID: "set", Type: "Button", Props: map[string]any{"child": "setText", "action": map[string]any{
			"functionCall": map[string]any{"@call": "relay:setInput", "args": map[string]any{"path": "/done", "value": true}}}}},
		text("setText", "Packed"),
		event("remove__1", "removeText", nil),
		text("removeText", "Remove Boots"),
		event("go", "goText", map[string]any{"variant": "primary"}),
		text("goText", "Plan the route"),
	}
	s := a2ui.Surface{ID: "card_10", CatalogID: a2ui.RelayCatalogID, Components: map[string]a2ui.Component{}, Data: map[string]any{"done": false}}
	for _, c := range comps {
		s.Components[c.ID] = c
	}
	return s
}

func buttonCard(rev int64) Card {
	return Card{ID: 10, Kind: CardSurface, Status: CardActive, Rev: rev, Owner: "steward", Title: txt("Pack", 10),
		Surface: &RoleSurface{A2UI: buttonSurface()}}
}

// opened is a board with the card open and the cursor on line n, put there
// by key presses at t0.
func opened(card Card, n int) Single {
	s := onBoard(card)
	s, _ = boardKeys(s, PaneEnter)
	for range n {
		s, _ = boardKeys(s, PaneTab)
	}
	// The shell's frame after the card came up: every button whole.
	return DrawnSingle(s, CardDrawn{At: t0, Card: *onScreen()})
}

// onScreen is what the pane says of the open card when the focused line is
// fully on the screen.
func onScreen() *CardScroll {
	return &CardScroll{Card: 10, Max: 5, Page: 3, Shown: true, Whole: []string{"set", "remove__1", "go", "add"}}
}

// press is the keys that press, from a live key at at.
func press(s Single, at time.Time) (Single, []SendCardOp) {
	s, fx := feedS(s, KeyPressed{At: at}, PaneKey{At: at, Action: PaneMark, Card: onScreen()})
	return s, effectsOf[SendCardOp](fx)
}

func TestTabVisitsBoxesAndButtonsInDrawnOrder(t *testing.T) {
	card := buttonCard(10)
	want := []string{"box", "set", "remove__1", "go"}
	s := onBoard(card)
	s, _ = boardKeys(s, PaneEnter)
	for i, id := range want {
		s, _ = boardKeys(s, PaneTab)
		c, _ := BoardCard(s.Board)
		if line := BoardLine(s.Board, c); line != i+1 || c.Inputs()[line-1].ID != id {
			t.Fatalf("after %d downs: line %d on %q, want %q", i+1, line, c.Inputs()[line-1].ID, id)
		}
	}
	// Past the last the focus goes back to the title, and shift+tab goes
	// back through them. Up and down scroll and leave the focus alone.
	s, _ = boardKeys(s, PaneTab)
	if c, _ := BoardCard(s.Board); BoardLine(s.Board, c) != 0 {
		t.Fatal("tab past the last button did not return to the title")
	}
	s, _ = boardKeys(s, PaneBackTab)
	if c, _ := BoardCard(s.Board); BoardLine(s.Board, c) != 4 {
		t.Fatal("shift+tab from the title did not reach the last button")
	}
	s, _ = boardKeys(s, PaneUp, PaneDown, PaneDown)
	if c, _ := BoardCard(s.Board); BoardLine(s.Board, c) != 4 {
		t.Fatal("scrolling moved the focus")
	}
	if c := buttonCard(10); !c.Inputs()[1].Button || c.Inputs()[1].Event != "" || c.Inputs()[2].Event != "remove_item" || c.Inputs()[0].Button {
		t.Fatalf("inputs %+v", c.Inputs())
	}
}

// A press sends the five fields and nothing else, with the id as sent, and
// the board waits for relay's answer before taking another op. Nothing is
// written to the card locally.
func TestAPressSendsExactlyTheFiveFieldOpAndWaits(t *testing.T) {
	for line, id := range map[int]string{2: "set", 3: "remove__1", 4: "go"} {
		s := opened(buttonCard(10), line)
		before, _ := BoardCard(s.Board)
		s, ops := press(s, t0.Add(ArmDelay))
		if len(ops) != 1 {
			t.Fatalf("line %d: %d ops", line, len(ops))
		}
		want := SendCardOp{Card: 10, Op: CardOp{Op: "press", Component: strp(id), Seen: int64p(10)}}
		if !reflect.DeepEqual(ops[0], want) {
			t.Fatalf("line %d: op %+v, want %+v", line, ops[0], want)
		}
		if s.Board.Sending != 10 || s.Board.SendingOp != "press" {
			t.Fatalf("line %d: not waiting: %+v", line, s.Board.Sending)
		}
		after, _ := BoardCard(s.Board)
		if !reflect.DeepEqual(before.Surface.A2UI.Data, after.Surface.A2UI.Data) || before.Rev != after.Rev {
			t.Fatalf("line %d: the card changed before relay answered", line)
		}
		// A second press while waiting sends nothing.
		s, ops = press(s, t0.Add(3*ArmDelay))
		if len(ops) != 0 || s.Board.Message != busyNotice {
			t.Fatalf("line %d: pressed again while waiting: %v, %q", line, ops, s.Board.Message)
		}
	}
}

func TestTheCardRelayAnswersWithIsTheCardDrawn(t *testing.T) {
	s := opened(buttonCard(10), 2)
	s, _ = press(s, t0.Add(ArmDelay))
	answer := buttonCard(11)
	answer.Surface.A2UI.Data = map[string]any{"done": true}
	s, _ = feedS(s, CardOpDone{At: t0.Add(ArmDelay), CardID: 10, Card: &answer})
	c, _ := BoardCard(s.Board)
	if c.Rev != 11 || c.Surface.A2UI.Data.(map[string]any)["done"] != true || s.Board.Sending != 0 {
		t.Fatalf("card %+v, sending %d", c, s.Board.Sending)
	}
	// The cursor stays on the button: the boxes and buttons are the same.
	if line := BoardLine(s.Board, c); line != 2 {
		t.Fatalf("cursor on line %d", line)
	}
}

func TestARefusalOfAPressShowsRelaysText(t *testing.T) {
	s := opened(buttonCard(10), 3)
	s, _ = press(s, t0.Add(ArmDelay))
	const why = "steward has not yet taken up your last press of that button."
	s, _ = feedS(s, CardOpDone{At: t0.Add(ArmDelay), CardID: 10, Err: why})
	if s.Board.Sending != 0 || s.Board.Failure != why || s.Board.Message != refusedNotice {
		t.Fatalf("sending %d, message %q, failure %q", s.Board.Sending, s.Board.Message, s.Board.Failure)
	}
}

// A press needs a live key ArmDelay after the button came under the
// cursor, with the card as drawn, and never one replayed while connecting.
func TestAPressIsTakenOnlyFromAnArmedLiveKey(t *testing.T) {
	// Within ArmDelay of the cursor arriving.
	s := opened(buttonCard(10), 3)
	s, ops := press(s, t0.Add(ArmDelay-time.Millisecond))
	if len(ops) != 0 || s.Board.Sending != 0 {
		t.Fatalf("sent %v within ArmDelay", ops)
	}
	if msg := s.State.Message.Text; msg != TooSoonNote {
		t.Fatalf("note %q", msg)
	}
	// Exactly ArmDelay after: taken.
	s = opened(buttonCard(10), 3)
	if _, ops = press(s, t0.Add(ArmDelay)); len(ops) != 1 {
		t.Fatalf("%d ops at ArmDelay", len(ops))
	}
	// A replayed key, however late.
	s = opened(buttonCard(10), 3)
	s, fx := feedS(s, KeyPressed{At: t0.Add(time.Hour), Replayed: true}, PaneKey{At: t0.Add(time.Hour), Action: PaneMark, Card: onScreen()})
	if len(effectsOf[SendCardOp](fx)) != 0 || s.State.Message.Text != ReplayedNote {
		t.Fatalf("a replayed key pressed: %v, %q", fx, s.State.Message.Text)
	}
	// Moving the cursor onto another button does not wait afresh: the wait
	// is for the card as a role left it (relay#306), and the button has been
	// in front of the operator since the card came on screen.
	s = opened(buttonCard(10), 2)
	s, _ = feedS(s, KeyPressed{At: t0.Add(time.Hour)}, PaneKey{At: t0.Add(time.Hour), Action: PaneTab})
	if _, ops = press(s, t0.Add(time.Hour)); len(ops) != 1 {
		t.Fatal("a press right after moving, on a card that had been up for an hour, was not taken")
	}
	// But not before the card has been up that long.
	s = opened(buttonCard(10), 2)
	s, _ = feedS(s, KeyPressed{At: t0.Add(ArmDelay / 2)}, PaneKey{At: t0.Add(ArmDelay / 2), Action: PaneTab})
	if _, ops = press(s, t0.Add(ArmDelay/2)); len(ops) != 0 {
		t.Fatal("a press on a card that had just come up was taken")
	}
	// A box is ticked at once, as before.
	s = opened(buttonCard(10), 1)
	if _, ops = press(s, t0); len(ops) != 1 || ops[0].Op.Op != "input" {
		t.Fatalf("a box did not tick at once: %v", ops)
	}
}

// A change to the card in any way, even one that leaves the button, arms
// the press afresh: the label read may be another one.
func TestAChangedCardArmsThePressAgain(t *testing.T) {
	s := opened(buttonCard(10), 3)
	at := t0.Add(time.Hour)
	next := buttonCard(11)
	s, _ = feedS(s, CardsChanged{At: at, Rev: 11, Cards: []Card{next}})
	s = framed(s, at)
	if _, ops := press(s, at.Add(ArmDelay-time.Millisecond)); len(ops) != 0 {
		t.Fatal("a press right after the card changed was taken")
	}
	s, _ = feedS(s, CardsChanged{At: at, Rev: 12, Cards: []Card{buttonCard(12)}})
	s = framed(s, at)
	s, ops := press(s, at.Add(ArmDelay))
	if len(ops) != 1 || *ops[0].Op.Seen != 12 {
		t.Fatalf("ops %v", ops)
	}
}

// Over any run of keys, resizes, scrolls, role changes, saves of her own
// and frames that draw nothing, at any times, replayed or live, a press op
// goes out only for the button the focus is on, from a live key, and only
// when that button, as the card now names it (its label at its current
// ArmRev), was whole in every frame for at least ArmDelay before the key.
// The converse holds as well: a live key on such a button, with the frame
// showing it whole and nothing in flight, presses. The test keeps its own
// record of the frames it sent and never reads the core's.
func TestPressesAreArmedWhateverTheKeys(t *testing.T) {
	sent := 0
	defer func() {
		if sent == 0 {
			t.Error("the run never sent a press")
		}
	}()
	type frame struct {
		at    time.Time
		rev   int64 // the ArmRev of the card as the frame was drawn
		drawn bool  // the frame drew the card at all
		whole map[string]bool
	}
	buttons := []string{"set", "remove__1", "go"}
	rapid.Check(t, func(t *rapid.T) {
		s := opened(buttonCard(10), 0)
		at := t0
		rev, roleRev := int64(10), int64(10)
		// opened sent the first frame: every button whole at t0.
		hist := []frame{{at: t0, rev: 10, drawn: true, whole: map[string]bool{"set": true, "remove__1": true, "go": true}}}
		// wholeSince is when the frames began showing button id whole,
		// every one since, for the card at its current ArmRev; false when
		// the last frame does not show it so.
		wholeSince := func(id string) (time.Time, bool) {
			var from time.Time
			for i := len(hist) - 1; i >= 0; i-- {
				f := hist[i]
				if f.rev != roleRev || !f.whole[id] {
					break
				}
				from = f.at
			}
			return from, !from.IsZero() && hist[len(hist)-1].rev == roleRev && hist[len(hist)-1].whole[id]
		}
		focus := func(s Single) string {
			c, _ := BoardCard(s.Board)
			if line := BoardLine(s.Board, c); line > 0 && c.Inputs()[line-1].Button {
				return c.Inputs()[line-1].ID
			}
			return ""
		}
		// draw is the shell's word after an event: a frame that draws
		// nothing, or one with some of the buttons whole.
		draw := func() {
			f := frame{at: at, rev: roleRev, whole: map[string]bool{}}
			var sc CardScroll
			switch rapid.IntRange(0, 5).Draw(t, "frame") {
			case 0: // nothing drawn: too small, or not on the screen
			case 1: // nothing whole: scrolled away
				sc = CardScroll{Card: 10, Max: 5, Page: 3}
				f.drawn = true
			default:
				sc = CardScroll{Card: 10, Max: 5, Page: 3, Shown: true}
				f.drawn = true
				for _, b := range buttons {
					if rapid.IntRange(0, 4).Draw(t, "whole "+b) != 0 {
						sc.Whole = append(sc.Whole, b)
						f.whole[b] = true
					}
				}
			}
			hist = append(hist, f)
			s = DrawnSingle(s, CardDrawn{At: at, Card: sc})
		}
		for step := range rapid.IntRange(1, 80).Draw(t, "steps") {
			ms := rapid.IntRange(0, 900).Draw(t, "ms")
			if rapid.IntRange(0, 15).Draw(t, "jump") == 0 {
				ms += 3600 * 1000
			}
			at = at.Add(time.Duration(ms) * time.Millisecond)
			switch rapid.IntRange(0, 9).Draw(t, "what") {
			case 0: // a role changes the card
				rev++
				roleRev = rev
				s, _ = feedS(s, CardsChanged{At: at, Rev: rev, Cards: []Card{buttonCard(rev)}})
				draw()
				continue
			case 1: // her own save: rev moves, roleRev does not
				rev++
				c := buttonCard(rev)
				c.RoleRev = roleRev
				s, _ = feedS(s, CardsChanged{At: at, Rev: rev, Cards: []Card{c}})
				draw()
				continue
			case 2: // a resize or a reflow: no key
				draw()
				continue
			}
			replayed := rapid.IntRange(0, 5).Draw(t, "replayed") == 0
			a := rapid.SampledFrom([]PaneAction{PaneBackTab, PaneTab, PaneUp, PaneDown, PageNext, PaneMark, PaneMark, PaneMark, PaneEnter}).Draw(t, "action")
			id := focus(s)
			// The key carries the last frame: the focused line is on the
			// screen when that frame showed it whole.
			var scroll *CardScroll
			if last := hist[len(hist)-1]; last.drawn {
				sc := onScreen()
				sc.Shown = id == "" || last.whole[id]
				scroll = sc
			}
			since, whole := wholeSince(id)
			armed := id != "" && whole && at.Sub(since) >= ArmDelay
			c, _ := BoardCard(s.Board)
			line := BoardLine(s.Board, c)
			inFlight := s.Board.Sending != 0
			next, fx := feedS(s, KeyPressed{At: at, Replayed: replayed}, PaneKey{At: at, Action: a, Card: scroll})
			presses := pressOps(fx)
			if live := (a == PaneMark || a == PaneEnter) && !replayed && scroll != nil && scroll.Shown && armed && !inFlight && line > 0; live && len(presses) != 1 {
				t.Fatalf("step %d: a live key on button %q whole since %v (now %v) sent %d presses", step, id, since, at, len(presses))
			}
			for _, op := range presses {
				sent++
				switch {
				case a != PaneMark && a != PaneEnter || id == "":
					t.Fatalf("step %d: press from %v on line %d", step, a, line)
				case replayed:
					t.Fatalf("step %d: press from a replayed key", step)
				case scroll == nil || !scroll.Shown:
					t.Fatalf("step %d: press with the button off the screen", step)
				case !armed:
					t.Fatalf("step %d: press on %q whole since %v (known %v), %v before now", step, id, since, whole, at.Sub(since))
				case op.Component == nil || *op.Component != id || op.Seen == nil || *op.Seen != c.Rev:
					t.Fatalf("step %d: op %+v for button %q", step, op, id)
				}
			}
			if s.Board.Sending != 0 && next.Board.Sending == 0 {
				t.Fatal("sending cleared without an answer")
			}
			s = next
			draw()
			// An answer now and then, so a later press can go out.
			if s.Board.Sending != 0 && rapid.Bool().Draw(t, "answer") {
				card, _ := BoardCard(s.Board)
				s, _ = feedS(s, CardOpDone{At: at, CardID: 10, Card: &card})
			}
		}
	})
}

// A button is pressed only on the pane's word that it is on the screen:
// a key that says nothing (no Card) presses nothing, however long the
// focus has been on it.
func TestAPressWithNoWordFromThePaneSendsNothing(t *testing.T) {
	s := opened(buttonCard(10), 2)
	s, fx := feedS(s, KeyPressed{At: t0.Add(time.Hour)}, PaneKey{At: t0.Add(time.Hour), Action: PaneMark})
	if len(effectsOf[SendCardOp](fx)) != 0 || s.Board.Sending != 0 {
		t.Fatalf("pressed with no word from the pane: %v", fx)
	}
}

// The button coming back on the screen arms the press afresh: an x that
// finds it there for the first time, after it was away, is too soon.
func TestAButtonThatCameBackOnScreenIsArmedAfresh(t *testing.T) {
	s := opened(buttonCard(10), 2)
	at := t0.Add(time.Hour)
	key := func(at time.Time) []SendCardOp {
		var fx []Effect
		s, fx = feedS(s, KeyPressed{At: at}, PaneKey{At: at, Action: PaneMark, Card: onScreen()})
		return effectsOf[SendCardOp](fx)
	}
	// Scrolled off the screen for a long while: the frame shows no button.
	s = DrawnSingle(s, CardDrawn{At: at.Add(-time.Minute), Card: CardScroll{Card: 10, Max: 5, Page: 3}})
	if ops := key(at); len(ops) != 0 {
		t.Fatal("pressed with the button off the screen")
	}
	// The frame that brings it back, a moment later: an x is too soon.
	at = at.Add(time.Millisecond)
	s = framed(s, at)
	if ops := key(at.Add(time.Millisecond)); len(ops) != 0 || s.State.Message.Text != TooSoonNote {
		t.Fatalf("pressed %v, note %q", ops, s.State.Message.Text)
	}
	// And one ArmDelay after that goes through.
	if ops := key(at.Add(ArmDelay)); len(ops) != 1 {
		t.Fatalf("%d ops after ArmDelay", len(ops))
	}
}

// Whatever replaces the card with other components sends the cursor to
// the title, so no key acts on a button of a layout the operator did not
// see.
func TestAChangedLayoutSendsTheCursorToTheTitleNotAButton(t *testing.T) {
	s := opened(buttonCard(10), 4)
	other := buttonCard(11)
	comps := map[string]a2ui.Component{}
	for k, v := range other.Surface.A2UI.Components {
		comps[k] = v
	}
	comps["root"] = a2ui.Component{ID: "root", Type: "Column", Props: map[string]any{"children": []any{"go", "set", "box", "remove__1"}}}
	other.Surface = &RoleSurface{A2UI: a2ui.Surface{ID: "card_10", CatalogID: a2ui.RelayCatalogID, Components: comps, Data: other.Surface.A2UI.Data}}
	s, _ = feedS(s, CardsChanged{At: t0, Rev: 11, Cards: []Card{other}})
	c, _ := BoardCard(s.Board)
	if line := BoardLine(s.Board, c); line != 0 || !strings.Contains(s.Board.Message, "changed") {
		t.Fatalf("line %d, message %q", line, s.Board.Message)
	}
	if _, ops := press(s, t0.Add(time.Hour)); len(ops) != 0 {
		t.Fatalf("a press on the title sent %v", ops)
	}
}

// A reveal with no key (a resize) arms the press from then: three seconds
// later one x presses, and is not refused for the id it replaced.
func TestAPressAfterARevealWithNoKeyGoesThrough(t *testing.T) {
	s := opened(buttonCard(10), 2)
	at := t0.Add(time.Hour)
	s = DrawnSingle(s, CardDrawn{At: at, Card: CardScroll{Card: 10, Max: 5, Page: 3}})
	s = DrawnSingle(s, CardDrawn{At: at.Add(time.Second), Card: *onScreen()})
	if _, ops := press(s, at.Add(time.Second+time.Millisecond)); len(ops) != 0 {
		t.Fatalf("pressed right after the reveal: %v", ops)
	}
	if _, ops := press(s, at.Add(4*time.Second)); len(ops) != 1 {
		t.Fatalf("%d ops three seconds after the reveal", len(ops))
	}
}

// Enter presses a button as Space does, so it is held to the same rule: a
// quick Enter after the focus came to the button, and a replayed one, send
// nothing (a field saved with Enter lands the focus on the next control).
func TestEnterPressesOnlyFromAnArmedLiveKey(t *testing.T) {
	enter := func(s Single, k KeyPressed) (Single, []SendCardOp, []Effect) {
		s, fx := feedS(s, k, PaneKey{At: k.At, Action: PaneEnter, Card: onScreen()})
		return s, effectsOf[SendCardOp](fx), fx
	}
	s := opened(buttonCard(10), 3)
	s, ops, _ := enter(s, KeyPressed{At: t0.Add(ArmDelay - time.Millisecond)})
	if len(ops) != 0 || s.State.Message.Text != TooSoonNote {
		t.Fatalf("Enter within ArmDelay sent %v, note %q", ops, s.State.Message.Text)
	}
	s = opened(buttonCard(10), 3)
	if _, ops, _ = enter(s, KeyPressed{At: t0.Add(ArmDelay)}); len(ops) != 1 {
		t.Fatalf("%d ops from Enter at ArmDelay", len(ops))
	}
	s = opened(buttonCard(10), 3)
	s, ops, _ = enter(s, KeyPressed{At: t0.Add(time.Hour), Replayed: true})
	if len(ops) != 0 || s.State.Message.Text != ReplayedNote {
		t.Fatalf("a replayed Enter pressed: %v, %q", ops, s.State.Message.Text)
	}
}
