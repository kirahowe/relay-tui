package wire

import "github.com/kirahowe/relay-tui/internal/core"

// Single is the app and one conversation, reduced as the hub reduces the
// conversation on screen: the fixtures of relay's cards are fed to it and
// the page is read back. It is test scaffolding only.
type Single struct {
	core.App
	core.State
}

func reduceSingle(s Single, e core.Event) (Single, []core.Effect) {
	a, st, fx := core.ReduceApp(s.App, s.State, e)
	return Single{App: a, State: st}, fx
}
