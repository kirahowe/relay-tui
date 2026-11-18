package core

// The surface is what has the keys: one thing on the screen, drawn as
// the active one, that the next key goes to. HubSurface and
// SingleSurface are the only place that decides it. The shell classifies
// a key against the surface's own keys and nothing else, the renderer
// draws that surface as the active one (an overlay only when it is the
// surface, or lies under the one that is), and the reducers drop an
// operator's event the surface does not take, so a key routed wrongly
// still cannot act anywhere else.
//
// Typing (the conversation's input, or the board's one-line editor) is a
// surface of its own, so nothing that arrives moves the keys or closes
// an editor.

// SurfaceKind is the kind of thing that has the keys.
type SurfaceKind int

const (
	// SurfaceConversation is the conversation column, moving: the keys
	// move about, scroll and open things.
	SurfaceConversation SurfaceKind = iota
	// SurfaceInput is the conversation's input, typing.
	SurfaceInput
	// SurfaceEditor is the board's one-line editor (a card's title, an
	// item's text), typing.
	SurfaceEditor
	// SurfacePane is the workspace pane (the board or the items), moving.
	SurfacePane
	// SurfaceList is the list of roles (hub mode only).
	SurfaceList
	// SurfaceEnd is the question whether to end the conversation.
	SurfaceEnd
	// SurfaceArchive is the question whether to archive the selected
	// card, asked in the pane.
	SurfaceArchive
	// SurfaceHelp is the list of keys, an overlay. Any key closes it.
	SurfaceHelp
	// SurfaceTranscript is the full-screen transcript, an overlay
	// (against a single agent; in hub mode the conversation is always
	// drawn whole).
	SurfaceTranscript
	// SurfaceReady is the view of what is ready for the operator, over the
	// whole screen (hub mode only), moving.
	SurfaceReady
	// SurfaceReadyInput is the reply being written in that view, typing.
	SurfaceReadyInput
	// SurfaceLinkAsk is the question whether to keep or drop a link,
	// asked in the pane over the list of a card's links.
	SurfaceLinkAsk
	// SurfaceReadyLinkAsk is the same question asked in the ready view,
	// over the list of an item's links.
	SurfaceReadyLinkAsk
	// SurfaceOuter is the keys choosing between the boxes (hub mode):
	// they move by position, Enter goes into a box, and nothing is typed.
	SurfaceOuter
)

// Column is the column of the screen the keys are in: the list of
// roles, the conversation, or the pane.
type Column int

const (
	ColumnList Column = iota
	ColumnConversation
	ColumnPane
)

// Surface is what has the keys, and where. Under is the surface the help
// covers, when Kind is SurfaceHelp (and the same as Kind otherwise), so
// the help can list the keys of what it covers. Column is where the keys
// are, under any overlay.
type Surface struct {
	Kind, Under SurfaceKind
	Column      Column
}

// Covered is the surface the help covers, or s itself.
func (s Surface) Covered() Surface {
	return Surface{Kind: s.Under, Under: s.Under, Column: s.Column}
}

// Typing says the keys type text: into the conversation's input or the
// board's editor. Nothing typed answers anything.
func (s Surface) Typing() bool {
	return s.Kind == SurfaceInput || s.Kind == SurfaceEditor || s.Kind == SurfaceReadyInput
}

// HubSurface is what has the keys in hub mode.
func HubSurface(h Hub) Surface {
	col := h.col()
	under := SurfaceOuter
	switch pl := h.Place(); {
	case pl.Box == BoxChat && pl.In:
		under = SurfaceInput
	case !pl.In:
	case pl.Box == BoxRoles || pl.Box == BoxPages:
		under = SurfaceList
	case h.App.PaneFocus:
		under = paneSurface(h.App)
	default:
		under = SurfaceConversation
	}
	s := Surface{Kind: under, Under: under, Column: col}
	if h.Ready.Open {
		// The view covers the screen, and has the keys whichever column
		// had them: it asks nothing and answers nothing but its reply.
		s.Kind, s.Under = SurfaceReady, SurfaceReady
		switch {
		case h.Ready.Input != nil:
			s.Kind, s.Under = SurfaceReadyInput, SurfaceReadyInput
		case h.Ready.Links != nil && h.Ready.Links.Ask != nil:
			s.Kind, s.Under = SurfaceReadyLinkAsk, SurfaceReadyLinkAsk
		}
		return s
	}
	switch {
	case h.Help:
		s.Kind = SurfaceHelp
	case h.EndAsk:
		s.Kind, s.Under = SurfaceEnd, SurfaceEnd
	}
	return s
}

// SingleSurface is what has the keys against a single agent: there is
// no list, and the transcript is an overlay.
func SingleSurface(x Single) Surface {
	col := ColumnConversation
	under := SurfaceConversation
	switch {
	case x.State.Transcript.Open && !x.State.Shared:
		under = SurfaceTranscript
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

// paneSurface is what has the keys in the pane: its editor, the archive
// question, the question about a link, or the pane itself, in the order
// the pane takes a key (see paneKey and boardKey).
func paneSurface(a App) SurfaceKind {
	b := a.Board
	switch {
	case b.Items:
		return SurfacePane
	case b.Input != nil:
		return SurfaceEditor
	case b.Confirm != 0:
		return SurfaceArchive
	case b.Links != nil && b.Links.Ask != nil:
		return SurfaceLinkAsk
	}
	return SurfacePane
}

// takes says the surface takes an event of the operator's. Every other
// event (the agent's, the shell's) is taken whatever has the keys. Any
// key counts as one (KeyPressed), and Unbound only puts a note on the
// status line.
func (s Surface) takes(e Event) bool {
	k := s.Kind
	in := func(kinds ...SurfaceKind) bool {
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	switch e := e.(type) {
	case KeyPressed, Unbound:
		return true
	case ToggleHelp:
		return in(SurfaceHelp, SurfaceInput, SurfaceConversation, SurfaceList, SurfacePane, SurfaceTranscript, SurfaceOuter)
	case FocusStep:
		return in(SurfaceOuter, SurfaceList, SurfaceConversation)
	case ConvMove, OpenReference, ItemScroll, ItemClose:
		return k == SurfaceConversation
	case OpenConversation:
		return in(SurfaceOuter, SurfaceList, SurfaceConversation, SurfaceInput, SurfacePane)
	case Submit, Pasted, StartConversation, StopTyping:
		return k == SurfaceInput
	case PaneKey:
		if e.Action == PaneToggle {
			// Into or out of the pane, as a column: the shell sends Move,
			// which is this from the conversation. It types nothing and
			// answers nothing, and the question or editor in the pane
			// keeps the keys.
			return in(SurfaceConversation, SurfaceInput, SurfaceList, SurfacePane)
		}
		// The archive question answers y, and cancels on any other key.
		// So does the question about a link.
		return in(SurfacePane, SurfaceEditor, SurfaceArchive, SurfaceLinkAsk)
	case ListMove, ListOpen, ListJump:
		return k == SurfaceList
	case AskEnd:
		return in(SurfaceConversation, SurfaceOuter)
	case ConfirmEnd:
		return k == SurfaceEnd
	case ReadyOpen:
		return in(SurfaceConversation, SurfaceList, SurfacePane, SurfaceReady, SurfaceOuter)
	case ReadyKey:
		return in(SurfaceReady, SurfaceReadyInput, SurfaceReadyLinkAsk)
	case Move:
		return in(SurfaceConversation, SurfaceList, SurfacePane, SurfaceOuter)
	case Type:
		return in(SurfaceConversation, SurfaceList, SurfacePane, SurfaceOuter)
	case FocusIndex:
		return in(SurfaceConversation, SurfaceInput, SurfaceList, SurfacePane, SurfaceOuter)
	case ShowTools, ShowThinking:
		return in(SurfaceConversation, SurfaceInput, SurfaceTranscript, SurfaceOuter, SurfaceList, SurfacePane)
	case TranscriptKey:
		if e.Action == TranscriptClose {
			return k == SurfaceTranscript
		}
		// The wheel scrolls the conversation wherever the keys are, but
		// under the questions and the editor, which have the keys.
		return !in(SurfaceHelp, SurfaceEnd, SurfaceEditor, SurfaceArchive, SurfaceLinkAsk, SurfaceReady, SurfaceReadyInput, SurfaceReadyLinkAsk)
	case Interrupt:
		return !in(SurfaceHelp, SurfaceEnd, SurfaceReady, SurfaceReadyInput, SurfaceReadyLinkAsk)
	case EOF:
		return !in(SurfaceHelp, SurfaceEnd, SurfaceEditor, SurfaceArchive, SurfaceLinkAsk, SurfaceReady, SurfaceReadyInput, SurfaceReadyLinkAsk)
	}
	return true
}
