package ui_test

// A form on a page, end to end (relay#107): the operator fills in a text
// field and a choice with the keyboard and presses the button. The fake hub
// holds the surface as relay does; the client sends an input for each field
// by path and rev, then the press, and never types the entry in the chat.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

const cardForm = `{"id": 51, "kind": "surface", "status": "active", "rev": 51, "owner": "steward",
 "title": {"text": "Grant applications", "outsider": false, "rev": 51},
 "surface": {"outsider": false, "a2ui": [{"version": "1.0", "createSurface": {
  "surfaceId": "card_51", "catalogId": "urn:relay:catalog:v1",
  "components": [
   {"id": "root", "component": "Column", "children": ["name", "status", "add"]},
   {"id": "name", "component": "TextField", "label": "Name", "value": {"@path": "/form/name"}},
   {"id": "status", "component": "ChoicePicker", "label": "Status", "variant": "mutuallyExclusive",
    "options": [{"label": "Drafting", "value": "drafting"}, {"label": "Sent", "value": "sent"}],
    "value": {"@path": "/form/status"}},
   {"id": "add", "component": "Button", "child": "addText",
    "action": {"event": {"name": "add_application", "context": {"name": {"@path": "/form/name"}, "status": {"@path": "/form/status"}}}}},
   {"id": "addText", "component": "Text", "text": "Add"}],
  "dataModel": {"form": {"name": "", "status": []}}}}]},
 "text": "Card 51"}`

const pageForm = `{"id": "page-52", "kind": "page", "title": {"text": "Grants", "outsider": false}, "cards": [51]}`

func TestAFormIsFilledInWithKeysAndPressed(t *testing.T) {
	cfg := threeRoles()
	cfg.Cards = append(cfg.Cards, json.RawMessage(cardForm))
	cfg.Pages = []json.RawMessage{json.RawMessage(pageForm)}
	h := startHub(t, cfg, 100, 30, "dev")
	h.waitScreen("the page in the sidebar", contains("Grants"))
	// esc to move, h to the list, tab to the pages, down from the Board to
	// Grants, enter to open it.
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("h")
	h.waitScreen("the list", contains("enter open"))
	h.keys("\tj\r")
	h.waitScreen("the form", contains("Name"))

	// tab to the text field, enter to type, enter to send.
	h.keys("\t")
	h.keys("\r")
	h.waitScreen("the field's input", contains("enter send"))
	h.keys("Harbor Fund\r")
	calls := func() []string { return h.logged("card-op ") }
	h.waitLog(`card-op {"card":51,"op":"input"`)
	if got := calls(); len(got) != 1 || got[0] != `card-op {"card":51,"op":"input","path":"/form/name","seen":51,"value":"Harbor Fund"}` {
		t.Fatalf("calls %q", got)
	}
	h.waitScreen("the typed name", contains("Harbor Fund"))

	// tab to the choice, enter picks the first option.
	h.keys("\t")
	h.keys("\r")
	h.waitScreen("the pick", func(s string) bool { return strings.Contains(s, "(•) Drafting") })
	if got := calls(); len(got) != 2 || !strings.Contains(got[1], `"path":"/form/status"`) || !strings.Contains(got[1], `"value":["drafting"]`) ||
		strings.Contains(got[1], `"seen":51`) {
		t.Fatalf("calls %q", got)
	}

	// right picks the next, and stops at the last.
	h.keys("l")
	h.waitScreen("the second pick", func(s string) bool { return strings.Contains(s, "(•) Sent") })
	h.keys("l")
	time.Sleep(150 * time.Millisecond)
	if got := calls(); len(got) != 3 {
		t.Fatalf("calls %q", got)
	}

	// tab to the button, wait for it to arm, and press.
	h.keys("\t")
	time.Sleep(core.ArmDelay + 150*time.Millisecond)
	h.keys("\r")
	h.waitLog(`card-op {"card":51,"component":"add","op":"press"`)
	if got := calls(); len(got) != 4 || strings.Contains(got[3], "Harbor") {
		t.Fatalf("a press carries the field's name only, not its words: %q", got)
	}
}
