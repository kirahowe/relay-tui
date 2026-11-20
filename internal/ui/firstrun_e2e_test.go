package ui_test

// First run, end to end against the real relay: relay acp with no setup asks
// its own questions (relay's stand-ins stand for the keychain, the key check
// and brew, so nothing real is touched), relay-tui draws them, and when they
// are done the same relay opens as a hub with a first screen that is only the
// conversation. The relay checkout is the -relay flag (see relay_e2e_test.go),
// and the tests skip when it lacks first run or bb is not there.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/kirahowe/relay-tui/internal/agent"
	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/ui"
)

const e2eKey = "sk-test-E2ESECRETE2ESECRETE2ESECRET99"

// relayWithFirstRun is the relay checkout's binary when it has first run.
func relayWithFirstRun(t *testing.T) string {
	t.Helper()
	bin, _ := filepath.Abs(filepath.Join(*relayDir, "bin", "relay"))
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no relay at %s", bin)
	}
	if _, err := exec.LookPath("bb"); err != nil {
		t.Skip("no bb")
	}
	out, err := exec.Command(bin, "help", "all", "--data", t.TempDir()).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--setup-stand-ins") {
		t.Skipf("the relay at %s has no first run", bin)
	}
	return bin
}

// startAgent runs relay-tui against the command, drawing into an emulator.
func startAgent(t *testing.T, command []string, dir string, w, h int) (*harness, *ringLog) {
	t.Helper()
	stderr := &ringLog{}
	h0 := &harness{t: t, emu: newTerminal(w, h), log: filepath.Join(dir, "agent.log"), done: make(chan struct{})}
	started := make(chan struct{})
	conn, err := agent.Start(command, dir, stderr, func(e core.Event) {
		<-started
		h0.p.Send(ui.EventMsg{Event: e})
	})
	if err != nil {
		t.Fatal(err)
	}
	h0.conn = conn
	h0.p = tea.NewProgram(ui.New(conn), tea.WithInput(h0.emu.in), tea.WithOutput(h0.emu),
		tea.WithWindowSize(w, h), tea.WithoutSignals(), tea.WithColorProfile(colorprofile.TrueColor), tea.WithFilter(ui.KeepWidthMethod))
	close(started)
	go func() { _, _ = h0.p.Run(); close(h0.done) }()
	t.Cleanup(func() {
		h0.p.Kill()
		select {
		case <-h0.done:
		case <-time.After(5 * time.Second):
			t.Error("the program did not stop")
		}
		conn.Shutdown()
		h0.emu.close()
	})
	return h0, stderr
}

// ringLog keeps what the agent writes to stderr.
type ringLog struct{ b strings.Builder }

func (r *ringLog) Write(p []byte) (int, error) { return r.b.Write(p) }

// A first run that stopped after the key was stored opens on the stored-key
// screen; Enter there goes on to the folder question and does not quit.
func TestRealRelayFirstRunOverAStoredKeyGoesOnToTheFolder(t *testing.T) {
	bin := relayWithFirstRun(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "home", "config.edn")
	if err := os.WriteFile(cfg+".stored-key", nil, 0o600); err != nil {
		// the home directory does not exist yet
		if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg+".stored-key", nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h, _ := startAgent(t, []string{bin, "acp", "--config-file", cfg, "--setup-stand-ins"}, dir, 100, 30)
	h.waitScreen("the stored key screen", contains("still works"))
	h.keys("\r")
	h.waitScreen("the folder question", contains("Where to keep your data"))
}

func TestRealRelayFirstRunThenTheBareConversation(t *testing.T) {
	bin := relayWithFirstRun(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "home", "config.edn")
	data := filepath.Join(dir, "my data")
	h, stderr := startAgent(t, []string{bin, "acp", "--config-file", cfg, "--setup-stand-ins"}, dir, 100, 30)

	// E6: relay's own frame, with the first question.
	h.waitScreen("the key question", func(s string) bool {
		return strings.Contains(s, "relay · first run") && strings.Contains(s, "Your Anthropic API key")
	})
	if s := h.screen(); strings.Contains(s, "Roles") || strings.Contains(s, "Pages") {
		t.Fatalf("a sidebar in first run:\n%s", s)
	}

	// A key relay's check refuses is said plainly, and the question stays.
	h.keys(bracketed("sk-bad-BADBADBADBADBADBADBADBADBAD"))
	h.keys("\r")
	h.waitScreen("the refusal", contains("did not accept that key"))
	if strings.Contains(h.screen(), "BADBAD") {
		t.Fatalf("a refused key is drawn:\n%s", h.screen())
	}

	// The right one, pasted, is never drawn.
	h.keys(bracketed(e2eKey))
	h.waitScreen("dots", contains("••••"))
	if strings.Contains(h.screen(), "SECRET") {
		t.Fatalf("the key is on the screen:\n%s", h.screen())
	}
	h.keys("\r")
	h.waitScreen("the folder question", func(s string) bool {
		return strings.Contains(s, "Where to keep your data") && strings.Contains(s, "~/relay")
	})
	if strings.Contains(h.screen(), "SECRET") {
		t.Fatalf("the key is on the screen:\n%s", h.screen())
	}

	// A folder that is a file is refused with a reason.
	file := filepath.Join(dir, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.keys(file + "\r")
	h.waitScreen("the folder refusal", contains("is a file"))
	h.keys("\x15") // ctrl+u clears what is left typed
	h.keys(data + "\r")
	h.waitScreen("the service question", func(s string) bool {
		return strings.Contains(s, "Keep relay running?") && strings.Contains(s, "No, only while relay-tui is open")
	})
	// Enter on the highlighted default answers no: a yes is a choice.
	h.keys("\r")
	done := h.waitScreen("done", contains("relay is ready"))
	// The answer was no: the service was not started.
	if !strings.Contains(done, "only while relay-tui is open") || strings.Contains(done, "running in the background now") {
		t.Fatalf("Enter on the default did not answer no:\n%s", done)
	}
	if _, err := os.Stat(filepath.Join(data, "relay.edn")); err != nil {
		t.Fatalf("no relay.edn: %v", err)
	}
	if b, err := os.ReadFile(cfg); err != nil || !strings.Contains(string(b), data) {
		t.Fatalf("config.edn: %v %q", err, b)
	}
	h.keys("\r")
	h.waitDone()

	// The key is in no file under the scratch directory, on no screen and in
	// no log of the agent or the client.
	for _, where := range []string{h.all(), stderr.b.String(), h.agentLog()} {
		if strings.Contains(where, "E2ESECRET") {
			t.Fatalf("the key is in a log or on a screen:\n%s", where)
		}
	}
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "E2ESECRET") {
				t.Errorf("the key is in %s", p)
			}
		}
		return nil
	})

	// The same relay, now set up, opens the conversation: no sidebar, no
	// frame, the welcome and the prompt.
	h2, _ := startAgent(t, []string{bin, "acp", "--config-file", cfg, "--setup-stand-ins", "--data", data, "--run-dir", dir}, dir, 100, 30)
	s := h2.waitScreen("the welcome", contains("Tell me what you want"))
	for _, not := range []string{"Roles", "Pages", "╭", "╔", "relay · first run"} {
		if strings.Contains(s, not) {
			t.Errorf("the first screen has %q:\n%s", not, s)
		}
	}
	if !strings.Contains(s, "calendar") || !strings.Contains(s, "spreadsheet") {
		t.Errorf("the welcome is missing its starting points:\n%s", s)
	}
}
