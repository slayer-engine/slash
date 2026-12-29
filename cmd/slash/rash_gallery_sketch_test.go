package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"go.uber.org/mock/gomock"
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

// galleryAssets is an assets checkout that holds the gallery library.
func galleryAssets(t *testing.T, library string) string {
	t.Helper()
	assets := t.TempDir()
	put(t, assets, galleryLibrarySource, library)
	return assets
}

// galleryModel is a model server that answers its readiness probe and
// replies to a request with the status and body given.
func galleryModel(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			return
		}
		if status != http.StatusOK {
			http.Error(w, "the model failed", status)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": message{Content: body}}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// galleryHere is the shell context a gallery is built in.
func galleryHere(t *testing.T) interp.HandlerContext {
	t.Helper()
	return interp.HandlerContext{Dir: t.TempDir(), Stderr: io.Discard}
}

// galleryLeft is the part the tests' request puts on the left.
func galleryLeft() string { return galleryPlinth }

// TestGadgetGalleryWithoutAssetsKeyNamesTheKey
//
//	tests: buildGallery
//	behaviour: with no assets key in the settings, the refusal names the key and the line it needs
//	added: 2026-12-09
//	anti-test of: TestGadgetGallerySketchPersistsModelPlacementAndShippedLibrary
func TestGadgetGalleryWithoutAssetsKeyNamesTheKey(t *testing.T) {
	// A builder that reads the library from anywhere it can find one
	// passes the positive and fails here.
	_, _, err := buildGallery(t.Context(), t.TempDir(), interp.HandlerContext{},
		slayerconfig.Settings{}, galleryWords, galleryPlinth)
	if err == nil || !strings.Contains(err.Error(), galleryAssetsKey+" key") {
		t.Errorf("got %v, want a refusal naming the assets key", err)
	}
}

// TestGadgetGalleryRequestNamesBothSides
//
//	tests: gallerySubject, galleryID
//	behaviour: a request naming both parts and their sides says which part is on the left
//	added: 2026-12-09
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

// TestARequestThatIsNotADisplayIsNotAGalleryRequest
//
//	tests: gallerySubject
//	behaviour: words that do not ask for a gallery or gadget display are not handled as one
//	added: 2026-12-11
//	anti-test of: TestGadgetGalleryRequestNamesBothSides
func TestARequestThatIsNotADisplayIsNotAGalleryRequest(t *testing.T) {
	// A router that takes every request passes the positive and fails
	// here.
	for _, words := range []string{"a blue clock on a shelf", "make a plinth", ""} {
		if left, handled := gallerySubject(words); left != "" || handled {
			t.Errorf("%q routed as %q, %v", words, left, handled)
		}
	}
}

// TestGadgetGalleryChecksExactNativePartsAndCoordinates
//
//	tests: galleryParts, checkGalleryPlace
//	behaviour: the exact layout is accepted, and a wrong side, name, template, view or place is refused
//	added: 2026-12-09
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
		{`[0.24,0,0]`, `[0.24,0]`},
		{`"view":"assembled"`, `"view":"assembled","view":"exploded"`},
		{`"view":"assembled"`, `"view":"assembled","note":"extra"`},
	} {
		if _, err := galleryParts(strings.Replace(galleryExample, one.from, one.to, 1), galleryPlinth); err == nil {
			t.Errorf("accepted %s", one.to)
		}
	}
}

// TestAGalleryReplyThatIsNotJSONIsRefusedAsNotTheLayout
//
//	tests: galleryParts
//	behaviour: text that is not the layout JSON is refused with the exact-layout message and no parts
//	added: 2026-12-11
//	anti-test of: TestGadgetGalleryChecksExactNativePartsAndCoordinates
func TestAGalleryReplyThatIsNotJSONIsRefusedAsNotTheLayout(t *testing.T) {
	// A checker that returns the parts it can find in any text passes the
	// positive and fails here.
	parts, err := galleryParts("a plinth and a label, please", galleryPlinth)
	failWith(t, err, "exact layout JSON")
	if parts != nil {
		t.Errorf("got parts %v", parts)
	}
}

// TestGadgetGallerySketchPersistsModelPlacementAndShippedLibrary
//
//	tests: buildGallery, saveGallery, galleryParts
//	behaviour: sketch asks the local model, then saves the layout, the assembly and the library verbatim
//	added: 2026-12-09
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

// TestAGalleryThatCannotBeBuiltSaysWhyAndSavesNothing
//
//	tests: buildGallery
//	behaviour: a relative renders path, no local model, a silent server, a failed ask or a bad layout each ends it
//	added: 2026-12-11
func TestAGalleryThatCannotBeBuiltSaysWhyAndSavesNothing(t *testing.T) {
	assets := galleryAssets(t, galleryTestLibrary)
	working := slayerconfig.Settings{Assets: assets, RashLocalModel: []string{"recorded-gallery"},
		RashLocalEndpoint: galleryModel(t, http.StatusOK, galleryExample)}
	silent := working
	silent.RashLocalEndpoint = "http://127.0.0.1:1"
	elsewhere := working
	elsewhere.RashLocalEndpoint = "http://models.invalid:1"
	failing := working
	failing.RashLocalEndpoint = galleryModel(t, http.StatusInternalServerError, "")
	crooked := working
	crooked.RashLocalEndpoint = galleryModel(t, http.StatusOK, "not a layout")
	renders := t.TempDir()
	for _, trial := range []struct {
		name     string
		renders  string
		settings slayerconfig.Settings
		problem  string
	}{
		{"a relative renders path", "renders", working, "absolute renders path"},
		{"a model server that is not on this machine", renders, elsewhere, ""},
		{"a server that does not answer", renders, silent, ""},
		{"a model that fails", renders, failing, ""},
		{"a layout that is not the layout", renders, crooked, "exact layout JSON"},
	} {
		t.Run(trial.name, func(t *testing.T) {
			path, note, err := buildGallery(t.Context(), trial.renders, galleryHere(t),
				trial.settings, galleryWords, galleryLeft())
			if err == nil || path != "" || note != "" ||
				!strings.Contains(err.Error(), trial.problem) {
				t.Errorf("got %q, %q, %v", path, note, err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(renders, stillsName)); err == nil {
		t.Error("a scene folder was made for a gallery that failed")
	}
}

// TestAGalleryTheModelLaidOutIsSavedAndNamesTheModel
//
//	tests: buildGallery, saveGallery
//	behaviour: a good layout is saved, and the note says which model placed the parts
//	added: 2026-12-11
//	anti-test of: TestAGalleryThatCannotBeBuiltSaysWhyAndSavesNothing
func TestAGalleryTheModelLaidOutIsSavedAndNamesTheModel(t *testing.T) {
	// A builder that fails whatever the model says passes the positive
	// and fails here.
	settings := slayerconfig.Settings{Assets: galleryAssets(t, galleryTestLibrary),
		RashLocalModel:    []string{"recorded-gallery"},
		RashLocalEndpoint: galleryModel(t, http.StatusOK, galleryExample)}
	path, note, err := buildGallery(t.Context(), t.TempDir(), galleryHere(t),
		settings, galleryWords, galleryLeft())
	if err != nil || filepath.Base(path) != gallerySetFile ||
		!strings.Contains(note, "recorded-gallery") {
		t.Fatalf("got %q, %q, %v", path, note, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}

// TestAGalleryThatCannotBeSavedLeavesNoFolderBehind
//
//	tests: saveGallery
//	behaviour: a missing or bad library, a bad renders path or a failed write is refused, folder removed
//	added: 2026-12-11
func TestAGalleryThatCannotBeSavedLeavesNoFolderBehind(t *testing.T) {
	parts, err := galleryParts(galleryExample, galleryPlinth)
	if err != nil {
		t.Fatal(err)
	}
	renders := t.TempDir()
	save := func(assets, where string) error {
		_, err := saveGallery(assets, where, galleryWords, "model", galleryExample, parts)
		return err
	}
	failWith(t, save(t.TempDir(), renders), "read the gallery library")
	root := t.TempDir()
	put(t, root, "file", "not a folder")
	if save(galleryAssets(t, galleryTestLibrary), filepath.Join(root, "file")) == nil {
		t.Error("saved under a file")
	}
	failWith(t, save(galleryAssets(t, "version: nonsense\n"), renders), "check gallery")
	disk := NewMockfileSystem(gomock.NewController(t))
	withFiles(t, disk)
	var writes int
	disk.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(name string, data []byte, perm fs.FileMode) error {
			writes++
			if writes > galleryFilesBeforeReceipt {
				return errors.New("disk full")
			}
			return os.WriteFile(name, data, perm)
		}).AnyTimes()
	failWith(t, save(galleryAssets(t, galleryTestLibrary), renders), "disk full")
	writes = 0
	disk = NewMockfileSystem(gomock.NewController(t))
	withFiles(t, disk)
	disk.EXPECT().WriteFile(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("disk full"))
	failWith(t, save(galleryAssets(t, galleryTestLibrary), renders), "disk full")
	kept, _ := os.ReadDir(filepath.Join(renders, stillsName))
	if len(kept) != 0 {
		t.Errorf("a failed save left %d folders", len(kept))
	}
}

// galleryFilesBeforeReceipt is how many files a gallery writes before its
// receipt: the library, the assembly, the two scenes and the model reply.
const galleryFilesBeforeReceipt = 5

// TestAGalleryThatIsSavedHoldsItsFilesAndAReceiptOfThem
//
//	tests: saveGallery
//	behaviour: a gallery that saves holds the scenes, the assembly, the library and a receipt with their digests
//	added: 2026-12-11
//	anti-test of: TestAGalleryThatCannotBeSavedLeavesNoFolderBehind
func TestAGalleryThatIsSavedHoldsItsFilesAndAReceiptOfThem(t *testing.T) {
	// A save that removes its folder when it succeeds passes the positive
	// and fails here.
	parts, err := galleryParts(galleryExample, galleryPlinth)
	if err != nil {
		t.Fatal(err)
	}
	path, err := saveGallery(galleryAssets(t, galleryTestLibrary), t.TempDir(),
		galleryWords, "model", galleryExample, parts)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := os.ReadFile(filepath.Join(filepath.Dir(path), gadgetSketchReceipt))
	if err != nil || !strings.Contains(string(receipt), "files_sha256") {
		t.Errorf("receipt %q, %v", receipt, err)
	}
}
