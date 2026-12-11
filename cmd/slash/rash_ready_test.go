package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/cmd/slash/mocks"
	"go.uber.org/mock/gomock"
)

// bonsaiTarget is the fixture's local provider with its start hook.
func bonsaiTarget(t *testing.T) rashTarget {
	t.Helper()
	file, err := loadCrush([]string{"testdata/crush-hook.json"})
	if err != nil {
		t.Fatal(err)
	}
	target, found := file.target()
	if !found {
		t.Fatal("no target in the hook fixture")
	}
	return target
}

// readied is a session whose Readier is a mock, and its model and
// drawer mocks, writing into the buffer.
func readied(t *testing.T, target rashTarget) (rashSession,
	*mocks.MockReadier, *mocks.MockModeller, *mocks.MockDrawer,
	*bytes.Buffer) {
	chat, model, drawer, out := opened(t)
	ready := mocks.NewMockReadier(gomock.NewController(t))
	chat.readier, chat.target = ready, target
	return chat, ready, model, drawer, out
}

func TestTheHookCrushDeclaresIsReadFromTheFile(t *testing.T) {
	target := bonsaiTarget(t)
	if target.provider != "bonsai" || target.endpoint != "http://localhost:8080" ||
		len(target.hooks) != 1 || target.hooks[0].Timeout != 60 ||
		target.hooks[0].Command != "/fixture/start-bonsai.sh" {
		t.Errorf("got %+v", target)
	}
}

func TestAServerThatAnswersRunsNoHook(t *testing.T) {
	chat, ready, model, drawer, _ := readied(t, bonsaiTarget(t))
	ready.EXPECT().Answers(gomock.Any(), "http://localhost:8080").
		Return(true)
	model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(goodAnswer(t, nil), nil)
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
}

func TestAServerThatIsDownGetsTheHookThenTheCall(t *testing.T) {
	chat, ready, model, drawer, _ := readied(t, bonsaiTarget(t))
	gomock.InOrder(
		ready.EXPECT().Answers(gomock.Any(), "http://localhost:8080").
			Return(false),
		ready.EXPECT().RunHook(gomock.Any(), "/fixture/start-bonsai.sh", 60,
			"bonsai", "bonsai-fixture").Return(nil),
		model.EXPECT().Complete(gomock.Any(), gomock.Any(), gomock.Any()).
			Return(goodAnswer(t, nil), nil))
	var setPath string
	paints(t, drawer, &setPath)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err != nil {
		t.Fatal(err)
	}
}

func TestAHookThatFailsIsSaidAndNothingIsAsked(t *testing.T) {
	chat, ready, _, _, out := readied(t, bonsaiTarget(t))
	ready.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
	ready.EXPECT().RunHook(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any(), gomock.Any()).Return(errors.New("no GPU memory"))
	if err := chat.handle(t.Context(), request{words: "a ball"}); err == nil {
		t.Fatal("a failed hook was not an error")
	}
	for _, want := range []string{"PreModelUse hook", "start bonsai",
		"failed", "no GPU memory", "http://localhost:8080"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestNoHookAndADownServerNamesTheAddress(t *testing.T) {
	target := rashTarget{provider: "llama", model: "m",
		endpoint: "http://127.0.0.1:8080"}
	chat, ready, _, _, out := readied(t, target)
	ready.EXPECT().Answers(gomock.Any(), gomock.Any()).Return(false)
	if err := chat.handle(t.Context(), request{words: "a ball"}); err == nil {
		t.Fatal("a server that is down was not an error")
	}
	for _, want := range []string{"http://127.0.0.1:8080", "does not answer",
		"no PreModelUse hook"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestOnlyHooksWhoseMatcherAcceptsTheModelAreRun(t *testing.T) {
	for _, hook := range bonsaiTarget(t).hooks {
		if strings.Contains(hook.Command, "never-for-bonsai") ||
			strings.Contains(hook.Command, "not-a-model-hook") {
			t.Errorf("hook %q does not belong to bonsai", hook.Command)
		}
	}
}

func TestARealHookGetsCrushsPayloadAndEnvironment(t *testing.T) {
	directory := t.TempDir()
	readier := localReadier{directory: directory}
	command := `cat > payload.json; printf '%s|%s|%s' "$CRUSH_PROVIDER" ` +
		`"$CRUSH_MODEL" "$CRUSH_EVENT" > env.txt`
	if err := readier.RunHook(t.Context(), command, 0, "bonsai",
		"m1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(directory, "payload.json"))
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err = json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["event"] != "PreModelUse" || payload["provider"] != "bonsai" ||
		payload["model"] != "m1" || payload["cwd"] != directory {
		t.Errorf("payload %s", raw)
	}
	env, _ := os.ReadFile(filepath.Join(directory, "env.txt"))
	if string(env) != "bonsai|m1|PreModelUse" {
		t.Errorf("environment gave %q", env)
	}
}

func TestARealHookThatFailsGivesItsStandardErrorAsTheReason(t *testing.T) {
	readier := localReadier{directory: t.TempDir()}
	err := readier.RunHook(t.Context(), "echo not enough memory >&2; exit 3",
		0, "p", "m")
	if err == nil || !strings.Contains(err.Error(), "not enough memory") {
		t.Errorf("got %v", err)
	}
}

func TestAnyHTTPReplyIsAnAnswerAndNoListenerIsNot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
	readier := localReadier{}
	if !readier.Answers(context.Background(), server.URL) {
		t.Error("a server that replied was said not to answer")
	}
	address := server.URL
	server.Close()
	if readier.Answers(context.Background(), address) {
		t.Error("a closed server was said to answer")
	}
}
