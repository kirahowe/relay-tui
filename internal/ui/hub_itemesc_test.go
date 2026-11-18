package ui

import (
	"testing"
	"time"

	"github.com/kirahowe/relay-tui/internal/core"
)

func keys(t *testing.T, m Model, names ...string) Model {
	t.Helper()
	for _, n := range names {
		next, _ := m.Update(press(t, n))
		m = next.(Model)
	}
	return m
}

// An item opened under a reply closes on esc and nothing else: the
// conversation box stays entered. Esc steps back one level.
func TestEscClosesAnOpenItemBeforeLeavingTheBox(t *testing.T) {
	m := hubModel(t)
	next, _ := m.Update(EventMsg{Event: core.Routed{Session: "s1", Event: core.ToolUpdated{At: time.Now(), ID: "a",
		Displays: []core.Display{{Title: "Venues", Body: "body", Ref: "shown:a"}}}}})
	m = next.(Model)
	m = keys(t, m, "esc")
	m = keys(t, m, "k")
	m = keys(t, m, "enter")
	m = keys(t, m, "k")
	m = keys(t, m, "enter")
	st := m.hub.Convs[0].State
	if !st.Pane.Detail {
		t.Fatalf("enter did not open the item: place %+v pane %+v", m.hub.Place(), st.Pane)
	}
	in := m.hub.Place()
	m = keys(t, m, "esc")
	st = m.hub.Convs[0].State
	if st.Pane.Detail || m.hub.Place() != in {
		t.Fatalf("esc: detail %v, place %+v, was %+v", st.Pane.Detail, m.hub.Place(), in)
	}
}
