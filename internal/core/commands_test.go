package core

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// typing is a hub with Dev's conversation on screen and the keys in its
// input.
func typingHub(t testing.TB) Hub { return loadedHub(t) }

func promptTexts(fx []Effect) []string {
	var out []string
	for _, f := range fx {
		switch f := f.(type) {
		case ForSession:
			if p, ok := f.Effect.(SendPrompt); ok {
				out = append(out, p.Text)
			}
		case SendPrompt:
			out = append(out, f.Text)
		}
	}
	return out
}

func TestParseSlashCases(t *testing.T) {
	cases := []struct {
		in   string
		want Slash
	}{
		{"hello", Slash{Kind: SlashNone}},
		{"", Slash{Kind: SlashNone}},
		{" /setup", Slash{Kind: SlashNone}},
		{"/setup", Slash{Kind: SlashCommand, Name: "setup"}},
		{"/SETUP", Slash{Kind: SlashCommand, Name: "setup"}},
		{"/setup  mail now ", Slash{Kind: SlashCommand, Name: "setup", Args: "mail now"}},
		{"/setup\n", Slash{Kind: SlashCommand, Name: "setup"}},
		{"//setup", Slash{Kind: SlashEscaped, Text: "/setup"}},
		{"//", Slash{Kind: SlashEscaped, Text: "/"}},
		{"/nope x", Slash{Kind: SlashUnknown, Name: "nope", Args: "x"}},
		{"/", Slash{Kind: SlashUnknown}},
		{"/ setup", Slash{Kind: SlashUnknown, Args: "setup"}},
		// A pasted block that starts with a path is text, not a command.
		{"/setup\nmore", Slash{Kind: SlashNone}},
		{"/usr/bin/x is broken\nsee below", Slash{Kind: SlashNone}},
	}
	for _, c := range cases {
		if got := ParseSlash(c.in); got != c.want {
			t.Errorf("ParseSlash(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// A line is ordinary text unless it starts with a slash, and whatever it
// is, the parse never loses the words: an escaped line comes back as the
// line less its first slash.
func TestParseSlashProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := rapid.StringMatching(`[ -~\n]{0,40}`).Draw(t, "text")
		sl := ParseSlash(text)
		if !strings.HasPrefix(text, "/") && sl.Kind != SlashNone {
			t.Fatalf("%q is not a slash line: %+v", text, sl)
		}
		if strings.HasPrefix(text, "//") && (sl.Kind != SlashEscaped || sl.Text != text[1:]) {
			t.Fatalf("%q: %+v", text, sl)
		}
		if sl.Kind == SlashCommand && FindCommand(sl.Name) == nil {
			t.Fatalf("a command that is not registered: %+v", sl)
		}
		if sl.Kind == SlashCommand && strings.ContainsAny(strings.TrimSpace(text), "\n") {
			t.Fatalf("a many-line draft is a command: %q", text)
		}
	})
}

func TestACommandIsNeverSentToTheRole(t *testing.T) {
	base := typingHub(t)
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.SampledFrom(commandNames()).Draw(t, "name")
		args := rapid.StringMatching(`( [a-z]{1,8}){0,3}`).Draw(t, "args")
		h, fx := apply(t, base, Submit{At: t0, Text: "/" + name + args})
		if p := promptTexts(fx); len(p) != 0 {
			t.Fatalf("a command was sent to the role: %v", p)
		}
		if len(effectsOf[RestoreInput](fx)) != 0 {
			t.Fatalf("a known command kept its line: %v", fx)
		}
		if c := h.ConvOf("dev"); c != nil && len(c.State.Queue) != 0 {
			t.Fatalf("queued: %+v", c.State.Queue)
		}
	})
}

func commandNames() []string {
	var out []string
	for _, c := range Commands {
		out = append(out, c.Name)
	}
	return out
}

func TestUnknownCommandSendsNothingAndKeepsTheLine(t *testing.T) {
	h := typingHub(t)
	h, fx := apply(t, h, Submit{At: t0, Text: "/nope now"})
	if len(promptTexts(fx)) != 0 {
		t.Fatalf("sent: %v", fx)
	}
	rs := effectsOf[RestoreInput](fx)
	if len(rs) != 1 || rs[0].Text != "/nope now" || rs[0].Role != "dev" {
		t.Fatalf("the line was not kept: %v", fx)
	}
	for _, want := range []string{"no such command /nope", "/setup", "start with // to send a line that begins with /"} {
		if !strings.Contains(h.Notice, want) {
			t.Errorf("notice %q lacks %q", h.Notice, want)
		}
	}
}

func TestEscapedLineIsSentWithoutItsFirstSlash(t *testing.T) {
	h := typingHub(t)
	_, fx := apply(t, h, Submit{At: t0, Text: "//setup the thing"})
	p := promptTexts(fx)
	if len(p) != 1 || p[0] != "/setup the thing" {
		t.Fatalf("sent %v", p)
	}
}

func TestAManyLineDraftThatStartsWithASlashIsSent(t *testing.T) {
	h := typingHub(t)
	_, fx := apply(t, h, Submit{At: t0, Text: "/etc/hosts says\nthis"})
	p := promptTexts(fx)
	if len(p) != 1 || p[0] != "/etc/hosts says\nthis" {
		t.Fatalf("sent %v", p)
	}
}

func TestSetupOpensTheSettingsAndAsksRelay(t *testing.T) {
	h := typingHub(t)
	h, fx := apply(t, h, Submit{At: t0, Text: "/setup"})
	if !h.Settings.Open || HubSurface(h).Kind != SurfaceSettings {
		t.Fatalf("not open: %+v", h.Settings)
	}
	if len(fx) != 1 || fx[0] != (RequestSettings{}) {
		t.Fatalf("effects %v", fx)
	}
}

func TestSlashMatchesAndCompletion(t *testing.T) {
	cases := []struct {
		draft string
		n     int
		done  string
	}{
		{"/", len(Commands), "/setup "}, // the one command there is; with more, several match and Tab waits
		{"/s", 1, "/setup "},
		{"/SE", 1, "/setup "},
		{"/setup", 1, "/setup "},
		{"/setup ", 0, ""},
		{"/x", 0, ""},
		{"//", 0, ""},
		{"s", 0, ""},
		{"/s\nx", 0, ""},
	}
	for _, c := range cases {
		if got := len(SlashMatches(c.draft)); got != c.n {
			t.Errorf("SlashMatches(%q) = %d, want %d", c.draft, got, c.n)
		}
		got, ok := CompleteSlash(c.draft)
		if ok != (c.done != "") || (ok && got != c.done) {
			t.Errorf("CompleteSlash(%q) = %q, %v", c.draft, got, ok)
		}
	}
}

// Every match starts with what was typed, and a draft that already
// has a space or a second slash matches nothing.
func TestSlashMatchesProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		draft := rapid.StringMatching(`/?[a-z/ ]{0,8}`).Draw(t, "draft")
		for _, c := range SlashMatches(draft) {
			if !strings.HasPrefix("/"+c.Name, strings.ToLower(draft)) {
				t.Fatalf("%q matched %q", draft, c.Name)
			}
		}
		if strings.ContainsAny(draft, " ") && len(SlashMatches(draft)) != 0 {
			t.Fatalf("%q matched after a space", draft)
		}
	})
}
