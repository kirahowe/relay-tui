package fakehub

// relay's settings, as the hub serves them to the operator: the screens of
// _relay/settings and _relay/settings/answer. A config with "settings":
// true has them; one without answers both methods method-not-found, as a
// relay from before them does. "settings_refuses": true makes every call
// answer a -32000 refusal instead, to see relay's words.
//
// The flow is the one the brief for relay's side gives, with one thing to
// turn on (calendar and reminders on this Mac):
//
//	list (choice: apple | close)
//	  apple (choice: on | back)
//	    apple-role (choice: a role)
//	      apple-calendars (multi) -> apple-lists (multi) -> review
//	        (diff lines; choice: apply | back) -> apple-done (continue) -> list
//
// Every call is logged as "settings" or "settings-answer <step> <value>".

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	acp "github.com/caelis-labs/acp-go-sdk"
)

// settingsState is what the flow has been told so far.
type settingsState struct {
	on        bool
	role      string
	calendars []string
	lists     []string
	// pending is what the review shows, kept until it is applied.
	pendRole      string
	pendCalendars []string
	pendLists     []string
}

var settingsMethods = []string{"_relay/settings", "_relay/settings/answer"}

type fScreen = map[string]any

func fChoice(step, title string, lines []string, opts ...[2]string) fScreen {
	var os []map[string]string
	for _, o := range opts {
		os = append(os, map[string]string{"value": o[0], "label": o[1]})
	}
	return fScreen{"step": step, "title": title, "lines": nonNil(lines), "ask": fScreen{"kind": "choice", "options": os}, "done": false}
}

func fMulti(step, title string, lines []string, defaults []string, opts ...[2]string) fScreen {
	var os []map[string]string
	for _, o := range opts {
		os = append(os, map[string]string{"value": o[0], "label": o[1]})
	}
	return fScreen{"step": step, "title": title, "lines": nonNil(lines), "ask": fScreen{"kind": "multi", "options": os, "defaults": nonNil(defaults)}, "done": false}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *settingsState) list() fScreen {
	state := "off"
	if s.on {
		state = "on for " + s.role
	}
	return fChoice("list", "Settings", []string{"What relay may use. Turn something on to see what changes first."},
		[2]string{"apple", "Calendar and reminders on this Mac: " + state}, [2]string{"close", "Close"})
}

var calendarOptions = [][2]string{{"home", "Home"}, {"work", "Work"}, {"birthdays", "Birthdays"}}
var listOptions = [][2]string{{"groceries", "Groceries"}, {"todo", "Todo"}}

// settingsMethod answers one of the settings methods. The caller holds no
// lock.
func (h *Hub) settingsMethod(method string, raw json.RawMessage) (any, error) {
	if method == "_relay/settings" {
		h.logf("settings")
	} else {
		h.logf("settings-answer %s", raw)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.settings == nil {
		return nil, acp.NewMethodNotFound(method)
	}
	if h.settings.refuses {
		return nil, refused("relay.edn is read-only\x1b[31m for now")
	}
	st := h.settings.state
	if method == "_relay/settings" {
		h.settings.state = settingsState{on: st.on, role: st.role, calendars: st.calendars, lists: st.lists}
		return h.settings.state.list(), nil
	}
	var p struct {
		Step  string          `json:"step"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.Step == "" {
		return nil, &acp.RequestError{Code: -32602, Message: "settings/answer needs a step and a value."}
	}
	var one string
	var many []string
	isMany := json.Unmarshal(p.Value, &many) == nil
	if !isMany {
		if err := json.Unmarshal(p.Value, &one); err != nil {
			return nil, &acp.RequestError{Code: -32602, Message: "the value is a string or a list of strings."}
		}
	}
	bad := func(want string) error {
		return refused(fmt.Sprintf("step %q does not take that answer (%s)", p.Step, want))
	}
	s := &h.settings.state
	switch p.Step {
	case "list":
		switch one {
		case "apple":
			return fChoice("apple", "Calendar and reminders", []string{"Lets a role read your calendar and reminders on this Mac."},
				[2]string{"on", "Turn on"}, [2]string{"back", "Back"}), nil
		case "close":
			return fScreen{"step": "close", "title": "", "lines": []string{}, "ask": fScreen{"kind": "none"}, "done": true}, nil
		}
		return nil, bad("apple or close")
	case "apple":
		switch one {
		case "on":
			var opts [][2]string
			for _, r := range h.roles {
				opts = append(opts, [2]string{r.ID, r.Title})
			}
			return fChoice("apple-role", "Which role holds it?", nil, opts...), nil
		case "back":
			return s.list(), nil
		}
		return nil, bad("on or back")
	case "apple-role":
		if !slices.ContainsFunc(h.roles, func(r *role) bool { return r.ID == one }) {
			return nil, bad("a role")
		}
		s.pendRole = one
		return fMulti("apple-calendars", "Which calendars?", []string{"It reads the ones you tick."}, []string{"home"}, calendarOptions...), nil
	case "apple-calendars":
		if !isMany {
			return nil, bad("a list")
		}
		s.pendCalendars = many
		return fMulti("apple-lists", "Which reminder lists?", nil, []string{"todo"}, listOptions...), nil
	case "apple-lists":
		if !isMany {
			return nil, bad("a list")
		}
		s.pendLists = many
		lines := []string{"This is what will change in relay.edn:"}
		lines = append(lines, "- :apple nil")
		lines = append(lines, "+ :apple {:role :"+s.pendRole+"}")
		for _, c := range s.pendCalendars {
			lines = append(lines, "+   :calendar "+c)
		}
		for _, l := range s.pendLists {
			lines = append(lines, "+   :list "+l)
		}
		return fChoice("review", "Review the change", lines, [2]string{"apply", "Apply"}, [2]string{"back", "Back"}), nil
	case "review":
		switch one {
		case "apply":
			s.on, s.role, s.calendars, s.lists = true, s.pendRole, s.pendCalendars, s.pendLists
			h.logLocked("settings-applied role=%s calendars=%s lists=%s", s.role, strings.Join(s.calendars, ","), strings.Join(s.lists, ","))
			return fScreen{"step": "apple-done", "title": "Done", "lines": []string{"Saved. It takes effect now."}, "ask": fScreen{"kind": "continue"}, "done": false}, nil
		case "back":
			return s.list(), nil
		}
		return nil, bad("apply or back")
	case "apple-done":
		return s.list(), nil
	}
	return nil, refused("no such step " + p.Step)
}

func (h *Hub) logLocked(format string, args ...any) {
	fmt.Fprintf(h.log, format+"\n", args...)
}

type settingsFlow struct {
	state   settingsState
	refuses bool
}
