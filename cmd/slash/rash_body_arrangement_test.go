package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/scene/bodies/template"
	"go.uber.org/mock/gomock"
)

// plainArrangement is a one-body arrangement the planner accepts.
const plainArrangement = `{"name":"n","bodies":[{"template":"mars",` +
	`"middle":[0,0,0],"radius":1}],"wide":40,"stars":false,` +
	`"cannot_express":[]}`

// nativeAnswer is an Ollama reply whose message holds the content.
func nativeAnswer(t *testing.T, content string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"done_reason": "stop",
		"message": map[string]string{"role": "assistant", "content": content}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestBodyArrangementSceneBuildsTheWorldItDescribes
//
//	tests: bodyArrangementScene
//	behaviour: bodies, a star's light and the sky make a scene the reader accepts, repeats renamed
//	added: 2026-12-11
func TestBodyArrangementSceneBuildsTheWorldItDescribes(t *testing.T) {
	reply := `{"name":"encounter","bodies":[{"template":" Sun ","middle":[-3,1,0],` +
		`"radius":2},{"template":"mars","middle":[2,-1,0],"radius":1},` +
		`{"template":"mars","middle":[5,-1,0],"radius":1}],"wide":40,` +
		`"stars":true,"cannot_express":["wind"]}`
	scene, err := bodyArrangementScene(reply)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = (rashSession{}).check(scene, request{}); err != nil {
		t.Fatal(err)
	}
	saysAll(t, scene, `"template":"sol"`, `"mars-3"`, `"suns"`, `"sky"`, "wind")
	saysNone(t, scene, `"template":"sun"`)
	plain, err := bodyArrangementScene(plainArrangement)
	if err != nil {
		t.Fatal(err)
	}
	saysNone(t, plain, `"sky"`)
}

// TestBodyArrangementSceneRefusesWhatItCannotCompose
//
//	tests: bodyArrangementScene
//	behaviour: a broken reply, a missing field, a range overrun or a bad body is refused
//	added: 2026-12-11
//	anti-test of: TestBodyArrangementSceneBuildsTheWorldItDescribes
func TestBodyArrangementSceneRefusesWhatItCannotCompose(t *testing.T) {
	// A compiler that built a scene from whatever decoded passes the
	// positive, whose reply is sound, and builds one for each reply here.
	change := func(from, to string) string {
		return strings.Replace(plainArrangement, from, to, 1)
	}
	for label, reply := range map[string]string{
		"not json":       "plain",
		"unknown member": change(`"stars":false`, `"stars":false,"colour":1`),
		"no bodies":      change(`[{"template":"mars","middle":[0,0,0],"radius":1}]`, `[]`),
		"no omissions":   change(`,"cannot_express":[]`, ``),
		"lens too small": change(`"wide":40`, `"wide":4`),
		"lens too large": change(`"wide":40`, `"wide":121`),
		"blank title":    change(`"name":"n"`, `"name":" "`),
		"unknown body":   change(`"mars"`, `"invented"`),
		"short middle":   change(`[0,0,0]`, `[0,0]`),
		"no radius":      change(`"radius":1`, `"radius":0`),
		"huge radius":    change(`"radius":1`, `"radius":2e13`),
	} {
		if scene, err := bodyArrangementScene(reply); err == nil {
			t.Errorf("%s: built %s", label, scene)
		}
	}
}

// TestBodyArrangementFormatNamesEveryFieldAndTemplate
//
//	tests: bodyArrangementFormat
//	behaviour: the format requires each plan field, forbids others and lists each native template
//	added: 2026-12-11
func TestBodyArrangementFormatNamesEveryFieldAndTemplate(t *testing.T) {
	format := bodyArrangementFormat()
	properties := format["properties"].(map[string]any)
	for _, field := range []string{"name", "wide", "stars", "cannot_express", "bodies"} {
		if properties[field] == nil {
			t.Errorf("the format lacks %s", field)
		}
	}
	required := format["required"].([]string)
	if len(required) != 5 || format["additionalProperties"] != false {
		t.Errorf("required %v, additional %v", required, format["additionalProperties"])
	}
	item := properties["bodies"].(map[string]any)["items"].(map[string]any)
	kind := item["properties"].(map[string]any)["template"].(map[string]any)
	if !slices.Equal(kind["enum"].([]string), template.Names()) {
		t.Errorf("the templates are %v", kind["enum"])
	}
}

// TestBodyArrangementFormatBoundsTheLensBodiesAndRadius
//
//	tests: bodyArrangementFormat
//	behaviour: the format bounds the lens, the body count, each centre and each radius
//	added: 2026-12-11
//	anti-test of: TestBodyArrangementFormatNamesEveryFieldAndTemplate
func TestBodyArrangementFormatBoundsTheLensBodiesAndRadius(t *testing.T) {
	// A format that named the fields and bounded nothing passes the
	// positive and fails each bound here.
	properties := bodyArrangementFormat()["properties"].(map[string]any)
	lens := properties["wide"].(map[string]any)
	bodies := properties["bodies"].(map[string]any)
	item := bodies["items"].(map[string]any)["properties"].(map[string]any)
	middle := item["middle"].(map[string]any)
	radius := item["radius"].(map[string]any)
	if lens["minimum"] != 5 || lens["maximum"] != 120 ||
		bodies["minItems"] != 1 || bodies["maxItems"] != 32 ||
		middle["minItems"] != 3 || middle["maxItems"] != 3 ||
		radius["exclusiveMinimum"] != 0 {
		t.Errorf("lens %v, bodies %v, middle %v, radius %v", lens, bodies, middle, radius)
	}
}

// TestArrangeBodiesAsksOnceForTheRequestedSubjects
//
//	tests: rashSession.arrangeBodies
//	behaviour: the instruction names each requested subject and an accepted plan is returned as a scene
//	added: 2026-12-11
func TestArrangeBodiesAsksOnceForTheRequestedSubjects(t *testing.T) {
	chat, model, _, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Cond(func(instruction string) bool {
		return strings.HasPrefix(instruction, arrangeBodiesInstruction) &&
			strings.Contains(instruction, "Requested native subject: star.") &&
			strings.Contains(instruction, "Requested native subject: gas or ice giant.")
	}), planetBrief).Return(bodiesPlan, nil)
	got, _, err := chat.arrangeBodies(t.Context(), request{words: planetBrief})
	if err != nil || !strings.Contains(got, "template: sol") {
		t.Fatalf("got %q, %v", got, err)
	}
}

// TestArrangeBodiesEndsOnAModelErrorAndAfterTwoRefusedPlans
//
//	tests: rashSession.arrangeBodies
//	behaviour: a model error ends the asking at once and two refused plans end it with the second reason
//	added: 2026-12-11
//	anti-test of: TestArrangeBodiesAsksOnceForTheRequestedSubjects
func TestArrangeBodiesEndsOnAModelErrorAndAfterTwoRefusedPlans(t *testing.T) {
	// An arranger that returned the first reply unchecked passes the
	// positive and returns a scene for each refused plan here.
	chat, model, _, _ := opened(t)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return("", errors.New(modelDown)).Times(1)
	if _, _, err := chat.arrangeBodies(t.Context(), request{words: "a ball"}); err == nil ||
		err.Error() != modelDown {
		t.Errorf("a model error gave %v", err)
	}
	chat, model, _, _ = opened(t)
	var prompts []string
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ any, _, prompt string) (string, error) {
			prompts = append(prompts, prompt)
			return "plain", nil
		}).Times(2)
	_, _, err := chat.arrangeBodies(t.Context(), request{words: "a ball"})
	if err == nil || len(prompts) != 2 {
		t.Fatalf("got %v after %d asks", err, len(prompts))
	}
	saysAll(t, prompts[1], "Your previous arrangement:\nplain", "Slayer checked it:")
}

// TestArrangeBodiesAsksAnHTTPModelForItsFormat
//
//	tests: rashSession.arrangeBodies
//	behaviour: an HTTP model is asked with the plan format and an output limit
//	added: 2026-12-11
func TestArrangeBodiesAsksAnHTTPModelForItsFormat(t *testing.T) {
	chat, _, _, _ := opened(t)
	transport := NewMockModelTransport(gomock.NewController(t))
	transport.EXPECT().RoundTrip(gomock.Any()).DoAndReturn(
		func(r *http.Request) (*http.Response, error) {
			sent, _ := io.ReadAll(r.Body)
			table := decoded(t, sent)
			options := table["options"].(map[string]any)
			if table["format"] == nil || options["num_predict"] != 720.0 {
				t.Errorf("no format or output limit in %s", sent)
			}
			return replyOf(http.StatusOK, nativeAnswer(t, bodiesPlan)), nil
		})
	asking := newModeller(rashTarget{ollama: true, endpoint: "http://127.0.0.1:11434",
		model: "fixture"})
	asking.client.Transport = transport
	chat.model = asking
	got, _, err := chat.arrangeBodies(t.Context(), request{words: planetBrief})
	if err != nil || !strings.Contains(got, "template: sol") {
		t.Fatalf("got %q, %v", got, err)
	}
}

// TestArrangeBodiesAsksAgainWithoutTheFormatWhenTheServerDeclinesIt
//
//	tests: rashSession.arrangeBodies
//	behaviour: a 501 for the format is asked again without it, as an ordinary request
//	added: 2026-12-11
//	anti-test of: TestArrangeBodiesAsksAnHTTPModelForItsFormat
func TestArrangeBodiesAsksAgainWithoutTheFormatWhenTheServerDeclinesIt(t *testing.T) {
	// An arranger that stopped at the first error passes the positive and
	// gives up on the 501 here.
	chat, _, _, _ := opened(t)
	transport := NewMockModelTransport(gomock.NewController(t))
	var formats []bool
	transport.EXPECT().RoundTrip(gomock.Any()).DoAndReturn(
		func(r *http.Request) (*http.Response, error) {
			sent, _ := io.ReadAll(r.Body)
			formats = append(formats, decoded(t, sent)["format"] != nil)
			if len(formats) == 1 {
				return replyOf(http.StatusNotImplemented, ""), nil
			}
			return replyOf(http.StatusOK, nativeAnswer(t, bodiesPlan)), nil
		}).Times(2)
	asking := newModeller(rashTarget{ollama: true, endpoint: "http://127.0.0.1:11434",
		model: "fixture"})
	asking.client.Transport = transport
	chat.model = asking
	got, _, err := chat.arrangeBodies(t.Context(), request{words: planetBrief})
	if err != nil || !strings.Contains(got, "template: sol") ||
		!slices.Equal(formats, []bool{true, false}) {
		t.Fatalf("got %q, %v, formats %v", got, err, formats)
	}
}
