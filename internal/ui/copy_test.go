package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/core"
)

// copyModel is a hub on Dev's conversation, n exchanges long, with the
// keys moving inside the conversation.
func copyModel(t *testing.T, n int) Model {
	t.Helper()
	now := time.Now()
	m := New(nopConn{}).Open("dev")
	for _, msg := range []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 24},
		EventMsg{Event: core.HubConnected{At: now}},
		EventMsg{Event: core.RosterUpdate{At: now, Roles: []core.Role{{ID: "dev", Title: "Dev", Conv: &core.RosterConv{Session: "s1", Turn: core.TurnIdle}}}}},
		EventMsg{Event: core.Attached{At: now, Role: "dev", Session: "s1"}},
	} {
		m, _ = stepCmd(m, msg)
	}
	for i := 0; i < n; i++ {
		m, _ = stepCmd(m, EventMsg{Event: core.Routed{Session: "s1", Event: core.UserChunk{At: now, MessageID: fmt.Sprint("u", i), Text: fmt.Sprint("question ", i)}}})
		m, _ = stepCmd(m, EventMsg{Event: core.Routed{Session: "s1", Event: core.TextChunk{At: now, MessageID: fmt.Sprint("a", i), Text: fmt.Sprintf("answer %d\n\nsecond line of %d", i, i)}}})
	}
	if got := core.HubSurface(m.hub).Kind; got != core.SurfaceConversation {
		t.Fatalf("the keys are on %v, want the conversation", got)
	}
	return m
}

func stepCmd(m Model, msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// clipboard is what the commands put on the clipboard, in order.
func clipboard(cmd tea.Cmd) []string {
	if cmd == nil {
		return nil
	}
	var out []string
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			out = append(out, clipboard(c)...)
		}
	default:
		if msg == nil {
			return nil
		}
		// tea's message for it is unexported: match it by value.
		if s := fmt.Sprint(msg); msg == tea.SetClipboard(s)() {
			out = append(out, s)
		}
	}
	return out
}

func TestYCopiesTheLatestReplyAtTheBottom(t *testing.T) {
	m := copyModel(t, 3)
	m, cmd := stepCmd(m, key("y"))
	got := clipboard(cmd)
	if want := []string{"answer 2\n\nsecond line of 2"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("copied %q, want %q", got, want)
	}
	if !strings.Contains(screenOf(m), "copied the reply · 3 lines") {
		t.Errorf("the status line does not say it copied:\n%s", screenOf(m))
	}
}

// Scrolled up, y copies a reply that is on screen, not the latest.
func TestYCopiesTheReplyScrolledTo(t *testing.T) {
	m := copyModel(t, 30)
	for i := 0; i < 4; i++ {
		m, _ = stepCmd(m, key("pgup"))
	}
	screen := screenOf(m)
	m, cmd := stepCmd(m, key("y"))
	got := clipboard(cmd)
	if len(got) != 1 {
		t.Fatalf("copied %q", got)
	}
	first, _, _ := strings.Cut(got[0], "\n")
	if first == "answer 29" {
		t.Fatalf("copied the latest reply while scrolled up")
	}
	if !strings.Contains(screen, first) && !strings.Contains(screen, strings.Replace(first, "answer", "second line of", 1)) {
		t.Fatalf("copied %q, which is not on screen:\n%s", first, screen)
	}
}

func TestShiftYCopiesTheWholeConversation(t *testing.T) {
	m := copyModel(t, 2)
	_, cmd := stepCmd(m, key("Y"))
	want := "You:\nquestion 0\n\nDev:\nanswer 0\n\nsecond line of 0\n\nYou:\nquestion 1\n\nDev:\nanswer 1\n\nsecond line of 1"
	if got := clipboard(cmd); len(got) != 1 || got[0] != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

func TestYWithNoReplySaysSo(t *testing.T) {
	m := copyModel(t, 0)
	m, cmd := stepCmd(m, key("y"))
	if got := clipboard(cmd); len(got) != 0 {
		t.Fatalf("copied %q from an empty conversation", got)
	}
	if !strings.Contains(screenOf(m), "no reply in view to copy") {
		t.Errorf("no word in the status line:\n%s", screenOf(m))
	}
}

func screenOf(m Model) string { return m.View().Content }

// A reply off screen is not the one in view: when a long message of the
// operator's fills the view, y copies nothing (Codex review, round 1).
func TestYDoesNotCopyAReplyOffScreen(t *testing.T) {
	m := copyModel(t, 1)
	now := time.Now()
	m, _ = stepCmd(m, EventMsg{Event: core.Routed{Session: "s1", Event: core.UserChunk{At: now, MessageID: "long", Text: strings.Repeat("a long line of mine\n", 40)}}})
	m, cmd := stepCmd(m, key("y"))
	if got := clipboard(cmd); len(got) != 0 {
		t.Fatalf("copied %q, a reply that is not on screen:\n%s", got, screenOf(m))
	}
}

// A key held while relay-tui connects copies nothing when it is replayed
// (Codex review, round 1).
func TestAReplayedYCopiesNothing(t *testing.T) {
	m := copyModel(t, 2)
	m.replaying = true
	m, cmd := stepCmd(m, key("Y"))
	if got := clipboard(cmd); len(got) != 0 {
		t.Fatalf("a replayed key copied %q", got)
	}
}
