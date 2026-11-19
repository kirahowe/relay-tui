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

// The whole walk with hjkl, the arrows and enter, never tab: j to the field,
// enter to type in place (hjkl typed too), enter to save and go on, j and k
// through the options of the choice and space to choose, down to the button
// and enter to press.
func TestAFormIsFilledInWithKeysAndPressed(t *testing.T) {
	cfg := threeRoles()
	cfg.Cards = append(cfg.Cards, json.RawMessage(cardForm))
	cfg.Pages = []json.RawMessage{json.RawMessage(pageForm)}
	h := startHub(t, cfg, 100, 30, "dev")
	h.waitScreen("the page in the sidebar", contains("Grants"))
	// esc stops typing, h goes to the pages box, enter goes in, j goes down
	// from the Board to Grants, enter opens it.
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("\x1b") // out of the conversation
	h.waitScreen("outside the boxes", contains("enter in"))
	h.keys("hj") // the roles, then the pages
	h.waitScreen("the boxes", contains("Pages:"))
	h.keys("\r")
	h.waitScreen("the list", contains("enter open"))
	h.keys("j\r")
	h.waitScreen("the form", contains("Name"))

	// The card opens with the keys on its title: j goes to the field, and
	// landing on it types nothing. Enter starts typing in place.
	h.keys("j")
	h.waitScreen("on the field", func(string) bool { return h.emu.selected("Name") })
	if got := h.logged("card-op "); len(got) != 0 {
		t.Fatalf("landing on a field sent %q", got)
	}
	h.keys("\r")
	h.waitScreen("typing in the field", contains("typing"))
	// Every key types while typing, hjkl and space too; enter saves and
	// goes on to the next control.
	h.keys("Harbor jk\r")
	calls := func() []string { return h.logged("card-op ") }
	h.waitLog(`card-op {"card":51,"op":"input"`)
	if got := calls(); len(got) != 1 || got[0] != `card-op {"card":51,"op":"input","path":"/form/name","seen":51,"value":"Harbor jk"}` {
		t.Fatalf("calls %q", got)
	}
	h.waitScreen("the typed name", contains("Harbor jk"))
	// Enter moved on to the choice: j and k walk its options and choose
	// nothing, space chooses the highlighted one.
	h.keys("jk")
	time.Sleep(150 * time.Millisecond)
	if got := calls(); len(got) != 1 {
		t.Fatalf("moving the highlight sent %q", got)
	}
	h.keys(" ")
	h.waitScreen("the pick", func(s string) bool { return strings.Contains(s, "(•) Drafting") })
	if got := calls(); len(got) != 2 || !strings.Contains(got[1], `"path":"/form/status"`) || !strings.Contains(got[1], `"value":["drafting"]`) {
		t.Fatalf("calls %q", got)
	}
	// Down to the second option and on past the last, to the button.
	h.keys("jj")
	time.Sleep(core.ArmDelay + 150*time.Millisecond)
	h.keys("\r")
	h.waitLog(`card-op {"card":51,"component":"add","op":"press"`)
	if got := calls(); len(got) != 3 || strings.Contains(got[2], "Harbor") {
		t.Fatalf("a press carries the field's name only, not its words: %q", got)
	}
}

// A bracketed paste into the field being typed in goes into the field, as
// one line: pasting the link is the natural way to fill a link field.
func TestAPasteGoesIntoTheFieldBeingTypedIn(t *testing.T) {
	cfg := threeRoles()
	cfg.Cards = append(cfg.Cards, json.RawMessage(cardForm))
	cfg.Pages = []json.RawMessage{json.RawMessage(pageForm)}
	h := startHub(t, cfg, 100, 30, "dev")
	h.waitScreen("the page in the sidebar", contains("Grants"))
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("\x1b") // out of the conversation
	h.waitScreen("outside the boxes", contains("enter in"))
	h.keys("hj") // the roles, then the pages
	h.waitScreen("the boxes", contains("Pages:"))
	h.keys("\r")
	h.waitScreen("the list", contains("enter open"))
	h.keys("j\r")
	h.waitScreen("the form", contains("Name"))
	h.keys("j\r")
	h.waitScreen("typing in the field", contains("typing"))
	h.keys("\x1b[200~https://example.org/apply/77\nsecond line\x1b[201~")
	h.waitScreen("the pasted text", contains("https://example.org/apply/77 second line"))
	h.keys("\r")
	h.waitLog(`card-op {"card":51,"op":"input"`)
	if got := h.logged("card-op "); len(got) != 1 || !strings.Contains(got[0], `"value":"https://example.org/apply/77 second line"`) {
		t.Fatalf("calls %q", got)
	}
}
