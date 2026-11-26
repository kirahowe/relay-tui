package core

import (
	"slices"
	"strings"
	"time"
)

// The tests of the board, the pane and the conversation reducers drive
// one conversation with the app around it, with no roster. Single is that
// harness: the app and one conversation, reduced as ReduceHub reduces the
// conversation on screen. It is test scaffolding only. relay-tui is a
// client of relay's hub, and no state in the program is a Single.

// Connected stands for the session being ready, in the tests: the board
// and the live links are asked for.
type Connected struct {
	At                           time.Time
	Agent, Title, Version, Model string
	InertText                    bool
}

func (e Connected) at() time.Time { return e.At }

// Single is the app and one conversation.
type Single struct {
	App
	State
	Draft   Draft
	Restore *Restore
}

// SingleSurface is what has the keys in the harness: the conversation,
// the pane when it has the keys, or the input.
func SingleSurface(x Single) Surface {
	col := ColumnConversation
	under := SurfaceConversation
	switch {
	case x.App.PaneFocus:
		col = ColumnPane
		under = paneSurface(x.App)
	case !x.App.Moving:
		under = SurfaceInput
	}
	s := Surface{Kind: under, Under: under, Column: col}
	if x.State.Help {
		s.Kind = SurfaceHelp
	}
	return s
}

// SingleSurfaceID names what has the keys in the harness.
func SingleSurfaceID(x Single) string { return surfaceID(SingleSurface(x), x.App, "") }

// PaneToggle stands for the keys going into the board, or out of it, in
// the tests: the page being opened or left.
const PaneToggle PaneAction = -1

// ReduceSingle applies one event, dropping an operator's event the
// surface does not take.
func ReduceSingle(x Single, e Event) (Single, []Effect) {
	out, fx := reduceSingleTop(x, e)
	out.App = settleSurface(out.App, SingleSurfaceID(out), e.at())
	return out, fx
}

func reduceSingleTop(x Single, e Event) (Single, []Effect) {
	surf := SingleSurface(x)
	id := SingleSurfaceID(x)
	if c, ok := e.(Connected); ok {
		r := &reducer{s: x.State, a: x.App, shown: true}
		if r.s.Phase == Starting {
			r.s.Phase = Idle
			r.refresh()
			r.a.Live = true
			r.a.Links.InertText = c.InertText
			r.askLinks()
			r.askCards()
			r.sendQueue(c.At)
		}
		x.State, x.App = r.s, r.a
		if x.Restore != nil {
			return restoreSingle(x, c.At, r.fx)
		}
		return x, r.fx
	}
	if k, ok := e.(PaneKey); ok && k.Action == PaneToggle {
		b := &x.App.Board
		b.Confirm, b.Message, b.Failure = 0, "", ""
		x.App.PaneFocus = !x.App.PaneFocus
		if x.App.PaneFocus {
			x.App.Moving = true
		}
		return x, nil
	}
	if !surf.takes(e) {
		return x, nil
	}
	if need := authorityOf(e, surf, x.App); !x.App.mayTake(need, id, e.at()) {
		x.State.Message = Message{Text: x.App.refusal(need), At: e.at()}
		return x, nil
	}
	switch e := e.(type) {
	case KeyPressed:
		x.App.KeyReplayed, x.App.Pressed = e.Replayed, true
	case Pasted:
		if x.State.Phase == Exited || e.Text == "" {
			return x, nil
		}
		f, note := x.Draft.pasted("", e.Text)
		x.State.Message = Message{Text: note, At: e.At}
		return x, []Effect{f}
	case RevealPaste:
		f, note := x.Draft.reveal("", e.Cursor)
		x.State.Message = Message{Text: note, At: e.At}
		if f == nil {
			return x, nil
		}
		return x, []Effect{f}
	case Submit:
		if strings.TrimSpace(e.Text) != "" {
			e.Pastes = x.Draft.take(e.Text)
		}
		return reduceSingle(x, e, surf)
	}
	return reduceSingle(x, e, surf)
}

func reduceSingle(x Single, e Event, surf Surface) (Single, []Effect) {
	if _, ok := e.(Unbound); ok && surf.Kind == SurfaceEditor {
		x.State.Message = Message{Text: EditorPasteNote, At: e.at()}
		return x, nil
	}
	rs := pending(x.Restore, e)
	a, s, fx := reduce(x.App, x.State, e, true)
	out := Single{App: a, State: s, Draft: x.Draft, Restore: rs}
	for _, f := range fx {
		if ri, ok := f.(RestoreInput); ok {
			out.Draft.giveBack(ri.Pastes)
		}
	}
	if rs != nil {
		out, fx = restoreSingle(out, e.at(), fx)
	}
	if out.App.PaneFocus {
		out.App.Moving = true
	}
	if !fromOperator(e) && surf.Typing() && !SingleSurface(out).Typing() && x.App.Pressed {
		out.App.PaneFocus, out.App.Moving = x.App.PaneFocus, x.App.Moving
		out.State.Help = false
		if surf.Kind == SurfaceEditor {
			keepEditor(&out.App, x.App)
		}
	}
	return out, fx
}

// RestoreSingle hands a saved view to the state at the start, as
// RestoreHub does. The shell calls it once the agent has said it is not
// relay's hub, so the view's hub part, if any, has nothing to go to.
func RestoreSingle(x Single, v View) Single {
	x.Restore = &Restore{View: v, Layout: v.PaneFocus, Board: v.Card != 0, Drafts: len(v.Drafts) > 0}
	if x.Restore.done() {
		x.Restore = nil
	}
	return x
}

// restoreSingle is restoreHub against a single agent: the drafts and
// the pane wait for the session, the card for the board.
func restoreSingle(x Single, at time.Time, fx []Effect) (Single, []Effect) {
	rs := x.Restore
	if rs.Board {
		if b := &x.App.Board; b.Loaded || b.Unavailable {
			rs.Board = false
			restoreCard(b, rs.View)
		}
	}
	if x.App.Live && x.State.Phase != Starting {
		if rs.Drafts {
			rs.Drafts = false
			lost := 0
			for _, d := range rs.View.Drafts {
				if d.Role != "" {
					lost++ // saved against relay's hub: no role here to go to
					continue
				}
				text, pastes, next := restoredDraft(d)
				if strings.TrimSpace(text) == "" && len(pastes) == 0 {
					continue
				}
				if len(pastes) > 0 {
					dr := &x.Draft
					text, pastes, next = afterPastes(text, pastes, next, dr.Pastes, dr.NextPaste)
					dr.Pastes, dr.NextPaste = append(slices.Clone(dr.Pastes), pastes...), max(next, dr.NextPaste)
				}
				fx = append(fx, RestoreDraft{Text: text})
			}
			if lost > 0 {
				x.State.Message = Message{Text: lostNote(lost), At: at}
			}
		}
		if rs.Layout {
			rs.Layout = false
			if rs.View.PaneFocus && x.State.Phase != Exited {
				x.App.PaneFocus, x.App.Moving = true, true
			}
		}
	}
	if rs.done() {
		x.Restore = nil
	}
	return x, fx
}

// SaveSingle is the saved view against a single agent.
func SaveSingle(x Single) View {
	v := appView(x.App)
	if strings.TrimSpace(x.Draft.Text) != "" {
		d := x.Draft
		d.Role = ""
		v.Drafts = []Draft{savedDraft(d)}
	}
	return carry(v, x.Restore)
}

// DrawnSingle is DrawnHub against a single agent.
func DrawnSingle(x Single, e CardDrawn) Single {
	x.App = noteDrawn(x.App, e.Card, e.At)
	return x
}

// reduceState is Reduce for a conversation on its own, with Connected
// standing for the session being ready: the banner, and the attach.
func reduceState(s State, e Event) (State, []Effect) {
	c, ok := e.(Connected)
	if !ok {
		return Reduce(s, e)
	}
	if s.Phase == Starting {
		title := ""
		for _, t := range []string{s.Title, c.Title, c.Agent, "agent"} {
			if strings.TrimSpace(t) != "" {
				title = t
				break
			}
		}
		var body []string
		if who := strings.TrimSpace(c.Agent + " " + c.Version); who != "" {
			body = append(body, who)
		}
		if c.Model != "" {
			body = append(body, c.Model)
		}
		s.Entries = append(slices.Clone(s.Entries), Entry{Kind: Banner, Title: title, Text: strings.Join(body, " · "), Final: true})
	}
	return Reduce(s, ConvAttached{At: c.At})
}

// moveBy is h (-1) or l (+1) going to the box on the left or the right.
func moveBy(at time.Time, delta int) FocusStep {
	if delta < 0 {
		return FocusStep{At: at, Intent: IntentLeft}
	}
	return FocusStep{At: at, Intent: IntentRight}
}
