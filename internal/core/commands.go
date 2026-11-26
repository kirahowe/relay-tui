package core

import (
	"strings"
	"unicode"
)

// Slash commands. A line typed in a role's input that starts with / is
// relay-tui's own, not the role's: it is handled here and never sent. The
// registry below is the one place that says which there are; a command is a
// pure function of the hub's state and the text after its name, returning
// the new state and the effects the shell then carries out. Adding one is a
// new entry in Commands and, if it needs one, an effect for the shell.
//
//	//rest     sends "/rest" to the role, as ordinary text (the escape)
//	/name args runs the command; nothing goes to the role
//	/unknown   sends nothing and keeps the line; the status line says so
//
// A draft of more than one line is ordinary text even when it starts with a
// single /: a pasted block that begins with a path is not a command.

// Command is one slash command.
type Command struct {
	// Name is what follows the slash, in lower case.
	Name string
	// Summary is one line on what it does, for the hint under the input.
	Summary string
	// Run applies the command. It is pure: whatever it needs done outside
	// the state it asks for with effects.
	Run func(h Hub, args string) (Hub, []Effect)
}

// Commands is the registry, in the order the hint lists them.
var Commands = []Command{
	{Name: "setup", Summary: "Turn on what relay may use", Run: runSetup},
}

// SlashKind is what a line typed in the input is.
type SlashKind int

const (
	// SlashNone is ordinary text.
	SlashNone SlashKind = iota
	// SlashEscaped is "//rest": ordinary text, sent as "/rest".
	SlashEscaped
	// SlashCommand is a known command.
	SlashCommand
	// SlashUnknown starts with / and names no command.
	SlashUnknown
)

// Slash is a parsed line.
type Slash struct {
	Kind SlashKind
	// Name and Args are the command and the text after it (SlashCommand
	// and SlashUnknown).
	Name, Args string
	// Text is what is sent for SlashEscaped.
	Text string
}

// ParseSlash says what the draft is.
func ParseSlash(text string) Slash {
	if !strings.HasPrefix(text, "/") {
		return Slash{Kind: SlashNone}
	}
	if strings.HasPrefix(text, "//") {
		return Slash{Kind: SlashEscaped, Text: text[1:]}
	}
	trimmed := strings.TrimRightFunc(text, unicode.IsSpace)
	if strings.ContainsAny(trimmed, "\n\r") {
		return Slash{Kind: SlashNone}
	}
	body := trimmed[1:]
	name, args := body, ""
	if i := strings.IndexFunc(body, unicode.IsSpace); i >= 0 {
		name, args = body[:i], strings.TrimSpace(body[i:])
	}
	name = strings.ToLower(name)
	if name != "" && FindCommand(name) != nil {
		return Slash{Kind: SlashCommand, Name: name, Args: args}
	}
	return Slash{Kind: SlashUnknown, Name: name, Args: args}
}

// FindCommand is the command named name, or nil.
func FindCommand(name string) *Command {
	for i := range Commands {
		if Commands[i].Name == name {
			return &Commands[i]
		}
	}
	return nil
}

// SlashMatches are the commands the draft could still become: the draft
// starts with a single / and has no space yet, and each name starts with
// what follows it. A lone / matches all of them.
func SlashMatches(draft string) []Command {
	if !strings.HasPrefix(draft, "/") || strings.HasPrefix(draft, "//") || strings.ContainsFunc(draft, unicode.IsSpace) {
		return nil
	}
	prefix := strings.ToLower(draft[1:])
	var out []Command
	for _, c := range Commands {
		if strings.HasPrefix(c.Name, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// CompleteSlash is the draft completed to the one command it matches, with
// a space after it, or false when it matches none or several. Tab does this
// where it is offered; nothing needs it.
func CompleteSlash(draft string) (string, bool) {
	m := SlashMatches(draft)
	if len(m) != 1 {
		return draft, false
	}
	return "/" + m[0].Name + " ", true
}

// UnknownCommandNote is what the status line says when a line starts with
// / and names no command.
func UnknownCommandNote(name string) string {
	names := make([]string, len(Commands))
	for i, c := range Commands {
		names[i] = "/" + c.Name
	}
	return "no such command /" + oneLineText(name) + " · commands: " + strings.Join(names, " ") +
		" · start with // to send a line that begins with /"
}

// runSetup opens the settings.
func runSetup(h Hub, _ string) (Hub, []Effect) { return openSettings(h) }
