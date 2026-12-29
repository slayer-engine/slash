package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
	"go.uber.org/mock/gomock"
)

const letteringTestBrief = "Show the freestanding three-dimensional word GLOW in brass on a cream plinth, with a warm spotlight and blue fill."

const letteringKnownStyle = `{
	"title":"Warm letter study","words":"GLOW","font":"go-bold",
	"lettering_rgb":[0.75,0.55,0.25],"floor_rgb":[0.025,0.028,0.033],
	"plinth_rgb":[0.82,0.74,0.60],"key_kelvin":3200,
	"fill_rgb":[0.16,0.29,0.75],"cannot_express":[]
}`

// letteringPlain is a brief that asks for the word and nothing about a
// plinth, a fill or a spotlight.
const letteringPlain = "Show the word GLOW"

// TestLetteringRescuePreservesOrdinaryAttemptsAndCompilesNativeParts
//
//	tests: rashSession.recoverLettering, compileLetteringStyle, letteringWorld
//	behaviour: after the ordinary attempts fail, one studio plan compiles to a set the reader accepts
//	added: 2026-12-09
func TestLetteringRescuePreservesOrdinaryAttemptsAndCompilesNativeParts(t *testing.T) {
	chat, whole, _, ordered := opened(t)
	studio := mocks.NewMockModeller(gomock.NewController(t))
	chat.letteringModel = studio
	original := whole.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, []string{}), nil).Times(rashAttempts)
	studio.EXPECT().Complete(gomock.Any(), letteringPlanInstructions, gomock.Any()).After(original).
		DoAndReturn(func(_ context.Context, _, brief string) (string, error) {
			wants(t, brief, letteringTestBrief)
			return letteringKnownStyle, nil
		})
	candidate, err := chat.proposeSketch(t.Context(), request{words: letteringTestBrief})
	if err != nil {
		t.Fatal(err)
	}
	scene, err := set.Read("gallery.yaml", []byte(candidate.text))
	if err != nil {
		t.Fatal(err)
	}
	world, _ := scene.World()
	if len(scene.Texts()) != 1 || scene.Texts()[0].Words() != "GLOW" ||
		len(world.Boxes()) != 2 || len(world.Spots()) != 1 || len(world.Floods()) != 1 || len(scene.Things()) != 0 {
		t.Fatal("the native scene lost typography or its authored support and lights")
	}
	wants(t, ordered.String(), "Attempt 1", "Attempt 2", "Attempt 3", "Trying one bounded local lettering plan.", "the reader accepted the set")
}

// TestAStudioThatFailsOrAnswersBadlyEndsTheRescueWithItsReason
//
//	tests: rashSession.recoverLettering
//	behaviour: a studio that errors, or sends a plan that will not read, is refused and the plan is shown
//	added: 2026-12-11
//	anti-test of: TestLetteringRescuePreservesOrdinaryAttemptsAndCompilesNativeParts
func TestAStudioThatFailsOrAnswersBadlyEndsTheRescueWithItsReason(t *testing.T) {
	// A rescue that returns a set whatever the studio says passes the
	// positive and fails here.
	for _, trial := range []struct {
		name, reply string
		failure     error
		problem     string
		printed     bool
	}{
		{"the model fails", "", errors.New("studio down"), "studio down", false},
		{"the plan does not read", "not a plan", nil, "read local lettering plan", true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			chat, _, _, out := opened(t)
			studio := mocks.NewMockModeller(gomock.NewController(t))
			chat.letteringModel = studio
			studio.EXPECT().Complete(gomock.Any(), letteringPlanInstructions, gomock.Any()).
				Return(trial.reply, trial.failure)
			text, cannot, err := chat.recoverLettering(t.Context(), request{words: letteringTestBrief})
			failWith(t, err, trial.problem)
			if text != "" || cannot != nil ||
				strings.Contains(out.String(), "Rejected lettering plan") != trial.printed {
				t.Errorf("got %q, %v, output %q", text, cannot, out.String())
			}
		})
	}
}

// TestLetteringRescueRejectsChangedLiteralAndUnboundedColour
//
//	tests: compileLetteringStyle, standaloneLettering
//	behaviour: a plan that changes the words, bounds no colour or declines is refused; standalone is exact
//	added: 2026-12-09
func TestLetteringRescueRejectsChangedLiteralAndUnboundedColour(t *testing.T) {
	asked := request{words: letteringTestBrief}
	for _, broken := range []string{
		strings.Replace(letteringKnownStyle, "GLOW", "LAMP", 1),
		strings.Replace(letteringKnownStyle, "0.75,0.55,0.25", "1,12,1", 1),
		strings.Replace(letteringKnownStyle, `"plinth_rgb"`, `"optional plinth_rgb"`, 1),
		`{"decline":true}`,
	} {
		if _, err := compileLetteringStyle(broken, asked); err == nil {
			t.Fatalf("invalid style was accepted: %s", broken)
		}
	}
	if standaloneLettering(request{words: "Make a sign near a cloud deck"}) ||
		standaloneLettering(request{words: "Show the word TIDE as 3D text with a cloud deck"}) ||
		!standaloneLettering(asked) {
		t.Fatal("studio fallback claimed the wrong request family")
	}
}

// TestAPlanThatKeepsTheWordsAndBoundsItsColoursIsCompiled
//
//	tests: compileLetteringStyle, letteringWorld, letteringBounds
//	behaviour: a good plan compiles to one set with the plinth, spotlight and fill the brief asked for
//	added: 2026-12-11
//	anti-test of: TestLetteringRescueRejectsChangedLiteralAndUnboundedColour
func TestAPlanThatKeepsTheWordsAndBoundsItsColoursIsCompiled(t *testing.T) {
	// A compiler that refuses every plan passes the positive and fails
	// here.
	text, err := compileLetteringStyle(letteringKnownStyle, request{words: letteringTestBrief})
	if err != nil {
		t.Fatal(err)
	}
	wants(t, text, `"cannot_express":[]`, `"plinth"`, `"spots"`, `"floods"`, `"GLOW"`)
}

// TestEachBreakOfALetteringPlanIsRefusedWithItsOwnReason
//
//	tests: compileLetteringStyle, letteringRGB, letteringPhrase, positiveLetteringCue, letteringBounds
//	behaviour: a plan that is too long, unreadable, badly worded, badly coloured or incomplete is refused by name
//	added: 2026-12-11
func TestEachBreakOfALetteringPlanIsRefusedWithItsOwnReason(t *testing.T) {
	nine := `"cannot_express":["a","b","c","d","e","f","g","h","i"]`
	for _, trial := range []struct{ name, reply, brief, problem string }{
		{"too long", strings.Repeat(" ", 9000) + letteringKnownStyle, letteringTestBrief, "exceeds 8192 bytes"},
		{"an unknown member", strings.Replace(letteringKnownStyle, `"key_kelvin"`, `"key_kelvins"`, 1), letteringTestBrief, "read local lettering plan"},
		{"no title", strings.Replace(letteringKnownStyle, "Warm letter study", "", 1), letteringTestBrief, "short title"},
		{"a font that is not bundled", strings.Replace(letteringKnownStyle, "go-bold", "arial", 1), letteringTestBrief, "bundled Go font"},
		{"two channels", strings.Replace(letteringKnownStyle, "[0.75,0.55,0.25]", "[0.75,0.55]", 1), letteringTestBrief, "bounded RGB"},
		{"a key that is too cold", strings.Replace(letteringKnownStyle, "3200", "100", 1), letteringTestBrief, "bounded RGB"},
		{"no plinth that was asked for", strings.Replace(letteringKnownStyle, `"plinth_rgb":[0.82,0.74,0.60]`, `"plinth_rgb":null`, 1), letteringTestBrief, "requested plinth"},
		{"no fill that was asked for", strings.Replace(letteringKnownStyle, `"fill_rgb":[0.16,0.29,0.75]`, `"fill_rgb":null`, 1), letteringTestBrief, "requested fill"},
		{"nine omissions", strings.Replace(letteringKnownStyle, `"cannot_express":[]`, nine, 1), letteringTestBrief, "at most eight"},
		{"a padded omission", strings.Replace(letteringKnownStyle, `"cannot_express":[]`, `"cannot_express":[" padded"]`, 1), letteringTestBrief, "each omission"},
		{"a character with no glyph", strings.Replace(letteringKnownStyle, "GLOW", "\\u200b", 1), "Show the lettering", "glyph"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			_, err := compileLetteringStyle(trial.reply, request{words: trial.brief})
			failWith(t, err, trial.problem)
		})
	}
}

// TestALetteringRunWithNothingToMeasureIsRefused
//
//	tests: compileLetteringStyle
//	behaviour: words whose glyphs have no surface at all are refused as having nothing to measure
//	added: 2026-12-11
func TestALetteringRunWithNothingToMeasureIsRefused(t *testing.T) {
	was := letteringMeasure
	measurer := NewMockletteringMeasurer(gomock.NewController(t))
	measurer.EXPECT().Measure(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(letteringExtent{}, nil)
	letteringMeasure = measurer
	t.Cleanup(func() { letteringMeasure = was })
	_, err := compileLetteringStyle(letteringKnownStyle, request{words: letteringPlain})
	failWith(t, err, "no measurable glyph surfaces")
}

// TestAnOrdinaryWordHasSurfacesToMeasure
//
//	tests: letteringBounds
//	behaviour: an ordinary word has glyph surfaces and so bounds that enclose some area
//	added: 2026-12-11
//	anti-test of: TestALetteringRunWithNothingToMeasureIsRefused
func TestAnOrdinaryWordHasSurfacesToMeasure(t *testing.T) {
	// A measure that finds nothing in every run passes the positive and
	// fails here.
	box, err := letteringBounds("GLOW", "go", 1, .2, .014)
	if err != nil || !(box.right > box.left) || !(box.top > box.bottom) {
		t.Errorf("got %+v, %v", box, err)
	}
}

// TestAPlanWithNoPlinthOrFillForABriefThatAsksForNeitherIsCompiled
//
//	tests: compileLetteringStyle, letteringWorld, positiveLetteringCue
//	behaviour: with no plinth, fill or spotlight asked for, none is made and the key is a lamp
//	added: 2026-12-11
//	anti-test of: TestEachBreakOfALetteringPlanIsRefusedWithItsOwnReason
func TestAPlanWithNoPlinthOrFillForABriefThatAsksForNeitherIsCompiled(t *testing.T) {
	// A compiler that insists on a plinth and a fill, or on a spotlight,
	// passes the positive and fails here.
	plain := strings.Replace(letteringKnownStyle, `"plinth_rgb":[0.82,0.74,0.60]`, `"plinth_rgb":null`, 1)
	plain = strings.Replace(plain, `"fill_rgb":[0.16,0.29,0.75]`, `"fill_rgb":null`, 1)
	plain = strings.Replace(plain, `"cannot_express":[]`, `"cannot_express":null`, 1)
	text, err := compileLetteringStyle(plain, request{words: letteringPlain})
	if err != nil {
		t.Fatal(err)
	}
	wants(t, text, `"lamps"`, `"cannot_express":[]`)
	for _, absent := range []string{`"plinth"`, `"floods"`, `"spots"`} {
		if strings.Contains(text, absent) {
			t.Errorf("the plan made %s though none was asked for", absent)
		}
	}
}

// TestTheWordsOfABriefAreTakenFromQuotesOrACapitalWord
//
//	tests: explicitLetteringLine
//	behaviour: quoted words and a capital word after says or reads are each taken as the lettering
//	added: 2026-12-11
func TestTheWordsOfABriefAreTakenFromQuotesOrACapitalWord(t *testing.T) {
	for _, pair := range []struct{ brief, want string }{
		{`Make a sign that says "Open Late" in neon`, "Open Late"},
		{"Make a sign that reads TIDE in brass", "TIDE"},
	} {
		if got := explicitLetteringLine(pair.brief); got != pair.want {
			t.Errorf("%q: got %q, want %q", pair.brief, got, pair.want)
		}
	}
}

// TestABriefThatQuotesNoWordsHasNoExplicitLettering
//
//	tests: explicitLetteringLine
//	behaviour: a brief with no quoted words and no capital word after says or reads has none
//	added: 2026-12-11
//	anti-test of: TestTheWordsOfABriefAreTakenFromQuotesOrACapitalWord
func TestABriefThatQuotesNoWordsHasNoExplicitLettering(t *testing.T) {
	// An extractor that takes any word from any brief passes the positive
	// and fails here.
	if got := explicitLetteringLine("Make a golden sign that says goodbye"); got != "" {
		t.Errorf("got %q", got)
	}
}

// TestARequestThatCarriesASourceOrAStanzaIsNotStandaloneLettering
//
//	tests: standaloneLettering
//	behaviour: a lettering request that holds a source set or a given stanza is not for a new dedicated set
//	added: 2026-12-11
func TestARequestThatCarriesASourceOrAStanzaIsNotStandaloneLettering(t *testing.T) {
	withSource := request{words: letteringTestBrief, source: &setdoc.Document{}}
	withStanza := request{words: letteringTestBrief, given: map[string]any{"orca": 1}}
	if standaloneLettering(withSource) || standaloneLettering(withStanza) {
		t.Error("a request with a source or a stanza was standalone")
	}
}

// TestTheSameLetteringRequestWithNothingCarriedIsStandalone
//
//	tests: standaloneLettering
//	behaviour: the same lettering request with no source and no stanza is standalone
//	added: 2026-12-11
//	anti-test of: TestARequestThatCarriesASourceOrAStanzaIsNotStandaloneLettering
func TestTheSameLetteringRequestWithNothingCarriedIsStandalone(t *testing.T) {
	// A check that refuses every request passes the positive and fails
	// here.
	if !standaloneLettering(request{words: letteringTestBrief}) {
		t.Error("a plain lettering request was not standalone")
	}
}

// TestAGlyphRunIsMeasuredAndAnUnknownFontIsRefused
//
//	tests: letteringBounds
//	behaviour: a font that is not bundled and a size of nothing are each refused, not measured
//	added: 2026-12-11
func TestAGlyphRunIsMeasuredAndAnUnknownFontIsRefused(t *testing.T) {
	if _, err := letteringBounds("GLOW", "no-such-face", 1, .2, .014); err == nil {
		t.Error("an unknown font was measured")
	}
	if _, err := letteringBounds("GLOW", "go-bold", 0, .2, .014); err == nil {
		t.Error("lettering of no size was measured")
	}
}

// TestAGlyphRunWithASpaceIsMeasuredAcrossTheGap
//
//	tests: letteringBounds
//	behaviour: lettering with a space has bounds that span both words and the space has no mesh of its own
//	added: 2026-12-11
//	anti-test of: TestAGlyphRunIsMeasuredAndAnUnknownFontIsRefused
func TestAGlyphRunWithASpaceIsMeasuredAcrossTheGap(t *testing.T) {
	// A measure that refuses every run passes the positive and fails
	// here.
	together, err := letteringBounds("GO", "go-bold", 1, .2, .014)
	if err != nil {
		t.Fatal(err)
	}
	apart, err := letteringBounds("G O", "go-bold", 1, .2, .014)
	if err != nil || !(apart.right-apart.left > together.right-together.left) ||
		!(apart.top > apart.bottom) {
		t.Errorf("got %+v and %+v, %v", together, apart, err)
	}
}

// TestLetteringStudioLeadsOnlyForAnExplicitStudioBrief
//
//	tests: directLetteringStudio, rashSession.proposeSketch
//	behaviour: a studio brief with its words starts with the studio, and falls back when it declines
//	added: 2026-12-09
func TestLetteringStudioLeadsOnlyForAnExplicitStudioBrief(t *testing.T) {
	for _, lab := range []string{"accept compact", "decline to whole set"} {
		t.Run(lab, func(t *testing.T) {
			chat, whole, _, messages := opened(t)
			studio := mocks.NewMockModeller(gomock.NewController(t))
			chat.letteringModel = studio
			asked := request{words: "Make a gallery study. " + letteringTestBrief}
			reply := letteringKnownStyle
			if lab == "decline to whole set" {
				reply = `{"decline":true}`
			}
			direct := studio.EXPECT().Complete(gomock.Any(), letteringPlanInstructions, gomock.Any()).Return(reply, nil)
			if lab == "decline to whole set" {
				candidate, err := compileLetteringStyle(letteringKnownStyle, asked)
				if err != nil {
					t.Fatal(err)
				}
				whole.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).After(direct).Return(candidate, nil)
			}
			if _, err := chat.proposeSketch(t.Context(), asked); err != nil {
				t.Fatal(err)
			}
			wants(t, messages.String(), "Trying a bounded local lettering studio plan.")
			if lab == "decline to whole set" {
				wants(t, messages.String(), "Trying whole-set authoring.")
			}
		})
	}
	if directLetteringStudio(request{words: letteringTestBrief}) ||
		directLetteringStudio(request{words: "Make a gallery study of 3D text beneath a pink cloud deck"}) {
		t.Fatal("mixed or unspecified text skipped the general scene author")
	}
}

// TestALiveLetteringModelIsRunInAGPULane
//
//	tests: rashSession.recoverLettering
//	behaviour: a lettering model that is a live HTTP one is wrapped in a GPU lane before it is asked
//	added: 2026-12-11
func TestALiveLetteringModelIsRunInAGPULane(t *testing.T) {
	chat, _, _, _ := opened(t)
	studio := mocks.NewMockModeller(gomock.NewController(t))
	studio.EXPECT().Complete(gomock.Any(), letteringPlanInstructions, gomock.Any()).Return(letteringKnownStyle, nil)
	wrapped := false
	was := letteringLane
	laner := NewMockletteringLaner(gomock.NewController(t))
	laner.EXPECT().Lane(gomock.Any(), gomock.Any()).DoAndReturn(
		func(model Modeller, _ io.Writer) Modeller {
			_, wrapped = model.(httpModeller)
			return studio
		})
	letteringLane = laner
	t.Cleanup(func() { letteringLane = was })
	chat.letteringModel = httpModeller{}
	if _, _, err := chat.recoverLettering(t.Context(), request{words: letteringTestBrief}); err != nil {
		t.Fatal(err)
	}
	if !wrapped {
		t.Error("the live model was asked without a lane")
	}
}

// TestAModelThatIsNotLiveIsAskedWithoutALane
//
//	tests: rashSession.recoverLettering
//	behaviour: a lettering model that is not a live HTTP one is asked as it is, with no lane
//	added: 2026-12-11
//	anti-test of: TestALiveLetteringModelIsRunInAGPULane
func TestAModelThatIsNotLiveIsAskedWithoutALane(t *testing.T) {
	// A rescue that puts every model in a lane passes the positive and
	// fails here.
	chat, _, _, _ := opened(t)
	studio := mocks.NewMockModeller(gomock.NewController(t))
	studio.EXPECT().Complete(gomock.Any(), letteringPlanInstructions, gomock.Any()).Return(letteringKnownStyle, nil)
	was := letteringLane
	// The mock has no Lane call expected, so a call to it fails the test.
	letteringLane = NewMockletteringLaner(gomock.NewController(t))
	t.Cleanup(func() { letteringLane = was })
	chat.letteringModel = studio
	if _, _, err := chat.recoverLettering(t.Context(), request{words: letteringTestBrief}); err != nil {
		t.Fatal(err)
	}
}

// TestTheOwnLaneWrapsAModelInAGameLane
//
//	tests: ownLetteringLane.Lane
//	behaviour: the packaged lane gives the model back inside a Game native lane
//	added: 2026-12-11
func TestTheOwnLaneWrapsAModelInAGameLane(t *testing.T) {
	model := mocks.NewMockModeller(gomock.NewController(t))
	if _, wrapped := (ownLetteringLane{}).Lane(model, io.Discard).(gameNativeModeller); !wrapped {
		t.Error("the model was not put in a Game lane")
	}
}

// TestTheOwnLaneKeepsTheModelAndTheNoticesItWasGiven
//
//	tests: ownLetteringLane.Lane
//	behaviour: the lane wraps the very model and notices it was given, not others
//	added: 2026-12-11
//	anti-test of: TestTheOwnLaneWrapsAModelInAGameLane
func TestTheOwnLaneKeepsTheModelAndTheNoticesItWasGiven(t *testing.T) {
	// A lane that returns an empty gameNativeModeller passes the positive
	// and fails here.
	model := mocks.NewMockModeller(gomock.NewController(t))
	notices := &strings.Builder{}
	lane, _ := (ownLetteringLane{}).Lane(model, notices).(gameNativeModeller)
	if lane.base != Modeller(model) || lane.out != io.Writer(notices) {
		t.Errorf("the lane holds %v and %v", lane.base, lane.out)
	}
}

// TestABriefWithNoStudioWordDoesNotLeadWithTheStudio
//
//	tests: directLetteringStudio
//	behaviour: lettering with explicit words but no studio word does not lead with the studio
//	added: 2026-12-11
//	anti-test of: TestLetteringStudioLeadsOnlyForAnExplicitStudioBrief
func TestABriefWithNoStudioWordDoesNotLeadWithTheStudio(t *testing.T) {
	// A check that leads with the studio for any lettering passes the
	// positive and fails here.
	if directLetteringStudio(request{words: letteringTestBrief}) {
		t.Error("the studio led with no studio word in the brief")
	}
}
