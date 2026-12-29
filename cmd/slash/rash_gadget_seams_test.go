package main

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/manufactory/gadgets/assembly"
	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
	yaml "gopkg.in/yaml.v3"
)

// errBookRefused is what a refusing gadget book, power vault or provider
// answers with.
var errBookRefused = errors.New("the book refused")

// mockedGadgets replaces the gadget book with a generated mock until the
// test ends. A test that uses it does not use t.Parallel.
func mockedGadgets(t *testing.T) *MockgadgetBook {
	t.Helper()
	book := NewMockgadgetBook(gomock.NewController(t))
	was := gadgets
	gadgets = book
	t.Cleanup(func() { gadgets = was })
	return book
}

// providerOf is a generated provider that gives the geometry and the
// error for its bounds, and the pose for every time.
func providerOf(t *testing.T, geometry assembly.MountAndBounds, boundsErr error,
	pose assembly.SolvedPose, poseErr error) *MockProvider {
	t.Helper()
	provider := NewMockProvider(gomock.NewController(t))
	provider.EXPECT().MountsAndBounds(gomock.Any(), gomock.Any()).Return(geometry, boundsErr).AnyTimes()
	provider.EXPECT().PoseAt(gomock.Any()).Return(pose, poseErr).AnyTimes()
	return provider
}

// forgetfulDisk is a receipt disk that writes every file for real except
// those whose name holds the text, which it says it wrote and did not.
func forgetfulDisk(t *testing.T, text string) {
	t.Helper()
	disk := NewMockReceiptDisk(gomock.NewController(t))
	actual := osReceiptDisk{}
	disk.EXPECT().MarshalIndent(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(actual.MarshalIndent)
	disk.EXPECT().MkdirAll(gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(actual.MkdirAll)
	disk.EXPECT().MkdirTemp(gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(actual.MkdirTemp)
	disk.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).AnyTimes().DoAndReturn(
		func(name string, data []byte, mode os.FileMode) error {
			if strings.Contains(name, text) {
				return nil
			}
			return actual.WriteFile(name, data, mode)
		})
	receiptDisk = disk
	t.Cleanup(func() { receiptDisk = osReceiptDisk{} })
}

// staticKind is the name of the first kind the manufactory keeps one shape
// for, and the name of the first that deforms.
func staticKind(t *testing.T) (static, deforming string) {
	t.Helper()
	for _, name := range manufacture.KindNames() {
		kind, err := manufacture.KindNamed(name)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case manufacture.Deforms(kind) && deforming == "":
			deforming = name
		case !manufacture.Deforms(kind) && static == "":
			static = name
		}
	}
	if static == "" || deforming == "" {
		t.Fatalf("the kinds hold static %q and deforming %q", static, deforming)
	}
	return static, deforming
}

// TestTheOwnGadgetBookMeasuresAKindThatKeepsOneShape
//
//	tests: ownGadgets.Static, ownGadgets.Extent
//	behaviour: a kind that keeps one shape is static and has a finite box for a seed
//	added: 2026-12-11
func TestTheOwnGadgetBookMeasuresAKindThatKeepsOneShape(t *testing.T) {
	static, _ := staticKind(t)
	book := ownGadgets{}
	box, err := book.Extent(static, 1)
	if !book.Static(static) || err != nil || !finiteFrameBox(box) {
		t.Fatalf("%s: static %v, box %+v, error %v", static, book.Static(static), box, err)
	}
}

// TestTheOwnGadgetBookRefusesAKindThatIsMissingOrChangesShape
//
//	tests: ownGadgets.Static, ownGadgets.Extent
//	behaviour: a name no kind has is not static and has no extent, and a deforming kind is not static
//	added: 2026-12-11
//	anti-test of: TestTheOwnGadgetBookMeasuresAKindThatKeepsOneShape
func TestTheOwnGadgetBookRefusesAKindThatIsMissingOrChangesShape(t *testing.T) {
	// A book that called every kind static passes the positive test and
	// fails here.
	_, deforming := staticKind(t)
	book := ownGadgets{}
	if book.Static("no-such-kind") || book.Static(deforming) {
		t.Error("a missing or deforming kind was called static")
	}
	if _, err := book.Extent("no-such-kind", 1); err == nil {
		t.Error("a missing kind had an extent")
	}
}

// TestAProfileTheBookProvesIsReadWithItsLibrariesAndBounds
//
//	tests: readGadgetProfile
//	behaviour: a bundled profile is read with its own file and given the bounds its provider checked
//	added: 2026-12-11
func TestAProfileTheBookProvesIsReadWithItsLibrariesAndBounds(t *testing.T) {
	want := maths.Box{Min: maths.V(-1, -2, -3), Max: maths.V(4, 5, 6)}
	book := mockedGadgets(t)
	book.EXPECT().Provider(gomock.Any()).Return(providerOf(t,
		assembly.MountAndBounds{Bounds: want, BoundKnown: true}, nil, assembly.SolvedPose{}, nil), nil)
	files, got, err := readGadgetProfile(embeddedGearbox)
	if err != nil || got != want || files[embeddedGearbox.file] == nil {
		t.Fatalf("bounds %+v, %d files, error %v", got, len(files), err)
	}
}

// TestAProfileTheBookCannotProveIsRefusedAtEachStep
//
//	tests: readGadgetProfile, saveEmbeddedGadget
//	behaviour: a file that is no assembly, a refused provider or bounds and unusable bounds are refused
//	added: 2026-12-11
//	anti-test of: TestAProfileTheBookProvesIsReadWithItsLibrariesAndBounds
func TestAProfileTheBookCannotProveIsRefusedAtEachStep(t *testing.T) {
	// A reader that took the bounds without asking whether they are known
	// passes the positive test and fails here.
	known := func(box maths.Box) assembly.MountAndBounds {
		return assembly.MountAndBounds{Bounds: box, BoundKnown: true}
	}
	inverted := maths.Box{Min: maths.V(1, 1, 1), Max: maths.V(0, 0, 0)}
	for _, trial := range []struct {
		name     string
		geometry assembly.MountAndBounds
		bounds   error
		provider error
		message  string
	}{
		{"provider", assembly.MountAndBounds{}, nil, errBookRefused, errBookRefused.Error()},
		{"bounds", assembly.MountAndBounds{}, errBookRefused, nil, errBookRefused.Error()},
		{"unknown", assembly.MountAndBounds{}, nil, nil, "no checked bounds"},
		{"inverted", known(inverted), nil, nil, "invalid authored bounds"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			book := mockedGadgets(t)
			if trial.provider != nil {
				book.EXPECT().Provider(gomock.Any()).Return(nil, trial.provider)
			} else {
				book.EXPECT().Provider(gomock.Any()).Return(providerOf(t, trial.geometry, trial.bounds,
					assembly.SolvedPose{}, nil), nil)
			}
			_, err := saveEmbeddedGadget(t.TempDir(), "words", embeddedGearbox)
			if err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
		})
	}
	libraries, err := fs.Glob(manufacture.GadgetAssemblyAssets(), "propulsion/libraries/engine-hardware.yaml")
	if err != nil || len(libraries) != 1 {
		t.Fatalf("the library is not bundled: %v, %v", libraries, err)
	}
	if _, _, err := readGadgetProfile(gadgetSpecimen{Title: "library", file: libraries[0]}); err == nil {
		t.Error("a library was read as an assembly")
	}
}

// TestAFramedSpecimenWhoseFilesAreLostIsRefusedNotStaged
//
//	tests: saveEmbeddedGadget
//	behaviour: a framed specimen is read back from its folder, and a folder that lost a library is refused
//	added: 2026-12-11
//	anti-test of: TestABundledSpecimenIsFramedAndSavedWithItsLibraries
func TestAFramedSpecimenWhoseFilesAreLostIsRefusedNotStaged(t *testing.T) {
	// A saver that never read the staged set back passes the saving test and
	// fails here.
	forgetfulDisk(t, "libraries")
	renders := t.TempDir()
	if _, err := saveEmbeddedGadget(renders, "words", embeddedGearbox); err == nil || !strings.Contains(err.Error(), "check the framed specimen") {
		t.Fatalf("got %v", err)
	}
}

// TestAGadgetThePlacedRecipeNamesGivesAPoseThroughTheBook
//
//	tests: placedGadget.pose, placedGadget.view
//	behaviour: the planetary recipe is posed through the book and its view edits the component
//	added: 2026-12-11
func TestAGadgetThePlacedRecipeNamesGivesAPoseThroughTheBook(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	book := mockedGadgets(t)
	book.EXPECT().Construction(gomock.Any()).DoAndReturn(ownGadgets{}.Construction).Times(2)
	book.EXPECT().Provider(gomock.Any()).DoAndReturn(ownGadgets{}.Provider).Times(2)
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if pose, err := gadget.pose(&scene); err != nil || len(pose.Parts) == 0 {
		t.Fatalf("pose of %d parts: %v", len(pose.Parts), err)
	}
	if candidate, _, err := gadget.view(document, "exploded"); err != nil || candidate.Hash() == document.Hash() {
		t.Fatalf("view: %v", err)
	}
}

// TestAGadgetThatCannotBePosedOrEditedIsRefused
//
//	tests: placedGadget.pose, placedGadget.view
//	behaviour: a refused recipe or provider and a selector with no mapping above it stop pose and view
//	added: 2026-12-11
//	anti-test of: TestAGadgetThePlacedRecipeNamesGivesAPoseThroughTheBook
func TestAGadgetThatCannotBePosedOrEditedIsRefused(t *testing.T) {
	// A pose that went on without its provider passes the positive test and
	// fails here.
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	scene, err := setReader.Read(document.Name(), document.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	book := mockedGadgets(t)
	book.EXPECT().Construction(gomock.Any()).DoAndReturn(ownGadgets{}.Construction)
	book.EXPECT().Provider(gomock.Any()).Return(nil, errBookRefused)
	if _, err := gadget.pose(&scene); !errors.Is(err, errBookRefused) {
		t.Errorf("a refused provider gave %v", err)
	}
	book.EXPECT().Construction(gomock.Any()).Return(nil, errBookRefused)
	if _, err := gadget.pose(&scene); !errors.Is(err, errBookRefused) {
		t.Errorf("a recipe that cannot be built gave %v", err)
	}
	gadget.selector, err = setdoc.NewPath("scene", "nowhere", "component")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := gadget.view(document, "exploded"); err == nil {
		t.Error("a view was made with no mapping to hold it")
	}
}

// TestAViewTheBookPosesDifferentlyIsProposedAndANoViewIsNot
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: an exploded view that poses apart from the assembled one is proposed
//	added: 2026-12-11
func TestAViewTheBookPosesDifferentlyIsProposedAndANoViewIsNot(t *testing.T) {
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	rig.assesses()
	rig.bench.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errNoRenderQueue)
	if err := rig.loop.proposeGadgetView(t.Context(), "show reduction exploded", "exploded", document, gadget); err != nil ||
		rig.loop.pending == nil {
		t.Fatalf("the view was not proposed: %v", err)
	}
}

// TestAViewThatCannotBeBuiltOrDiffersFromTheAssembledOneIsRefused
//
//	tests: rashLoop.proposeGadgetView
//	behaviour: a view that fails, an assembled view that fails and a view posed as the assembled one refuse
//	added: 2026-12-11
//	anti-test of: TestAViewTheBookPosesDifferentlyIsProposedAndANoViewIsNot
func TestAViewThatCannotBeBuiltOrDiffersFromTheAssembledOneIsRefused(t *testing.T) {
	// A proposal that skipped the comparison with the assembled view passes
	// the positive test and fails here.
	rig := gadgetRig(t, planetaryFixture)
	document, gadget := reductionOf(t, rig.loop)
	pose := assembly.SolvedPose{Parts: []assembly.PosedPart{{MeshID: "plate"}}}
	same := providerOf(t, assembly.MountAndBounds{}, nil, pose, nil)
	for _, trial := range []struct {
		name    string
		answer  func(book *MockgadgetBook)
		message string
	}{
		{"first view", func(book *MockgadgetBook) {
			book.EXPECT().Provider(gomock.Any()).Return(nil, errBookRefused)
		}, errBookRefused.Error()},
		{"assembled view", func(book *MockgadgetBook) {
			gomock.InOrder(
				book.EXPECT().Provider(gomock.Any()).Return(same, nil),
				book.EXPECT().Provider(gomock.Any()).Return(nil, errBookRefused))
		}, errBookRefused.Error()},
		{"same view", func(book *MockgadgetBook) {
			book.EXPECT().Provider(gomock.Any()).Return(same, nil).Times(2)
		}, "no distinct authored exploded view"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			book := mockedGadgets(t)
			book.EXPECT().Construction(gomock.Any()).DoAndReturn(ownGadgets{}.Construction).AnyTimes()
			trial.answer(book)
			err := rig.loop.proposeGadgetView(t.Context(), "show reduction exploded", "exploded", document, gadget)
			if err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
		})
	}
}

// TestTheVerifierPosesTheAssemblyThroughTheBook
//
//	tests: verifyInlineEngine
//	behaviour: an inline engine is verified at 24 sampled times through the book's provider
//	added: 2026-12-11
func TestTheVerifierPosesTheAssemblyThroughTheBook(t *testing.T) {
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(inlineEngineAssembly(design))
	if err != nil {
		t.Fatal(err)
	}
	mockedGadgets(t).EXPECT().Provider(gomock.Any()).DoAndReturn(ownGadgets{}.Provider)
	if check, err := verifyInlineEngine(raw, design); err != nil || check.Samples != 24 {
		t.Fatalf("checks %+v: %v", check, err)
	}
}

// TestAnAssemblyTheBookCannotPoseOrWhoseStrokeIsNotSeenIsRefused
//
//	tests: verifyInlineEngine
//	behaviour: a refused provider, a refused pose and a stroke the design does not show are refused
//	added: 2026-12-11
//	anti-test of: TestTheVerifierPosesTheAssemblyThroughTheBook
func TestAnAssemblyTheBookCannotPoseOrWhoseStrokeIsNotSeenIsRefused(t *testing.T) {
	// A verifier that took the design's stroke on trust passes the positive
	// test and fails here.
	design, err := readInlineEngine(inlineEngineFixture, 3)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(inlineEngineAssembly(design))
	if err != nil {
		t.Fatal(err)
	}
	book := mockedGadgets(t)
	book.EXPECT().Provider(gomock.Any()).Return(nil, errBookRefused)
	if _, err := verifyInlineEngine(raw, design); !errors.Is(err, errBookRefused) {
		t.Errorf("a refused provider gave %v", err)
	}
	book.EXPECT().Provider(gomock.Any()).Return(providerOf(t, assembly.MountAndBounds{}, nil,
		assembly.SolvedPose{}, errBookRefused), nil)
	if _, err := verifyInlineEngine(raw, design); !errors.Is(err, errBookRefused) {
		t.Errorf("a refused pose gave %v", err)
	}
	// A provider that puts each wrist pin on the other side of its crank
	// after the first sample keeps every pin joined and every rod its length,
	// and travels far past the stroke.
	book.EXPECT().Provider(gomock.Any()).DoAndReturn(func(kind manufacture.Kind) (assembly.Provider, error) {
		actual, err := ownGadgets{}.Provider(kind)
		if err != nil {
			return nil, err
		}
		flipped := NewMockProvider(gomock.NewController(t))
		flipped.EXPECT().PoseAt(gomock.Any()).DoAndReturn(func(at time.Duration) (assembly.SolvedPose, error) {
			pose, err := actual.PoseAt(at)
			if at == 0 || err != nil {
				return pose, err
			}
			pins := map[string]float64{}
			for _, part := range pose.Parts {
				if strings.HasSuffix(part.MeshID, "/crankpin") {
					pins[strings.Split(part.MeshID, "/")[2]] = part.Pose.Origin.Y
				}
			}
			parts := slices.Clone(pose.Parts)
			for index, part := range parts {
				if strings.HasSuffix(part.MeshID, "/rod/wrist-eye") || strings.HasSuffix(part.MeshID, "/piston/wrist-pin") {
					parts[index].Pose.Origin.Y = 2*pins[strings.Split(part.MeshID, "/")[1]] - part.Pose.Origin.Y
				}
			}
			pose.Parts = parts
			return pose, nil
		}).AnyTimes()
		return flipped, nil
	})
	if _, err := verifyInlineEngine(raw, design); err == nil || !strings.Contains(err.Error(), "did not show the selected piston stroke") {
		t.Errorf("a wrist pin that jumps the crank gave %v", err)
	}
}

// TestLandscapeSubjectsAreMeasuredThroughTheBook
//
//	tests: landscapeFootprints
//	behaviour: a static kind's box for its seed becomes a footprint of the scaled radius
//	added: 2026-12-11
func TestLandscapeSubjectsAreMeasuredThroughTheBook(t *testing.T) {
	box := maths.Box{Min: maths.V(-2, 0, -2), Max: maths.V(2, 3, 2)}
	book := mockedGadgets(t)
	book.EXPECT().Static("boulder").Return(true)
	book.EXPECT().Extent("boulder", gomock.Any()).Return(box, nil)
	feet, unit, err := landscapeFootprints([]landscapeSubject{{Name: "a", Kind: "boulder", Seed: 1, Scale: 1}})
	if err != nil || len(feet) != 1 || math.Abs(feet[0].radius-math.Hypot(2, 2)) > 1e-9 || unit < feet[0].radius {
		t.Fatalf("footprints %+v, unit %v: %v", feet, unit, err)
	}
}

// TestASubjectTheBookCannotMeasureIsRefusedByItsKind
//
//	tests: landscapeFootprints
//	behaviour: a kind that is not static, an extent that fails and one that is not finite are refused
//	added: 2026-12-11
//	anti-test of: TestLandscapeSubjectsAreMeasuredThroughTheBook
func TestASubjectTheBookCannotMeasureIsRefusedByItsKind(t *testing.T) {
	// A measurer that took the box without checking it passes the positive
	// test and fails here.
	nan := maths.Box{Min: maths.V(math.NaN(), 0, 0), Max: maths.V(1, 1, 1)}
	for _, trial := range []struct {
		name    string
		static  bool
		box     maths.Box
		err     error
		message string
	}{
		{"not static", false, maths.Box{}, nil, "no static native placement extent"},
		{"extent refused", true, maths.Box{}, errBookRefused, "no finite native extent"},
		{"not finite", true, nan, nil, "no finite native extent"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			book := mockedGadgets(t)
			book.EXPECT().Static("boulder").Return(trial.static)
			if trial.static {
				book.EXPECT().Extent("boulder", gomock.Any()).Return(trial.box, trial.err)
			}
			_, _, err := landscapeFootprints([]landscapeSubject{{Name: "a", Kind: "boulder", Seed: 1, Scale: 1}})
			if err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
		})
	}
}

// TestAWorkshopPlanIsBuiltFromTheMechanismAndBoundsTheBookGives
//
//	tests: buildWorkshopStudy
//	behaviour: the book's mechanism is kept and the scene is framed on the bounds it gives
//	added: 2026-12-11
func TestAWorkshopPlanIsBuiltFromTheMechanismAndBoundsTheBookGives(t *testing.T) {
	plan, err := readWorkshopPlan(testWorkshopDrum)
	if err != nil {
		t.Fatal(err)
	}
	box := maths.Box{Min: maths.V(-1, -1, -1), Max: maths.V(1, 1, 1)}
	mockedGadgets(t).EXPECT().WorkshopStudy(gomock.Any(), gomock.Any()).Return([]byte("mechanism"), box, nil)
	mechanism, scene, err := buildWorkshopStudy(plan)
	if err != nil || string(mechanism) != "mechanism" || !strings.Contains(string(scene), "static workshop study") {
		t.Fatalf("mechanism %q, scene %q: %v", mechanism, scene, err)
	}
}

// TestAWorkshopStudyTheBookRefusesOrBoundsWithoutNumbersIsRefused
//
//	tests: buildWorkshopStudy
//	behaviour: a refused study and bounds that are not numbers each stop the build
//	added: 2026-12-11
//	anti-test of: TestAWorkshopPlanIsBuiltFromTheMechanismAndBoundsTheBookGives
func TestAWorkshopStudyTheBookRefusesOrBoundsWithoutNumbersIsRefused(t *testing.T) {
	// A builder that framed the scene on any bounds passes the positive test
	// and fails here.
	plan, err := readWorkshopPlan(testWorkshopDrum)
	if err != nil {
		t.Fatal(err)
	}
	book := mockedGadgets(t)
	book.EXPECT().WorkshopStudy(gomock.Any(), gomock.Any()).Return(nil, maths.Box{}, errBookRefused)
	if _, _, err := buildWorkshopStudy(plan); !errors.Is(err, errBookRefused) {
		t.Errorf("a refused study gave %v", err)
	}
	nan := maths.Box{Min: maths.V(math.NaN(), 0, 0), Max: maths.V(1, 1, 1)}
	book.EXPECT().WorkshopStudy(gomock.Any(), gomock.Any()).Return([]byte("x"), nan, nil)
	if _, _, err := buildWorkshopStudy(plan); err == nil || !strings.Contains(err.Error(), "must be finite") {
		t.Errorf("bounds without numbers gave %v", err)
	}
}
