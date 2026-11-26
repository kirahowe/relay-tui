package core

import "strings"

// The keymap, in one place. Each state of the keys has a table of rows: the
// keys, the command they mean, and the words the help screen, the row of
// hints and the README say for them. A key becomes a command with Classify,
// a pure function of (state, key): it reads no relay data and no client
// state, so what a key means is decided only by where the keys are. The
// help screen draws these rows, and tests check the README and the shell's
// classifiers against them, so the four cannot drift.
//
// The commands are intents (move, go in, back, tick, choose, type, press,
// send). The reducers apply them; nothing here knows what a box holds.

// KeyState is where the keys are, as far as a key's meaning goes.
type KeyState int

const (
	// KeysTyping is the input entered (the conversation's, or the chat box
	// under a page): it takes what is typed.
	KeysTyping KeyState = iota
	// KeysOuter is the keys choosing between boxes.
	KeysOuter
	// KeysList is the keys inside the roles or the pages.
	KeysList
	// KeysConversation is the keys inside the conversation.
	KeysConversation
	// KeysPage is the keys inside an open page.
	KeysPage
	// KeysField is a page's text field being typed in.
	KeysField
)

// KeyStates lists every state, for tests and the help.
var KeyStates = []KeyState{KeysTyping, KeysOuter, KeysList, KeysConversation, KeysPage, KeysField}

func (s KeyState) String() string {
	return [...]string{"typing", "choosing a box", "in a list", "in the conversation", "on a page", "typing in a field"}[s]
}

// Cmd is what a key means.
type Cmd int

const (
	CmdNone Cmd = iota // not bound: a letter says "i to type"
	CmdLeft
	CmdRight
	CmdUp
	CmdDown
	CmdTop
	CmdBottom
	CmdPageUp
	CmdPageDown
	CmdEnter // go in, open, press, start typing in a field, choose
	CmdBack  // out one level; cancel
	CmdNext  // tab
	CmdPrev  // shift+tab
	CmdMark  // space: tick, or choose the highlighted option
	CmdType  // i: to the chat box
	CmdJump  // 1 to 9, alt+1 to alt+9: that role
	CmdEnd   // X: end the conversation, after asking
	CmdNew   // n: a new conversation with the role under the cursor
	CmdReady // R: the ready view
	CmdHelp
	CmdTools
	CmdThinking
	CmdInterrupt
	CmdEOF
	CmdDump // ctrl+x: save the shown thread's whole record, for debugging
	CmdSend
	CmdNewline
	CmdShowPaste // ctrl+r: a paste's placeholder in full
	// The page's own commands.
	CmdRefresh
	CmdLinks
	CmdDrop
	CmdArchive
	CmdYes
	CmdBackspace
	CmdDelete
	// The conversation's own commands.
	CmdCopy    // y: the reply in view, to the clipboard
	CmdCopyAll // Y: the whole conversation, to the clipboard
)

// KeyRow is one line of a keymap.
type KeyRow struct {
	Keys []string
	Cmd  Cmd
	Help string
	// Hint is the short form for the row of hints along the bottom of the
	// screen, "key words", or empty when the row is not one of them.
	Hint string
}

// Hinted is r with a hint for the row along the bottom.
func (r KeyRow) Hinted(h string) KeyRow { r.Hint = h; return r }

// KeyHints are the hints of a state, in the order of its rows.
func KeyHints(s KeyState) []string {
	var out []string
	for _, r := range keymaps[s] {
		if r.Hint != "" {
			out = append(out, r.Hint)
		}
	}
	return out
}

func row(cmd Cmd, help string, keys ...string) KeyRow {
	return KeyRow{Keys: keys, Cmd: cmd, Help: help}
}

// Rows every state shares, apart from typing.
var commonRows = []KeyRow{
	row(CmdTools, "show or hide tool calls", "ctrl+t"),
	row(CmdThinking, "show or hide thinking", "ctrl+o"),
	row(CmdInterrupt, "stop the turn, or quit", "ctrl+c"),
	row(CmdEOF, "quit, from an empty input", "ctrl+d"),
	row(CmdHelp, "these keys", "?"),
}

// typeHelp is the help for i, which is the same in every state: it types to
// the role, in the conversation's input or in the chat under a page.
const typeHelp = "type a message (in the conversation, or the chat under a page)"

// dumpHelp is ctrl+x's help. It is for debugging relay, so it has no hint
// along the bottom, and it is bound only in the thread: in the conversation
// and while typing to it.
const dumpHelp = "save the thread's raw record, for debugging"

var jumpRow = row(CmdJump, "role 1 (2 for 2, up to 9)", "1", "alt+1")

var keymaps = map[KeyState][]KeyRow{
	KeysTyping: {
		row(CmdSend, "send", "enter").Hinted("enter send"),
		row(CmdNewline, "a new line", "shift+enter", "ctrl+enter", "alt+enter", "ctrl+j"),
		row(CmdShowPaste, "show the paste by the cursor in full", "ctrl+r"),
		row(CmdBack, "stop typing; what you typed stays", "esc").Hinted("esc stop typing"),
		row(CmdJump, "role 1 (alt+2 for 2, up to 9), still typing", "alt+1").Hinted("alt+1 role"),
		row(CmdPageUp, "scroll the conversation", "shift+up", "pgup"),
		row(CmdPageDown, "scroll the conversation", "shift+down", "pgdown"),
		row(CmdTools, "show or hide tool calls", "ctrl+t").Hinted("ctrl+t details"),
		row(CmdThinking, "show or hide thinking", "ctrl+o"),
		row(CmdInterrupt, "stop the turn, clear, or quit", "ctrl+c"),
		row(CmdEOF, "quit, from an empty input", "ctrl+d"),
		row(CmdDump, dumpHelp, "ctrl+x"),
		row(CmdHelp, "these keys, from an empty input", "?").Hinted("? keys"),
	},
	KeysOuter: append([]KeyRow{
		row(CmdLeft, "the box to the left", "h", "left").Hinted("hjkl move"),
		row(CmdRight, "the box to the right", "l", "right"),
		row(CmdUp, "the box above", "k", "up"),
		row(CmdDown, "the box below", "j", "down"),
		row(CmdEnter, "go into the box", "enter").Hinted("enter in"),
		row(CmdBack, "out one level (nothing at the top)", "esc"),
		row(CmdNext, "the next box", "tab"),
		row(CmdPrev, "the box before", "shift+tab"),
		row(CmdType, typeHelp, "i").Hinted("i type"),
		jumpRow,
		row(CmdPageUp, "scroll the conversation", "shift+up", "pgup"),
		row(CmdPageDown, "scroll the conversation", "shift+down", "pgdown"),
		row(CmdEnd, "end this conversation, after asking", "X"),
		row(CmdReady, "what is ready for you", "R").Hinted("R ready"),
	}, commonRows...),
	KeysList: append([]KeyRow{
		row(CmdUp, "the row above", "k", "up").Hinted("jk move"),
		row(CmdDown, "the row below", "j", "down"),
		row(CmdTop, "the first row", "g", "home"),
		row(CmdBottom, "the last row", "G", "end"),
		row(CmdEnter, "open it: a role's latest conversation, a conversation or task under it, or the older ones", "enter").Hinted("enter open"),
		row(CmdNew, "start a new conversation with the role", "n").Hinted("n new"),
		row(CmdBack, "out of the box", "esc").Hinted("esc out"),
		row(CmdNext, "the next box", "tab"),
		row(CmdPrev, "the box before", "shift+tab"),
		row(CmdType, typeHelp, "i"),
		jumpRow,
		row(CmdPageUp, "scroll the conversation", "shift+up", "pgup"),
		row(CmdPageDown, "scroll the conversation", "shift+down", "pgdown"),
		row(CmdReady, "what is ready for you", "R"),
	}, commonRows...),
	KeysConversation: append([]KeyRow{
		row(CmdUp, "up a line, or the reference above", "k", "up").Hinted("jk scroll"),
		row(CmdDown, "down a line, the reference below, or the input at the end", "j", "down"),
		row(CmdTop, "the top", "g", "home"),
		row(CmdBottom, "the bottom", "G", "end"),
		row(CmdPageUp, "a page up", "shift+up", "pgup"),
		row(CmdPageDown, "a page down", "shift+down", "pgdown"),
		row(CmdEnter, "open the reference chosen, or type in the input", "enter").Hinted("enter open"),
		row(CmdCopy, "copy the reply in view", "y").Hinted("y copy"),
		row(CmdCopyAll, "copy the whole conversation", "Y"),
		row(CmdBack, "out of the box", "esc"),
		row(CmdNext, "the next box", "tab"),
		row(CmdPrev, "the box before", "shift+tab"),
		row(CmdType, typeHelp, "i"),
		jumpRow,
		row(CmdEnd, "end this conversation, after asking", "X"),
		row(CmdReady, "what is ready for you", "R"),
		row(CmdDump, dumpHelp, "ctrl+x"),
	}, commonRows...),
	KeysPage: append([]KeyRow{
		row(CmdUp, "the control above", "k", "up").Hinted("jk move"),
		row(CmdDown, "the control below", "j", "down"),
		row(CmdTop, "the first line", "g", "home"),
		row(CmdBottom, "the last line", "G", "end"),
		row(CmdPageUp, "scroll a page up", "shift+up", "pgup"),
		row(CmdPageDown, "scroll a page down", "shift+down", "pgdown"),
		row(CmdEnter, "edit the title, an item, a row or a column, add on a + add line, or tick, choose, press and type on a control", "enter").Hinted("enter act"),
		row(CmdMark, "tick a box or item, mark a cell, choose, or press", "space").Hinted("space tick"),
		row(CmdNext, "the next control", "tab"),
		row(CmdPrev, "the control before", "shift+tab"),
		row(CmdBack, "out of the page", "esc").Hinted("esc out"),
		row(CmdType, typeHelp, "i"),
		jumpRow,
		row(CmdReady, "what is ready for you", "R"),
		row(CmdRefresh, "load the board again", "r"),
		row(CmdLinks, "the links in the card", "L"),
		row(CmdDrop, "drop the link (in the links list)", "d"),
		row(CmdArchive, "archive the card, after asking", "X"),
		row(CmdYes, "yes, when asked", "y", "Y"),
		row(CmdLeft, "the column to the left (a tracker)", "h", "left"),
		row(CmdRight, "the column to the right (a tracker)", "l", "right"),
	}, commonRows...),
	KeysField: {
		row(CmdEnter, "save, and go to the next control", "enter").Hinted("enter save"),
		row(CmdNext, "save, and go to the next control", "tab"),
		row(CmdPrev, "save, and go to the control before", "shift+tab"),
		row(CmdBack, "stop typing; the field keeps what it had", "esc").Hinted("esc cancel"),
		row(CmdLeft, "move left in the text", "left", "ctrl+b").Hinted("←→ move"),
		row(CmdRight, "move right in the text", "right", "ctrl+f"),
		row(CmdTop, "to the start of the text", "home", "ctrl+a"),
		row(CmdBottom, "to the end of the text", "end", "ctrl+e"),
		row(CmdBackspace, "delete before the cursor", "backspace", "ctrl+h"),
		row(CmdDelete, "delete at the cursor", "delete"),
	},
}

// Keymap is the rows of a state, in the order the help lists them.
func Keymap(s KeyState) []KeyRow { return keymaps[s] }

// Classify is what a key means in a state: the command, and for CmdJump
// the index of the role (0 for 1). It is pure: it reads nothing but its
// arguments. key is the key as Bubble Tea names it.
func Classify(s KeyState, key string) (Cmd, int) {
	if n, ok := strings.CutPrefix(key, "alt+"); ok && s != KeysField {
		if len(n) == 1 && n[0] >= '1' && n[0] <= '9' {
			return CmdJump, int(n[0] - '1')
		}
	}
	for _, r := range keymaps[s] {
		for _, k := range r.Keys {
			if k == key {
				return r.Cmd, 0
			}
			if r.Cmd == CmdJump && s != KeysTyping && len(key) == 1 && key[0] >= '1' && key[0] <= '9' && k == "1" {
				return CmdJump, int(key[0] - '1')
			}
		}
	}
	return CmdNone, 0
}

// Intent is the focus intent of a command, or IntentNone when the command
// does not move the focus between boxes.
func (c Cmd) Intent() Intent {
	switch c {
	case CmdLeft:
		return IntentLeft
	case CmdRight:
		return IntentRight
	case CmdUp:
		return IntentUp
	case CmdDown:
		return IntentDown
	case CmdEnter:
		return IntentEnter
	case CmdBack:
		return IntentBack
	case CmdNext:
		return IntentNext
	case CmdPrev:
		return IntentPrev
	}
	return IntentNone
}

// PaneAction is what a command does on a page.
func (c Cmd) PaneAction() PaneAction {
	switch c {
	case CmdUp:
		return PaneUp
	case CmdDown:
		return PaneDown
	case CmdLeft:
		return PaneLeft
	case CmdRight:
		return PaneRight
	case CmdTop:
		return PaneTop
	case CmdBottom:
		return PaneBottom
	case CmdPageUp:
		return PagePrev
	case CmdPageDown:
		return PageNext
	case CmdEnter:
		return PaneEnter
	case CmdMark:
		return PaneMark
	case CmdNext:
		return PaneTab
	case CmdPrev:
		return PaneBackTab
	case CmdBack:
		return PaneEsc
	case CmdRefresh:
		return PaneRefresh
	case CmdLinks:
		return PaneLinks
	case CmdDrop:
		return PaneDrop
	case CmdArchive:
		return PaneArchive
	case CmdYes:
		return PaneYes
	case CmdBackspace:
		return PaneBackspace
	case CmdDelete:
		return PaneDelete
	}
	return PaneOther
}
