# relay-tui

relay-tui is the terminal client for
[relay](https://github.com/kirahowe/relay): the roles and their live
conversations, the pages the roles build for you, and the board of cards.
It never asks you to approve anything. It is a client of relay's hub and of
nothing else: it speaks the
[Agent Client Protocol](https://agentclientprotocol.com) and relay's small
`_relay/` extensions, which carry data and relay's answers, never relay's
internals. It presents and navigates only. A key becomes an intent (move,
go in, back, tick, choose, type, press, send), pure client state applies
the intent, and the screen is drawn from the result. What a press records,
what happens to a form after it, who keeps a page and where a message from
under it goes are relay's to say, so relay-macos and an iOS app can build
their own screens on the same answers without copying any of it.

## Using it

```sh
make build
bin/relay-tui -- relay acp
```

Everything after `--` is the agent's command, which must be relay's hub.
It runs in the current directory. Pointed at any other ACP agent,
relay-tui says that the agent is not relay's hub, ends, and exits with
status 1. `--open ROLE` focuses that role at the start, on its
conversation, with the keys inside it and no typing (see "Several
conversations"). `--state-dir DIR` says where to keep the saved view (see
"Reopening where you left off").

### First run

With nothing set up, `relay` (which runs relay-tui against `relay acp`)
has no hub yet. `relay acp` says so in its first answer
(`_meta["relay/setup"]`) and asks its own questions through two methods,
`_relay/setup` (the screen now) and `_relay/setup/answer` (the answer to
the question on screen). relay-tui draws each screen in a frame titled
"relay · first run", under the top bar's "◆ relay", and sends what is typed
or chosen. The questions, their words, their checks and everything that is
written (the key in the login keychain, the settings, the background
service) are relay's, so the macOS and iOS apps show the same first run
from the same two methods. Nothing a role built can be on this screen:
there is no hub, so no role, page or card exists to draw.

A question is one of four kinds. A secret (the API key) is typed or
pasted and drawn as a dot for each character. It goes to relay in one
request when Enter is pressed and leaves relay-tui's state at that moment:
it is never drawn after it is sent, never kept, never written to a file and
never put in a log. A text question takes a line, and an empty answer takes
relay's suggestion (relay applies it). A choice is a vertical list: j and k
or the arrows move the highlight, which never answers, and Enter or Space
chooses. A notice is answered by Enter. Ctrl-C quits at any point and
answers nothing; Ctrl-U clears what was typed. When relay says the last
screen is done, Enter ends relay-tui and relay opens it again on the hub.

Then the first screen is only the conversation with the steward: relay's
welcome and the prompt, centred, with no sidebar and no frame, and the
keys already in the prompt. relay says when that is the case (`_relay/roles`
answers `home: {alone, welcome}`): the steward is the only role, with at
most one conversation, nothing on the board and no page. The first time
relay says there is something to list (a page, a second conversation, a
helper's task) the sidebar appears, and it stays.

The conversation shows your messages in blocks of their own, so your turns
stand apart from the role's. Tool calls made one after another share one
line, a mark and one word (`worked`, `working`, `failed`), and the role's
thinking shows as one faint line, `∴ thought`. The chat names no tool, and
the status line shows no context share or cost, until you turn on the
detail toggle, Ctrl-T: then the conversation names the tools, and the
status line also names the running tool and, when the agent reports them,
how much of its context window is in use and what the session has cost.
Ctrl-O shows the thinking in full.

Enter sends. Ctrl-J starts a new line in any terminal; Shift-Enter,
Ctrl-Enter and Alt-Enter do too where the terminal reports them. Pressing
Enter while the role is working queues the text, and everything queued goes
out as one message when the turn ends. Ctrl-C cancels the turn and puts any
queued text back in the input. With nothing running and an empty input,
Ctrl-C or Ctrl-D quits. `?` lists the keys of the box you are in; any key
closes the list. Esc stops typing, and the next section says what the keys
do then.

The agent's stderr would garble the screen, so relay-tui keeps the last
64 KiB and prints them if the agent exits on its own. `--agent-log FILE`
writes all of it to a file. relay-tui's own notes about the connection,
such as a line it dropped as unreadable, go to the same place.

### Slash commands and settings

A line typed in a role's input that starts with `/` is relay-tui's own, not
the role's. Enter on it runs the command, the input is cleared and nothing
goes to the role. `//rest` is the way to send a line that starts with a
slash: it goes to the role as `/rest`. A name that is not a command sends
nothing and keeps the line, and the status line says there is no such
command, lists the commands, and says to start with `//` to send a line
that begins with `/`. A draft of more than one line is ordinary text even
when it starts with a single `/`, so a pasted block that begins with a path
is sent, not taken for a command. While the line is `/` and the start of a
name, with no space yet, a row above the input lists the commands it could
become with what each does; Tab completes the name when exactly one
matches, and the name can always be typed out.

| Command  | What it does                                      |
|----------|---------------------------------------------------|
| `/setup` | Turn on what relay may use: opens the settings    |

The commands are a registry in `internal/core/commands.go`: a name, a
summary and a pure function of the hub and the text after the name, which
returns the new state and effects. The shell only carries the effects out,
so the next command is one entry there and, if it needs one, an effect.

Settings is relay's own screen, in relay's own frame titled
"relay · settings" under the top bar's "◆ relay", so nothing a role builds
can look like it. It opens from `/setup` or from the Settings line at the
foot of the sidebar: outside a box, down from Roles (or from Pages) moves
to it, Tab reaches it, and Enter opens it. While it is open it has the
keys, and Esc closes it and sends nothing. relay asks the questions and
takes the answers (`_relay/settings`, `_relay/settings/answer`); the
screens are first run's (a choice, a notice that Enter continues, a text
or secret line) with one more kind, a list with a box for each option,
where j and k or the arrows move, Space ticks and unticks, and Enter sends
the ticked values as a list in the order of the options. A review is a
screen of relay's lines, the ones starting `- ` and `+ ` tinted, and a
choice to apply or go back; relay-tui draws it and sends the answer, and
relay writes the change. A body taller than the box scrolls: PgUp and PgDn move it a page, a faint
"↑ n more" or "↓ n more" row says what is out of view, and j or k (or the
arrows) bring it back to the highlighted option, so a long review can be
read whole at 80 by 24. If relay refuses the first screen, the overlay shows
its words and Enter asks again, Esc closes. A last screen with nothing to read closes the
overlay at once, and one with lines waits for Enter. A relay from before
settings answers method-not-found, and the status line says this relay has
no settings yet and to upgrade it; any other refusal is drawn in the
overlay, in relay's words, escaped. The first screen with only the
steward has no sidebar and so no Settings line; `/setup` works there.

### Permission requests

relay-tui advertises no approvals, and it asks you nothing about a tool
call. An agent that still sends `session/request_permission` (relay did,
before it dropped its holds) is answered at once with a plain `cancelled`,
without a dialog, a summary, a mark or a note on screen. The call is
refused and the turn goes on. `_relay/permission/settled` is ignored, and
so is anything else about permissions or trust that an older relay sends.
Nothing in relay-tui turns a refusal into an allow: it has no key for it.

The two questions relay-tui does ask are not approvals. They are about
its own screen: whether to end a conversation (`X`, see "Several
conversations") and whether to archive a card (`X` on the board). Each is
a line of its own where you are, and the next key answers it. A `y` is
taken only from a key you pressed, not one held while connecting, and
only a moment (0.6 s) after the question came up, so a key meant for what
was there before cannot answer it. On the end question, n and Esc keep
the conversation and other keys do nothing; on the archive question any
other key keeps the card.

## Typing and moving

relay-tui draws boxes on a grid and the keys are always in one of them.
Under an open page there are four:

    Roles | Page
    Pages | Chat

On a role's conversation there are three, and the conversation takes the
whole right side:

    Roles | Conversation
    Pages |

Roles and Pages are the sidebar, and the Settings line is the last row
under them (a box of its own for the keys: Enter opens the settings, see
"Slash commands and settings"). The main role, the one relay says
leads the others, is always first in Roles, marked ◆ with "leads the
others" under it; the rest sit under a "helpers" rule, each with the reach
relay gives it: private (it reads your things and sends nothing out),
public (it never sees anything private) or web (public, and it reaches the
internet). Chat is the box that talks to an open
page's owner, and it exists only while a page is open: at the right of the
page when the screen is wide enough, otherwise under it. On a role's
conversation there is no Chat box: the input is the last item inside the
conversation's box, after its messages. j and k move through them, down
past the last line reaches the input, Enter or `i` there starts typing,
Esc stops typing, and Esc again steps out of the box. The keys
work at two levels. At the outer level they choose between boxes: h, j, k
and l, or the arrows, move to the box by position, Tab goes round them,
and Enter goes into the one the keys are on. Inside a box they work on
what it holds, and Esc steps back out. Esc never does more than go back
one level (cancel what is being edited, leave a box, close what is
open), and at the top it does nothing. Nothing is reachable only with
Tab, and Space never scrolls or pages: it ticks a box or chooses an
option, except that on a control scrolled out of view it brings the
control into view without acting. Ctrl+C stops a running turn.

Typing is never a surprise. It starts in three ways only: Enter on a
text field or on a line of a card that is text you may write (a title, a
checklist item, a tracker row or column, which Enter edits, and a
"+ add item", "+ add row" or "+ add column" line, which opens the editor
for a new one), `i` from anywhere, and the Enter that saves a text field
and moves on to another text field, which then opens for typing, so a form
fills in with Enter alone. No letter ever opens an editor, or gets one
ready: the board's old `a`, `A`, `e` and `E` are gone. Landing on a field with
j and k, opening a role with Enter, starting relay-tui on a role and going
to a box with the arrows never start it. j and k at the first or last
line of a box stop there: they never carry the keys to another box, and
leaving a box is Esc. While typing, every key you press is typed apart
from the few below, and Esc or Tab leaves it (a send stays in it). You
can always tell: there is a cursor, and the row at the bottom says
`TYPING to Dev` or `TYPING in Name`, naming what is typed into. When you are not typing it says
`MOVING` and the name of the box that has the keys, and the hints that
follow are that box's (`Pages: jk move • enter open • esc out`). Every
box has rounded corners and a light frame, whatever has the keys. The box
with the keys has its frame in the accent colour and its title in bold, and
the others are faint, so where the keys are shows in a light or dark
terminal; with no colours at all the row at the bottom still names the box. On a
page the focused control has a `›` in front of it as well as a bar behind
it.

A card's one-line editor (a title, an item's text) is typing too. Only you
move the keys out of typing: nothing that happens elsewhere does. If the
card you are editing is archived or changed away meanwhile, the editor
stays open with your text and says so ("card 12 left the board · enter
does nothing · esc to discard"); if the role you are typing to is
removed, the input keeps your text, says so, and sends nothing; in both,
what you go on typing is still typed.

Enter on a role in the Roles box opens its conversation, inside it, and
you are moving, on the input. Enter again, with nothing under a reply
chosen, or `i`, starts typing to it. In a conversation the input sits where
your next message will land, in the same tinted block a sent message has,
with a tinted row above and below it where the height allows (not at
80x24, where every row counts): it grows upward as you write more lines and
the conversation scrolls above it, and the hints
(`ready · shift+enter for a new line · ? keys`) are in the box's bottom
border. When relay is not running as a service, the note that chats end
when you close relay-tui is at the right of the top border, and stays whole
there, also while an item is open under a reply: a long role name is cut
instead.
Under an open page the Chat box, titled with the owner's name, talks to the role
relay says keeps the page (the board's is the main role; a page relay
gives no owner has no one to talk to under it). It shows that role's
conversation, your messages and its replies, with the input as the last
thing in it, and the page stays on screen while you type there. Where the
screen is wide enough (a main area of 100 columns, so about 130 with the
sidebar), the chat sits at the right of the page, the full height: l or →
from the page reaches it, and h or ← comes back. Otherwise it is under the
page, j and k between them, and shows your last message and the reply
after it, up to a third of the height. Its size follows that exchange,
never whether you are typing, so the page above doesn't move, and it is
drawn faint when you are not typing. The page above it always keeps at
least eight rows of its own: a long queue of messages waiting is cut to
"… N more queued", and a tall draft gives up its top rows, before the page
loses a row. Enter on the Chat box, or `i`, types in it; shift+↑ and
shift+↓ (or pgup, pgdown and the wheel) scroll it in place. Choosing a role
from Roles shows its whole conversation in the main area, and the page
closes. Each role keeps its own draft.

Every table below is the keymap in `internal/core/keymap.go`: the help
screen, the row of hints, these tables and the classifiers all read it.

Typing:

| Key | What it does |
|---|---|
| `enter` | send |
| `shift+enter`, `ctrl+enter`, `alt+enter`, `ctrl+j` | a new line |
| `ctrl+r` | show the paste by the cursor in full |
| `esc` | stop typing; what you typed stays |
| `alt+1` | role 1 (alt+2 for 2, up to 9), still typing |
| `shift+up`, `pgup` | scroll the conversation |
| `shift+down`, `pgdown` | scroll the conversation |
| `ctrl+t` | show or hide tool calls |
| `ctrl+o` | show or hide thinking |
| `ctrl+c` | stop the turn, clear, or quit |
| `ctrl+d` | quit, from an empty input |
| `ctrl+x` | save the thread's raw record, for debugging |
| `?` | these keys, from an empty input |

Choosing a box:

| Key | What it does |
|---|---|
| `h`, `left` | the box to the left |
| `l`, `right` | the box to the right |
| `k`, `up` | the box above |
| `j`, `down` | the box below |
| `enter` | go into the box |
| `esc` | out one level (nothing at the top) |
| `tab` | the next box |
| `shift+tab` | the box before |
| `i` | type a message (in the conversation, or the chat under a page) |
| `1`, `alt+1` | role 1 (2 for 2, up to 9) |
| `shift+up`, `pgup` | scroll the conversation |
| `shift+down`, `pgdown` | scroll the conversation |
| `X` | end this conversation, after asking |
| `R` | what is ready for you |
| `ctrl+t` | show or hide tool calls |
| `ctrl+o` | show or hide thinking |
| `ctrl+c` | stop the turn, or quit |
| `ctrl+d` | quit, from an empty input |
| `?` | these keys |

In a list:

| Key | What it does |
|---|---|
| `k`, `up` | the row above |
| `j`, `down` | the row below |
| `g`, `home` | the first row |
| `G`, `end` | the last row |
| `enter` | open it: a role's latest conversation, a conversation or task under it, or the older ones |
| `n` | start a new conversation with the role |
| `esc` | out of the box |
| `tab` | the next box |
| `shift+tab` | the box before |
| `i` | type a message (in the conversation, or the chat under a page) |
| `1`, `alt+1` | role 1 (2 for 2, up to 9) |
| `shift+up`, `pgup` | scroll the conversation |
| `shift+down`, `pgdown` | scroll the conversation |
| `R` | what is ready for you |
| `ctrl+t` | show or hide tool calls |
| `ctrl+o` | show or hide thinking |
| `ctrl+c` | stop the turn, or quit |
| `ctrl+d` | quit, from an empty input |
| `?` | these keys |

In the conversation:

| Key | What it does |
|---|---|
| `k`, `up` | up a line, or the reference above |
| `j`, `down` | down a line, the reference below, or the input at the end |
| `g`, `home` | the top |
| `G`, `end` | the bottom |
| `shift+up`, `pgup` | a page up |
| `shift+down`, `pgdown` | a page down |
| `enter` | open the reference chosen, or type in the input |
| `y` | copy the reply in view |
| `Y` | copy the whole conversation |
| `esc` | out of the box |
| `tab` | the next box |
| `shift+tab` | the box before |
| `i` | type a message (in the conversation, or the chat under a page) |
| `1`, `alt+1` | role 1 (2 for 2, up to 9) |
| `X` | end this conversation, after asking |
| `R` | what is ready for you |
| `ctrl+x` | save the thread's raw record, for debugging |
| `ctrl+t` | show or hide tool calls |
| `ctrl+o` | show or hide thinking |
| `ctrl+c` | stop the turn, or quit |
| `ctrl+d` | quit, from an empty input |
| `?` | these keys |

On a page:

| Key | What it does |
|---|---|
| `k`, `up` | the control above |
| `j`, `down` | the control below |
| `g`, `home` | the first line |
| `G`, `end` | the last line |
| `shift+up`, `pgup` | scroll a page up |
| `shift+down`, `pgdown` | scroll a page down |
| `enter` | edit the title, an item, a row or a column, add on a + add line, or tick, choose, press and type on a control |
| `space` | tick a box or item, mark a cell, choose, or press |
| `tab` | the next control |
| `shift+tab` | the control before |
| `esc` | out of the page |
| `i` | type a message (in the conversation, or the chat under a page) |
| `1`, `alt+1` | role 1 (2 for 2, up to 9) |
| `R` | what is ready for you |
| `r` | load the board again |
| `L` | the links in the card |
| `d` | drop the link (in the links list) |
| `X` | archive the card, after asking |
| `y`, `Y` | yes, when asked |
| `h`, `left` | the column to the left (a tracker) |
| `l`, `right` | the column to the right (a tracker) |
| `ctrl+t` | show or hide tool calls |
| `ctrl+o` | show or hide thinking |
| `ctrl+c` | stop the turn, or quit |
| `ctrl+d` | quit, from an empty input |
| `?` | these keys |

Typing in a field:

| Key | What it does |
|---|---|
| `enter` | save, and go to the next control |
| `tab` | save, and go to the next control |
| `shift+tab` | save, and go to the control before |
| `esc` | stop typing; the field keeps what it had |
| `left`, `ctrl+b` | move left in the text |
| `right`, `ctrl+f` | move right in the text |
| `home`, `ctrl+a` | to the start of the text |
| `end`, `ctrl+e` | to the end of the text |
| `backspace`, `ctrl+h` | delete before the cursor |
| `delete` | delete at the cursor |

In the Roles and Pages boxes, j and k move the cursor and stop at the
ends, Enter opens the row, and 1 to 9 jump to a role from anywhere. Inside
the conversation, j and k walk the references and displays listed under
the latest reply (what the reply cites, and what a tool showed), then
scroll; Enter opens the one the cursor is on, esc closes it. A letter
that does nothing where you are shows "i to type" in the status line. A
paste while moving goes nowhere, with the same note, and so does a paste
into a card's editor: a card's text is your own words, so a paste, which
may be anyone's, does not go into it.

relay-tui takes the mouse so the wheel can scroll, so the terminal's own
selection does not reach the conversation (most terminals still select
with a key held while you drag: Option in iTerm2, Shift in Ghostty, kitty
and WezTerm, Fn in Terminal.app). Inside the conversation, `y` copies the
reply in view to the clipboard, everything the role wrote after one of
your messages and before the next: at the bottom that is the latest reply,
and scrolled up it is the last reply with a line on screen. `Y` copies the
whole conversation, each message under "You" or the role's name. A reply
is copied as it is drawn, unwrapped and without its colours, not as the
markdown the role wrote, so what you paste is what you could read: no
link title or other markdown the screen leaves out, none of the
characters nobody sees, and in a reply written under contamination every
link broken as it is on screen. Your own messages are copied as you typed
them. The status line says how many lines went, and a `y` typed while
relay-tui is still connecting copies nothing. The copy goes through the
terminal's clipboard escape (OSC 52), which Ghostty, kitty, WezTerm and
iTerm2 support. iTerm2 needs "Applications in terminal may access
clipboard" turned on, and Terminal.app does not support it.

A held key never answers a question: a `y`, `X` or Enter typed while
connecting types or moves, and archives or ends nothing.

## The look

Colours come from the terminal's own palette, so relay-tui follows a light
theme as well as a dark one. At startup relay-tui asks the terminal for its
background and text colours and blends its tints from them: the bar
behind a selection, the block behind your own messages, a key chip, a
label pill. A terminal that does not answer gets reverse video for a
selection and no tints. Your messages are then drawn in boxes.

Once the session has read text from outside (the agent reports it in
`_meta["agentloop/labels"]`), URLs in what the agent writes (replies,
notices, tool names, arguments and output) show defanged, as
`hxxps://host[.]tld/path`, so a click cannot carry data out. A scheme
that a link finder follows with no `//` after it is broken too, in the
forms relay writes: `https:/host.tld` reads `hxxps:/host[.]tld`, and
`ssh:`, `sftp:`, `file:`, `magnet:`, `news:` and `git:` have their colon
bracketed, as in `ssh[:]user@host[.]tld`. `mailto:`, `tel:` and `sms:`
are left as written for now. The label itself is never shown, and
nothing is held or withheld because of it. relay-tui never sends
`resource_link` blocks.

Against a relay without `relay/inertText` (see below), relay-tui does
this itself, and in such a session it first takes
every hidden character out of what the agent writes: a zero-width space or joiner, a variation
selector, a filler, a bidi mark, a control. One of those inside `://` or
`www.` would hide a link from relay-tui and might not hide it from your
terminal. With it gone the pieces come together, and the link is broken
like any other. The joiner or selector that holds an emoji together
stays. The rule is relay's own (`relay.text/hidden?` and `emoji-glue?`),
and relay's docs/client-protocol.md has it for every client.

A combining mark or a Hangul vowel takes no cell of its own either, and
a link finder may read past it, but such characters are not hidden: they
show on the letter before them. So relay-tui's own breaker reads each
word a second time with them skipped. If the skipped word holds a link the word as
written does not, that link is broken and shown in the word's place.
Every other word keeps its marks. The rows as drawn get the same second
reading, which catches the keycap glue Markdown can move inside a `://`.

Some lines carry no mark of where their words came from, and those have
their links broken always, after the same hidden characters are gone: a role's title, which another role may have
written, the status line's name for the tool that is running and its
reason for a retry, the notice at the foot of the hub, and relay's own
lines in the ready view (where a thing came from, why a reply or an undo
was refused, what an undo did).

A link in text from outside is always shown broken, and no address is
put on screen as text. What differs is whether you can click it. relay
keeps a set of live links: addresses it can say came from somewhere it
takes links from, because the web showed one to a scout or you called it
safe. relay-tui asks relay for that set (`_relay/links`). A link whose
address is in the set, character for character, is drawn underlined, in
its broken form, as an OSC 8 hyperlink to the address. Any other link is
plain broken text. Against a relay without
`_relay/links`, they all are.

On a card and in a ready item relay-tui reads no address out of the
text. relay sends the text with every link broken and, beside it, the
live links that text shows (`links`, each an address and its broken
form). Where a broken form stands in the text as relay wrote it, with
nothing after it in its word but closing marks, it becomes the hyperlink
to the address relay listed. An agent's reply comes as the agent wrote
it and has no such list, so a whole address in it that is in the set is
drawn the same way. That holds for a reply from a relay without
`relay/inertText`; one that has it lists a reply's links as well.

A relay whose `initialize` says `relay/inertText` makes a contaminated
session's text inert itself: every link broken, hidden characters shown
as escapes, Markdown's link syntax escaped. relay-tui then draws that
text as relay sent it and leaves out its own breaker and the step that
takes hidden characters out. A reply's links come from the list relay
sends beside each chunk of it (`relay/links`), found in the text as on a
card. Against a relay without `relay/inertText`, relay-tui breaks links itself
as described above.

The address travels only as the hyperlink's target, so what a click
opens does not depend on how your terminal reads text. Terminals find
links in text each in their own way, and they disagree on where an
address ends, so relay-tui gives them none to find. A link longer than
its row wraps as any text does, and every piece of it opens the whole
address. For a click to work your terminal has to pass OSC 8 on
(cmd+click in Ghostty and iTerm2). tmux does from 3.4, with `hyperlinks`
in `terminal-features` for the terminal it runs in. Where OSC 8 does not
get through there is nothing to click.

`L` on a card or on something in the ready view lists its links, each
in full and each in its broken form: a filled dot before a live one,
which is a hyperlink there too, and a ring before a broken one. The
live ones are the links relay listed for that thing. The broken ones
are the other broken addresses in its text, which relay-tui reads only
to show them and to hand one back to relay when you keep it. When relay
has more live links for the thing than it listed, the list says how
many. Enter on a broken link asks "relay cannot say where this link came
from. Keep it?", and `y` keeps it. relay then lists it as live wherever
it shows it, so every client can open it, in mail and on the command
line too. `d` on a live link asks whether to drop it, and `y` drops it:
nothing opens it after that, whoever shows it again. Both are yours
alone, the same acts as `relay link` and `relay link drop`
(`_relay/links/keep`, `_relay/links/drop`). A keep sends relay the link
exactly as the list shows it, and a drop sends the address relay listed.
A `y` counts only once the question has been on screen for a moment, so
a key meant for something else cannot answer it, and any other key says
no. If the link changes while the question is up, the question closes
with a note. The question shows the link's whole host, however long,
before anything after it; on a screen too small for that a `y` keeps
nothing and says to make the screen larger. When relay refuses, as it
does for an address with a bracket in it, the list shows relay's
reason.

Where a thing came from is said in plain words, where it is shown: "from
the web" for an item with a web source, "from outside" for any other text
that arrived through a tool (`core.Provenance`). The words "contaminated",
"untrusted" and "private" never appear on screen.

## What a reply cites and shows

Agents that run under relay put work in front of you as they go: what a
tool found, and the documents the latest reply cites. In the hub there
is no pane for them: they are listed in the conversation, under the
latest reply, and Enter on one opens it in the main area.

Under the reply, "cited in this reply" lists each reference relay says
the reply cites, written `[[fact:12]]` or `[[doc:notes/venues.md]]`, with
the title relay gives it. Which references a reply cites is relay's to
say: relay lists them with each chunk of the reply (`_meta["relay/refs"]`)
and relay-tui never reads the model's words for them. A reference relay
cannot find shows as `missing` in reverse video. A reference not yet
checked shows as `unchecked`. Below it, "shown" lists what a tool showed,
newest first: a title, where it came from if that was outside (see "The
look"), and its sources. Inside the conversation, k from the bottom
reaches the last of them and j and k walk them; Enter opens the one the
cursor is on, and up, down, Page Up and Page Down scroll it. Esc closes
it.

Text from outside shows with its URLs defanged.

## Pages

relay arranges the app: when a role keeps something for you to come back
to, relay can put it on a page of its own. The sidebar lists them under
Pages, in the order relay sends, with the board first, since the board is
a page relay places itself. Go to the Pages box (h from the main area or
tab, down from Roles), press Enter to go into it, j and k to a page, which
stop at the last, and Enter again: the page opens in the main area at the
full width, drawn as the card is drawn on the board, and has the keys, so
you tick and press as you would on the board. Esc steps out of the page,
which stays open beside the sidebar with the chat under it. Picking a
role, or 1 to 9, takes the main area back for its conversation. A card on
a page is not on the board. A page is named by relay's id for as long as
it is open, so one that moves in the list while you are on it stays open,
and one relay removes closes. relay says who keeps each page (the role
that owns its card): what you type in the chat box under the page goes to
that role, so you can ask it for another field and the page it rebuilds
keeps what you entered. The Pages panel needs a sidebar at least 8 rows
tall; a shorter one leaves it out.

## The board

relay keeps cards: small structured things you work through over days,
such as a checklist or a tracker of accounts by month. Roles make them.
The board is the first page in the sidebar (see Pages). The board belongs to the connection, not to
a conversation: relay-tui asks relay for it with `_relay/cards` once the
connection is up (right after `initialize`), so the board is there before
any conversation opens, and the Pages box can open it with no role in
focus. After that relay sends
`_relay/cards/changed` whenever a card changes, here, in a terminal or by
a role, and the board redraws from what relay sent. An archived card
leaves the board. Against an agent without relay the board says "This
agent has no board."

An agent without a board has no Pages box.

Each card is a panel of its own, with a blank row between cards. The
title sits in the top border in the colour of its kind, and how far along
the card is sits at the right. The selected card's frame is in the accent
colour while the page has the keys. Enter opens a card, and the selected
line is then a tinted bar. A checklist shows a green ✓ and struck-through
text for a done item and ○ for an open one. The list shows the first six
items. A tracker is a grid: the column names across the top, then one row
per line, with ● for done, × for skipped and ○ for open. A note keeps the
line breaks it was written with. In a note of your own a `#` heading and
`**bold**` are bold, and a list line's marker is faint. A note with text
from outside shows exactly as relay sent it, marks and all: taking a
mark out changes what the text reads as, and relay checked it as it was.
A surface card is a card a role lays out itself from relay's catalog:
text, rows, columns, lists, boxes, rules, checkboxes, text fields, choice
pickers and buttons.
relay-tui draws what relay sent, in the card's panel, and you can tick and
untick a checkbox, type into a text field, pick in a choice picker and
press a button, and nothing else on it. A checkbox
with a fixed value is not a line you can select. A button is drawn as its
label between brackets, in the accent colour and bold when the role marks
it primary and faint otherwise. It is never underlined and never a link,
even when its label is the text of a live link. In an open surface card,
up and down (j and k), and tab and shift+tab, move the focus over the
title and then each control in the order they are drawn, and the window
follows the focus so the focused one is always visible. Page Up and Page
Down scroll without moving the focus. On a
checkbox, space or enter sends relay the opposite of the value shown. On a button, space or enter sends relay `press` with the
button's id and the rev you saw, and nothing else, and then shows the card
relay answers with. relay-tui never does what a button says itself: relay
either sets the box the button names or tells the role that owns the card,
which costs it a model turn. A press is therefore taken like a yes to an
archive question: only from a key you pressed live, and only once every
frame has shown the button whole for `core.ArmDelay` (`Board.WholeSince`,
kept per button from what the shell reports of each finished frame), and
never from a key held while connecting. A frame that draws nothing (a
terminal too small, the connecting line, a card not on the screen) shows no
button, so it clears the wait of all of them. The wait follows only a role's
change to the card (relay sends each card `roleRev` next to `rev`, and only
a role's change moves it, giving the button a new id), so your own saves,
which move the focus to the next control, and the clearing after a press
never start it: save the last field and press Enter again at once, and the
button is pressed. Moving the focus to a button does not start it either,
and a button that comes back on screen after being scrolled away does. Until the wait is over the
focused button reads "ready in a moment" and its frame is faint; once a
press is taken the frame is lit. A key that comes sooner says so and does nothing:
the word stays on the button. relay answers every press with its state,
which the page draws beside the button that was pressed, in relay's words
and never worked out from the keys sent: `Sent to Steward` while the role
has not taken it up, `Steward is working on it` while it has, and `Steward
is done` once it has finished, until the button is pressed again. The first
two show in the Chat box under the page too. If relay refuses a press, for instance because
the role has not yet read your last press of that button, the refusal is
shown as relay wrote it.

A form is a surface with text fields, choice pickers and a button whose event
names them. j and k, or tab, move the focus to a field; landing on one
never starts typing. On a text field, enter starts typing in place: the
field shows what you type with a cursor cell (bold, underlined and
reversed, so it shows on the focused line's bar), and every key you press
types (hjkl too) at the cursor, which left, right, home, end, ctrl+b,
ctrl+f, ctrl+a and ctrl+e move, while backspace and delete edit at it. Enter saves the field and goes on to the next control, tab
saves and goes on, and esc stops without saving. A field takes one line of
at most 200 characters (empty to start with when the card came from
outside). A choice is a vertical list of options, `(•)` for the one
chosen and `( )` for the others. j and k move a highlight through them and
on past either end to the next or the previous control, and moving the
highlight never changes the choice: space or enter chooses the highlighted
option. Each is an `input` sent to relay with the field's
path and the rev you saw, and relay answers with the card. On the form's
button, enter or space presses it as above, and relay tells the role that owns the
card what each field held, so you do not type it again in the conversation.
relay-tui sends nothing but those: the form's button never carries text from
this client.

A surface with a button in any other form than
relay sends (another function, a link to open, a message, a
label that is not text) shows the card's text form, as does any
surface relay-tui cannot draw in full. Like a box, a button is pressed only
while all of it is on the screen. The frame around a surface is relay-tui's own: the
top corner names the card's owner, the role that laid it out, and "from
outside" is on the bottom border when the surface or its title may have
been written outside. Text an outsider may have written is drawn exactly as
sent, in the warning colour, with every link in its broken form, and the
card's foot says "from outside". One of relay's live links can be
clicked, as on any card (see The look). When relay's newer copy of an
open surface differs in anything but what is ticked, the cursor goes back
to the title and a note says so, since a checkbox has nothing to be
followed by. relay's answer to your own tick is the one exception: the
cursor stays when the card still has the same checkboxes. A refusal
already on screen stays there in place of the note. The list shows the
first twelve lines of a surface.

A card of a kind relay-tui does not know shows the text form relay sends
with every card.

Keys on the board:

- Up and down, or k and j, select a card, or, in an open checklist or
  tracker, its title and then each item or row; the card scrolls to keep
  the selected line in view. Page Up and Page Down scroll any open card
  and leave the selection where it is. An open note and a card shown as
  its text form are read like a page: up and down scroll them. On a
  surface, up and down and tab and shift+tab move the focus from control
  to control and bring it into view; scrolling leaves the focus where it
  is. A space on a focused box that has scrolled out of sight brings it
  back into view and ticks nothing, so space never acts on a box you
  cannot see. g and G, or home and end, go to the first and the last
  line.
  An open card's frame stays in place while its inside scrolls, so the
  title, the owner and "from outside" are always on the screen. Left and right, or h and l, select a
  tracker's column in an open tracker card (and do nothing on a page of controls). When a change arrives, the cursor stays on the item,
  row or column it was on. If that one is gone, the cursor stays where it
  was and a note says so.
- space ticks or unticks the selected item. On a tracker it moves
  the selected cell from open to done to skipped and back to open. On a
  surface card it sends relay the opposite of the selected checkbox's
  value, with the path it is bound to and the rev you saw, or presses
  the selected button (see above; a button's press is armed).
- enter on the title, an item or a row edits its text: the title, an item or
  a row's name. In a tracker each column is a line after the rows, and
  enter renames it. A checklist ends with a "+ add item" line, and a
  tracker has "+ add row" after its rows and "+ add column" after its
  columns: enter on one opens the editor for a new one. Enter on an item
  edits it and space ticks it, so a stray Enter never ticks. No letter
  opens an editor. A note's text cannot be edited here.
- X asks whether to archive the selected card: "Archive “title”?" with
  `y archive · any other key keeps it` in the foot. The question is
  about the card as you saw it: if it changes meanwhile (another device
  retitles it, say), the question closes with a note. The archive also
  carries the rev you saw (`seen`). relay's CLI can restore an archived
  card.
- L lists the links in the selected card's text from outside (see The
  look). In the list, up and down select, Enter keeps a broken link and
  d drops a live one, each after a question that `y` answers, and Esc
  or L goes back to the card.
- r asks relay for the board again. An agent with no board is not asked
  again.

Adding and editing use a one-line input at the foot of the page: Enter
sends, Esc cancels. An edit starts from the current text, unless that text
came from outside. What you send counts as your own text, so relay-tui
does not offer outside words for you to send back unchanged. Every edit carries the
revision you were looking at when you opened it, so relay refuses it if
someone changed that text in the meantime. A paste into the input goes
nowhere, as anywhere else on a page.

relay-tui never changes a card itself. Each key sends relay an op with
`_relay/cards/op` and waits for the card relay sends back. Until then the
card is marked `sending…`, and a key for another op is dropped with a
note saying so. When relay refuses an op, the page shows "Refused." with
relay's reason, until relay takes your next op or you close the input.
If the op carried text, the input opens again with what you typed.
After a refused edit it carries the card's current revision, so Enter
sends your text over the newer change; Esc drops it. While the input is
open every key goes to it, digits and `h` and `l` included; Ctrl-C closes
it, unless a turn is running, which it stops.

Card text is shown as relay sent it. relay has already made hidden
characters visible and defanged links in text from outside, which it
marks as such. relay-tui shows that text in the warning colour, and the
bottom border of a card that holds any says `from outside`. A link in it
can be clicked only when it is one of relay's live links (see The look),
and relay-tui fetches nothing.

## What is ready for you

`R`, while you are moving, opens a view of what is ready for you: what
relay told you, drafts it prepared in your own accounts, entries on the
agent's calendar, findings it put on the board and files it moved,
newest first; things that came at the same moment are in the order
relay recorded them, the latest first. `R`
again, Esc, `q` or `h` closes it. It covers the whole screen, and the keys row names it everywhere as `R ready`, with how many things
are in it.

Each thing is a panel of its own. Its kind and title sit in the top
border and how long ago at the right. The bottom border says where it
came from, in words relay chose, such as "from a mail by
booker@example.org" or "from the web", in the warning colour. Things of
your own say nothing. The words "contaminated", "untrusted" and "private"
never appear, whatever relay sends.

An event's time reads `Sat 12 Dec · 19:00–21:00`, day before month, in the
zone relay names for you (`timezone` in its `_relay/ready` answer, an IANA
name such as `America/Halifax`), so the dashboard and relay's own output
agree. When relay names none, or one
this machine cannot read (an offset such as `+05:30`), the times show in
this machine's zone. When new things arrive while you look and the list is
scrolled so they are out of sight above, the top bar says `↑ 2 new`; it
goes once you move up to them.

Keys: up and down, or k and j, select; g and G go to the top and bottom;
r asks relay again; `?` lists the keys, wrapped to the width, and any key
closes the list. The connection asks for the view once it is up
(`_relay/ready`), and after that relay sends what changes
(`_relay/ready/changed`), so a draft prepared while you look appears
without a key. Against an agent that is not relay the view says it has
nothing to show.

A panel shows the first few lines of a thing. When the title is too long
for the top border, it moves into the panel, wrapped, so the age stays in
the border and two titles that start alike can be told apart. When there
is more, the last row says so. Enter, or `o`, opens the selected thing
whole on a screen of its own, framed, with the same words and nothing cut.
Up and down, `j` and `k`, the page keys, `g` and `G` scroll it, and Esc,
`q` or `h` goes back to the list. `R` closes the view from either.

To answer a message, select it, or open it, and press `a`, type, and press
Enter. The reply goes to relay as yours (`_relay/reply`), and relay wakes
the role that wrote the message. Esc cancels a reply you are writing. The
reply is a one-line input that takes no paste, as a card's editor takes
none. While it is on its way a second one waits, and a refusal gives your
words back. A message relay wrote itself, or any draft, calendar entry or
finding, has nobody to answer, and `a` says so. Once relay has the reply,
the message shows "you replied" with the start of it.

A daily note numbers the things it offers: a change a mailbox shaped, to
undo, and a suggestion, to drop or to say no to its offer of help. Open
the note and it keeps its headings ("Changes to check", "Coming up"), and
the numbers are the note's own. A marker shows the picked one; the number
keys `1` to `9` pick that number and Tab, `]` and `[` step through them.
In the list, a number key opens the selected note at that item. `v`
undoes the picked change, `n` says no to the picked suggestion's offer
and keeps the suggestion, and `d` drops it for good, each with one key
and no question, through `_relay/messages/act`, the same as `relay
revert`, `relay decline` and `relay dismiss`. The wrong key for an item
says which one is right, an item done already says so, and a done item
reads "(undone)", "(dropped)" or "(offer declined)", whichever note or
command did it. One change is on its way at a time. The keys row names
the keys that work on the picked item.

A move shows what moved where, relative to the folder you granted, one
row per file, under a summary such as "41 files in notes, into 13
folders". The panel shows the summary and the first few files, and a count
of the rest; Enter lists them all. To put it back, select it and press
`u`. relay undoes it as `relay undo` does (`_relay/undo`): each file that
is as the move left it goes back exactly, and the status line says "Put
back 3 files." A file you changed since, such as one you edited after it
moved, stays, and the view names it, relative to your folder, with why.
When nothing could go back, relay refuses and the view shows its reason.
Either reason takes up to a third of the screen, so it reads whole even
on the smallest terminal. Once all of it is back, the panel reads "Moved back". One undo is
on its way at a time.

`L` lists the links in the selected thing, or in the one open whole,
when it has any (see The look). In the list, up and
down select, Enter keeps a broken link and `d` drops a live one, each
after a question that `y` answers, and Esc or `L` goes back.

## Several conversations (relay's hub)

When the agent is relay's hub, relay-tui shows every role at once. It knows
this from `_meta["relay/hub"]` in the answer to `initialize`. Against any
other agent nothing here applies, and the client works as described
above. `relay [--open ROLE]` runs it as
`relay-tui [--open ROLE] -- relay acp`.

relay-tui needs a terminal of at least 80 columns by 24 rows. On a
smaller one it says so, draws nothing else and takes no key but ctrl+c,
so nothing it would draw can be acted on unseen.

The whole screen is drawn on the alternate screen, from state, as
panels, each in a frame with its title in the top border: the roles and the
pages, then the page or the conversation in focus with the chat under it.
Every frame is rounded and light. The panel that has the keys has its
frame in the accent colour and its title in bold, and the role in focus
sits on a tinted bar.
A top row names relay, the role in focus and what the other roles want.
A bottom row lists the keys for whatever has them, each key in the
accent colour. Without `--open` relay-tui starts on the list, moving.

If relay had to drop the oldest history from a replay, the conversation
starts with "relay: earlier history is not shown".

A role can have as many conversations as you start (relay keeps up to
eight open at once). Each is its own session with its own history. Choosing
a role (Enter on its row, a number, or `--open`) opens its latest, attached
with its history: relay replays what was said, including your own prompts
(shown in their boxes), and prompts sent from another device arrive as
they happen. `n` on the roles starts another conversation with the role
under the cursor. A role with none shows "No conversation"; typing a
message, or pressing enter on an empty input, starts one. Moving between
roles never starts a conversation. Closing relay-tui does not end a
conversation when relay runs as a service. Every role keeps its own unsent
text while you are elsewhere.

### Threads

relay owns the list of what each role has been doing (`_relay/threads`), and
relay-tui only shows and navigates it, so the native apps get the same list.
The Roles box lists each role's threads under it, in relay's order:

- a conversation, by the name relay gave it from its opening (a short
  title, as Claude Code names a session; "new conversation" until relay
  has one), then
- a task: work the role did that you did not start, from a memo another
  role sent or from a routine. It reads `task: name ← who asked`, with `~`
  while it runs. relay-tui calls these tasks, never chats or conversations,
  since nobody talks to you in them.

Enter on a conversation opens it. Enter on a task, or on a conversation
that has ended, opens it to be read: its transcript as relay keeps it
(what the role was given, each tool call with its input, what came back,
what it sent back) drawn as a conversation is, with no input. `ctrl+t`
shows each call's input (a search's query, a fetch's address) and its
result, which relay pairs by the call's id, so calls made together each
show their own result. The title
says `task: grant search, asked by Steward`, the row of hints begins with
`task, read-only` and `ctrl+t details`, and `i` or Enter says that nothing can be sent into a
task. Text from outside in a task is shown as it is everywhere else, with
its links broken and hidden characters shown as `\u{...}`; so are the
names. A task that runs is read again as it moves on.

For debugging relay, `ctrl+x` in a thread (in the conversation, or while
typing to it) asks relay to save the thread's whole record, as `relay dump`
does: the transcript with thinking and every tool call in full, the log
events about it and its trace, raw, in a new folder relay picks under its
`runs/_dumps/`. The status line says where. A conversation has no thread
until its first turn, so there is nothing to save before then.

A thread with no new turn for 14 days retires. relay decides that, from
its log and the clock: it leaves the list under the role, which then ends
with `▸ older (3)`. Enter on that line lists the role's retired threads,
and Enter on one of them asks relay to bring it back, and opens it. Nothing
is deleted; a conversation that ended is read, not carried on, and `n`
starts a new one. A relay without threads draws the roles alone.

What the sidebar shows beside a role (the `?` list explains them too):

- `▶` a turn is running, `…` a prompt waits for the role's scheduled work
  to finish (the status line says "waiting for the role's scheduled
  work"), `~` the role's scheduled work is running
- `●` the latest reply is unread

Beside a conversation the same marks say its own turn and reply; beside a
task, `~` says it runs.

The keys are in "Typing and moving". With the hub:

- `X`, while moving, ends this conversation. The view asks first; y ends
  it, n keeps it. relay cancels a running turn before it ends.
- The mouse wheel scrolls too; `ctrl+t` and `ctrl+o` show tool calls and
  thinking in full.
- `ctrl+c` cancels a running turn, including one another device started,
  and otherwise clears the input or quits. Quitting only detaches, and
  the conversations keep running. When relay runs as a service, relay-tui says so as it exits. When it does
  not (relay says so in `initialize`), the view says "relay service not
  running: conversations end when you close this" all the time.

The board is the same whichever role is in focus, with the same card
selected, and it opens as a page with no conversation open. Its ops work
from a role that has no conversation, and open none. The items listed
under a reply are the focused conversation's own. Opening another role
takes the main area back for its conversation.

relay-tui tells relay the latest turn has been seen (`_relay/seen`) once
the conversation is attached, on screen, scrolled to its end and idle,
so the unread mark clears on every device.

## Reopening where you left off

Close relay-tui and open it again against the same agent, and it looks
the way you left it. It keeps the role in focus, the list of roles and
its cursor, the page that was open and whether the keys were inside it,
the selected card and whether it was open (with its line and
column), and your unsent drafts with their pastes. It does not keep scroll positions.
It keeps which box had the keys, not the mode: it always reopens
moving, so a key meant for the dashboard is not typed into an input. A role
with no conversation yet counts as anywhere else, so the keys of the
dashboard (`R`) work on the first key; its status line says `esc moves`
first. If the conversation fails to open, or ends,
before you have pressed a key, you are moving too. Once you have pressed
a key, the keys stay where you put them.

The saved view goes in a file of relay-tui's own, one per agent command
(everything after `--`), under `~/.local/state/relay-tui/`, or under
`--state-dir DIR`. Each machine keeps its own, so two computers can look
different. No environment variable chooses the path. The file
is written atomically, readable only by you, at most every half second
while the view changes, and again when relay-tui closes, so a crash or a
kill loses little. It holds your drafts as plain text.

Each part comes back once what it refers to has arrived: the focus, the
list and the drafts when relay has sent the roster, the card when it has
sent the board. Anything that has gone since falls back to the default.
A removed role is not focused and its draft is dropped, with a note. An
archived card is not selected. A role whose conversation has ended
shows none, and opening the view opens no conversation. Keys wait for
the roster (see below), so only the card can be overtaken: if you press
a key after the roster but before the board arrives, what you did
stands and the card is not put back over it. A saved draft
goes ahead of anything you typed for that role meanwhile, and its
pastes take the numbers after any you made, so neither is lost, even if
you close relay-tui before it came back. `--open ROLE` wins over the
saved focus.

Until relay-tui knows the screen your keys will land on, it handles
nothing you type: the screen says "connecting…", and your keys and
pastes wait, in order. Against a plain agent that is once its session
exists; against relay's hub, once the roles have come and the saved
view has been put back (or found nothing to put back). relay-tui then
replays them as if you had just typed them on that screen, at the times
you pressed them, so they do not stop the saved view coming back. They
type and move, and nothing else: a replayed key never archives or ends
anything, since you never saw what it would have answered: with
`--open`, or a saved role in focus, they land in that role's input
after its saved draft, and on the list they are the list's keys. Only
the card, which waits for the board, can still be cancelled by them.
If the roles fail to load, your keys go to the list, with a note.
Ctrl-C quits while connecting. If the agent exits before then, the
saved view is left as it was. A view saved against the other kind of
agent puts back what it can, and a draft with nowhere to go is not put
back, with a note.

A damaged file, one for another command, one too large or of an unknown
version (this is version 2) means the defaults, and the status line says
so. A version 1 file, from before pastes were all your own, is still
read: its drafts come back, and its placeholders such as
`[pasted 2 lines · untrusted #1]` become `[pasted 2 lines #1]`. Nothing restored counts as sent or answered: no question waiting for
y, and no queued message is saved.

## Pasting

What you paste is yours. A short paste, of three lines and 800
characters at most, goes into the prompt as if you had typed it. A longer
one would fill the box, so relay-tui holds it, and the input shows a
placeholder such as `[pasted 42 lines #1]`. When you send, each placeholder still in the prompt is
replaced by the pasted text, in one pass (pasted text that happens to
spell another placeholder is not expanded again). The prompt is plain
text: no resource block, no label, no note in the transcript. Delete a
placeholder from the input and that paste is not sent.

To see what is behind a placeholder, press `ctrl+r` with the cursor in
it or just after it, or paste the same text again. The placeholder turns
into the text itself, which you can then read and edit like anything you
typed, and the cursor goes just after it. With the cursor elsewhere,
`ctrl+r` shows the nearest placeholder before it, or the first one after
it when none is before. After each held paste the status line says so
until the next key. A paste whose placeholder you deleted, or a
different text, is held as a new paste.

Line breaks in a paste may arrive as LF, CR or CRLF depending on the terminal; all three
count as lines and are sent as LF. A terminal that
does not do bracketed paste types the text in as keys, and relay-tui
cannot tell. relay cleans what you paste when it arrives (invisible
characters and lookalikes, reported in one plain line), so relay-tui does
not.

A draft belongs to its role, not to a conversation: its text and its
pastes stay as they are when the conversation ends, here or on another
device, or fails to open, and a message that could not be sent comes
back to it with its pastes. A paste's number is never used again in
the same draft.

A paste made while a page has the keys or the mode is moving goes
nowhere, and the status line says how to type.


## How it is built

The state of a chat, and every rule for changing it, lives in
`internal/core`. `core.Reduce` takes the state and one event (a chunk of
reply, a tool call, a key press, a clock tick) and returns the new state
and a list of effects, such as "send this prompt" or "print these entries".
It reads no clock and does no IO, so property tests can check it over long
random sessions. `internal/wire` turns ACP messages into those events, and
`internal/render` turns the state into terminal lines. The renderer uses
the terminal's own colours and tints blended from them (see The look).
The terminal's colours are its one input that is not part of the state.

relay-tui is presentation and navigation, and nothing more. relay's
primitives, data model and engine power every client (this one now, a
native macOS app and an iOS app later), and each builds its own UI on the
same ones, so every decision about data is relay's and reaches the client
as data over ACP and `_relay`: who keeps a page (`owner` on a page), which
references a reply cites (`relay/refs` on a chunk), what a press sends and
what becomes of a form's values after it, the order of entries. A client
never works one of these out from what it draws, and nothing in relay
knows about keys or this layout. The keys go through four steps, each a
small pure function: a key becomes a command by `core.Classify(state, key)`,
which takes the state of the keys and the key and nothing else (the keymap
in `internal/core/keymap.go` is the one source the help screen, the row of
hints, the README tables and the tests all read); a command becomes a focus
intent, `core.Step(layout, place, intent)`, which moves between the boxes
on the grid in `internal/core/focus.go`; the reducers apply the intent to
the client's own state (the focus, the cursor, which box, the draft); and
`internal/render` draws the state.

The client's state comes in two parts. `core.App` is one per
connection: relay's board, the page open and whether the keys are
inside it. `core.State` is one per conversation: its transcript and the items listed
under its replies. The input and its pastes are the draft's
(`core.Draft`). `core.Hub` holds the app beside the roster and the
conversations, and `core.ReduceHub` applies an event to them. `core` holds its state and the board's cards, `wire` reads relay's `_meta`, its
`_relay/items`, `_relay/resolve`, `_relay/cards` and
`_relay/cards/op` answers and its `_relay/cards/changed` notifications,
and `render` draws it all. relay's live links are the connection's too
(`core.Links`, from `_relay/links` and `_relay/links/changed`), and
`render/links.go` is the one place that decides what a terminal is given
to follow. The `agent` package makes the calls one at a
time and in order.

The settings overlay reuses first run's screens: `core.Setup` and
`core.ReduceSetup` hold the screen, the typed text, the highlight and the
ticks, and `core.Hub.Settings` wraps one. The two differ only in the
methods their effects call (`RequestSetup` and `SendSetupAnswer` for first
run, `RequestSettings` and `SendSettingsAnswer` for the overlay, which
`core.reduceSettings` translates). The overlay is a surface of its own
(`SurfaceSettings`), so it takes the keys and nothing under it takes any.

The two questions live in `core/authority.go`. `core.authorityOf` says
which events need a yes that is live and armed, `App.mayTake` decides
whether one is taken (a key that was not replayed, on a question that has
been the surface for `core.ArmDelay`, or on a button that frames have shown
whole for that long), and `core.Provenance` says in plain
words where something came from.

`internal/agent` runs the agent process, and `internal/ui` is the Bubble
Tea program. Both are thin code around the core that carries out its
effects.

The saved view follows the same split. `core.SaveHub` derives it from
state, and `core.RestoreHub` hands a loaded one to the reducers, which put
it back part by part as the roster, the session and the board arrive.
`internal/viewfile` encodes it, with a digest of the view, and does the
file's IO in the background.

Hub mode adds one level above the conversation. `core.Hub` holds the
app, relay's roster as it last sent it, one `State` per conversation (marked `Shared`, so it
takes updates in any phase, since a replay has no end marker and another
device may be driving the turn), relay's threads, and which role is in focus
and which of its conversations is open. A thread opened to be read is a
`Conv` with no session behind it (`Conv.Thread`).
`core.ReduceHub` reduces events for one conversation together with the
app and wraps the effects with the session they belong to. Every event
from the agent about a conversation carries its session id
(`core.Routed`); the board's answers and notifications carry none and go
to the app. `render.HubView` draws the whole
screen from the hub alone, and the roster is replaced whole each time
relay sends it, so applying one twice changes nothing.

## Reading JSON

relay-tui reads everything the agent sends, and every recording another
process wrote, by the one dialect that relay and agentloop also use
(relay#58). `internal/strictjson` implements it with
`encoding/json/v2`. A message is one JSON object in valid UTF-8, with
nothing but whitespace after it. A name may not appear twice in an
object at any depth, and names match exactly, case included. Nesting
stops at 128 levels, a number literal at 1000 characters, and an
exponent at 9999 either way (by value, so `1e+0009999` passes). Unknown
members are ignored. `testdata/strict-json/cases.jsonl` is a copy of the
table of hostile lines shared by the three repos (the source is relay's
`testdata/strict-json`), and the tests run every case through relay-tui's
reader.

Each line from the agent goes through `wire.Screen` before the ACP SDK
sees it. A line that breaks the dialect is dropped. The SDK never sees
it, and relay-tui notes it, with a count, where it keeps the agent's stderr,
not on the screen. The SDK decodes with `encoding/json` v1, which
matches names without regard to case, so the screen also removes any
member that v1 would read under a different name, such as `"Method"`
where the message has `method`. Names that differ only in case and name
no field the SDK reads are unknown to v1 as to the dialect, and pass as
written. If v1 would put one of them in
a field and which one it took cannot be seen, the line is dropped. The
screen does this first for the SDK's own
envelope, the step where the SDK reads `method` and `id`, so the member
goes even when the params that follow cannot be decoded. A line the SDK
cannot read as an envelope at all, such as one whose `method` is not a
string, is dropped. After that the SDK reads each line the way relay and
agentloop read it. Lines that a JSON encoder wrote pass
through byte for byte. Answers to relay's extension methods and its
`_meta` values are read by the strict reader directly.

## Building

Go 1.27 or later.

```sh
make build    # bin/relay-tui
make check    # gofmt, vet, and every test with the race detector
make update   # move every dependency to its latest version, then check
```

The property tests run 100 cases each by default. For a longer run:

```sh
go test ./... -rapid.checks=5000
```

`cmd/fakehub` stands in for relay's hub in the tests: the roster, the
threads and reading one, attach with replay, several sessions, a permission request and a settle notice
from a relay that still held calls (relay-tui refuses and ignores them),
and a turn queued behind scheduled work. A control file plays the
second device; see `internal/fakehub` for its commands.

`testdata/agentloop` holds ACP streams recorded from agentloop. The tests
replay them; nothing imports agentloop. The end-to-end tests run relay-tui
against `cmd/fakehub`, once in process on an emulated terminal and once as a
built binary on a real pseudo-terminal. `cmd/fakeagent` plays a script as a
plain ACP agent, which relay-tui refuses (`testdata/scripts/simple.jsonl`).

`walks/` holds walks: EDN files that use the built binary the way a person
would, in tmux against `cmd/fakehub`, with real bracketed pastes, checking
what the screen shows and what the hub received. `walks/paste.edn` covers
pasting. factory's walk driver runs them, from a factory checkout beside
this one (`../factory`, or `make walk FACTORY=<dir>`); its `WALKS.md` says
how to write one. `make walk` runs them all and fails if the driver is
missing, and `make check` runs `make walk`. Walks need tmux and babashka;
`go test ./...` needs neither, nor a factory checkout.

## License

MIT
