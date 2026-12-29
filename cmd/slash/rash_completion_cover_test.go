package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// completerFor is a completer over the loop of a new rig.
func completerFor(t *testing.T) (*rashCompleter, *rashLoop) {
	t.Helper()
	loop := newRig(t).loop
	return &rashCompleter{loop: loop}, loop
}

// TestAnEmptyPromptOffersAShortList
//
//	tests: rashCompleter.words
//	behaviour: at an empty prompt there are a few openers, and a session adds its own
//	added: 2026-12-11
//	anti-test of: TestRashTabDirectRefineCompletesWithoutSubmitting
func TestAnEmptyPromptOffersAShortList(t *testing.T) {
	// A completer that offers every phrase at an empty prompt passes the
	// positive, which types a prefix, and fails this.
	bare := (&rashCompleter{}).words("")
	if !slices.Equal(bare, []string{"help", "gadget catalog", "list turbines",
		"planetary gearbox", exitWord}) {
		t.Errorf("bare prompt: %v", bare)
	}
	session, _ := completerFor(t)
	if got := session.words(""); !slices.Contains(got, "new sketch") ||
		len(got) > len(bare)*3 {
		t.Errorf("session prompt: %v", got)
	}
}

// TestWithNoChoiceInHandTheWordsAreTheWholeSet
//
//	tests: rashCompleter.words
//	behaviour: with no engine or placement being chosen a prefix is offered the full phrase list
//	added: 2026-12-11
//	anti-test of: TestRashTabListsAmbiguousPhrasesAndEngineChoices
func TestWithNoChoiceInHandTheWordsAreTheWholeSet(t *testing.T) {
	// A completer that always offers the engine choices passes the
	// positive and fails this.
	session, _ := completerFor(t)
	got := session.words("tur")
	if !slices.Contains(got, "gadget catalog") || !slices.Contains(got, "help") ||
		slices.Equal(got, []string{"inline", "turbine"}) {
		t.Errorf("got %v", got)
	}
}

// TestNoExamplesAreOfferedWhileASketchSubjectIsAwaited
//
//	tests: rashCompleter.words
//	behaviour: while the sketch subject is awaited the working set's examples are not offered
//	added: 2026-12-11
//	anti-test of: TestRashTabUsesWorkingSetExamplesAndNewSketchChoices
func TestNoExamplesAreOfferedWhileASketchSubjectIsAwaited(t *testing.T) {
	// A completer that offers the examples whatever is awaited passes the
	// positive and offers the film example here.
	session, loop := completerFor(t)
	const example = "Add 7 degrees to the field of view"
	if !slices.Contains(session.words("add"), example) {
		t.Fatal("the example is not offered when no subject is awaited")
	}
	loop.awaitSketchSubject = true
	if slices.Contains(session.words("add"), example) {
		t.Error("an example was offered while a subject was awaited")
	}
}

// TestTheCloudShellOffersOnlyItsOwnWords
//
//	tests: rashCompleter.words
//	behaviour: a standalone cloud prompt offers help, tools and exit and nothing else
//	added: 2026-12-11
//	anti-test of: TestRashTabNestedPromptsAndOuterFileCompletion
func TestTheCloudShellOffersOnlyItsOwnWords(t *testing.T) {
	// A completer that offers the catalog there passes the positive and
	// fails this.
	cloud := &rashCompleter{standaloneCloud: true}
	want := []string{"help", "what can I do here?", "tools", "tool", exitWord}
	if got := cloud.words("any"); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

// TestWhileAChoiceIsPendingOnlyItsNamesAreOffered
//
//	tests: rashCompleter.words
//	behaviour: an engine choice, a placement choice or listed specimens give only their own names
//	added: 2026-12-11
func TestWhileAChoiceIsPendingOnlyItsNamesAreOffered(t *testing.T) {
	session, loop := completerFor(t)
	loop.chooseEngine = true
	if got := session.words("x"); !slices.Equal(got, []string{"inline", "turbine"}) {
		t.Errorf("engine choice: %v", got)
	}
	loop.chooseEngine = false
	loop.gadgetChoice = &gadgetPlacementChoice{options: []placedGadget{{name: "reduction"}}}
	if got := session.words("x"); !slices.Equal(got, []string{"reduction"}) {
		t.Errorf("placement choice: %v", got)
	}
	loop.gadgetChoice = nil
	loop.completionChoices = []gadgetSpecimen{{ID: "allison-t56"}}
	if got := session.words(""); !slices.Equal(got, []string{"allison-t56"}) {
		t.Errorf("listed specimens: %v", got)
	}
}

// TestCameraNamesAreOfferedOnlyAfterCam
//
//	tests: rashCompleter.words
//	behaviour: a prefix that starts cam is offered each camera by name and any other is not
//	added: 2026-12-11
//	anti-test of: TestWhileAChoiceIsPendingOnlyItsNamesAreOffered
func TestCameraNamesAreOfferedOnlyAfterCam(t *testing.T) {
	// A completer that offers every choice name at once passes the
	// positive and fails this.
	session, _ := completerFor(t)
	if !slices.Contains(session.words("cam"), "camera front") {
		t.Error("cam did not offer the front camera")
	}
	if slices.Contains(session.words("hel"), "camera front") {
		t.Error("hel offered the front camera")
	}
}

// TestANewSketchPrefixIsKeptBeforeEachSpecimen
//
//	tests: rashCompleter.words
//	behaviour: after new sketch in a session each specimen is offered with that opening kept
//	added: 2026-12-11
func TestANewSketchPrefixIsKeptBeforeEachSpecimen(t *testing.T) {
	session, _ := completerFor(t)
	if !slices.Contains(session.words("new sketch tur"), "new sketch turbine") {
		t.Error("the opening was not kept")
	}
}

// TestWithoutASessionNewSketchIsNotAnOpening
//
//	tests: rashCompleter.words
//	behaviour: with no session new sketch is not stripped and the specimens come bare
//	added: 2026-12-11
//	anti-test of: TestANewSketchPrefixIsKeptBeforeEachSpecimen
func TestWithoutASessionNewSketchIsNotAnOpening(t *testing.T) {
	// A completer that always keeps the opening passes the positive and
	// offers it here.
	got := (&rashCompleter{}).words("new sketch tur")
	if slices.Contains(got, "new sketch turbine") ||
		!slices.Contains(got, "turbine") {
		t.Errorf("got %v", got)
	}
}

// TestAnAccentAloneLeavesNothingToReplace
//
//	tests: rashCompleter.complete
//	behaviour: a line that ends at a non-ASCII rune gives no replacement span and no completions
//	added: 2026-12-11
func TestAnAccentAloneLeavesNothingToReplace(t *testing.T) {
	session, _ := completerFor(t)
	if got := session.complete([]rune("é"), 1); got.PREFIX != "" {
		t.Errorf("prefix %q", got.PREFIX)
	}
}

// TestTextAfterAnAccentIsTheReplacementSpan
//
//	tests: rashCompleter.complete
//	behaviour: the replacement span is the text after the last non-ASCII rune
//	added: 2026-12-11
//	anti-test of: TestAnAccentAloneLeavesNothingToReplace
func TestTextAfterAnAccentIsTheReplacementSpan(t *testing.T) {
	// A completer that always returns the empty set passes the positive
	// and fails this.
	session, _ := completerFor(t)
	line := []rune("héllo he")
	if got := session.complete(line, len(line)); got.PREFIX != "llo he" {
		t.Errorf("prefix %q", got.PREFIX)
	}
}

// TestAPhraseWhoseLowerCaseIsShorterIsNotCutInsideARune
//
//	tests: rashCompleter.complete
//	behaviour: a phrase whose lower case is shorter than its bytes is dropped, not cut mid-rune
//	added: 2026-12-11
func TestAPhraseWhoseLowerCaseIsShorterIsNotCutInsideARune(t *testing.T) {
	// The dotted capital I is two bytes and lowers to one, so the typed
	// "iix" matches the phrase and its length lands inside the second rune.
	line := []rune("iix")
	completer := &rashCompleter{choices: []gadgetSpecimen{{ID: "İİxy"}}}
	got := fmt.Sprintf("%+v", completer.complete(line, len(line)))
	if strings.Contains(got, "İİxy") {
		t.Errorf("a phrase cut inside a rune was offered: %s", got)
	}
}

// TestAPhraseThatLowersToTheSameBytesIsOffered
//
//	tests: rashCompleter.complete
//	behaviour: a phrase whose lower case has the same bytes as the typed text is offered
//	added: 2026-12-11
//	anti-test of: TestAPhraseWhoseLowerCaseIsShorterIsNotCutInsideARune
func TestAPhraseThatLowersToTheSameBytesIsOffered(t *testing.T) {
	// A completer that drops every specimen phrase passes the positive
	// and fails this.
	line := []rune("iix")
	completer := &rashCompleter{choices: []gadgetSpecimen{{ID: "iixz"}}}
	got := fmt.Sprintf("%+v", completer.complete(line, len(line)))
	if !strings.Contains(got, "iixz") {
		t.Errorf("the phrase was not offered: %s", got)
	}
}
