package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/edits"
	"go.uber.org/mock/gomock"
)

// TestAPlacedGadgetGivesItsPoseItsViewsAndItsParts
//
//	tests: placedGadget.pose, placedGadget.view, placedGadget.availableViews, rashLoop.gadgetParts
//	behaviour: a placed gearbox gives a pose with parts, an exploded view, its view names and a part list
//	added: 2026-12-11
func TestAPlacedGadgetGivesItsPoseItsViewsAndItsParts(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	pose, err := gadget.pose(&scene)
	if err != nil || len(pose.Parts) == 0 {
		t.Fatalf("pose %d parts: %v", len(pose.Parts), err)
	}
	if _, exploded, err := gadget.view(document, "exploded"); err != nil || len(exploded.Parts) == 0 {
		t.Fatalf("exploded view %d parts: %v", len(exploded.Parts), err)
	}
	views, err := gadget.availableViews(document)
	if err != nil || !slices.Contains(views, "assembled") || !slices.Contains(views, "exploded") {
		t.Fatalf("views %v: %v", views, err)
	}
	if err := rig.loop.gadgetParts(document, gadget); err != nil {
		t.Fatal(err)
	}
	wants(t, rig.out.String(), "leaf parts")
}

// TestAGadgetOfAMissingRecipeAndAnUnreadableSceneEachRefuse
//
//	tests: placedGadget.pose, placedGadget.view, placedGadget.availableViews, rashLoop.gadgetParts
//	behaviour: a recipe the scene lacks, or a set that will not read, is refused by every view step
//	added: 2026-12-11
//	anti-test of: TestAPlacedGadgetGivesItsPoseItsViewsAndItsParts
func TestAGadgetOfAMissingRecipeAndAnUnreadableSceneEachRefuse(t *testing.T) {
	// A gadget that guessed a pose passes the positive test and fails here.
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	lost := gadget
	lost.recipe = "no-such-recipe"
	if _, err := lost.pose(&scene); err == nil || !strings.Contains(err.Error(), "no-such-recipe") {
		t.Fatalf("a missing recipe gave %v", err)
	}
	unreadableSets(t)
	if _, _, err := gadget.view(document, "exploded"); !errors.Is(err, errUnreadableSet) {
		t.Errorf("view gave %v", err)
	}
	if _, err := gadget.availableViews(document); !errors.Is(err, errUnreadableSet) {
		t.Errorf("availableViews gave %v", err)
	}
	if err := rig.loop.gadgetParts(document, gadget); !errors.Is(err, errUnreadableSet) {
		t.Errorf("gadgetParts gave %v", err)
	}
}

// TestASecondProposalSetsTheFirstAsideAndEachPreviewIsAnswered
//
//	tests: rashLoop.proposeGadgetView, rashLoop.drawProposedView
//	behaviour: a new proposal sets the earlier aside, and a queued or finished draw is reported
//	added: 2026-12-11
func TestASecondProposalSetsTheFirstAsideAndEachPreviewIsAnswered(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	rig.bench.EXPECT().Assess(gomock.Any(), gomock.Any()).Return(nil).Times(2)
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(queuedPreview{path: "queued.png"})
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	loop.command(t.Context(), "show reduction exploded")
	first := loop.pending
	loop.command(t.Context(), "show the cutaway view of separated")
	wants(t, rig.out.String(), "Set aside the earlier proposal.", "Type accept")
	if first == nil || loop.pending == nil || loop.pending == first {
		t.Fatal("the second proposal did not replace the first")
	}
}

// TestAViewOnAStaleDocumentOrNamingAGroupIsRefused
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: a proposal made on a document the scene has moved from is refused and sets nothing pending
//	added: 2026-12-11
//	anti-test of: TestASecondProposalSetsTheFirstAsideAndEachPreviewIsAnswered
func TestAViewOnAStaleDocumentOrNamingAGroupIsRefused(t *testing.T) {
	// A proposal that skipped the scene's hash passes the positive test and
	// fails here.
	rig := gadgetRig(t, planetaryFixture)
	loop := rig.loop
	document, gadget := reductionOf(t, loop)
	changed := append(document.Bytes(), []byte("\n# by hand\n")...)
	if err := os.WriteFile(filepath.Join(rig.folder, edits.SceneFile), changed, fileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := loop.session.Refresh(); err != nil {
		t.Fatal(err)
	}
	if err := loop.proposeGadgetView(t.Context(), "show", "exploded", document, gadget); err == nil {
		t.Fatal("a stale document was proposed")
	}
	if err := loop.proposeGadgetView(t.Context(), "show", "assembled/reduction/sun-input", loop.session.Document(), gadget); err == nil {
		t.Fatal("a group of parts was isolated as one leaf")
	}
	if loop.pending != nil {
		t.Fatal("a refused proposal was left pending")
	}
}
