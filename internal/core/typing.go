package core

// What the keys type into, as the screen says it. Typing is never a
// surprise: it starts only on Enter on a text field, on i, and on Enter
// that saves a field and moves on to another text field, and the screen
// shows it in the box that has the keys and in the mode line, which names
// what is being typed into.

// TypingKind is the kind of thing being typed into.
type TypingKind int

const (
	// TypingNone is every state of the keys that is not typing.
	TypingNone TypingKind = iota
	// TypingChat is the chat box, a message to a role.
	TypingChat
	// TypingField is a page's text field, or another one-line input of a
	// page (a title, an item).
	TypingField
	// TypingReply is the reply written in the ready view.
	TypingReply
)

// TypingInto says what the keys type into, and its name for the mode line:
// the role the message goes to, the field's label, or nothing. It is
// derived from what has the keys (HubSurface), so the mode line, the box
// that is drawn typing and the keys that are taken always agree.
type TypingInto struct {
	Kind TypingKind
	// Name is who a message goes to (a role's title, or its id before the
	// roster names it) or the label of the field, as relay sent it.
	Name string
}

// Typing is what the keys type into now.
func (h Hub) Typing() TypingInto {
	switch HubSurface(h).Covered().Kind {
	case SurfaceInput:
		name := h.ChatRole()
		if r := h.RoleByID(name); r != nil && r.Title != "" {
			name = r.Title
		}
		return TypingInto{Kind: TypingChat, Name: name}
	case SurfaceEditor:
		if in := h.App.Board.Input; in != nil {
			return TypingInto{Kind: TypingField, Name: in.Prompt}
		}
		return TypingInto{Kind: TypingField}
	case SurfaceReadyInput:
		return TypingInto{Kind: TypingReply}
	}
	return TypingInto{}
}
