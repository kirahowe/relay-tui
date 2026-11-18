package ui_test

// End to end, in process: the real ui.Model and internal/agent, talking
// to the scripted fake agent, drawing into an x/vt emulator. Keys go in
// as the raw bytes a terminal would send.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/agent"
)

var fakeHub string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "relay-tui-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeHub = filepath.Join(dir, "fakehub")
	if out, err := exec.Command("go", "build", "-o", fakeHub, "../../cmd/fakehub").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building fakehub: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type harness struct {
	t    *testing.T
	emu  *terminal
	p    *tea.Program
	conn *agent.Agent
	log  string
	done chan struct{}
}

// keys sends raw bytes, as a terminal would.
func (h *harness) keys(s string) { h.emu.SendText(s) }

func (h *harness) screen() string { return h.emu.String() }

// all is the scrollback, then the screen.
func (h *harness) all() string {
	var b strings.Builder
	for _, l := range h.emu.scrollback() {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString(h.screen())
	return b.String()
}

func (h *harness) wait(what string, get func() string, cond func(string) bool) string {
	h.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		s := get()
		if cond(s) {
			return s
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s; screen:\n%s\nscrollback and screen:\n%s", what, h.screen(), h.all())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (h *harness) waitScreen(what string, cond func(string) bool) string {
	h.t.Helper()
	return h.wait(what, h.screen, cond)
}

func (h *harness) agentLog() string { b, _ := os.ReadFile(h.log); return string(b) }

func (h *harness) waitDone() {
	h.t.Helper()
	select {
	case <-h.done:
	case <-time.After(8 * time.Second):
		h.t.Fatal("relay-tui did not quit")
	}
}

var lastHarness *harness

func bracketed(s string) string { return "\x1b[200~" + s + "\x1b[201~" }
func count(s, sub string) int   { return strings.Count(s, sub) }
