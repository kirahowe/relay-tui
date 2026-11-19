package core

// The keys of the questions and views that are not boxes: the question
// whether to end a conversation, the ready view, and the one-line editor
// of a page's field. They are pure functions of the key as Bubble Tea
// names it (and the text a key types, for the two that type), kept beside
// the keymap (keymap.go) so that every key becomes a command in this
// package and nowhere else.

// ClassifyEnd decides what a key press answers when the view asks
// whether to end a conversation: yes only for y, no for n, Esc and
// Ctrl-C, and nothing for any other key. It is pure.
func ClassifyEnd(key string) (answered, yes bool) {
	switch key {
	case "y", "Y":
		return true, true
	case "n", "N", "esc", "ctrl+c":
		return true, false
	}
	return false, false
}

// ClassifyReady decides what a key press does in the ready view while no
// reply is being written, in the list and in an item open whole alike (the
// core reads the action by where the operator is). R opens and closes the
// view, so it is handled by the caller. A digit names a numbered item of
// a daily note, and the text is that digit; in the list it opens the note
// at that item. The question about a link has its own keys
// (ClassifyReadyAsk). It is pure.
func ClassifyReady(key string) (ReadyAction, string) {
	switch s := key; s {
	case "up", "k":
		return ReadyUp, ""
	case "down", "j":
		return ReadyDown, ""
	case "pgup", "shift+up":
		return ReadyPageUp, ""
	case "pgdown", "shift+down":
		return ReadyPageDown, ""
	case "g", "home":
		return ReadyTop, ""
	case "G", "end":
		return ReadyBottom, ""
	case "tab", "]":
		return ReadyNext, ""
	case "shift+tab", "[":
		return ReadyPrev, ""
	case "a":
		return ReadyReplyKey, ""
	case "u":
		return ReadyUndoKey, ""
	case "v":
		return ReadyRevert, ""
	case "d":
		return ReadyDismiss, ""
	case "n":
		return ReadyDecline, ""
	case "enter", "o":
		return ReadyOpenKey, ""
	case "?":
		return ReadyHelp, ""
	case "esc", "q", "h", "left", "ctrl+c":
		return ReadyEsc, ""
	case "r":
		return ReadyRefresh, ""
	case "L":
		return ReadyLinksKey, ""
	default:
		if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
			return ReadyPick, s
		}
	}
	return ReadyOther, ""
}

// ClassifyReadyAsk decides what a key press answers while the ready view
// asks whether to keep or drop a link: yes only for y, and no for every
// other key. It is pure.
func ClassifyReadyAsk(key string) ReadyAction {
	switch key {
	case "y", "Y":
		return ReadyYes
	}
	return ReadyEsc
}

// ClassifyReadyInput decides what a key press does while a reply is being
// written: enter sends, esc cancels, backspace deletes, and a key that
// types text types it. It is pure.
func ClassifyReadyInput(key, text string) (ReadyAction, string) {
	switch key {
	case "enter":
		return ReadyEnter, ""
	case "esc", "ctrl+c":
		return ReadyEsc, ""
	case "backspace", "ctrl+h":
		return ReadyBackspace, ""
	}
	if text != "" {
		return ReadyChar, text
	}
	return ReadyOther, ""
}

// ClassifyEditor decides what a key press does while the board's
// one-line input is open: enter sends, esc cancels, backspace and delete
// delete, the arrows, home and end (and ctrl+b, f, a, e) move the cursor in
// the text, and a key that types text types it. The keys are the keymap's
// KeysField rows. It is pure.
func ClassifyEditor(key, text string) (PaneAction, string) {
	switch key {
	case "enter":
		return PaneEnter, ""
	case "tab":
		return PaneTab, ""
	case "shift+tab":
		return PaneBackTab, ""
	case "esc":
		return PaneEsc, ""
	case "backspace", "ctrl+h":
		return PaneBackspace, ""
	case "delete":
		return PaneDelete, ""
	case "left", "ctrl+b":
		return PaneLeft, ""
	case "right", "ctrl+f":
		return PaneRight, ""
	case "home", "ctrl+a":
		return PaneTop, ""
	case "end", "ctrl+e":
		return PaneBottom, ""
	}
	if text != "" {
		return PaneChar, text
	}
	return PaneOther, ""
}
