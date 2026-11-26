package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func keyScreen() SetupScreen {
	return SetupScreen{Step: "key", Title: "Key", N: 1, Of: 3, Ask: AskSecret, Label: "API key"}
}

func loadedSetup(sc SetupScreen) Setup {
	s, _ := ReduceSetup(Setup{}, SetupScreenLoaded{At: t0, Screen: sc})
	return s
}

func TestSetupConnectedAsksRelayForItsScreen(t *testing.T) {
	_, fx := ReduceSetup(Setup{}, SetupConnected{At: t0})
	if len(fx) != 1 || fx[0] != (RequestSetup{}) {
		t.Fatalf("effects = %v", fx)
	}
}

// What was typed for the key goes in one effect and leaves the state at
// once: it is never in the state after Enter, whatever came before.
func TestASecretLeavesTheStateAsItIsSent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		secret := "sk-test-" + rapid.StringMatching(`[A-Za-z0-9_-]{20,60}`).Draw(t, "secret")
		s := loadedSetup(keyScreen())
		for _, chunk := range splitAt(secret, rapid.IntRange(1, len(secret)).Draw(t, "cut")) {
			s, _ = ReduceSetup(s, SetupType{At: t0, Text: chunk})
		}
		if s.Typed != secret {
			t.Fatalf("typed %q, want %q", s.Typed, secret)
		}
		s, fx := ReduceSetup(s, SetupEnter{At: t0})
		if len(fx) != 1 || fx[0] != (SendSetupAnswer{Step: "key", Value: secret}) {
			t.Fatalf("effects = %v", fx)
		}
		if s.Typed != "" || !s.Sending {
			t.Fatalf("after sending: typed %q sending %v", s.Typed, s.Sending)
		}
		if strings.Contains(strings.Join(dump(s), " "), secret) {
			t.Fatalf("the secret is still in the state: %+v", s)
		}
		// Nothing more is typed or sent while relay is answering.
		s2, fx2 := ReduceSetup(s, SetupType{At: t0, Text: "more"})
		s2, fx3 := ReduceSetup(s2, SetupEnter{At: t0})
		if s2.Typed != "" || len(fx2)+len(fx3) != 0 {
			t.Fatalf("typing or sending while an answer is out: %+v %v %v", s2, fx2, fx3)
		}
		// Whatever relay answers, the next screen starts empty.
		s, _ = ReduceSetup(s, SetupScreenLoaded{At: t0, Screen: SetupScreen{Step: "key", Ask: AskSecret, Problem: "no"}})
		if s.Typed != "" || s.Sending {
			t.Fatalf("a refused answer left %+v", s)
		}
	})
}

func splitAt(s string, n int) []string {
	if n >= len(s) {
		return []string{s}
	}
	return []string{s[:n], s[n:]}
}

// dump is the state's text fields, for looking for a secret in them.
func dump(s Setup) []string {
	out := []string{s.Typed, s.Err, s.Screen.Step, s.Screen.Title, s.Screen.Problem, s.Screen.Suggestion, s.Screen.Label}
	out = append(out, s.Screen.Lines...)
	for _, o := range s.Screen.Options {
		out = append(out, o.Value, o.Label)
	}
	return out
}

func TestEnterOnAnEmptySecretSendsNothing(t *testing.T) {
	s := loadedSetup(keyScreen())
	s, fx := ReduceSetup(s, SetupEnter{At: t0})
	if len(fx) != 0 || s.Sending {
		t.Fatalf("sent nothing-answer: %v %+v", fx, s)
	}
}

// A text question takes what was typed, or, when nothing was, sends the
// empty answer so relay applies its own suggestion.
func TestATextQuestionSendsTheEmptyAnswerForTheSuggestion(t *testing.T) {
	sc := SetupScreen{Step: "data", Ask: AskText, Label: "Folder", Suggestion: "~/relay"}
	s, fx := ReduceSetup(loadedSetup(sc), SetupEnter{At: t0})
	if len(fx) != 1 || fx[0] != (SendSetupAnswer{Step: "data", Value: ""}) {
		t.Fatalf("effects = %v", fx)
	}
	s = loadedSetup(sc)
	s, _ = ReduceSetup(s, SetupType{At: t0, Text: "~/mine"})
	_, fx = ReduceSetup(s, SetupEnter{At: t0})
	if fx[0] != (SendSetupAnswer{Step: "data", Value: "~/mine"}) {
		t.Fatalf("effects = %v", fx)
	}
}

func TestAChoiceStartsOnRelaysDefaultAndNeverLeavesItsOptions(t *testing.T) {
	sc := SetupScreen{Step: "service", Ask: AskChoice, Default: "no",
		Options: []SetupOption{{Value: "yes", Label: "Yes"}, {Value: "no", Label: "No"}}}
	s := loadedSetup(sc)
	if s.Pick != 1 {
		t.Fatalf("starts on %d, want the default (1)", s.Pick)
	}
	_, fx := ReduceSetup(s, SetupEnter{At: t0})
	if fx[0] != (SendSetupAnswer{Step: "service", Value: "no"}) {
		t.Fatalf("Enter on the default sent %v: a yes must be chosen", fx)
	}
	rapid.Check(t, func(t *rapid.T) {
		s := loadedSetup(sc)
		for range rapid.IntRange(0, 20).Draw(t, "moves") {
			s, _ = ReduceSetup(s, SetupMove{At: t0, Delta: rapid.IntRange(-3, 3).Draw(t, "delta")})
			if s.Pick < 0 || s.Pick >= len(sc.Options) {
				t.Fatalf("pick %d", s.Pick)
			}
		}
		// Moving never answers: only Enter does.
	})
	moved, fx := ReduceSetup(s, SetupMove{At: t0, Delta: -1})
	if len(fx) != 0 || moved.Sending {
		t.Fatalf("moving sent something: %v", fx)
	}
	_, fx = ReduceSetup(moved, SetupEnter{At: t0})
	if fx[0] != (SendSetupAnswer{Step: "service", Value: "yes"}) {
		t.Fatalf("Enter on yes sent %v", fx)
	}
}

func TestANoticeEndsTheScreensOnEnterAndSendsNothing(t *testing.T) {
	s := loadedSetup(SetupScreen{Step: "done", Ask: AskNone, Done: true})
	if !s.Finished {
		t.Fatal("not finished")
	}
	s, fx := ReduceSetup(s, SetupEnter{At: t0})
	if !s.Quit || len(fx) != 0 {
		t.Fatalf("%+v %v", s, fx)
	}
}

func TestEnterOnAContinueScreenSendsOkAndDoesNotQuit(t *testing.T) {
	s := loadedSetup(SetupScreen{Step: "stored-key", Ask: AskContinue})
	s, fx := ReduceSetup(s, SetupEnter{At: t0})
	if s.Quit || !s.Sending || len(fx) != 1 || fx[0] != (SendSetupAnswer{Step: "stored-key", Value: "ok"}) {
		t.Fatalf("%+v %v", s, fx)
	}
}

func TestTypedTextIsOneLineWithoutControlCharactersAndBounded(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		kind := rapid.SampledFrom([]AskKind{AskSecret, AskText}).Draw(t, "kind")
		s := loadedSetup(SetupScreen{Step: "x", Ask: kind})
		s, _ = ReduceSetup(s, SetupType{At: t0, Text: rapid.String().Draw(t, "text")})
		s, _ = ReduceSetup(s, SetupType{At: t0, Text: strings.Repeat("a", 2*maxSetupText)})
		for _, r := range s.Typed {
			if r < 0x20 || r == 0x7f {
				t.Fatalf("control character %q in %q", r, s.Typed)
			}
		}
		if len([]rune(s.Typed)) > maxSetupText {
			t.Fatalf("%d characters", len([]rune(s.Typed)))
		}
		if kind == AskSecret && strings.ContainsAny(s.Typed, " \t\n ") {
			t.Fatalf("whitespace in a secret: %q", s.Typed)
		}
	})
}

// A key typed at a choice, a notice or a screen not yet loaded types
// nothing: text only goes into a question that takes text.
func TestTextGoesOnlyIntoQuestionsThatTakeText(t *testing.T) {
	for _, s := range []Setup{
		{},
		loadedSetup(SetupScreen{Step: "c", Ask: AskChoice, Options: []SetupOption{{Value: "a"}}}),
		loadedSetup(SetupScreen{Step: "n", Ask: AskNone}),
	} {
		s, _ = ReduceSetup(s, SetupType{At: t0, Text: "abc"})
		if s.Typed != "" {
			t.Errorf("typed %q into %+v", s.Typed, s.Screen)
		}
	}
}

func TestQuitDropsWhatWasTyped(t *testing.T) {
	s := loadedSetup(keyScreen())
	s, _ = ReduceSetup(s, SetupType{At: t0, Text: "sk-test-abcdefghijklmnopqrstuvwxyz"})
	s, _ = ReduceSetup(s, SetupQuit{At: t0})
	if !s.Quit || s.Typed != "" {
		t.Fatalf("%+v", s)
	}
}

func TestBackspaceAndClear(t *testing.T) {
	s := loadedSetup(keyScreen())
	s, _ = ReduceSetup(s, SetupType{At: t0, Text: "abé"})
	s, _ = ReduceSetup(s, SetupBackspace{At: t0})
	if s.Typed != "ab" {
		t.Fatalf("typed %q", s.Typed)
	}
	s, _ = ReduceSetup(s, SetupClear{At: t0})
	if s.Typed != "" {
		t.Fatalf("typed %q", s.Typed)
	}
}

func TestAnErrorFromRelayIsShownAndKeepsTheLastScreen(t *testing.T) {
	s := loadedSetup(keyScreen())
	s, _ = ReduceSetup(s, SetupScreenLoaded{At: t0, Err: "relay is gone"})
	if s.Err == "" || s.Screen.Step != "key" || s.Sending {
		t.Fatalf("%+v", s)
	}
}

func multiScreen(defaults ...string) SetupScreen {
	return SetupScreen{Step: "apple-calendars", Title: "Calendars", Ask: AskMulti, Defaults: defaults,
		Options: []SetupOption{{"a", "Home"}, {"b", "Work"}, {"c", "Birthdays"}}}
}

func TestMultiStartsOnItsDefaultsAndSendsTheTickedInOrder(t *testing.T) {
	s := loadedSetup(multiScreen("c", "a"))
	if want := []bool{true, false, true}; !slicesEqual(s.Ticked, want) {
		t.Fatalf("ticked %v", s.Ticked)
	}
	s, fx := ReduceSetup(s, SetupEnter{At: t0})
	got, ok := fx[0].(SendSetupMulti)
	if !ok || got.Step != "apple-calendars" || !slicesEqual(got.Values, []string{"a", "c"}) {
		t.Fatalf("effects %v", fx)
	}
	if !s.Sending {
		t.Fatal("not sending")
	}
}

func TestMultiWithNothingTickedSendsAnEmptyList(t *testing.T) {
	_, fx := ReduceSetup(loadedSetup(multiScreen()), SetupEnter{At: t0})
	got := fx[0].(SendSetupMulti)
	if got.Values == nil || len(got.Values) != 0 {
		t.Fatalf("values %#v", got.Values)
	}
}

func slicesEqual[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Toggling twice at any place is a no-op; a toggle changes exactly the
// highlighted box and never mutates the state it was given.
func TestMultiToggleProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 8).Draw(t, "n")
		sc := SetupScreen{Step: "x", Ask: AskMulti}
		var defaults []string
		for i := 0; i < n; i++ {
			v := string(rune('a' + i))
			sc.Options = append(sc.Options, SetupOption{Value: v, Label: v})
			if rapid.Bool().Draw(t, "default") {
				defaults = append(defaults, v)
			}
		}
		sc.Defaults = defaults
		s := loadedSetup(sc)
		for range rapid.IntRange(0, 20).Draw(t, "moves") {
			s, _ = ReduceSetup(s, SetupMove{At: t0, Delta: rapid.IntRange(-2, 2).Draw(t, "delta")})
		}
		before := append([]bool(nil), s.Ticked...)
		once, _ := ReduceSetup(s, SetupToggle{At: t0})
		if !slicesEqual(s.Ticked, before) {
			t.Fatal("the toggle changed the state it was given")
		}
		for i := range before {
			if (once.Ticked[i] != before[i]) != (i == s.Pick) {
				t.Fatalf("toggle at %d changed box %d: %v -> %v", s.Pick, i, before, once.Ticked)
			}
		}
		twice, _ := ReduceSetup(once, SetupToggle{At: t0})
		if !slicesEqual(twice.Ticked, before) {
			t.Fatalf("twice: %v -> %v", before, twice.Ticked)
		}
		// What is sent is the ticked values in option order.
		_, fx := ReduceSetup(once, SetupEnter{At: t0})
		var want []string
		for i, o := range sc.Options {
			if once.Ticked[i] {
				want = append(want, o.Value)
			}
		}
		got := fx[0].(SendSetupMulti).Values
		if !slicesEqual(got, want) {
			t.Fatalf("sent %v, ticked %v", got, want)
		}
	})
}

// Tick all ticks every box unless every one is ticked, which it clears;
// so twice from all ticked is all ticked again, and it never mutates the
// state it was given.
func TestMultiToggleAllProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(1, 40).Draw(t, "n")
		sc := SetupScreen{Step: "x", Ask: AskMulti}
		var defaults []string
		for i := 0; i < n; i++ {
			v := fmt.Sprint(i)
			sc.Options = append(sc.Options, SetupOption{Value: v, Label: v})
			if rapid.Bool().Draw(t, "default") {
				defaults = append(defaults, v)
			}
		}
		sc.Defaults = defaults
		s := loadedSetup(sc)
		before := append([]bool(nil), s.Ticked...)
		all := !slices.Contains(before, false)
		once, fx := ReduceSetup(s, SetupToggleAll{At: t0})
		if len(fx) != 0 {
			t.Fatalf("tick all sent %v", fx)
		}
		if !slicesEqual(s.Ticked, before) {
			t.Fatal("tick all changed the state it was given")
		}
		for i, v := range once.Ticked {
			if v == all {
				t.Fatalf("all ticked %v: box %d is %v after tick all", all, i, v)
			}
		}
		twice, _ := ReduceSetup(once, SetupToggleAll{At: t0})
		if !all && slices.Contains(twice.Ticked, true) {
			t.Fatalf("twice from a mix should clear: %v", twice.Ticked)
		}
		if all && slices.Contains(twice.Ticked, false) {
			t.Fatalf("twice from all should tick all again: %v", twice.Ticked)
		}
	})
}

func TestToggleAllDoesNothingOnOtherKinds(t *testing.T) {
	s := loadedSetup(SetupScreen{Step: "x", Ask: AskChoice, Options: []SetupOption{{"a", "A"}}})
	s2, fx := ReduceSetup(s, SetupToggleAll{At: t0})
	if len(fx) != 0 || len(s2.Ticked) != 0 {
		t.Fatalf("%+v %v", s2, fx)
	}
}

func TestToggleDoesNothingOnOtherKinds(t *testing.T) {
	s := loadedSetup(SetupScreen{Step: "x", Ask: AskChoice, Options: []SetupOption{{"a", "A"}}})
	s2, fx := ReduceSetup(s, SetupToggle{At: t0})
	if len(fx) != 0 || len(s2.Ticked) != 0 {
		t.Fatalf("%+v %v", s2, fx)
	}
}

// Scrolling is from where the frame drew, to at most what it can, and the
// highlight takes the body back.
func TestSetupScrollProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := loadedSetup(multiScreen("a"))
		from, maxv := rapid.IntRange(0, 50).Draw(t, "from"), rapid.IntRange(0, 50).Draw(t, "max")
		delta := rapid.IntRange(-80, 80).Draw(t, "delta")
		s2, fx := ReduceSetup(s, SetupScroll{At: t0, Delta: delta, From: from, Max: maxv})
		if len(fx) != 0 || !s2.Manual || s2.Scroll < 0 || s2.Scroll > maxv {
			t.Fatalf("scroll %d manual %v (from %d delta %d max %d)", s2.Scroll, s2.Manual, from, delta, maxv)
		}
		if want := min(max(from+delta, 0), maxv); s2.Scroll != want {
			t.Fatalf("scroll %d, want %d", s2.Scroll, want)
		}
		s3, _ := ReduceSetup(s2, SetupMove{At: t0, Delta: 1})
		if s3.Manual {
			t.Fatal("moving the highlight left the body where it was scrolled")
		}
		s4, _ := ReduceSetup(s2, SetupScreenLoaded{At: t0, Screen: multiScreen()})
		if s4.Manual || s4.Scroll != 0 {
			t.Fatalf("a new screen kept the scroll: %+v", s4)
		}
	})
}

func TestEnterRetriesAScreenThatCouldNotBeHad(t *testing.T) {
	s, _ := ReduceSetup(Setup{}, SetupScreenLoaded{At: t0, Err: "relay.edn is read-only"})
	s, fx := ReduceSetup(s, SetupEnter{At: t0})
	if len(fx) != 1 || fx[0] != (RequestSetup{}) || !s.Sending || s.Err != "" {
		t.Fatalf("%+v %v", s, fx)
	}
	if _, fx := ReduceSetup(s, SetupEnter{At: t0}); len(fx) != 0 {
		t.Fatalf("asked twice: %v", fx)
	}
	s, _ = ReduceSetup(s, SetupScreenLoaded{At: t0, Err: "still no"})
	if s.Err != "still no" || s.Sending {
		t.Fatalf("%+v", s)
	}
}
