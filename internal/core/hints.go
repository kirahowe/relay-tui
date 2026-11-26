package core

import "github.com/kirahowe/relay-tui/internal/a2ui"

// The row of hints along the bottom of the screen says what the keys do
// where they are. Most rows of a keymap mean the same wherever the state of
// the keys holds, but Enter and Space do not: what Enter does in the
// conversation depends on whether a reference is chosen, and on a page on
// the control the focus is on. A hint that promised "enter open" where Enter
// types would send the operator into typing they did not choose, so those
// two hints are read from the same state the reducers act on, never from a
// fixed string. Hints is pure, and reads nothing the keys do not.

// Hints are the hints of keys state st for the hub as it is: the keymap's,
// with the Enter and Space hints replaced by what those keys do now, or left
// out when they do nothing.
func (h Hub) Hints(st KeyState) []string {
	var out []string
	for _, r := range keymaps[st] {
		if r.Hint == "" {
			continue
		}
		switch {
		case r.Cmd == CmdEnter && st != KeysTyping && st != KeysField:
			if w := h.EnterHint(); w != "" {
				out = append(out, w)
			}
		case r.Cmd == CmdMark && st == KeysPage:
			if w := h.SpaceHint(); w != "" {
				out = append(out, w)
			}
		default:
			out = append(out, r.Hint)
		}
	}
	return out
}

// EnterHint is what Enter does where the keys are, as a hint ("enter
// type"), or "" when it does nothing. It follows the intent Classify gives
// Enter in the state the keys are in, and the state the reducers then act
// on.
func (h Hub) EnterHint() string {
	pl := h.Place()
	switch HubSurface(h).Covered().Kind {
	case SurfaceInput:
		return "enter send"
	case SurfaceEditor:
		return "enter save"
	case SurfaceList:
		return "enter open"
	case SurfaceConversation:
		if st := h.Focused(); st != nil && st.State.Pane.OnItem && SelectedIndex(st.State) >= 0 {
			return "enter open"
		}
		if h.ChatRole() != "" {
			return "enter type"
		}
		return ""
	case SurfacePane:
		return h.paneEnterHint()
	case SurfaceOuter:
		if pl.Box == BoxChat { // only under a page
			return "enter type"
		}
		if pl.Box == BoxSettings {
			return "enter settings"
		}
		return "enter in"
	}
	return ""
}

// paneEnterHint is what Enter does on the open page's focused line.
func (h Hub) paneEnterHint() string {
	b := h.App.Board
	c, i := BoardCard(b)
	if i < 0 {
		return ""
	}
	if !b.Detail {
		return "enter open"
	}
	line := BoardLine(b, c)
	switch kind, at := c.LineAt(line); kind {
	case LineTitle:
		return "enter retitle"
	case LineItem, LineRow:
		return "enter edit"
	case LineColumn:
		return "enter rename"
	case LineAddItem, LineAddRow, LineAddColumn:
		return "enter add"
	case LineInput:
		switch c.Inputs()[at].Kind {
		case a2ui.KindButton:
			return "enter press"
		case a2ui.KindText:
			return "enter type"
		case a2ui.KindChoice:
			return "enter choose"
		case a2ui.KindCheckBox:
			return "enter tick"
		}
	}
	return ""
}

// SpaceHint is what Space does on the open page's focused line, or "": it
// ticks, marks, chooses and presses, never types, and does nothing on a title
// or a "+ add" line.
func (h Hub) SpaceHint() string {
	b := h.App.Board
	c, i := BoardCard(b)
	if i < 0 || !b.Detail {
		return ""
	}
	switch kind, at := c.LineAt(BoardLine(b, c)); kind {
	case LineItem:
		return "space tick"
	case LineRow:
		return "space mark"
	case LineInput:
		switch c.Inputs()[at].Kind {
		case a2ui.KindButton:
			return "space press"
		case a2ui.KindChoice:
			return "space choose"
		case a2ui.KindCheckBox:
			return "space tick"
		}
	}
	return ""
}
