package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/slayer-engine/manufactory/geom"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/sets"
)

// geometryScene is a source with one camera, one sphere and one box.
const geometryScene = `scene:
  film: {wide: 44, width: 160, height: 120}
  cameras:
    front:
      location: {at: [0, -4, 0]}
      orientation: {look_at: [0, 0, 0]}
  world:
    spheres:
      ball: {middle: [0, 0, 0], radius: 1}
    boxes:
      crate: {middle: [0, 0, 0], size: [1, 1, 1]}
`

// geometryDocument is the source set made of text.
func geometryDocument(t *testing.T, text string) *setdoc.Document {
	t.Helper()
	document, err := setdoc.NewDocument("source.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// geometrySceneMap is the camera and film of geometryScene as the model
// reply and the source give them.
func geometrySceneMap(t *testing.T) map[string]any {
	t.Helper()
	stanza, ok := asStanza(geometryScene)
	if !ok {
		t.Fatal("the scene did not read")
	}
	return geometryMap(stanza, "scene")
}

// TestCountedGeometryIgnoresAGivenStanzaAndAMissingSource
//
//	tests: countedGeometry
//	behaviour: an addition with a given stanza or no source set is left to the general author
//	added: 2026-12-11
//	anti-test of: TestCountedGeometryNeedsOneLiteralAddition
func TestCountedGeometryIgnoresAGivenStanzaAndAMissingSource(t *testing.T) {
	source := geometryDocument(t, geometryScene)
	given := request{words: "add two balls", source: source, given: map[string]any{"scene": 1}}
	if got := countedGeometry(given); got.count != 0 {
		t.Fatalf("a given stanza was counted: %+v", got)
	}
	if got := countedGeometry(request{words: "add two balls"}); got.count != 0 {
		t.Fatalf("a missing source was counted: %+v", got)
	}
}

// TestUncountedRequestsPassThroughTheCountedEditUntouched
//
//	tests: countedGeometryInstruction, applyCountedGeometry, countedGeometryPlacementHint
//	behaviour: a request that adds no counted shapes gets no guidance, no hint and an unchanged reply
//	added: 2026-12-11
//	anti-test of: TestSketchFromAppendsTwoBoxesWithoutReplacingTheSource
func TestUncountedRequestsPassThroughTheCountedEditUntouched(t *testing.T) {
	source := geometryDocument(t, geometryScene)
	reply := map[string]any{"scene": map[string]any{"name": "kept"}}
	for _, words := range []string{"make the ball red", "add a box", "add three balls"} {
		asked := request{words: words, source: source}
		if words == "make the ball red" && countedGeometryInstruction(asked) != "" {
			t.Errorf("%q was given counted guidance", words)
		}
		if countedGeometryPlacementHint(asked) != "" {
			t.Errorf("%q was given a placement hint", words)
		}
	}
	got, err := applyCountedGeometry(request{words: "make the ball red", source: source}, reply)
	if err != nil || !reflect.DeepEqual(got, reply) {
		t.Fatalf("reply changed: %v, %v", got, err)
	}
}

// TestCountedGeometryRefusesShapesItCannotPlaceAndSourcesItCannotUse
//
//	tests: applyCountedGeometry, geometryAddition.checkPlacement, geometryAddition.geometry
//	behaviour: bad names, shapes, boxes that touch, and a source with no scene all refuse the reply
//	added: 2026-12-11
func TestCountedGeometryRefusesShapesItCannotPlaceAndSourcesItCannotUse(t *testing.T) {
	source := geometryDocument(t, geometryScene)
	ball := request{words: "add a ball", source: source}
	box := request{words: "add a box", source: source}
	for _, trial := range []struct {
		name, want string
		asked      request
		reply      map[string]any
	}{
		{"no scene", "source scene mapping", request{words: "add a ball", source: geometryDocument(t, "name: bare\n")},
			addShapeReply("spheres", map[string]any{"b": testSphere(0, 0, 0.1)})},
		{"empty source", "source scene mapping", request{words: "add a ball", source: geometryDocument(t, "{}\n")},
			addShapeReply("spheres", map[string]any{"b": testSphere(0, 0, 0.1)})},
		{"short middle", "finite middle", ball, addShapeReply("spheres", map[string]any{
			"b": map[string]any{"middle": []any{0.0, 0.0}, "radius": 0.1}})},
		{"text in middle", "finite middle", ball, addShapeReply("spheres", map[string]any{
			"b": map[string]any{"middle": []any{0.0, 0.0, "x"}, "radius": 0.1}})},
		{"no radius", "finite middle", ball, addShapeReply("spheres", map[string]any{
			"b": map[string]any{"middle": []any{0.0, 0.0, 0.0}, "radius": 0.0}})},
		{"not a shape", "finite middle", ball, addShapeReply("spheres", map[string]any{"b": 5})},
		{"blank name", "fresh, nonempty name", ball, addShapeReply("spheres", map[string]any{
			" ": testSphere(1.38, 0, 0.15)})},
		{"touching box", "leave a physical gap between \"b\" and \"crate\"", box, addShapeReply("boxes",
			map[string]any{"b": map[string]any{"middle": []any{0.5, 0.0, 0.0}, "size": []any{1.0, 1.0, 1.0}}})},
		{"flat box", "finite middle and positive dimensions", box, addShapeReply("boxes",
			map[string]any{"b": map[string]any{"middle": []any{3.0, 0.0, 0.0}, "size": []any{0.0, 1.0, 1.0}}})},
	} {
		t.Run(trial.name, func(t *testing.T) {
			if _, err := applyCountedGeometry(trial.asked, trial.reply); err == nil ||
				!strings.Contains(err.Error(), trial.want) {
				t.Fatalf("wanted %q, got %v", trial.want, err)
			}
		})
	}
}

// TestCountedGeometryAddsToASourceWithNoWorldOrNoSuchShapes
//
//	tests: applyCountedGeometry, geometryAddition.checkPlacement
//	behaviour: new shapes are added to a source whose world or shape table is not there yet
//	added: 2026-12-11
//	anti-test of: TestCountedGeometryRefusesShapesItCannotPlaceAndSourcesItCannotUse
func TestCountedGeometryAddsToASourceWithNoWorldOrNoSuchShapes(t *testing.T) {
	for _, trial := range []struct{ name, source string }{
		{"no world", "scene:\n  name: bare\n"},
		{"no shapes", "scene:\n  world:\n    materials: {clay: {}}\n"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			asked := request{words: "add a ball", source: geometryDocument(t, trial.source)}
			reply := addShapeReply("spheres", map[string]any{"b": testSphere(0, 0, 0.1)})
			got, err := applyCountedGeometry(asked, reply)
			shapes := geometryMap(geometryMap(geometryMap(got, "scene"), "world"), "spheres")
			if err != nil || shapes["b"] == nil {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

// TestGeometryViewKeepsWholeSpheresInFrameAndApart
//
//	tests: simpleGeometryView, geometryView.contains, geometryView.overlaps
//	behaviour: a sphere in the camera's frame is contained, and spheres on one line of sight overlap
//	added: 2026-12-11
func TestGeometryViewKeepsWholeSpheresInFrameAndApart(t *testing.T) {
	view := simpleGeometryView(geometrySceneMap(t))
	if view == nil {
		t.Fatal("the ordinary camera was refused")
	}
	if !view.contains(placedGeometry{radius: 0.1}) || view.contains(placedGeometry{middle: geom.Vec3{10, 0, 0}, radius: 0.1}) {
		t.Error("the frame test is wrong")
	}
	near, far := placedGeometry{radius: 0.5}, placedGeometry{middle: geom.Vec3{0, 3, 0}, radius: 0.5}
	apart := placedGeometry{middle: geom.Vec3{2, 0, 0}, radius: 0.1}
	around := placedGeometry{middle: geom.Vec3{0, -4, 0}, radius: 5}
	if !view.overlaps(near, far) || view.overlaps(near, apart) || !view.overlaps(near, around) {
		t.Error("the overlap test is wrong")
	}
}

// TestGeometryViewRefusesCamerasItCannotModel
//
//	tests: simpleGeometryView
//	behaviour: no camera, two cameras, an odd pose, a bad film or a camera looking straight up give no view
//	added: 2026-12-11
//	anti-test of: TestGeometryViewKeepsWholeSpheresInFrameAndApart
func TestGeometryViewRefusesCamerasItCannotModel(t *testing.T) {
	change := map[string]func(scene map[string]any){
		"no cameras": func(scene map[string]any) { delete(scene, "cameras") },
		"two cameras": func(scene map[string]any) {
			geometryMap(scene, "cameras")["back"] = map[string]any{}
		},
		"extra location": func(scene map[string]any) {
			geometryMap(geometryMap(geometryMap(scene, "cameras"), "front"), "location")["on"] = 1
		},
		"no target": func(scene map[string]any) {
			delete(geometryMap(geometryMap(geometryMap(scene, "cameras"), "front"), "orientation"), "look_at")
		},
		"wide film": func(scene map[string]any) { geometryMap(scene, "film")["wide"] = 200.0 },
		"no width":  func(scene map[string]any) { geometryMap(scene, "film")["width"] = 0.0 },
		"straight up": func(scene map[string]any) {
			geometryMap(geometryMap(geometryMap(scene, "cameras"), "front"), "orientation")["look_at"] =
				[]any{0.0, -4.0, 5.0}
		},
	}
	for name, edit := range change {
		scene := geometrySceneMap(t)
		edit(scene)
		if view := simpleGeometryView(scene); view != nil {
			t.Errorf("%s gave a view", name)
		}
	}
}

// TestPlacementHintNamesTwoFreeSlotsBesideOneSphere
//
//	tests: countedGeometryPlacementHint, geometryView.flank
//	behaviour: adding two balls beside one in an open frame gives the model two checked positions
//	added: 2026-12-11
func TestPlacementHintNamesTwoFreeSlotsBesideOneSphere(t *testing.T) {
	asked := request{words: "add two balls", source: geometryDocument(t, geometryScene)}
	wants(t, countedGeometryPlacementHint(asked), "Placement hint", "two free slots")
}

// TestPlacementHintStaysSilentWhenNothingFits
//
//	tests: countedGeometryPlacementHint, geometryView.flank
//	behaviour: no hint is given for a huge, bad or crowded anchor, or for a source with no camera
//	added: 2026-12-11
//	anti-test of: TestPlacementHintNamesTwoFreeSlotsBesideOneSphere
func TestPlacementHintStaysSilentWhenNothingFits(t *testing.T) {
	for name, source := range map[string]string{
		"huge anchor":    strings.Replace(geometryScene, "radius: 1}", "radius: 3}", 1),
		"bad anchor":     strings.Replace(geometryScene, "radius: 1}", "radius: -1}", 1),
		"two anchors":    strings.Replace(geometryScene, "ball:", "twin: {middle: [3, 0, 0], radius: 1}\n      ball:", 1),
		"no camera":      strings.Replace(geometryScene, "cameras:", "lenses:", 1),
		"no source tree": "name: bare\n",
	} {
		asked := request{words: "add two balls", source: geometryDocument(t, source)}
		if hint := countedGeometryPlacementHint(asked); hint != "" {
			t.Errorf("%s was given %q", name, hint)
		}
	}
}

// TestSketchSourceRefusesBrokenAmbiguousAndUnreadableFiles
//
//	tests: readSketchSource, readSketchFile
//	behaviour: a non-YAML file, a repeated key or a file that will not open is refused; not as root
//	added: 2026-12-11
func TestSketchSourceRefusesBrokenAmbiguousAndUnreadableFiles(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "broken.yaml", "{{ not yaml")
	put(t, folder, "twice.yaml", "scene: 1\nscene: 2\n")
	put(t, folder, "locked.yaml", geometryScene)
	if err := os.Chmod(filepath.Join(folder, "locked.yaml"), 0); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"broken.yaml", "twice.yaml", "locked.yaml"} {
		if _, err := readSketchSource(filepath.Join(folder, name), localSketchBytes); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestSketchSourceTakesAValidSetWithinTheLimit
//
//	tests: readSketchSource, readSketchFile
//	behaviour: a self-contained set within the byte limit is read as the source document
//	added: 2026-12-11
//	anti-test of: TestSketchSourceRefusesBrokenAmbiguousAndUnreadableFiles
func TestSketchSourceTakesAValidSetWithinTheLimit(t *testing.T) {
	path := validSketchSource(t)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := readSketchSource(path, len(raw))
	if err != nil || !bytes.Equal(document.Bytes(), raw) {
		t.Fatalf("document %v, %v", document, err)
	}
}

// TestSketchChangesListsEachPathOrSaysThereAreNone
//
//	tests: showSketchChanges, sketchChanges
//	behaviour: changed paths are listed, an empty list says none, and no source has no changes
//	added: 2026-12-11
func TestSketchChangesListsEachPathOrSaysThereAreNone(t *testing.T) {
	var out bytes.Buffer
	showSketchChanges(&out, nil)
	showSketchChanges(&out, []string{"scene.film.width"})
	wants(t, out.String(), "No structural changes.\n", "Structural changes\n  - scene.film.width\n")
	if changed, err := sketchChanges(nil, "not used"); changed != nil || err != nil {
		t.Fatalf("no source gave %v, %v", changed, err)
	}
	source := geometryDocument(t, geometryScene)
	if changed, err := sketchChanges(source, geometryScene); err != nil || len(changed) != 0 {
		t.Fatalf("same text gave %v, %v", changed, err)
	}
}

// TestSketchFromLocalModelsTakeASourceThatHostedOnesRefuse
//
//	tests: withSketchSource
//	behaviour: a source over the hosted limit is accepted for the local model and refused for a hosted one
//	added: 2026-12-11
//	anti-test of: TestSketchFromHostedLimitIncludesTheSourceAndDescription
func TestSketchFromLocalModelsTakeASourceThatHostedOnesRefuse(t *testing.T) {
	folder := t.TempDir()
	put(t, folder, "big.yaml", string(sets.ClayBall())+"# "+strings.Repeat("x", 30<<10))
	path := filepath.Join(folder, "big.yaml")
	asked, err := withSketchSource(request{words: "Brighter"}, path, rashLocal)
	if err != nil || asked.source == nil {
		t.Fatalf("local gave %v, %v", asked.source, err)
	}
	if _, err := withSketchSource(request{words: "Brighter"}, path, rashOpenAI); err == nil {
		t.Fatal("a hosted model took an oversize source")
	}
}

// TestSketchFromLocalDryRunNamesTheSourceButNoPaidDestination
//
//	tests: previewSketchRequest
//	behaviour: a local dry run names the source set and says nothing of a paid service
//	added: 2026-12-11
//	anti-test of: TestSketchFromPaidNoticeIncludesTheSource
func TestSketchFromLocalDryRunNamesTheSourceButNoPaidDestination(t *testing.T) {
	out, errs, failed := runSketchProvider(t, "", false,
		[]string{"sketch", "--dry-run", "--from", "source.yaml", "Add sunlight"})
	if failed || errs != "" || !strings.Contains(out, "Source set source.yaml") ||
		strings.Contains(out, "Would send") {
		t.Fatalf("failed=%v, stdout=%q, stderr=%q", failed, out, errs)
	}
}

// TestSketchProviderDryRunKeepsLocalModelsPrivate
//
//	tests: previewSketchRequest
//	behaviour: a dry run with the local or mlx provider says nothing about sending the request away
//	added: 2026-12-11
//	anti-test of: TestSketchProviderDryRunNamesPaidDestination
func TestSketchProviderDryRunKeepsLocalModelsPrivate(t *testing.T) {
	for _, provider := range []string{"local", "mlx"} {
		out, errs, failed := runSketchProvider(t, "", false,
			[]string{"sketch", "--dry-run", "--provider", provider, "a lamp"})
		if failed || errs != "" || strings.Contains(out, "Would send") || !strings.Contains(out, "Sketch a lamp") {
			t.Errorf("%s: failed=%v, stdout=%q, stderr=%q", provider, failed, out, errs)
		}
	}
}

// TestSketchProviderDoesNotAdvertiseExternalReachForAssess
//
//	tests: toolFor
//	behaviour: the assess verb's facts line does not claim to reach outside this machine
//	added: 2026-12-11
//	anti-test of: TestSketchProviderAdvertisesExternalReach
func TestSketchProviderDoesNotAdvertiseExternalReachForAssess(t *testing.T) {
	out, errs, failed := runSketchProvider(t, "", false, []string{"--agent-help"})
	if failed || errs != "" {
		t.Fatalf("failed=%v, stderr=%q", failed, errs)
	}
	found := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "facts assess: ") {
			found = true
			if strings.Contains(line, "reaches outside this machine") {
				t.Errorf("assess advertised reach: %s", line)
			}
		}
	}
	if !found {
		t.Fatal("no facts line for assess")
	}
}

// TestSketchChangesRefusesACandidateThatIsNotYAML
//
//	tests: sketchChanges
//	behaviour: a candidate that cannot be read as a set document is an error, not a change list
//	added: 2026-12-11
//	anti-test of: TestSketchChangesListsEachPathOrSaysThereAreNone
func TestSketchChangesRefusesACandidateThatIsNotYAML(t *testing.T) {
	source := geometryDocument(t, geometryScene)
	if changed, err := sketchChanges(source, "{{ not yaml"); err == nil || changed != nil {
		t.Fatalf("got %v, %v", changed, err)
	}
}
