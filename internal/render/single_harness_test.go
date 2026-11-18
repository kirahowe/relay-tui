package render

import (
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The tests of how a card and the board are drawn look at one open page
// and the state behind it with no roster. Single is that: the app and one
// conversation, reduced as the hub reduces the conversation on screen.
// View draws what it holds as a page, all the room wide. It is test
// scaffolding only: relay-tui draws the hub's screen (HubView).

// Single is the app and one conversation.
type Single struct {
	core.App
	core.State
}

// Frame is a page as View drew it.
type Frame struct {
	Content   string
	DetailMax int
	Card      core.CardScroll
	AskShown  bool
	Active    core.SurfaceKind
	Print     []string
	PrintTo   core.Cursor
}

func reduceSingle(s Single, e core.Event) (Single, []core.Effect) {
	a, st, fx := core.ReduceApp(s.App, s.State, e)
	return Single{App: a, State: st}, fx
}

// View draws the page of s, height-1 rows tall as the screen's frame was.
func View(s Single, _, _ string, now time.Time, width, height int) Frame {
	lines, pd := paneRender(s.App, s.State, now, width, max(height-1, 1))
	content := gate(strings.Join(lines, "\n"), s.App.Links)
	return Frame{Content: content, DetailMax: pd.Max, Card: pd.Card, AskShown: askShown(boardAsk(s.App), lines),
		Active: paneActive(s.App, s.State)}
}

// TranscriptFrame is the conversation of a state as drawn, whole.
type TranscriptFrame struct {
	Content string
	Max     int
	Page    int
}

// TranscriptView draws the entries of s width wide, with tool calls and
// thinking in full as s.Transcript says, and the links relay listed. The
// hub draws them the same way in its conversation box.
func TranscriptView(s core.State, live core.Links, now time.Time, width, height int) TranscriptFrame {
	x := expand{tools: s.Transcript.Tools, thinking: s.Transcript.Thinking}
	lines := entriesAs(nil, s.Entries, x, live, width, now)
	return TranscriptFrame{Content: gate(strings.Join(lines, "\n"), live), Max: max(len(lines)-height, 0), Page: max(height-1, 1)}
}

// entry is one entry drawn width wide, as the conversation draws it.
func entry(e core.Entry, live core.Links, width int, now time.Time) []string {
	return entryAs(e, expand{}, live, width, now)
}
