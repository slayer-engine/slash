package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/model"
	"mvdan.cc/sh/v3/interp"
)

const (
	rendererQuestion = "Which Go package implements Slayer’s renderer?"
	queueQuestion    = "How does Slayer's render queue work?"
)

// TestAQuestionNotOnTheListIsNotSentToTheDocs
//
//	tests: parseRequest
//	behaviour: a plain scene and a question that only starts like a listed one are taken as words
//	added: 2026-12-11
//	anti-test of: TestRashEngineeringQuestionsPointToDocs
func TestAQuestionNotOnTheListIsNotSentToTheDocs(t *testing.T) {
	// A parser that redirected anything starting "how does slayer" passes
	// the positive, whose questions are listed, and redirects this one.
	for _, words := range []string{"a clay ball at dawn", "How does Slayer's wake behave around a hull?"} {
		asked, err := parseRequest([]string{words}, "")
		if err != nil || asked.words != words {
			t.Errorf("%q returned %+v, %v", words, asked, err)
		}
	}
}

// TestRashEngineeringQuestionsPointToDocs
//
//	tests: parseRequest
//	behaviour: each listed question about Slayer names its guides, which exist in a checkout
//	added: 2026-12-09
func TestRashEngineeringQuestionsPointToDocs(t *testing.T) {
	slayerRoot := filepath.Join("..", "..", "..", "slayer")
	_, siblingErr := os.Stat(filepath.Join(slayerRoot, "PACKAGES.md"))
	for _, test := range []struct {
		words string
		docs  []string
	}{
		{rendererQuestion, []string{"doc/renderer.md", "PACKAGES.md"}},
		{queueQuestion, []string{"doc/azazel.md"}},
		{"Where is the code for Azazel?", []string{"doc/azazel.md"}},
		{"Please explain Slayer's software architecture.", []string{"PACKAGES.md", "doc/developing.md"}},
	} {
		_, err := parseRequest([]string{test.words}, "")
		for _, doc := range test.docs {
			if err == nil || !strings.Contains(err.Error(), doc) {
				t.Errorf("%q returned %v, want %s", test.words, err, doc)
			}
			if siblingErr == nil {
				data, err := os.ReadFile(filepath.Join(slayerRoot, doc))
				if err != nil || len(data) == 0 {
					t.Errorf("checkout doc %s is missing or empty: %v", doc, err)
				}
			}
		}
	}
}

// TestAnEngineeringQuestionIsRedirectedInAnyCaseAfterPlease
//
//	tests: parseRequest
//	behaviour: a listed question in capitals, after please and a comma, is still sent to its guide
//	added: 2026-12-11
//	anti-test of: TestRashEngineeringLeavesArtPrompts
func TestAnEngineeringQuestionIsRedirectedInAnyCaseAfterPlease(t *testing.T) {
	// A parser that redirected nothing passes the positive, which wants
	// words left alone, and lets this through.
	_, err := parseRequest([]string{"PLEASE, where are Slayer's package boundaries?"}, "")
	if err == nil || !strings.Contains(err.Error(), "PACKAGES.md") {
		t.Errorf("returned %v", err)
	}
}

// TestRashEngineeringLeavesArtPrompts
//
//	tests: parseRequest
//	behaviour: art words about architecture and a quoted engineering question are left as the request
//	added: 2026-12-09
func TestRashEngineeringLeavesArtPrompts(t *testing.T) {
	for _, words := range []string{
		"Sketch Brutalist architecture in fog",
		"Focus on the architecture of a stranded ferry",
		"How do I render a Brutalist staircase in Slayer?",
		"Draw a placard that reads '" + queueQuestion + "'",
		"How should I light a sign that says '" + queueQuestion + "'",
		"“" + queueQuestion + "” in white letters on black",
		"Set the exposure on the Brutalist facade to 0.7",
	} {
		asked, err := parseRequest([]string{words}, "")
		if err != nil || asked.words != words {
			t.Errorf("art prompt %q returned %+v, %v", words, asked, err)
		}
	}
	stanza := "title: \"" + queueQuestion + "\""
	asked, err := parseRequest([]string{stanza}, "")
	if err != nil || asked.given["title"] != queueQuestion {
		t.Fatalf("art stanza returned %+v, %v", asked, err)
	}
}

// TestAPlainRequestGoesOnToProviderSetup
//
//	tests: shell.rash
//	behaviour: a scene request with a provider and no key fails on the provider, not on the docs
//	added: 2026-12-11
//	anti-test of: TestRashEngineeringPrecedesProviderSetup
func TestAPlainRequestGoesOnToProviderSetup(t *testing.T) {
	// A shell that sent every request to the docs passes the positive and
	// names a guide for a clay ball here.
	root := smallCheckout(t)
	t.Chdir(root)
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "missing-settings"))
	t.Setenv("OPENAI_API_KEY", "")
	var output, report bytes.Buffer
	inside := &shell{root: root}
	here := interp.HandlerContext{Dir: root, Stdout: &output, Stderr: &report}
	err := inside.rash(context.Background(), here,
		[]string{"--provider=openai", "a clay ball at dawn"})
	if err == nil || strings.Contains(report.String(), "doc/") {
		t.Errorf("rash returned %v, %q", err, report.String())
	}
}

// TestRashEngineeringPrecedesProviderSetup
//
//	tests: shell.rash, tool
//	behaviour: an engineering question stops rash and sketch with its guide before any provider is set up
//	added: 2026-12-09
func TestRashEngineeringPrecedesProviderSetup(t *testing.T) {
	root := smallCheckout(t)
	t.Chdir(root)
	t.Setenv("SLAYER_CONFIG", filepath.Join(root, "missing-settings"))
	t.Setenv("OPENAI_API_KEY", "")
	var output, report bytes.Buffer
	inside := &shell{root: root}
	here := interp.HandlerContext{Dir: root, Stdout: &output, Stderr: &report}
	err := inside.rash(context.Background(), here,
		[]string{"--provider=openai", rendererQuestion})
	if err == nil || !strings.Contains(report.String(), "doc/renderer.md") {
		t.Errorf("rash returned %v, %q", err, report.String())
	}
	report.Reset()
	args := []string{"sketch", "--provider", "openai", queueQuestion}
	status := tool().RunWith(args, nil, &output, &report)
	if status == 0 || !strings.Contains(report.String(), "doc/azazel.md") {
		t.Errorf("sketch returned %d, %q", status, report.String())
	}
}

// TestAPlainRequestGoesOnToTheCheckedScene
//
//	tests: shell.openLoop
//	behaviour: a scene request over a missing scene fails on the scene and not on the docs
//	added: 2026-12-11
//	anti-test of: TestRashEngineeringPrecedesCheckedSceneAndModel
func TestAPlainRequestGoesOnToTheCheckedScene(t *testing.T) {
	// A loop that sent every request to the docs passes the positive and
	// names a guide for a clay ball here.
	inside := &shell{}
	_, err := inside.openLoop(t.Context(), interp.HandlerContext{}, &loopOptions{
		scene: filepath.Join(t.TempDir(), "missing.scene"), words: "a clay ball at dawn",
	})
	if err == nil || strings.Contains(err.Error(), "doc/") {
		t.Errorf("returned %v", err)
	}
}

// TestRashEngineeringPrecedesCheckedSceneAndModel
//
//	tests: shell.openLoop, rashLoop.turn
//	behaviour: an engineering question stops a one-shot request and an open scene's turn with its guide
//	added: 2026-12-09
func TestRashEngineeringPrecedesCheckedSceneAndModel(t *testing.T) {
	ctx := context.Background()
	inside := &shell{}
	_, err := inside.openLoop(ctx, interp.HandlerContext{}, &loopOptions{
		scene: filepath.Join(t.TempDir(), "missing.scene"), words: queueQuestion,
	})
	if err == nil || !strings.Contains(err.Error(), "doc/azazel.md") {
		t.Errorf("one-shot checked request returned %v", err)
	}
	rig := newRig(t)
	before := rig.loop.session.Document().Hash()
	_, err = rig.loop.turn(ctx, rendererQuestion)
	if err == nil || !strings.Contains(err.Error(), "doc/renderer.md") {
		t.Errorf("interactive checked request returned %v", err)
	}
	session := rig.loop.session
	if len(session.Turns()) != 0 || session.Document().Hash() != before {
		t.Fatal("engineering question changed the checked session")
	}
}

// TestAnEngineeringTurnTouchesNeitherModelNorBench
//
//	tests: rashLoop.turn
//	behaviour: an engineering question in an open scene is sent to its guide and nothing is printed
//	added: 2026-12-11
//	anti-test of: TestRashEngineeringLeavesCheckedArtEdits
func TestAnEngineeringTurnTouchesNeitherModelNorBench(t *testing.T) {
	// A loop that redirected only after asking the model or drawing passes
	// the positive and makes a call the rig's mocks refuse here.
	rig := newRig(t)
	_, err := rig.loop.turn(t.Context(), queueQuestion)
	if err == nil || !strings.Contains(err.Error(), "doc/azazel.md") || rig.out.Len() != 0 {
		t.Errorf("returned %v, printed %q", err, rig.out.String())
	}
}

// TestRashEngineeringLeavesCheckedArtEdits
//
//	tests: rashLoop.turn
//	behaviour: a film request naming a Brutalist style goes through replay and is applied
//	added: 2026-12-09
func TestRashEngineeringLeavesCheckedArtEdits(t *testing.T) {
	const words = "Set the exposure on the Brutalist facade to 0.7"
	inputs := testInputs(t)
	row := `{"contract":"camera-film","state":{"exposure":1,"height":450,"rays":1,"wide":31,"width":350},` +
		`"request":"` + words + `","reply":{"field":"exposure","op":"set","value":0.7}}`
	replay, err := model.NewReplay([]byte(row))
	if err != nil {
		t.Fatal(err)
	}
	inputs.answerer = &answerer{source: replay, standing: standingReplay}
	rig := newRigWith(t, inputs)
	rig.assesses()
	rig.draws("turn-1.png", 1, nil)
	turn, err := rig.loop.turn(t.Context(), words)
	if err != nil || !turn.Applied() || rig.loop.contract != "camera-film" {
		t.Fatalf("artistic film adjustment returned %v, %v", turn, err)
	}
}
