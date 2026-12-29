package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/sets"
	"mvdan.cc/sh/v3/interp"
)

// TestNativeDiscoveryRanksUnrelatedKindsAndAuthoredLandmarks
//
//	tests: discoverNativeEvidence, shortlistNative, nativePromptEvidence
//	behaviour: a brief names real constructors and an authored set whose landmarks reach the prompt
//	added: 2026-12-09
func TestNativeDiscoveryRanksUnrelatedKindsAndAuthoredLandmarks(t *testing.T) {
	project, collection := t.TempDir(), t.TempDir()
	lookup, _ := manufactoryBeside(t, nil)
	put(t, collection, "bad.yaml", "unrelated: true\n")
	clay := string(sets.ClayBall())
	put(t, collection, "stone/ragged-mesa.yaml", strings.Replace(clay, "name: clay ball", "name: Ragged Mesa", 1))
	put(t, collection, "stone/ragged-mesa.native.yaml", "summary: Dry canyon rim\ntags: [sandstone, cliff]\nplacement_notes: Place subjects near the cairn.\nlandmarks: [{name: cairn, east: 2, north: -1, up: 0}]\n")
	cards, err := discoverNativeEvidence(t.Context(), project, lookup, collection)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]nativeEvidence{}
	for _, card := range cards {
		found[card.ID] = card
	}
	for _, name := range manufacture.KindNames() {
		if found["constructor/"+name].Kind != nativeConstructor {
			t.Errorf("native constructor %q absent from the index", name)
		}
	}
	mesa := found["authored/stone/ragged-mesa"]
	if mesa.Kind != nativeSet || !slices.Equal(mesa.Cameras, []string{"front"}) ||
		len(mesa.Landmarks) != 1 || mesa.Landmarks[0].East != 2 || found["authored/bad"].ID != "" {
		t.Fatalf("wrong authored catalog evidence: %+v", mesa)
	}
	named := shortlistNative("Compose a pebble beside a ragged mesa", cards)
	if !named.Load.High || !slices.Equal(nativeEvidenceTypes(named.Evidence), []string{"constructor", "set"}) {
		t.Fatalf("multi-domain selection %+v", named.Load)
	}
	prompt := nativePromptEvidence([]nativeEvidence{found["constructor/pebble"], mesa}, true)
	if !strings.Contains(prompt[0].Example, "kind: pebble") || prompt[1].PlacementNotes == "" {
		t.Fatal("shortlist lacks a real constructor example or authored notes")
	}
	if simple := shortlistNative("sketch a pebble", cards); simple.Load.High {
		t.Fatalf("single object was treated as high load: %+v", simple.Load)
	}
}

// TestNativeSketchChoosesThenLaysOutUsingTwoBoundedLocalModels
//
//	tests: shell.sketchNativeStudy, shell.prepareNativeSketch, layoutNativeGroups, saveNativeSketch
//	behaviour: a planner picks the subjects and a layout model places them in groups into a saved set
//	added: 2026-12-09
func TestNativeSketchChoosesThenLaysOutUsingTwoBoundedLocalModels(t *testing.T) {
	root, collection, renders := smallCheckout(t), t.TempDir(), t.TempDir()
	put(t, root, setSchemaFile, string(set.EcosystemV2Schema()))
	clay := string(sets.ClayBall())
	put(t, collection, "ragged-mesa.yaml", strings.Replace(clay, "name: clay ball", "name: Ragged Mesa", 1))
	put(t, collection, "ragged-mesa.native.yaml", "placement_notes: Place beside the cairn.\nlandmarks: [{name: cairn, east: 2, north: -1, up: 0}]\n")
	put(t, root, "config", "sets "+collection+"\nrenders "+renders+"\n")
	var calls []string
	failSecondGroup := false
	lock := sync.Mutex{}
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		switch in.URL.Path {
		case "/v1/models":
			fmt.Fprint(out, `{"data":[{"id":"planner-fixture"},{"id":"layout-fixture"}]}`)
		case "/v1/chat/completions":
			var body struct {
				Model    string    `json:"model"`
				Messages []message `json:"messages"`
				Maximum  int       `json:"max_tokens"`
				Format   struct {
					Type string         `json:"type"`
					JSON map[string]any `json:"json_schema"`
				} `json:"response_format"`
				Template map[string]bool `json:"chat_template_kwargs"`
			}
			if err := json.NewDecoder(in.Body).Decode(&body); err != nil || len(body.Messages) != 2 {
				t.Errorf("invalid model request: %v", err)
				out.WriteHeader(http.StatusBadRequest)
				return
			}
			lock.Lock()
			calls = append(calls, body.Model)
			failGroup := failSecondGroup
			lock.Unlock()
			context := body.Messages[1].Content
			if body.Format.Type != "json_schema" || body.Format.JSON["schema"] == nil ||
				body.Template["enable_thinking"] {
				t.Error("bounded local transport omitted its structured no-thinking policy")
			}
			if strings.Contains(context, collection) || in.Header.Get("Authorization") != "" {
				t.Error("local context included a source path or authorization")
			}
			switch body.Model {
			case "planner-fixture":
				if body.Maximum != nativePlannerMaxTokens || !strings.Contains(context, "constructor/pebble") ||
					!strings.Contains(context, "native_placement_schema") {
					t.Errorf("planner lacked bounded native advice: %s", context)
				}
				reply := `{"environment":"authored/ragged-mesa","camera":"front","placements":[{"asset":"constructor/pebble","name":"west","seed":9},{"asset":"constructor/pebble","name":"middle"},{"asset":"constructor/pebble","name":"east"},{"asset":"constructor/pebble","name":"near"},{"asset":"constructor/pebble","name":"far"}],"unresolved":[]}`
				fmt.Fprintf(out, `{"choices":[{"message":{"content":%q}}]}`, reply)
			case "layout-fixture":
				if body.Maximum != nativeLayoutMaxTokens || !strings.Contains(context, "cairn") || !strings.Contains(context, "ragged-mesa") {
					t.Errorf("layout lacked selected shot context: %s", context)
				}
				reply := `{"placements":[{"name":"near","east":11,"north":-1,"up":0,"heading":35},{"name":"east","east":8,"north":-1,"up":0,"heading":35},{"name":"middle","east":5,"north":-1,"up":0,"heading":35},{"name":"west","east":2,"north":-1,"up":0,"heading":35}]}`
				if strings.Contains(context, `"prior":[`) {
					if !strings.Contains(context, `"name":"west","east":2`) {
						t.Errorf("the second group lacked the first group's anchor: %s", context)
					}
					reply = `{"placements":[{"name":"far","east":14,"north":-1,"up":0,"heading":35}]}`
					if failGroup {
						reply = `{"placements":[{"name":"west","east":14,"north":-1,"up":0,"heading":35}]}`
					}
				}
				fmt.Fprintf(out, `{"choices":[{"message":{"content":%q}}]}`, reply)
			default:
				t.Errorf("unexpected model %q", body.Model)
				out.WriteHeader(http.StatusBadRequest)
			}
		default:
			out.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	put(t, root, "native-models", "rash-planner-mode auto\nrash-planner-model planner-fixture\nrash-planner-endpoint "+server.URL+
		"\nrash-layout-model layout-fixture\nrash-layout-endpoint "+server.URL+"\n")
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "config"))
	t.Setenv("SLAYER_SETS", collection)
	t.Setenv("SLAYER_RENDERS", renders)
	t.Setenv("SLAYER_QUEUE", "")
	var out, notices bytes.Buffer
	destination := interp.HandlerContext{Dir: root, Stdout: &out, Stderr: &notices}
	lookup, _ := manufactoryBeside(t, nil)
	inside := &shell{root: root, nativeModelCall: askNativeModel, manufactory: lookup}
	for _, bypass := range []struct {
		provider rashProvider
		asked    request
	}{
		{rashLocal, request{words: "sketch a pebble"}},
		{rashOpenAI, request{words: "Compose a pebble beside a ragged mesa"}},
		{rashLocal, request{words: "Compose a pebble beside a ragged mesa", given: map[string]any{"kind": "pebble"}}},
	} {
		if used, err := inside.sketchNativeStudy(t.Context(), destination, bypass.provider, bypass.asked); used || err != nil {
			t.Fatalf("overrode an existing route: %+v, %v", bypass, err)
		}
	}
	used, err := inside.sketchNativeStudy(t.Context(), destination, rashLocal, request{words: "Compose a pebble beside a ragged mesa"})
	if err != nil || !used {
		t.Fatalf("native route failed: %v (%s)", err, &notices)
	}
	lock.Lock()
	order := slices.Clone(calls)
	lock.Unlock()
	if !slices.Equal(order, []string{"planner-fixture", "layout-fixture", "layout-fixture"}) {
		t.Fatalf("model calls were %v", order)
	}
	path := strings.TrimSpace(out.String())
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), nativeReceiptFile))
	if err != nil {
		t.Fatal(err)
	}
	var receipt nativeSketchReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil || len(receipt.Plan.Placements) != 5 ||
		receipt.Plan.Placements[0].East != 2 || receipt.Plan.Placements[0].Seed != 9 ||
		receipt.Plan.Placements[4].Name != "far" || receipt.Plan.Placements[4].East != 14 ||
		len(receipt.LayoutJobs) != 2 || len(receipt.Requests) != 3 || receipt.SceneHash == "" {
		t.Fatalf("bad native render receipt %s, error %v", raw, err)
	}
	var first struct {
		Messages []message `json:"messages"`
	}
	if err := json.Unmarshal(receipt.Requests[0], &first); err != nil || len(first.Messages) != 2 ||
		first.Messages[0].Content != nativePlanInstructions || !strings.Contains(first.Messages[1].Content, "Compose a pebble beside a ragged mesa") {
		t.Fatalf("the receipt lost the first model prompt: %+v, %v", first.Messages, err)
	}
	lock.Lock()
	failSecondGroup = true
	lock.Unlock()
	out.Reset()
	used, err = inside.sketchNativeStudy(t.Context(), destination, rashLocal, request{words: "Compose a pebble beside a ragged mesa"})
	folders, listErr := os.ReadDir(filepath.Join(renders, stillsName))
	if !used || err == nil || !strings.Contains(err.Error(), "group 2") || out.Len() != 0 ||
		listErr != nil || len(folders) != 1 {
		t.Fatalf("failed group published a sketch: %v, %s, %v", err, &out, listErr)
	}
	lock.Lock()
	callCount := len(calls)
	lock.Unlock()
	if callCount != 7 {
		t.Fatalf("expected one repair across the failed sketch, got %d total calls", callCount)
	}
	refusals, err := filepath.Glob(filepath.Join(renders, "native-attempts", "*", "native-attempt.json"))
	if err != nil || len(refusals) != 1 {
		t.Fatalf("missing failure receipt: %v, %v", refusals, err)
	}
	raw, err = os.ReadFile(refusals[0])
	if err != nil || json.Unmarshal(raw, &receipt) != nil || len(receipt.LayoutJobs) != 2 ||
		len(receipt.LayoutJobs[1].Rejected) != 2 || !strings.Contains(receipt.LayoutJobs[1].Reply, "west") {
		t.Fatalf("did not retain the failing group replies: %s, %v", raw, err)
	}
	server.Close()
	used, err = inside.sketchNativeStudy(t.Context(), destination, rashLocal, request{words: "Compose a pebble beside a ragged mesa"})
	if used || err != nil || !strings.Contains(notices.String(), "Continuing with local scene authoring") {
		t.Fatalf("offline optional planner stopped the artist: used=%t err=%v", used, err)
	}
}

// TestNativeSelectionAndLayoutRefuseInventedCriteria
//
//	tests: readNativeSelection, applyNativeLayout
//	behaviour: an unsupported feature, camera, asset or option, and a renamed layout, are all refused
//	added: 2026-12-09
//	anti-test of: TestNativeSketchChoosesThenLaysOutUsingTwoBoundedLocalModels
func TestNativeSelectionAndLayoutRefuseInventedCriteria(t *testing.T) {
	// A broken implementation that accepts any model reply passes the
	// sketch test, whose replies are all valid, and fails here.
	cards := []nativeEvidence{
		{ID: "islet", Kind: nativeSet, Cameras: []string{"front"}},
		{ID: "pebble", Kind: nativeConstructor, Name: "pebble"},
	}
	for _, reply := range []string{
		`{"environment":"islet","placements":[],"unresolved":["requested oak species"]}`,
		`{"environment":"islet","camera":"nonexistent","placements":[]}`,
		`{"environment":"islet","placements":[{"asset":"unknown","name":"rock"}]}`,
		`{"environment":"islet","placements":[{"asset":"pebble","name":"rock","options":{"file":"other.yaml"}}]}`,
	} {
		if _, _, err := readNativeSelection(reply, cards); err == nil {
			t.Fatalf("accepted unsupported selection %s", reply)
		}
	}
	double := `{"environment":"islet","placements":[{"asset":"pebble","name":"west"},{"asset":"pebble","name":"east"}]}`
	plan, chosen, err := readNativeSelection(double, cards)
	if err != nil || len(chosen) != 2 {
		t.Fatalf("could not reuse one native constructor: %v", err)
	}
	bad := `{"placements":[{"name":"west","east":1,"north":0,"up":0,"heading":0},{"name":"west","east":1,"north":0,"up":0,"heading":0}]}`
	if _, err := applyNativeLayout(bad, plan); err == nil {
		t.Fatal("layout replaced a selected name with a duplicate")
	}
}

// TestNativeModelFinalRejectsTruncationAndUnusedReasoning
//
//	tests: nativeFinalText
//	behaviour: a length stop and a reply of reasoning only are refused with a finish reason
//	added: 2026-12-09
func TestNativeModelFinalRejectsTruncationAndUnusedReasoning(t *testing.T) {
	for _, wire := range []string{
		`{"choices":[{"finish_reason":"length","message":{"content":"{\"environment\":"}}]}`,
		`{"choices":[{"finish_reason":"stop","message":{"reasoning_content":"thoughts only"}}]}`,
	} {
		if _, err := nativeFinalText([]byte(wire)); err == nil || !strings.Contains(err.Error(), "finish reason") {
			t.Fatalf("expected a bounded finish-reason error: %v", err)
		}
	}
	if final, err := nativeFinalText([]byte(`{"message":{"content":"{}"},"done_reason":"stop"}`)); err != nil || final != "{}" {
		t.Fatalf("got %q, %v", final, err)
	}
}

// TestNativeOllamaLayoutSendsSchemaAndCapsOutput
//
//	tests: nativeModelTarget, nativeLayoutFormat, chatRequest
//	behaviour: an Ollama layout request carries the name enum, the token cap and no thinking
//	added: 2026-12-09
func TestNativeOllamaLayoutSendsSchemaAndCapsOutput(t *testing.T) {
	target, err := nativeModelTarget("http://127.0.0.1:11434", "layout-fixture", 100)
	if err != nil {
		t.Fatal(err)
	}
	target.replySchema = nativeLayoutFormat([]string{"one", "two"})
	_, raw, err := chatRequest(target, "layout", "fixture")
	wants(t, string(raw), `"format":`, `"enum":["one","two"]`, `"num_predict":100`, `"think":false`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestNativeOllamaFallsBackOnceOnStructuredUnavailable
//
//	tests: checkedNativeReply, nativeLayoutExample
//	behaviour: a server that refuses structured output is asked once more in plain chat, keeping the repair
//	added: 2026-12-09
func TestNativeOllamaFallsBackOnceOnStructuredUnavailable(t *testing.T) {
	var structured, ordinary atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		if in.URL.Path == "/api/tags" {
			fmt.Fprint(out, `{"models":[{"name":"layout-fixture","model":"layout-fixture","size":42}]}`)
			return
		}
		var body struct {
			Format   json.RawMessage `json:"format"`
			Messages []message       `json:"messages"`
		}
		if in.URL.Path != "/api/chat" || json.NewDecoder(in.Body).Decode(&body) != nil || len(body.Messages) != 2 {
			out.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(body.Format) != 0 {
			structured.Add(1)
			http.Error(out, "private upstream error detail to suppress", http.StatusNotImplemented)
			return
		}
		ordinary.Add(1)
		if !strings.Contains(body.Messages[1].Content, "json_example_with_exact_group_names") ||
			!strings.Contains(body.Messages[1].Content, `"seal":{"east":0,"heading":0,"north":0,"up":0}`) {
			t.Errorf("missing exact keyed example %s", body.Messages[1].Content)
		}
		reply := `{"placements":{"seal":{"east":3,"north":2,"up":0,"heading":45}}}`
		fmt.Fprintf(out, `{"message":{"content":%q},"done_reason":"stop"}`, reply)
	}))
	defer server.Close()
	target, err := nativeModelTarget(server.URL+"/api", "layout-fixture", 100)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"seal"}
	target.replySchema = nativeLayoutFormat(names)
	var capability nativeReplyCapability
	repairUsed := false
	original := nativePlan{Placements: []nativePlacement{{Name: "seal", Asset: "constructor/seal"}}}
	for call := range 2 {
		_, rejected, err := checkedNativeReply(t.Context(), target, "layout", nil, &repairUsed, &capability, nativeLayoutExample(names), askNativeModel, func(reply string) error {
			plan, err := applyNativeLayout(reply, original)
			if err == nil && (plan.Placements[0].East != 3 || plan.Placements[0].Asset != "constructor/seal") {
				t.Fatal("keyed coordinates changed the chosen asset")
			}
			return err
		})
		if err != nil || repairUsed || capability.accepted != "ollama-chat" {
			t.Fatalf("ordinary fallback failed or spent the repair budget: %s, %v", capability.accepted, err)
		}
		if (call == 0 && (len(rejected) != 1 || strings.Contains(rejected[0].Problem, "private upstream"))) ||
			(call == 1 && len(rejected) != 0) {
			t.Fatalf("wrong fallback diagnostics %+v", rejected)
		}
	}
	if structured.Load() != 1 || ordinary.Load() != 2 {
		t.Fatalf("unexpected Ollama calls %d structured, %d ordinary", structured.Load(), ordinary.Load())
	}
}

// TestAutoNativePlanningRequiresGroundedSubjectsAndWorld
//
//	tests: nativeShortlist.canPlan
//	behaviour: a long brief, or one with no compatible set, is left to ordinary authoring
//	added: 2026-12-09
func TestAutoNativePlanningRequiresGroundedSubjectsAndWorld(t *testing.T) {
	list := nativeShortlist{Load: nativeLoad{High: true}, Evidence: []nativeEvidence{{Kind: nativeSet}}}
	if list.canPlan() {
		t.Fatal("length alone captured an open-ended brief")
	}
	list.Load.MatchedClauses = 1
	if !list.canPlan() {
		t.Fatal("lost an evidenced composition")
	}
	list.Evidence[0].Kind = nativeConstructor
	if list.canPlan() {
		t.Fatal("captured a brief with no compatible environment")
	}
}
