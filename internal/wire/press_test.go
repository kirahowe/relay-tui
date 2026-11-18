package wire

import (
	"encoding/json"
	"testing"

	"github.com/kirahowe/relay-tui/internal/core"
)

// A page's presses are read as relay says them: sent, working and done, each
// with the role it went to. A press in a state this client does not know is
// left out, and so is one that names no role.
func TestAPagesPressesAreReadAsRelaySaysThem(t *testing.T) {
	raw := func(s string) []json.RawMessage { return []json.RawMessage{json.RawMessage(s)} }
	pages := pageList(raw(`{"id": "page-9", "kind": "page", "title": {"text": "Grants", "outsider": false}, "cards": [7], "owner": "steward",
	 "presses": [
	  {"card": 7, "component": "a", "to": "steward", "since": "2026-11-18T10:00:00Z", "state": "sent"},
	  {"card": 7, "component": "b", "to": "steward", "since": "2026-11-18T10:00:01Z", "state": "working"},
	  {"card": 7, "component": "c", "to": "steward", "since": "2026-11-18T10:00:02Z", "state": "done"},
	  {"card": 7, "component": "d", "to": "steward", "since": "2026-11-18T10:00:03Z", "state": "failed"},
	  {"card": 7, "component": "e", "to": "", "since": "2026-11-18T10:00:04Z", "state": "sent"}]}`))
	if len(pages) != 1 {
		t.Fatalf("pages %+v", pages)
	}
	var got []string
	for _, p := range pages[0].Presses {
		got = append(got, p.Component+":"+string(p.State))
	}
	want := []string{"a:" + string(core.PressSent), "b:" + string(core.PressWorking), "c:" + string(core.PressDone)}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("presses %v, want %v", got, want)
	}
}
