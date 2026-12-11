package main

import (
	"context"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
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
