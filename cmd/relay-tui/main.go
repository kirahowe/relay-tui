// Command relay-tui is relay's terminal client:
//
//	relay-tui [--open ROLE] [--agent-log FILE] [--state-dir DIR] -- COMMAND [ARGS...]
//
// It starts COMMAND as the agent, which must be relay's hub (relay acp or
// relay serve's client), in the current directory, and keeps where the
// operator was (the saved view) in a file under DIR, by default
// ~/.local/state/relay-tui, one per COMMAND. It speaks ACP and relay's
// _relay/ extensions, and presents and navigates only: what relay answers
// is what it draws. With nothing set up, relay says it is asking its
// first-run questions (_meta["relay/setup"]) and relay-tui draws them, sends
// the answers, and exits 0 when the operator goes on from the last screen:
// relay then opens it again on the hub. Exit status: 0 after a normal quit, 1 when the agent
// fails to start, is not relay's hub, or exits on its own, 2 for a usage
// error.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/user"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kirahowe/relay-tui/internal/agent"
	"github.com/kirahowe/relay-tui/internal/core"
	"github.com/kirahowe/relay-tui/internal/ui"
	"github.com/kirahowe/relay-tui/internal/viewfile"
)

func main() { os.Exit(run(os.Args[1:])) }

// saveEvery is how often, at most, the saved view is written while it
// changes.
const saveEvery = 500 * time.Millisecond

func run(args []string) int {
	fs := flag.NewFlagSet("relay-tui", flag.ContinueOnError)
	logPath := fs.String("agent-log", "", "also write the agent's stderr to `FILE`")
	open := fs.String("open", "", "focus the role `ROLE` at the start (open or attach to its conversation)")
	stateDir := fs.String("state-dir", "", "keep the saved view in `DIR` (default ~/.local/state/relay-tui)")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: relay-tui [--open ROLE] [--agent-log FILE] [--state-dir DIR] -- COMMAND [ARGS...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	command := fs.Args()
	if len(command) == 0 {
		fs.Usage()
		return 2
	}
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "relay-tui:", err)
		return 1
	}

	// The agent's stderr would garble the screen, so keep its tail to
	// show after the TUI exits, and copy it all to --agent-log.
	tail := &ring{max: 64 << 10}
	var stderr io.Writer = tail
	if *logPath != "" {
		f, err := os.Create(*logPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "relay-tui:", err)
			return 1
		}
		defer f.Close()
		stderr = io.MultiWriter(tail, f)
	}

	// The default comes from the user database, not from $HOME: no
	// environment variable chooses the path.
	if *stateDir == "" {
		u, err := user.Current()
		if err != nil || u.HomeDir == "" {
			fmt.Fprintln(os.Stderr, "relay-tui: no home directory for the saved view; pass --state-dir")
			return 2
		}
		*stateDir = viewfile.DefaultDir(u.HomeDir)
	}
	view, note := viewfile.Load(*stateDir, command)
	if note != "" {
		fmt.Fprintln(stderr, "relay-tui:", note)
	}

	var p *tea.Program
	started := make(chan struct{})
	conn, err := agent.Start(command, dir, stderr, func(e core.Event) {
		<-started
		p.Send(ui.EventMsg{Event: e})
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "relay-tui: starting the agent:", err)
		return 1
	}
	saver := viewfile.NewSaver(viewfile.Path(*stateDir, command), command, saveEvery, func(n string) {
		fmt.Fprintln(stderr, "relay-tui:", n)
	})
	p = tea.NewProgram(ui.New(conn).Open(*open).Restore(view, note).OnView(saver.Save), tea.WithFilter(ui.KeepWidthMethod))
	close(started)
	final, err := p.Run()
	if m, ok := final.(ui.Model); ok && m.Known() {
		saver.Close(m.SavedView())
	} else {
		// The agent never said what it is, so nothing the operator did was
		// handled: the saved view stays exactly as it was.
		saver.Stop()
	}
	if err != nil {
		conn.Shutdown()
		fmt.Fprintln(os.Stderr, "relay-tui:", err)
		return 1
	}
	if not, who := final.(ui.Model).NotHub(); not {
		if who == "" {
			who = command[0]
		}
		fmt.Fprintf(os.Stderr, "relay-tui: %s is not relay's hub. relay-tui is a client of relay only: start it with relay acp, as in relay-tui -- relay acp\n", who)
		conn.Shutdown()
		return 1
	}
	if died, why := final.(ui.Model).Died(); died {
		fmt.Fprintln(os.Stderr, "relay-tui: the agent exited:", why)
		os.Stderr.Write(tail.bytes())
		return 1
	}
	if known, keeps := final.(ui.Model).Keeps(); known {
		if keeps {
			fmt.Fprintln(os.Stderr, "relay-tui: conversations keep running in the relay service")
		} else {
			fmt.Fprintln(os.Stderr, "relay-tui: relay service not running: the conversations ended")
		}
	}
	return 0
}

// ring keeps the last max bytes written to it.
type ring struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (r *ring) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, b...)
	if over := len(r.buf) - r.max; over > 0 {
		r.buf = append([]byte(nil), r.buf[over:]...)
	}
	return len(b), nil
}

func (r *ring) bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.buf...)
}
