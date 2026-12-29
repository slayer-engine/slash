package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/sets"
	"go.uber.org/mock/gomock"
	"mvdan.cc/sh/v3/interp"
)

// nativeLocalModels configures a planner and a layout model that are never
// contacted, because a test supplies their replies.
const nativeLocalModels = "rash-planner-mode always\nrash-planner-model planner-fixture\n" +
	"rash-planner-endpoint http://127.0.0.1:1\nrash-layout-model layout-fixture\n" +
	"rash-layout-endpoint http://127.0.0.1:1\n"

// nativeRun is a configured checkout with an authored set collection, a
// renders folder, and a shell whose model replies come from a mock.
type nativeRun struct {
	root, collection, renders string
	inside                    *shell
	here                      interp.HandlerContext
	out, notices              *bytes.Buffer
	asker                     *MocknativeAsker
}

// newNativeRun builds the run. An empty config or models text takes the
// ordinary one, and the environment is pointed at the run's own files.
func newNativeRun(t *testing.T, config, models string) *nativeRun {
	t.Helper()
	run := &nativeRun{root: smallCheckout(t), collection: t.TempDir(), renders: t.TempDir(),
		out: &bytes.Buffer{}, notices: &bytes.Buffer{}}
	put(t, run.root, setSchemaFile, string(set.EcosystemV2Schema()))
	clay := string(sets.ClayBall())
	put(t, run.collection, "ragged-mesa.yaml", strings.Replace(clay, "name: clay ball", "name: Ragged Mesa", 1))
	put(t, run.collection, "ragged-mesa.native.yaml", "placement_notes: Place beside the cairn.\nlandmarks: [{name: cairn, east: 2, north: -1, up: 0}]\n")
	if config == "" {
		config = "sets " + run.collection + "\nrenders " + run.renders + "\n"
	}
	if models == "" {
		models = nativeLocalModels
	}
	put(t, run.root, "config", config)
	put(t, run.root, "native-models", models)
	t.Setenv("SLAYER_CONFIG", filepath.Join(run.root, "config"))
	t.Setenv("SLAYER_SETS", run.collection)
	t.Setenv("SLAYER_RENDERS", run.renders)
	t.Setenv("SLAYER_QUEUE", "")
	lookup, _ := manufactoryBeside(t, nil)
	run.asker = NewMocknativeAsker(gomock.NewController(t))
	run.inside = &shell{root: run.root, nativeModelCall: run.asker.Ask, manufactory: lookup}
	run.here = interp.HandlerContext{Dir: run.root, Stdout: run.out, Stderr: run.notices}
	return run
}

// sketch asks for a native sketch of the words from the local provider.
func (run *nativeRun) sketch(ctx context.Context, words string) (bool, error) {
	return run.inside.sketchNativeStudy(ctx, run.here, rashLocal, request{words: words})
}

// nativeBrief is a request that names a constructor and an authored set.
const nativeBrief = "Compose a pebble beside a ragged mesa"

// TestNativeShortlistFallsBackToTheShippedShellWhenNothingMatches
//
//	tests: shortlistNative
//	behaviour: a brief that matches no set is given the shipped clay ball shell as its environment
//	added: 2026-12-11
//	anti-test of: TestNativeDiscoveryRanksUnrelatedKindsAndAuthoredLandmarks
func TestNativeShortlistFallsBackToTheShippedShellWhenNothingMatches(t *testing.T) {
	// A broken implementation that offers only ranked matches passes the
	// discovery test, where a set matched, and offers no set here.
	shell := nativeEvidence{ID: "shipped/clay-ball", Kind: nativeSet, Name: "clay ball", Environment: &nativeEnvironmentFacts{}}
	pebble := nativeEvidence{ID: "constructor/pebble", Kind: nativeConstructor, Name: "pebble"}
	with := shortlistNative("a pebble", []nativeEvidence{pebble, shell})
	without := shortlistNative("a pebble", []nativeEvidence{pebble})
	if !slices.ContainsFunc(with.Evidence, func(card nativeEvidence) bool { return card.ID == shell.ID }) ||
		slices.ContainsFunc(without.Evidence, func(card nativeEvidence) bool { return card.Kind == nativeSet }) {
		t.Fatalf("with %+v, without %+v", with.Evidence, without.Evidence)
	}
}

// TestNativeModelFinalRefusesAnEmptyAnswerAndKeepsAStoppedOne
//
//	tests: nativeFinalText
//	behaviour: a stopped reply gives its content even when reasoning is attached
//	added: 2026-12-11
//	anti-test of: TestNativeModelFinalRejectsTruncationAndUnusedReasoning
func TestNativeModelFinalRefusesAnEmptyAnswerAndKeepsAStoppedOne(t *testing.T) {
	// A broken implementation that refuses any reply with reasoning
	// passes the positive test and fails here.
	wire := `{"choices":[{"finish_reason":"stop","message":{"content":"{\"a\":1}","reasoning_content":"thoughts"}}]}`
	if final, err := nativeFinalText([]byte(wire)); err != nil || final != `{"a":1}` {
		t.Fatalf("got %q, %v", final, err)
	}
	if _, err := nativeFinalText([]byte("not json")); err == nil {
		t.Fatal("a reply that is not JSON was accepted")
	}
}

// TestNativeOllamaChatWithoutASchemaSendsNoFormat
//
//	tests: nativeModelTarget, chatRequest
//	behaviour: an Ollama request with no reply schema carries no format member
//	added: 2026-12-11
//	anti-test of: TestNativeOllamaLayoutSendsSchemaAndCapsOutput
func TestNativeOllamaChatWithoutASchemaSendsNoFormat(t *testing.T) {
	// A broken implementation that always sends a format passes the
	// positive test and fails here.
	target, err := nativeModelTarget("http://127.0.0.1:11434", "layout-fixture", 100)
	if err != nil {
		t.Fatal(err)
	}
	_, raw, err := chatRequest(target, "layout", "fixture")
	if err != nil || strings.Contains(string(raw), `"format":`) {
		t.Fatalf("an unconstrained request carried a format: %s, %v", raw, err)
	}
}

// TestNativeOllamaDoesNotFallBackOnOtherFailures
//
//	tests: checkedNativeReply
//	behaviour: a server error other than declined structured output gets no plain-chat retry
//	added: 2026-12-11
//	anti-test of: TestNativeOllamaFallsBackOnceOnStructuredUnavailable
func TestNativeOllamaDoesNotFallBackOnOtherFailures(t *testing.T) {
	// A broken implementation that retries plain chat after any failure
	// passes the positive test and makes a second call here.
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		if in.URL.Path == "/api/tags" {
			_, _ = out.Write([]byte(`{"models":[{"name":"layout-fixture","model":"layout-fixture","size":42}]}`))
			return
		}
		calls++
		http.Error(out, "broken", http.StatusInternalServerError)
	}))
	defer server.Close()
	target, err := nativeModelTarget(server.URL+"/api", "layout-fixture", 100)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"seal"}
	target.replySchema = nativeLayoutFormat(names)
	used := false
	_, _, err = checkedNativeReply(t.Context(), target, "layout", nil, &used, &nativeReplyCapability{},
		nativeLayoutExample(names), askNativeModel, func(string) error { return nil })
	if err == nil || calls != 1 {
		t.Fatalf("calls %d, error %v", calls, err)
	}
}

// TestAutoNativePlanningAcceptsAnEvidencedComposition
//
//	tests: nativeShortlist.canPlan
//	behaviour: a high-load brief with a matched clause and an offered set may be planned
//	added: 2026-12-11
//	anti-test of: TestAutoNativePlanningRequiresGroundedSubjectsAndWorld
func TestAutoNativePlanningAcceptsAnEvidencedComposition(t *testing.T) {
	// A broken implementation that never plans passes the positive
	// test and fails here.
	list := nativeShortlist{Load: nativeLoad{High: true, MatchedClauses: 2}, Evidence: []nativeEvidence{{Kind: nativeSet}}}
	if !list.canPlan() {
		t.Fatal("an evidenced composition was left to ordinary authoring")
	}
}

// TestNativeSketchRefusesUnusableConfigurationAndBriefs
//
//	tests: shell.sketchNativeStudy
//	behaviour: bad config, bad mode, long or unmatched briefs, failed discovery and no planner each refuse
//	added: 2026-12-11
func TestNativeSketchRefusesUnusableConfigurationAndBriefs(t *testing.T) {
	auto := "rash-planner-mode auto\nrash-planner-model planner-fixture\n"
	for name, try := range map[string]struct{ config, models, words string }{
		"bad config":         {config: "bogus 1\n", models: nativeLocalModels, words: nativeBrief},
		"bad native models":  {models: "bogus 1\n", words: nativeBrief},
		"bad mode":           {models: "rash-planner-mode sometimes\n", words: nativeBrief},
		"brief too long":     {models: nativeLocalModels, words: strings.Repeat("a pebble ", nativeBriefLimit)},
		"nothing matches":    {models: nativeLocalModels, words: "qqqq zzzz"},
		"auto with no model": {models: auto, words: nativeBrief},
	} {
		run := newNativeRun(t, try.config, try.models)
		used, err := run.sketch(t.Context(), try.words)
		if !used || err == nil {
			t.Errorf("%s: used=%t err=%v", name, used, err)
		}
	}
	run := newNativeRun(t, "", "")
	if used, err := run.sketch(cancelledContext(t), nativeBrief); !used || !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled discovery: used=%t err=%v", used, err)
	}
}

// TestNativeSketchLeavesRequestsAloneWhenPlanningIsOff
//
//	tests: shell.sketchNativeStudy
//	behaviour: with the planner mode off the request goes on to ordinary authoring unchanged
//	added: 2026-12-11
//	anti-test of: TestNativeSketchRefusesUnusableConfigurationAndBriefs
func TestNativeSketchLeavesRequestsAloneWhenPlanningIsOff(t *testing.T) {
	// A broken implementation that claims every request passes the
	// positive test, where each refuses, and fails here.
	run := newNativeRun(t, "", "rash-planner-mode off\n")
	if used, err := run.sketch(t.Context(), nativeBrief); used || err != nil {
		t.Fatalf("used=%t err=%v", used, err)
	}
}

// TestNativeSketchReportsAProbeThatEndsWithTheRequest
//
//	tests: shell.sketchNativeStudy
//	behaviour: an Ollama probe that outlives its request returns the request's own error
//	added: 2026-12-11
func TestNativeSketchReportsAProbeThatEndsWithTheRequest(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, _ *http.Request) {
		stop()
		http.Error(out, "gone", http.StatusInternalServerError)
	}))
	defer server.Close()
	run := newNativeRun(t, "", "rash-planner-mode auto\nrash-planner-model planner-fixture\nrash-planner-endpoint "+server.URL+"/api\n")
	if used, err := run.sketch(ctx, nativeBrief); !used || !errors.Is(err, context.Canceled) {
		t.Fatalf("used=%t err=%v", used, err)
	}
}

// TestNativeSketchContinuesLocallyWhenThePlannerIsOffline
//
//	tests: shell.sketchNativeStudy
//	behaviour: an optional planner that does not answer is noted and the request goes on to local authoring
//	added: 2026-12-11
//	anti-test of: TestNativeSketchReportsAProbeThatEndsWithTheRequest
func TestNativeSketchContinuesLocallyWhenThePlannerIsOffline(t *testing.T) {
	// A broken implementation that returns the request's own error for
	// every failed probe passes the positive test, where the request
	// ended, and stops the artist here.
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	run := newNativeRun(t, "", "rash-planner-mode auto\nrash-planner-model fixture\nrash-planner-endpoint "+gone.URL+"\n")
	used, err := run.sketch(t.Context(), nativeBrief)
	if used || err != nil || !strings.Contains(run.notices.String(), "Continuing with local scene authoring") {
		t.Fatalf("used=%t err=%v notices=%s", used, err, run.notices)
	}
}

// TestNativeSketchGoesOnToPlanningWhenTheProbeSucceeds
//
//	tests: shell.sketchNativeStudy, shell.prepareNativeSketch
//	behaviour: an advertised planner is asked, and its refusal is reported with a saved diagnostic
//	added: 2026-12-11
//	anti-test of: TestNativeSketchKeepsThePlannerErrorWhenTheDiagnosticCannotBeSaved
func TestNativeSketchGoesOnToPlanningWhenTheProbeSucceeds(t *testing.T) {
	// A broken implementation that returns only the save failure passes
	// the positive test, where saving fails, and loses the diagnostic here.
	server := modelServer(t, "")
	run := newNativeRun(t, "", "rash-planner-mode auto\nrash-planner-model fixture\nrash-planner-endpoint "+server.URL+"\n")
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Return(`{"environment":"nowhere","camera":"","placements":[],"unresolved":[]}`, nil).AnyTimes()
	used, err := run.sketch(t.Context(), nativeBrief)
	if !used || err == nil || !strings.Contains(err.Error(), "native planning") ||
		!strings.Contains(run.notices.String(), "Native plan diagnostic") {
		t.Fatalf("used=%t err=%v notices=%s", used, err, run.notices)
	}
	found, globErr := filepath.Glob(filepath.Join(run.renders, "native-attempts", "*", "native-attempt.json"))
	if globErr != nil || len(found) != 1 {
		t.Fatalf("the diagnostic was not saved: %v %v", found, globErr)
	}
}

// TestNativeSketchKeepsThePlannerErrorWhenTheDiagnosticCannotBeSaved
//
//	tests: shell.prepareNativeSketch
//	behaviour: an unsavable diagnostic is joined to the planner's error, which is not lost
//	added: 2026-12-11
func TestNativeSketchKeepsThePlannerErrorWhenTheDiagnosticCannotBeSaved(t *testing.T) {
	run := newNativeRun(t, "", "")
	t.Setenv("SLAYER_RENDERS", "relative-renders")
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return("", errors.New("offline"))
	_, err := run.sketch(t.Context(), nativeBrief)
	if err == nil || !strings.Contains(err.Error(), "native planning") || !strings.Contains(err.Error(), "record the native refusal") {
		t.Fatalf("lost one of the errors: %v", err)
	}
}

// TestNativePreparationRefusesWhatItCannotPlanFrom
//
//	tests: shell.prepareNativeSketch
//	behaviour: no planner, no schema and no usable environment each stop the plan before a model is asked
//	added: 2026-12-11
func TestNativePreparationRefusesWhatItCannotPlanFrom(t *testing.T) {
	run := newNativeRun(t, "", "")
	asset := []nativeEvidence{{ID: "constructor/pebble", Kind: nativeConstructor, Name: "pebble"}}
	planner := slayerconfig.Settings{RashPlannerEndpoint: "http://127.0.0.1:1", RashPlannerModel: "planner-fixture", Renders: run.renders}
	bare := &shell{root: t.TempDir()}
	for name, try := range map[string]func() error{
		"no planner": func() error {
			return run.inside.prepareNativeSketch(t.Context(), run.here, slayerconfig.Settings{}, "always", nativeBrief, nativeShortlist{})
		},
		"no schema": func() error {
			return bare.prepareNativeSketch(t.Context(), run.here, planner, "always", nativeBrief, nativeShortlist{})
		},
		"no environment": func() error {
			return run.inside.prepareNativeSketch(t.Context(), run.here, planner, "always", nativeBrief, nativeShortlist{Evidence: asset})
		},
		"no environment of the needed kind": func() error {
			list := nativeShortlist{Evidence: asset, Environment: nativeEnvironmentNeed{OpenWater: true}}
			return run.inside.prepareNativeSketch(t.Context(), run.here, planner, "always", nativeBrief, list)
		},
	} {
		if err := try(); err == nil {
			t.Errorf("%s: planned anyway", name)
		}
	}
}

// TestNativePreparationAsksThePlannerOnceItHasWhatItNeeds
//
//	tests: shell.prepareNativeSketch
//	behaviour: with a planner, a schema and a set offered, the planner is asked and its error is returned
//	added: 2026-12-11
//	anti-test of: TestNativePreparationRefusesWhatItCannotPlanFrom
func TestNativePreparationAsksThePlannerOnceItHasWhatItNeeds(t *testing.T) {
	// A broken implementation that refuses every preparation passes the
	// positive test and never asks the planner here.
	run := newNativeRun(t, "", "")
	planner := slayerconfig.Settings{RashPlannerEndpoint: "http://127.0.0.1:1", RashPlannerModel: "planner-fixture", Renders: run.renders}
	run.asker.EXPECT().Ask(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return("", errors.New("stop here"))
	list := nativeShortlist{Evidence: []nativeEvidence{{ID: "set", Kind: nativeSet}}}
	err := run.inside.prepareNativeSketch(t.Context(), run.here, planner, "always", nativeBrief, list)
	if err == nil || !strings.Contains(err.Error(), "stop here") {
		t.Fatalf("the planner was not asked: %v", err)
	}
}

// TestNativeModelAskRefusesWhatItCannotSendOrTrust
//
//	tests: askNativeModel
//	behaviour: an unmarshalable or oversized prompt, a dead server and an oversized reply each refuse
//	added: 2026-12-11
func TestNativeModelAskRefusesWhatItCannotSendOrTrust(t *testing.T) {
	server := modelServer(t, "ok")
	live := rashTarget{endpoint: server.URL, model: "fixture", outputTokens: 100}
	if _, err := askNativeModel(t.Context(), live, "i", make(chan int)); err == nil {
		t.Error("a prompt that cannot be marshalled was sent")
	}
	if _, err := askNativeModel(t.Context(), live, "i", strings.Repeat("x", cloudRequestBytes+1)); err == nil ||
		!strings.Contains(err.Error(), "exceeds") {
		t.Errorf("an oversized prompt was sent: %v", err)
	}
	if _, err := askNativeModel(t.Context(), rashTarget{endpoint: "http://127.0.0.1:1", model: "fixture"}, "i", "p"); err == nil {
		t.Error("a dead server was asked")
	}
	long := modelServer(t, strings.Repeat("a", nativeReplyLimit+100))
	reply, err := askNativeModel(t.Context(), rashTarget{endpoint: long.URL, model: "fixture", outputTokens: 100}, "i", "p")
	if err == nil || len(reply) > nativeReplyLimit {
		t.Errorf("an oversized reply was accepted: %d bytes, %v", len(reply), err)
	}
}

// TestNativeModelAskReturnsAReplyWithinTheLimits
//
//	tests: askNativeModel
//	behaviour: a small prompt to a server that advertises the model gets the reply
//	added: 2026-12-11
//	anti-test of: TestNativeModelAskRefusesWhatItCannotSendOrTrust
func TestNativeModelAskReturnsAReplyWithinTheLimits(t *testing.T) {
	// A broken implementation that refuses every ask passes the
	// positive test and fails here.
	server := modelServer(t, "ok")
	reply, err := askNativeModel(t.Context(), rashTarget{endpoint: server.URL, model: "fixture", outputTokens: 100}, "i", "p")
	if err != nil || reply != "ok" {
		t.Fatalf("reply %q, error %v", reply, err)
	}
}

// TestNativeRefusalRecordRefusesWhatItCannotWrite
//
//	tests: saveNativeRefusal
//	behaviour: a relative, blocked, unwritable or unmarshalable record is refused
//	added: 2026-12-11
func TestNativeRefusalRecordRefusesWhatItCannotWrite(t *testing.T) {
	receipt := nativeSketchReceipt{Brief: "b"}
	if _, err := saveNativeRefusal("relative", receipt, errors.New("why")); err == nil {
		t.Error("a relative renders path was used")
	}
	file := t.TempDir()
	put(t, file, "plain", "a file")
	if _, err := saveNativeRefusal(filepath.Join(file, "plain", "below"), receipt, errors.New("why")); err == nil {
		t.Error("a path below a file was used")
	}
	shut := t.TempDir()
	if err := os.Mkdir(filepath.Join(shut, "native-attempts"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(shut, "native-attempts"), 0o700) })
	if _, err := saveNativeRefusal(shut, receipt, errors.New("why")); err == nil {
		t.Error("an unwritable attempts folder was used")
	}
	receipt.Requests = []json.RawMessage{json.RawMessage("{")}
	if _, err := saveNativeRefusal(t.TempDir(), receipt, errors.New("why")); err == nil {
		t.Error("an invalid request body was marshalled")
	}
}

// TestNativeRefusalRecordKeepsTheReceiptAndTheProblem
//
//	tests: saveNativeRefusal
//	behaviour: a writable absolute renders path gets a record naming the brief and the problem
//	added: 2026-12-11
//	anti-test of: TestNativeRefusalRecordRefusesWhatItCannotWrite
func TestNativeRefusalRecordKeepsTheReceiptAndTheProblem(t *testing.T) {
	// A broken implementation that refuses every record passes the
	// positive test and fails here.
	path, err := saveNativeRefusal(t.TempDir(), nativeSketchReceipt{Brief: "a pebble"}, errors.New("why not"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "a pebble") || !strings.Contains(string(raw), "why not") {
		t.Fatalf("record %s, %v", raw, err)
	}
}

// savedSketch is what saveNativeSketch needs for the harbor environment.
func savedSketch(t *testing.T) (*nativeSketchReceipt, string) {
	t.Helper()
	harbor, _ := nativeHarbor(t)
	return &nativeSketchReceipt{Plan: nativePlan{Environment: "harbor"}, Evidence: []nativeEvidence{harbor}},
		filepath.Dir(filepath.Dir(harbor.Source))
}

// TestNativeSaveRefusesWhatCannotBeSavedWhole
//
//	tests: saveNativeSketch
//	behaviour: bad renders, a missing environment, a bad registry, a bad receipt and a lost output refuse
//	added: 2026-12-11
func TestNativeSaveRefusesWhatCannotBeSavedWhole(t *testing.T) {
	draw := rashSession{out: io.Discard, drawer: mocks.NewMockDrawer(gomock.NewController(t))}
	file := t.TempDir()
	put(t, file, "plain", "a file")
	receipt, collection := savedSketch(t)
	if err := saveNativeSketch(t.Context(), draw, "relative", io.Discard, receipt, "", collection); err == nil {
		t.Error("a relative renders path was used")
	}
	if err := saveNativeSketch(t.Context(), draw, filepath.Join(file, "plain"), io.Discard, receipt, "", collection); err == nil {
		t.Error("a path below a file was used")
	}
	renders := t.TempDir()
	missing := *receipt
	missing.Plan.Environment = "nowhere"
	if err := saveNativeSketch(t.Context(), draw, renders, io.Discard, &missing, "", collection); err == nil {
		t.Error("an environment outside the catalog was saved")
	}
	left, err := filepath.Glob(filepath.Join(renders, stillsName, "*"))
	if err != nil || len(left) != 0 {
		t.Errorf("a refused sketch left %v behind: %v", left, err)
	}
	shut, blocked := savedSketch(t)
	if err := os.Mkdir(filepath.Join(blocked, nativeRegistryFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := saveNativeSketch(t.Context(), draw, t.TempDir(), io.Discard, shut, "", blocked); err == nil {
		t.Error("a registry folder was carried")
	}
	invalid := *receipt
	invalid.Requests = []json.RawMessage{json.RawMessage("{")}
	if err := saveNativeSketch(t.Context(), draw, t.TempDir(), io.Discard, &invalid, "", collection); err == nil {
		t.Error("an invalid receipt was written")
	}
	closed, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	if err := saveNativeSketch(t.Context(), draw, t.TempDir(), writer, receipt, "", collection); err == nil {
		t.Error("a lost output was ignored")
	}
}

// TestNativeSaveWritesTheSceneTheReceiptAndTheFolderName
//
//	tests: saveNativeSketch
//	behaviour: a good plan is saved with its receipt, printed by name, and handed to the drawer
//	added: 2026-12-11
//	anti-test of: TestNativeSaveRefusesWhatCannotBeSavedWhole
func TestNativeSaveWritesTheSceneTheReceiptAndTheFolderName(t *testing.T) {
	// A broken implementation that refuses every save passes the
	// positive test and fails here.
	drawer := mocks.NewMockDrawer(gomock.NewController(t))
	drawer.EXPECT().Draw(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
	var notices, out bytes.Buffer
	receipt, collection := savedSketch(t)
	renders := t.TempDir()
	if err := saveNativeSketch(t.Context(), rashSession{out: &notices, drawer: drawer}, renders, &out, receipt, "", collection); err != nil {
		t.Fatal(err)
	}
	name := strings.TrimSpace(out.String())
	if _, err := os.Stat(filepath.Join(filepath.Dir(name), nativeReceiptFile)); err != nil || receipt.SceneHash == "" {
		t.Fatalf("receipt missing: %v", err)
	}
}

// TestNativeNewBriefIgnoresEditsAndNonRequests
//
//	tests: nativeNewBrief
//	behaviour: a line with no building verb and a request to change the active scene are not new briefs
//	added: 2026-12-11
func TestNativeNewBriefIgnoresEditsAndNonRequests(t *testing.T) {
	for _, line := range []string{"hello there", "make the sky bluer", "please make this scene brighter"} {
		if nativeNewBrief(line) {
			t.Errorf("%q was taken as a new brief", line)
		}
	}
}

// TestNativeNewBriefRecognizesAnExplicitNewSubject
//
//	tests: nativeNewBrief
//	behaviour: building verbs followed by a new subject, or compose, stage and sketch, are new briefs
//	added: 2026-12-11
//	anti-test of: TestNativeNewBriefIgnoresEditsAndNonRequests
func TestNativeNewBriefRecognizesAnExplicitNewSubject(t *testing.T) {
	// A broken implementation that never recognizes a new brief
	// passes the positive test and fails here.
	for _, line := range []string{"make a pebble beside a mesa", "compose pebbles", "sketch rocks"} {
		if !nativeNewBrief(line) {
			t.Errorf("%q was not taken as a new brief", line)
		}
	}
}
