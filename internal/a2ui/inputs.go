package a2ui

// Input kinds.
const (
	KindCheckBox = "checkbox"
	KindText     = "text"
	KindChoice   = "choice"
	KindButton   = "button"
)

// Option is one choice of a ChoicePicker: what the operator reads, and
// the value relay keeps when it is picked.
type Option struct{ Label, Value string }

// Input is a CheckBox, a TextField or a ChoicePicker the operator can
// change, or a Button they can press.
type Input struct {
	// Kind is one of the Kind constants.
	Kind string
	// Text is a TextField's value, and Options and Picked a ChoicePicker's
	// options and the values picked.
	Text    string
	Options []Option
	Picked  []string
	ID      string // the component, as relay sent it
	Path    string // a CheckBox: the absolute path its value is bound to
	Label   string // its label, resolved; a Button's is its child Text's
	On      bool   // a CheckBox: its value in the data model
	// Button says the input is a Button. Event is the name of the event
	// it tells the role, or empty when it sets a box (relay:setInput).
	Button bool
	Event  string
}

// boundPath is the path a CheckBox's value is bound to, when it is bound
// to one.
func boundPath(value any) (string, bool) {
	m, ok := value.(map[string]any)
	if !ok || len(m) != 1 {
		return "", false
	}
	p, ok := m["@path"].(string)
	return p, ok
}

// Inputs lists, in drawing order, the CheckBoxes, TextFields and
// ChoicePickers the root reaches whose value is bound to a path, and the
// Buttons.
func (s Surface) Inputs() []Input {
	var out []Input
	s.Walk(func(n Node) {
		if s.Kind(n.Component) == "Button" {
			in := Input{ID: n.Component.ID, Button: true, Kind: KindButton}
			if kids := s.Children(n.Component, n.Scope); len(kids) == 1 {
				if t, ok := s.Components[kids[0].ID]; ok {
					in.Label = s.String(kids[0].Scope, t.Props["text"])
				}
			}
			act, _ := n.Component.Props["action"].(map[string]any)
			if ev, ok := act["event"].(map[string]any); ok {
				in.Event, _ = ev["name"].(string)
			}
			out = append(out, in)
			return
		}
		kind := s.Kind(n.Component)
		if kind != "CheckBox" && kind != "TextField" && kind != "ChoicePicker" {
			return
		}
		path, ok := boundPath(n.Component.Props["value"])
		if !ok {
			return
		}
		abs, ok := n.Scope.Abs(path)
		if !ok {
			return
		}
		in := Input{
			ID:    n.Component.ID,
			Path:  abs,
			Label: s.String(n.Scope, n.Component.Props["label"]),
		}
		switch kind {
		case "CheckBox":
			in.Kind = KindCheckBox
			in.On, _ = s.Bool(n.Scope, n.Component.Props["value"])
		case "TextField":
			in.Kind = KindText
			in.Text = s.String(n.Scope, n.Component.Props["value"])
		case "ChoicePicker":
			in.Kind = KindChoice
			in.Picked = s.Strings(n.Scope, n.Component.Props["value"])
			opts, _ := n.Component.Props["options"].([]any)
			for i, o := range opts {
				if i >= MaxItems {
					break
				}
				m, _ := o.(map[string]any)
				in.Options = append(in.Options, Option{Label: s.String(n.Scope, m["label"]), Value: Text(m["value"])})
			}
		}
		out = append(out, in)
	})
	return out
}
