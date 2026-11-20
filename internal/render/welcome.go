package render

import (
	"strings"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The first screen of a new setup is only the conversation with the steward:
// relay's welcome and the prompt, centred, with no sidebar and no frame.
// Whether it is shown is relay's to say (core.Home: alone, and a welcome
// until the first turn); the client draws the words as they come and keeps
// the prompt where the keys are.

// welcomeMax is how wide the welcome and the prompt are.
const welcomeMax = 64

// welcomeWidth is how wide the prompt block is at screen width width.
func welcomeWidth(width int) int { return min(max(width-4, 1), welcomeMax) }

// welcomeShown says the first screen is drawn: the screen is bare, relay
// sent a welcome, and the conversation has nothing in it yet.
func welcomeShown(h core.Hub) bool {
	if !h.Bare() || len(h.Home.Welcome) == 0 || h.App.Board.OpenPage() != nil || h.Help {
		return false
	}
	if c := h.Focused(); c != nil && len(c.State.Entries) > 0 {
		return false
	}
	return h.Focus != ""
}

// welcomeScreen draws the welcome and the prompt in the middle of mid
// rows at width. It returns the frame (its InputY is relative to the whole
// screen, as panels sets it), the rows, and where the input block starts.
func welcomeScreen(h core.Hub, input, hint string, now time.Time, width, mid int) (HubFrame, []string, int) {
	bw := welcomeWidth(width)
	f := hubConv(h, input, hint, now, bw, mid, nil)
	var words []string
	for _, p := range h.Home.Welcome {
		words = append(words, wrap(sanitize(p), bw)...)
	}
	left := max((width-bw)/2, 0)
	pad := strings.Repeat(" ", left)
	// Where the block starts does not move as the input grows or shrinks.
	top := max((mid-(len(words)+1+3))/2, 0)
	rows := make([]string, 0, mid)
	for i := 0; i < top; i++ {
		rows = append(rows, "")
	}
	for _, l := range words {
		rows = append(rows, pad+l)
	}
	rows = append(rows, "")
	f.InputY = 1 + len(rows) + f.inputAt // the top bar, then the rows above the input
	for _, l := range f.bottom {
		rows = append(rows, pad+l)
	}
	for len(rows) < mid {
		rows = append(rows, "")
	}
	if len(rows) > mid {
		rows = rows[:mid]
		f.Cursor = false
	}
	return f, rows, left + 1
}
