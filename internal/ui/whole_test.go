package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"

	"github.com/kirahowe/relay-tui/internal/a2ui"
	"github.com/kirahowe/relay-tui/internal/core"
)

// wholeItem is one thing in a generated surface's column.
type wholeItem int

const (
	itemText wholeItem = iota
	itemButton
	itemField
	itemRowOfButtons
	itemBoxedButton
)

// wholeSurface is a card whose root column holds items in order. Buttons are
// labelled Btn0, Btn1, ... on one row each, so a label on the screen means
// its button is whole there. It returns the card and the button ids by label.
func wholeSurface(t tb, items []wholeItem) (core.Card, map[string]string) {
	t.Helper()
	comps := map[string]a2ui.Component{}
	data := map[string]any{}
	labels := map[string]string{}
	var kids []any
	n := 0
	button := func() string {
		n++
		id, lid := fmt.Sprintf("b%d", n), fmt.Sprintf("l%d", n)
		label := fmt.Sprintf("Btn%d", n)
		comps[lid] = a2ui.Component{ID: lid, Type: "Text", Props: map[string]any{"text": label}}
		comps[id] = a2ui.Component{ID: id, Type: "Button", Props: map[string]any{"child": lid,
			"action": map[string]any{"event": map[string]any{"name": "go" + label}}}}
		labels[label] = id
		return id
	}
	text := func() string {
		n++
		id := fmt.Sprintf("t%d", n)
		comps[id] = a2ui.Component{ID: id, Type: "Text", Props: map[string]any{"text": fmt.Sprintf("text %d", n)}}
		return id
	}
	field := func(variant string) string {
		n++
		id := fmt.Sprintf("f%d", n)
		p := map[string]any{"label": fmt.Sprintf("Field%d", n), "value": map[string]any{"@path": "/" + id}}
		if variant != "" {
			p["variant"] = variant
		}
		data[id] = ""
		comps[id] = a2ui.Component{ID: id, Type: "TextField", Props: p}
		return id
	}
	for _, it := range items {
		switch it {
		case itemText:
			kids = append(kids, text())
		case itemButton:
			kids = append(kids, button())
		case itemField:
			kids = append(kids, field(""))
		case itemRowOfButtons:
			n++
			id := fmt.Sprintf("r%d", n)
			comps[id] = a2ui.Component{ID: id, Type: "Row", Props: map[string]any{"children": []any{button(), button()}}}
			kids = append(kids, id)
		case itemBoxedButton:
			n++
			col, card := fmt.Sprintf("c%d", n), fmt.Sprintf("k%d", n)
			comps[col] = a2ui.Component{ID: col, Type: "Column", Props: map[string]any{"children": []any{text(), button()}}}
			comps[card] = a2ui.Component{ID: card, Type: "Card", Props: map[string]any{"child": col}}
			kids = append(kids, card)
		}
	}
	comps["root"] = a2ui.Component{ID: "root", Type: "Column", Props: map[string]any{"children": kids}}
	s := a2ui.Surface{ID: "card_1", CatalogID: a2ui.RelayCatalogID, Components: comps, Data: data}
	if err := a2ui.Resolved(s); err != nil {
		t.Fatal(err)
	}
	return core.Card{ID: 1, Rev: 10, RoleRev: 1, Kind: core.CardSurface, Status: core.CardActive, Owner: "steward",
		Title: core.CardText{Text: "Whole", Rev: 1}, Text: "a surface", Surface: &core.RoleSurface{A2UI: s}}, labels
}

// The pane's word on which buttons are whole on the screen is checked
// against the screen itself, which this test reads independently: a button
// is listed exactly when its row is in the drawn text. The surfaces mix
// fields (which draw taller while typed in and as boxes), buttons in rows
// and boxes, at any scroll and focus (relay#315).
func TestTheWholeButtonsAreTheOnesOnTheScreen(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		items := rapid.SliceOfN(rapid.SampledFrom([]wholeItem{itemText, itemText, itemText, itemButton, itemField,
			itemRowOfButtons, itemBoxedButton}), 1, 40).Draw(t, "items")
		card, labels := wholeSurface(t, items)
		w := rapid.IntRange(80, 120).Draw(t, "width")
		h := rapid.IntRange(24, 40).Draw(t, "height")
		var ops []core.CardOp
		m := tallHub(t, &ops, w, h, card)
		keys := []string{"j", "k", "tab", "shift+tab", "pgdown", "pgup", "down", "up", "enter", "esc", "x", "y", "end", "home"}
		for i := range rapid.IntRange(0, 25).Draw(t, "n") {
			k := rapid.SampledFrom(keys).Draw(t, fmt.Sprintf("key%d", i))
			m = update(m, key(k))
			if rapid.IntRange(0, 5).Draw(t, "long") == 0 && m.hub.App.Board.Input != nil {
				m = typeText(m, strings.Repeat("z", rapid.IntRange(1, 200).Draw(t, "len")))
			}
			check := func() {
				if !m.hub.App.Board.Detail {
					return // the card is not open: the list shows no buttons to press
				}
				whole := map[string]bool{}
				for _, id := range m.paneCard(m.now()).Whole {
					whole[id] = true
				}
				scr := screen(m)
				for label, id := range labels {
					// A button in a row can lose its closing bracket to its own
					// "ready in a moment" note; the label is what the operator reads.
					shown := regexp.MustCompile(`\[ ` + label + `( |$)`).MatchString(scr)
					if shown != whole[id] {
						t.Fatalf("after %d keys, button %s (%s): on the screen %v, listed whole %v\n%s", i+1, label, id, shown, whole[id], scr)
					}
				}
			}
			check()
		}
	})
}

// A button that was off the screen while a long text was typed in a field
// below it is not whole when the focus brings it back: saving the field and
// pressing at once is refused for being too soon, and the screen says so.
func TestAButtonScrolledIntoViewByLeavingAFieldBelowItIsNotPressedAtOnce(t *testing.T) {
	items := make([]wholeItem, 0, 42)
	for range 30 {
		items = append(items, itemText)
	}
	items = append(items, itemButton)
	for range 14 {
		items = append(items, itemText)
	}
	items = append(items, itemField)
	for range 10 {
		items = append(items, itemText)
	}
	card, labels := wholeSurface(t, items)
	var label string
	for l := range labels {
		label = l
	}
	var ops []core.CardOp
	clock := time.Now()
	m := tallHub(t, &ops, 80, 24, card)
	m.clock = func() time.Time { return clock }
	m = update(m, key("j"), key("j"), key("enter"))
	if in := typingOf(m); in.Kind != core.TypingField {
		t.Fatalf("not typing in the field: %+v", in)
	}
	m = typeText(m, strings.Repeat("z", 200))
	if strings.Contains(screen(m), "[ "+label+" ]") {
		t.Fatalf("the button is on the screen:\n%s", screen(m))
	}
	clock = clock.Add(10 * time.Second)
	m = update(m, key("shift+tab"))
	answer := card
	answer.Rev = 11
	clock = clock.Add(5 * time.Millisecond)
	m = update(m, ev(core.CardOpDone{At: clock, CardID: 1, Card: &answer}), ev(core.CardsChanged{At: clock, Rev: 11, Cards: []core.Card{answer}}))
	clock = clock.Add(5 * time.Millisecond)
	m = update(m, tea.KeyPressMsg{Code: tea.KeySpace})
	for _, op := range ops {
		if op.Op == "press" {
			t.Fatalf("a press went out on a button that had just come into view: %+v", ops)
		}
	}
	if !strings.Contains(screen(m), "[ "+label+" ]") {
		t.Fatalf("the button did not come into view:\n%s", screen(m))
	}
	if m.hub.Notice != core.TooSoonNote {
		t.Fatalf("the refusal said %q", m.hub.Notice)
	}
	clock = clock.Add(core.ArmDelay + 10*time.Millisecond)
	m = update(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = update(m, tea.KeyPressMsg{Code: tea.KeySpace})
	pressed := false
	for _, op := range ops {
		pressed = pressed || op.Op == "press"
	}
	if !pressed {
		t.Fatalf("no press after the wait: %+v", ops)
	}
}
