package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/kirahowe/relay-tui/internal/core"
)

// The help screen explains the marks beside a role, what working means and
// the words a press goes through, in plain words, at any width the screen can
// be (relay#293).
func TestTheHelpExplainsTheMarksAndTheWorkingState(t *testing.T) {
	h := hubStep(pagesHubFixture(t, "Grants"), core.ToggleHelp{At: t0})
	for _, width := range []int{80, 100, 140} {
		got := ansi.Strip(HubView(h, "", "", t0, width, 50).Content)
		for _, want := range []string{"unread", "replying", "queued", "working: its scheduled work is running", "Sent, working on it, done"} {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: the help does not say %q:\n%s", width, want, got)
			}
		}
	}
}
