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

// TestRashEngineeringQuestionsPointToDocs covers the documented
// topic boundaries and checks that the suggested checkout files exist.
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

// TestRashEngineeringLeavesArtPrompts tests both generic architectural
// direction and an exact engineering question used as lettering.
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

// TestRashEngineeringPrecedesProviderSetup uses no provider credentials
// and exercises the plain Rash and standalone sketch entry points.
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

// TestRashEngineeringPrecedesCheckedSceneAndModel covers a one-shot
// checked request and a turn in an already open scene.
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

// TestRashEngineeringLeavesCheckedArtEdits lets a film request that
// names an artistic architectural style continue through replay.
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
