package fakehub

// The board, as relay's hub keeps it for every client on a connection:
// _relay/cards and _relay/cards/op, about no conversation, and
// _relay/cards/changed once the client has asked.
//
// A config with "cards" (wire forms, as relay sends them) has a board; one
// without answers the board's methods method-not-found. An op takes tick
// and untick of a checklist item, archive (refused if "seen" is not the
// card's rev), and input on a surface card, which sets the boolean a
// CheckBox of the surface is bound to, and press on one of its buttons,
// with relay's refusals. Each call
// is logged as "cards <params>" or "card-op <params>". As relay does,
// each refuses a parameter it does not take: the board is the
// connection's, so a sessionId is refused. The control file's
// "archive-card <id>" archives a card and notifies it, and
// "bump-card <id>" moves a card's rev on without telling the client.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	acp "github.com/caelis-labs/acp-go-sdk"
)

type board struct {
	rev        int64
	cards      []map[string]any // wire forms, as JSON objects
	subscribed bool
	// pages are the pages beside the board, as wire forms.
	pages []any
	// unread holds the buttons whose last press the card's owner has not
	// yet taken up, as "<card>/<component>".
	unread map[string]bool
}

func newBoard(raw, pages []json.RawMessage) (*board, error) {
	if raw == nil {
		return nil, nil
	}
	b := &board{}
	for _, r := range pages {
		var p map[string]any
		if err := json.Unmarshal(r, &p); err != nil {
			return nil, err
		}
		b.pages = append(b.pages, p)
	}
	for _, r := range raw {
		var c map[string]any
		if err := json.Unmarshal(r, &c); err != nil {
			return nil, err
		}
		// A card as given was last written by a role, at its rev.
		if _, ok := c["roleRev"]; !ok && c["rev"] != nil {
			c["roleRev"] = c["rev"]
		}
		b.cards = append(b.cards, c)
		b.rev = max(b.rev, int64(num(c["rev"])))
	}
	return b, nil
}

// num is a number of a wire form: a float64 as decoded, or the int64 a
// bump stores.
func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	}
	return 0
}

func (b *board) card(id float64) map[string]any {
	for _, c := range b.cards {
		if num(c["id"]) == id {
			return c
		}
	}
	return nil
}

func (b *board) active() []map[string]any {
	out := []map[string]any{}
	for _, c := range b.cards {
		if c["status"] == "active" {
			out = append(out, c)
		}
	}
	return out
}

// arrangement is the pages as relay sends them: the board first, holding
// the active cards that are on no page, then the pages as configured.
func (b *board) arrangement() []any {
	placed := map[float64]bool{}
	for _, p := range b.pages {
		cards, _ := p.(map[string]any)["cards"].([]any)
		for _, id := range cards {
			placed[num(id)] = true
		}
	}
	on := []any{}
	for _, c := range b.active() {
		if !placed[num(c["id"])] {
			on = append(on, c["id"])
		}
	}
	board := map[string]any{"id": "board", "kind": "board", "title": map[string]any{"text": "Board", "outsider": false}, "cards": on}
	return append([]any{board}, b.pages...)
}

// bump gives card c the board's next rev, for a change the operator made:
// roleRev stays where it was, as relay's does (relay#306).
func (b *board) bump(c map[string]any) {
	b.rev++
	c["rev"] = b.rev
}

// roleBump is bump for a change a role made: roleRev moves with rev.
func (b *board) roleBump(c map[string]any) {
	b.bump(c)
	c["roleRev"] = b.rev
}

// strict refuses a parameter the method does not take, as relay does.
func strict(method string, params map[string]any, takes ...string) error {
	var unknown []string
	for k := range params {
		if !slices.Contains(takes, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return &acp.RequestError{Code: -32602, Message: fmt.Sprintf("%s has no parameter %v.", method, unknown)}
	}
	return nil
}

func refused(msg string) error { return &acp.RequestError{Code: -32000, Message: msg} }

// boardMethods are the methods boardMethod answers.
var boardMethods = []string{"_relay/cards", "_relay/cards/op"}

// boardMethod answers one of the board's methods, with a copy of what it
// holds. The caller holds no lock.
func (h *Hub) boardMethod(method string, raw json.RawMessage) (json.RawMessage, error) {
	var params map[string]any
	_ = json.Unmarshal(raw, &params)
	h.logf("%s %s", map[string]string{"_relay/cards": "cards", "_relay/cards/op": "card-op"}[method], raw)
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.board
	if b == nil {
		return nil, acp.NewMethodNotFound(method)
	}
	switch method {
	case "_relay/cards":
		if err := strict(method, params, "archived"); err != nil {
			return nil, err
		}
		b.subscribed = true
		return copyOf(map[string]any{"rev": b.rev, "cards": b.active(), "pages": b.arrangement()}), nil
	case "_relay/cards/op":
		if err := strict(method, params, "card", "op", "item", "row", "column", "state", "text", "path", "value", "component", "seen"); err != nil {
			return nil, err
		}
		c := b.card(num(params["card"]))
		if c == nil {
			return nil, refused(fmt.Sprintf("There is no card %v on the board.", params["card"]))
		}
		op, _ := params["op"].(string)
		if op == "input" {
			return b.input(c, params)
		}
		if op == "press" {
			return b.press(c, params)
		}
		if c["status"] != "active" {
			return nil, refused(fmt.Sprintf("There is no card %v on the board.", params["card"]))
		}
		if op == "archive" {
			if seen, ok := params["seen"]; ok && num(seen) != num(c["rev"]) {
				return nil, refused(fmt.Sprintf("The card %v changed since you saw it.", params["card"]))
			}
			c["status"] = "archived"
			b.bump(c)
			return copyOf(map[string]any{"card": c, "changed": true}), nil
		}
		if op != "tick" && op != "untick" {
			return nil, refused("fakehub takes tick, untick and archive only.")
		}
		items, _ := c["items"].([]any)
		for _, it := range items {
			if m, _ := it.(map[string]any); m != nil && num(m["id"]) == num(params["item"]) {
				m["done"] = op == "tick"
				b.bump(c)
				return copyOf(map[string]any{"card": c, "changed": true}), nil
			}
		}
		return nil, refused(fmt.Sprintf("Item %v is not on card %v.", params["item"], params["card"]))
	default:
		return nil, acp.NewMethodNotFound(method)
	}
}

// input is the op input on card c: it sets the boolean a CheckBox of the
// card's surface is bound to, in the data model of the stored createSurface
// message. The refusals are relay's, with the card's id and revs.
func (b *board) input(c map[string]any, params map[string]any) (json.RawMessage, error) {
	id := params["card"]
	if c["kind"] != "surface" {
		return nil, refused(fmt.Sprintf("input is not an op on a %v.", c["kind"]))
	}
	if c["status"] != "active" {
		return nil, refused(fmt.Sprintf("Card %v is archived. Restore it first.", id))
	}
	seen, ok := params["seen"]
	if !ok {
		return nil, refused("input needs seen: the card's rev when you read it.")
	}
	// Neither refusal says which rev the card is at, as relay's do not:
	// the op cannot be sent again without the card being read.
	if num(seen) < num(c["rev"]) {
		return nil, refused(fmt.Sprintf("Card %v has changed since rev %v. Read the card again before you change it.", id, num(seen)))
	}
	if num(seen) > num(c["rev"]) {
		return nil, refused("seen must be a rev you read. Read the card again for it.")
	}
	create := surfaceMessage(c)
	path, _ := params["path"].(string)
	var input map[string]any
	if create != nil {
		input = inputAt(create, path)
	}
	if input == nil {
		return nil, refused(fmt.Sprintf("Nothing on card %v takes input at that path.", id))
	}
	var value any
	switch input["component"] {
	case "TextField":
		text, ok := params["value"].(string)
		if !ok || len([]rune(text)) > 200 || strings.ContainsAny(text, "\n\r\t") {
			return nil, refused("A text field takes one line of text, at most 200 characters.")
		}
		value = text
	case "ChoicePicker":
		list, _ := params["value"].([]any)
		known := map[any]bool{}
		opts, _ := input["options"].([]any)
		for _, o := range opts {
			m, _ := o.(map[string]any)
			known[m["value"]] = true
		}
		ok := params["value"] != nil && len(list) <= 1
		for _, v := range list {
			ok = ok && known[v]
		}
		if !ok {
			return nil, refused("A choice takes a list of the values of its options, one at most.")
		}
		value = list
	default:
		b, ok := params["value"].(bool)
		if !ok {
			return nil, refused("A checkbox takes true or false.")
		}
		value = b
	}
	data, _ := create["dataModel"].(map[string]any)
	if data == nil {
		data = map[string]any{}
		create["dataModel"] = data
	}
	if now, found := getPointer(data, path); found && reflect.DeepEqual(now, value) {
		return copyOf(map[string]any{"card": c, "changed": false}), nil
	}
	setPointer(data, path, value)
	b.bump(c)
	return copyOf(map[string]any{"card": c, "changed": true}), nil
}

// press is the op press on card c: a button whose action is setInput is
// that box's input, and one whose action is an event changes nothing,
// tells the card's owner, and is refused until the owner has taken it up
// (the control file's "take-up <card>"). The refusals are relay's.
func (b *board) press(c map[string]any, params map[string]any) (json.RawMessage, error) {
	id := params["card"]
	if c["kind"] != "surface" {
		return nil, refused(fmt.Sprintf("press is not an op on a %v.", c["kind"]))
	}
	if c["status"] != "active" {
		return nil, refused(fmt.Sprintf("Card %v is archived. Restore it first.", id))
	}
	seen, ok := params["seen"]
	if !ok {
		return nil, refused("press needs seen: the card's rev when you read it.")
	}
	if num(seen) < num(c["rev"]) {
		return nil, refused(fmt.Sprintf("Card %v has changed since rev %v. Read the card again before you change it.", id, num(seen)))
	}
	if num(seen) > num(c["rev"]) {
		return nil, refused("seen must be a rev you read. Read the card again for it.")
	}
	component, _ := params["component"].(string)
	action := buttonAction(surfaceMessage(c), component)
	if action == nil {
		return nil, refused(fmt.Sprintf("Nothing on card %v is a button with that id.", id))
	}
	owner, _ := c["owner"].(string)
	if owner == "" || owner == "operator" {
		return nil, refused(fmt.Sprintf("Nobody keeps card %v now, so a press would tell no one.", id))
	}
	if fc, ok := action["functionCall"].(map[string]any); ok {
		args, _ := fc["args"].(map[string]any)
		return b.input(c, map[string]any{"card": id, "path": args["path"], "value": args["value"], "seen": seen})
	}
	key := fmt.Sprintf("%v/%s", id, component)
	if b.unread[key] {
		return nil, refused(owner + " has not yet taken up your last press of that button.")
	}
	if b.unread == nil {
		b.unread = map[string]bool{}
	}
	b.unread[key] = true
	return copyOf(map[string]any{"card": c, "changed": true}), nil
}

// buttonAction is the action of the Button with id in the createSurface
// message, or nil.
func buttonAction(create map[string]any, id string) map[string]any {
	comps, _ := create["components"].([]any)
	for _, x := range comps {
		comp, _ := x.(map[string]any)
		if comp["component"] == "Button" && comp["id"] == id {
			a, _ := comp["action"].(map[string]any)
			return a
		}
	}
	return nil
}

// takeUp is the card's owner reading the memos of every press on card
// id, so its buttons can be pressed again.
func (h *Hub) takeUp(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.board == nil {
		return
	}
	for k := range h.board.unread {
		if strings.HasPrefix(k, id+"/") {
			delete(h.board.unread, k)
		}
	}
}

// surfaceMessage is the createSurface member of a surface card's first
// A2UI message, or nil.
func surfaceMessage(c map[string]any) map[string]any {
	sf, _ := c["surface"].(map[string]any)
	msgs, _ := sf["a2ui"].([]any)
	if len(msgs) == 0 {
		return nil
	}
	m, _ := msgs[0].(map[string]any)
	create, _ := m["createSurface"].(map[string]any)
	return create
}

// inputAt is the CheckBox, TextField or ChoicePicker of the createSurface
// message whose value is bound to path, or nil.
func inputAt(create map[string]any, path string) map[string]any {
	comps, _ := create["components"].([]any)
	for _, x := range comps {
		comp, _ := x.(map[string]any)
		switch comp["component"] {
		case "CheckBox", "TextField", "ChoicePicker":
		default:
			continue
		}
		if v, _ := comp["value"].(map[string]any); v != nil && v["@path"] == path {
			return comp
		}
	}
	return nil
}

// pointerParts splits an absolute pointer into its keys.
func pointerParts(path string) []string {
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}

// getPointer reads the value at path in a data model.
func getPointer(data any, path string) (any, bool) {
	n := data
	for _, p := range pointerParts(path) {
		switch x := n.(type) {
		case map[string]any:
			v, ok := x[p]
			if !ok {
				return nil, false
			}
			n = v
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			n = x[i]
		default:
			return nil, false
		}
	}
	return n, true
}

// setPointer writes v at path in a data model whose steps exist.
func setPointer(data any, path string, v any) {
	parts := pointerParts(path)
	n := data
	for i, p := range parts {
		last := i == len(parts)-1
		switch x := n.(type) {
		case map[string]any:
			if last {
				x[p] = v
				return
			}
			n = x[p]
		case []any:
			j, err := strconv.Atoi(p)
			if err != nil || j < 0 || j >= len(x) {
				return
			}
			if last {
				x[j] = v
				return
			}
			n = x[j]
		default:
			return
		}
	}
}

// bumpCard moves a card's rev on, as another process changing it would,
// and does not notify the client.
func (h *Hub) bumpCard(id string) {
	n, err := strconv.ParseFloat(id, 64)
	h.mu.Lock()
	defer h.mu.Unlock()
	var c map[string]any
	if h.board != nil && err == nil {
		c = h.board.card(n)
	}
	if c == nil {
		h.logf("control: no card %q", id)
		return
	}
	h.board.roleBump(c)
}

// archiveCard archives a card, as another process would, and notifies
// the client if it has asked for the board.
func (h *Hub) archiveCard(ctx context.Context, id string) {
	n, err := strconv.ParseFloat(id, 64)
	h.mu.Lock()
	b, conn := h.board, h.conn
	var c map[string]any
	if b != nil && err == nil {
		c = b.card(n)
	}
	if c == nil {
		h.mu.Unlock()
		h.logf("control: no card %q", id)
		return
	}
	c["status"] = "archived"
	b.roleBump(c)
	body := copyOf(map[string]any{"rev": b.rev, "cards": []any{c}})
	notify := b.subscribed
	h.mu.Unlock()
	if notify && conn != nil {
		_ = conn.NotifyExtension(ctx, "_relay/cards/changed", body)
	}
}

// setPages replaces the pages beside the board, as relay does when a role
// places a surface, and notifies the client if it has asked for the board.
func (h *Hub) setPages(ctx context.Context, raw string) {
	var pages []any
	if err := json.Unmarshal([]byte(raw), &pages); err != nil {
		h.logf("control: set-pages: %v", err)
		return
	}
	h.mu.Lock()
	b, conn := h.board, h.conn
	if b == nil {
		h.mu.Unlock()
		return
	}
	b.pages = pages
	b.rev++
	body := copyOf(map[string]any{"rev": b.rev, "cards": []any{}, "pages": b.arrangement()})
	notify := b.subscribed
	h.mu.Unlock()
	if notify && conn != nil {
		_ = conn.NotifyExtension(ctx, "_relay/cards/changed", body)
	}
}

// copyOf is v as JSON, so what is sent is what the board held when it was
// answered.
func copyOf(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
