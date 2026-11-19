package ui_test

// Pages, end to end: the real ui.Model and internal/agent against the
// fake hub, which sends the arrangement as relay does. A page the agent
// places appears under PAGES in the sidebar, opens in the main area at
// full width, and the conversation stays reachable.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kirahowe/relay-tui/internal/fakehub"
)

const cardGrants = `{"id": 41, "kind": "surface", "status": "active", "rev": 41, "owner": "steward",
 "title": {"text": "Grant applications", "outsider": false, "rev": 41},
 "surface": {"outsider": false, "a2ui": [{"version": "1.0", "createSurface": {
  "surfaceId": "card_41", "catalogId": "urn:relay:catalog:v1",
  "components": [
   {"id": "root", "component": "Column", "children": ["intro", "sent"]},
   {"id": "intro", "component": "Text", "text": "Where each application stands."},
   {"id": "sent", "component": "CheckBox", "label": "Harbor Fund sent", "value": {"@path": "/sent"}}],
  "dataModel": {"sent": false}}}]},
 "text": "Card 41"}`

const pageGrants = `{"id": "page-42", "kind": "page", "title": {"text": "Grants", "outsider": false}, "cards": [41]}`

// pagesRoles is threeRoles with the board holding a checklist and a
// surface on the page Grants.
func pagesRoles() (cfg fakehub.Config) {
	cfg = threeRoles()
	for _, c := range []string{cardTrip, cardGrants} {
		cfg.Cards = append(cfg.Cards, json.RawMessage(c))
	}
	cfg.Pages = []json.RawMessage{json.RawMessage(pageGrants)}
	return cfg
}

func TestAPageIsListedAndOpensAtFullWidth(t *testing.T) {
	h := startHub(t, pagesRoles(), 100, 30, "dev")
	h.waitScreen("the pages in the sidebar", contains("Pages"))
	s := h.waitScreen("Grants listed", contains("Grants"))
	if strings.Contains(s, "Grant applications") {
		t.Errorf("a card on a page is on the board too:\n%s", s)
	}
	// esc stops typing, h goes to the pages box (left of the chat), enter
	// goes into it, j goes down from the Board to Grants, and enter opens it.
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("\x1b") // out of the conversation
	h.waitScreen("outside the boxes", contains("enter in"))
	h.keys("hj") // the roles, then the pages
	h.waitScreen("the boxes", contains("Pages:"))
	h.keys("\r")
	h.waitScreen("inside the pages", contains("enter open"))
	h.keys("j\r")
	s = h.waitScreen("the page", contains("Where each application stands."))
	for _, want := range []string{"Harbor Fund sent", "esc out"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q missing:\n%s", want, s)
		}
	}
	if strings.Contains(s, "hello from dev") {
		t.Errorf("the conversation shows beside the page:\n%s", s)
	}
	// A role by number takes the main area back: the conversation is there.
	h.keys("1")
	h.waitScreen("the conversation", contains("hello from dev"))
	// A role by number, from the page.
	h.keys("hj\rj\r") // the roles, the pages, in, down to Grants, open
	h.waitScreen("the page again", contains("Where each application stands."))
	h.keys("2")
	h.waitScreen("mail", contains("No conversation with Mail"))
}

func TestAPageThatAppearsLaterIsListed(t *testing.T) {
	cfg := threeRoles()
	cfg.Cards = append(cfg.Cards, json.RawMessage(cardTrip), json.RawMessage(cardGrants))
	h := startHub(t, cfg, 100, 30, "dev")
	h.waitScreen("the board", contains("Pages"))
	if s := h.waitScreen("no page yet", contains("Board")); strings.Contains(s, "Grants") {
		t.Fatalf("a page nobody placed:\n%s", s)
	}
	h.say("set-pages [" + pageGrants + "]")
	h.waitScreen("the new page", contains("Grants"))
}

const pageOwnedByDev = `{"id": "page-42", "kind": "page", "title": {"text": "Grants", "outsider": false}, "cards": [41], "owner": "dev"}`

// The chat stays under an open page. It shows the latest reply of the role
// relay says keeps the page, and what is typed there goes to that role,
// whichever role was in focus, with the page still open.
func TestTheChatUnderAPageTalksToTheRoleRelaySaysKeepsIt(t *testing.T) {
	cfg := threeRoles()
	cfg.Cards = append(cfg.Cards, json.RawMessage(cardTrip), json.RawMessage(cardGrants))
	cfg.Pages = []json.RawMessage{json.RawMessage(pageOwnedByDev)}
	h := startHub(t, cfg, 120, 30, "")
	h.waitScreen("the pages", contains("Grants"))
	h.keys("2") // Mail is in focus, with no conversation; Dev keeps the page
	h.waitScreen("mail", contains("No conversation with Mail"))
	h.keys("hj\rj\r") // the roles, the pages, in, down to Grants, open
	s := h.waitScreen("the page with its owner's reply under it", contains("hello from dev"))
	for _, want := range []string{"Where each application stands.", "─ Dev ─"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q missing:\n%s", want, s)
		}
	}
	// i types in the chat under the page, and the message goes to Dev.
	h.keys("i")
	h.waitScreen("typing", contains("TYPING"))
	h.keys("add a field\r")
	h.waitLog("prompt fh-dev-1")
	if opened := h.logged("new "); len(opened) != 0 {
		t.Errorf("a conversation with Mail was started: %q", opened)
	}
	s = h.screen()
	if !strings.Contains(s, "Where each application stands.") {
		t.Errorf("the page closed when a message was sent:\n%s", s)
	}
	// Esc stops typing and the keys are outside the chat; enter there types
	// in it again, and the page stays (decision 13). The chat shows the
	// owner's conversation under or beside the page.
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("\r")
	s = h.waitScreen("typing again", contains("TYPING"))
	if !strings.Contains(s, "Where each application stands.") {
		t.Errorf("enter on the chat closed the page:\n%s", s)
	}
	if !strings.Contains(s, "echo: add a field") {
		t.Errorf("the owner's reply is not in the chat:\n%s", s)
	}
}
