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
	// esc to move, h to the list, then down onto the pages.
	h.keys("\x1b")
	h.waitScreen("moving", contains("MOVING"))
	h.keys("h")
	h.waitScreen("the list has the keys", contains("enter open"))
	h.keys("\tj") // the pages, then down from the Board to Grants
	h.keys("\r")
	s = h.waitScreen("the page", contains("Where each application stands."))
	for _, want := range []string{"Harbor Fund sent", "esc back"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q missing:\n%s", want, s)
		}
	}
	if strings.Contains(s, "hello from dev") {
		t.Errorf("the conversation shows beside the page:\n%s", s)
	}
	// The conversation is still reachable: esc, and it is back.
	h.keys("\x1b")
	h.waitScreen("the conversation", contains("hello from dev"))
	// A role by number, from the page.
	h.keys("h")
	h.waitScreen("the list", contains("enter open"))
	h.keys("\tj\r")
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
