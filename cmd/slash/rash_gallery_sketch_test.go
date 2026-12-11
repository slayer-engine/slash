package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"mvdan.cc/sh/v3/interp"
)

const galleryWords = "make a gadget display with a gallery plinth on the left and a label on the right"
const galleryExample = `{"name":"gallery-display","view":"assembled","parts":[{"id":"plinth","template":"gallery-plinth","at":[-0.17,0,0]},{"id":"label","template":"curatorial-label","at":[0.24,0,0]}]}`

// galleryTestLibrary is the gallery library as the assets checkout holds
// it, written into a temporary assets checkout by the sketch test.
const galleryTestLibrary = `version: gadget-library/v1
templates:
  gallery-plinth:
    - {id: foot, at: [0, 0, -0.018], solid: {kind: box, finish: casting, size: [0.18, 0.13, 0.022]}}
    - {id: support, at: [0, 0, 0.017], solid: {kind: box, finish: steel, size: [0.095, 0.08, 0.05]}}
    - {id: cap, at: [0, 0, 0.052], cover: true, explode: [0, 0, 0.03], solid: {kind: box, finish: brass, size: [0.145, 0.11, 0.016]}}
  curatorial-label:
    - {id: rail, at: [0, 0, -0.013], solid: {kind: box, finish: casting, size: [0.17, 0.042, 0.024]}}
    - {id: plate, at: [0, 0, 0.005], cover: true, explode: [0, 0, 0.027], solid: {kind: box, finish: paint, size: [0.145, 0.03, 0.009]}}
`

// TestGadgetGalleryWithoutAssetsKeyNamesTheKey: the anti-test of the
// sketch test above; with no assets key the refusal names the key.
func TestGadgetGalleryWithoutAssetsKeyNamesTheKey(t *testing.T) {
	_, _, err := buildGallery(t.Context(), t.TempDir(), interp.HandlerContext{},
		slayerconfig.Settings{}, galleryWords, galleryPlinth)
	if err == nil || !strings.Contains(err.Error(), galleryAssetsKey+" key") {
		t.Errorf("got %v, want a refusal naming the assets key", err)
	}
}

func TestGadgetGalleryRequestNamesBothSides(t *testing.T) {
	for _, one := range []struct {
		request, left string
		handled       bool
	}{
		{galleryWords, "plinth", true},
		{"Could you show me a gallery display with the plinth on the right and a curatorial label to the left?", "label", true},
		{"make a gadget display with a plinth and a label", "", true},
		{"show a gadget display with a plinth on the left and a label on the left", "", true},
		{"make a display of a blue clock", "", false},
	} {
		left, handled := gallerySubject(one.request)
		if left != one.left || handled != one.handled {
			t.Errorf("%q routed as %q, %v", one.request, left, handled)
		}
	}
}

func TestGadgetGalleryChecksExactNativePartsAndCoordinates(t *testing.T) {
	parts, err := galleryParts(galleryExample, galleryPlinth)
	if err != nil || len(parts) != 2 || parts[0].At[0] != -0.17 || parts[1].At[0] != 0.24 {
		t.Fatalf("parts %v, error %v", parts, err)
	}
	if _, err := galleryParts(galleryExample, galleryLabel); err == nil {
		t.Fatal("accepted a reply with the wrong requested sides")
	}
	for _, one := range []struct{ from, to string }{
		{`"name":"gallery-display"`, `"name":"invented"`},
		{`"view":"assembled"`, `"view":"exploded"`},
		{`"id":"label"`, `"id":"plinth"`},
		{`"template":"curatorial-label"`, `"template":"gallery-plinth"`},
		{`[0.24,0,0]`, `[0.7,0,0]`},
		{`[0.24,0,0]`, `[0.02,0,0]`},
		{`[0.24,0,0]`, `[0.24,null,0]`},
		{`[0.24,0,0]`, `[0.24,0,0.05]`},
		{`"view":"assembled"`, `"view":"assembled","view":"exploded"`},
		{`"view":"assembled"`, `"view":"assembled","note":"extra"`},
	} {
		if _, err := galleryParts(strings.Replace(galleryExample, one.from, one.to, 1), galleryPlinth); err == nil {
			t.Errorf("accepted %s", one.to)
		}
	}
}

func TestGadgetGallerySketchPersistsModelPlacementAndShippedLibrary(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "slayer.conf")
	t.Setenv("SLAYER_CONFIG", settings)
	t.Setenv(renderHomeVariable, t.TempDir())
	t.Setenv(queueVariable, "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			return
		}
		var asked struct {
			Messages []message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			t.Error(err)
		}
		if len(asked.Messages) != 2 || asked.Messages[1].Content != galleryWords {
			t.Errorf("wrong model request %+v", asked.Messages)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": message{Content: galleryExample}}}}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	checkout := t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, "go.mod"), []byte("module "+moduleName+"\n"), fileMode); err != nil {
		t.Fatal(err)
	}
	t.Setenv(checkoutEnvironment, checkout)
	assets := t.TempDir()
	if err := os.MkdirAll(filepath.Join(assets, galleryLibraryFolder), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, galleryLibrarySource), []byte(galleryTestLibrary), fileMode); err != nil {
		t.Fatal(err)
	}
	lines := "rash-local-model recorded-gallery\nrash-local-endpoint " + server.URL + "\nassets " + assets + "\n"
	if err := os.WriteFile(settings, []byte(lines), fileMode); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	work := workflow{ctx: t.Context(), stderr: &errs}
	code := toolFor(work).RunWith([]string{"sketch", "--provider", "local", galleryWords}, strings.NewReader(""), &out, &errs)
	if code != 0 {
		t.Fatalf("sketch exited %d: %s", code, &errs)
	}
	folder := filepath.Dir(strings.TrimSpace(out.String()))
	for file, snippet := range map[string]string{
		gallerySetFile: "gadget-assembly", galleryBeforeFile: "Gallery display", galleryAssemblyFile: `"use": "gallery-plinth"`,
		galleryLibraryFile: galleryPlinthStock, gadgetSketchReceipt: "recorded-gallery", "model-reply.json": galleryExample,
	} {
		raw, err := os.ReadFile(filepath.Join(folder, file))
		if err != nil || !strings.Contains(string(raw), snippet) {
			t.Errorf("%s carries %q, error %v", file, raw, err)
		}
	}
	authored := []byte(galleryTestLibrary)
	copied, err := os.ReadFile(filepath.Join(folder, galleryLibraryFile))
	if err != nil || !bytes.Equal(copied, authored) {
		t.Fatalf("the packaged gallery library was not copied verbatim: %v", err)
	}
}
