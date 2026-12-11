package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/vaults/authoring"
	"github.com/slayer-engine/slayer/vaults/caprica"
	yaml "gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/interp"
)

const powerExhibitArchive = "san-onofre/san-onofre.yaz"

type powerExhibit struct{ view, title string }

// authoredPowerSubject maps the requested subject to a known authored power exhibit.
func authoredPowerSubject(words string) (powerExhibit, bool) {
	switch gadgetSubject(words) {
	case "nuclear power station", "nuclear power plant", "nuclear power station exhibit", "nuclear power plant exhibit",
		"civil nuclear power station", "civil nuclear power plant", "san onofre", "san onofre site", "san onofre nuclear power station", "san onofre nuclear power plant":
		return powerExhibit{"site", "San Onofre site overview"}, true
	case "turbine generator", "turbine generator exhibit", "turbine generator display", "san onofre turbine generator",
		"san onofre turbine generator exhibit", "san onofre turbine generator display", "turbine generator cutaway",
		"steam turbine", "steam turbine cutaway", "steam turbine generator", "nuclear steam turbine",
		"nuclear generated steam turbine", "nuclear powered steam turbine", "nuclear turbine", "new nuclear turbine",
		"new nuclear steam turbine", "new nuclear generated steam turbine", "new nuclear powered steam turbine":
		return powerExhibit{"turbine", "San Onofre steam turbine-generator cutaway"}, true
	default:
		return powerExhibit{}, false
	}
}

// sketchAuthoredPowerExhibit opens a local authored view and emits a portable
// working set through the same output and preview path as any sketch.
func (inside *shell) sketchAuthoredPowerExhibit(ctx context.Context, here interp.HandlerContext,
	provider rashProvider, asked request) (bool, error) {
	view, matches := authoredPowerSubject(asked.words)
	if !matches || asked.source != nil || asked.given != nil {
		return false, nil
	}
	if provider != rashLocal {
		return true, fmt.Errorf("the authored power exhibit opens with --provider local")
	}
	settings, _, err := slayerconfig.Read()
	if err != nil {
		return true, err
	}
	assets := setting("SLAYER_SETS", settings.Sets)
	renders := setting(renderHomeVariable, settings.Renders)
	path, err := savePowerExhibit(assets, renders, view)
	if err != nil {
		return true, err
	}
	if _, err := fmt.Fprintln(here.Stdout, path); err != nil {
		return true, err
	}
	fmt.Fprintf(here.Stderr, "Opened the authored %s visual reconstruction from %s.\n", view.title, powerExhibitArchive)
	chat := rashSession{out: here.Stderr, drawer: queueDrawer{root: inside.root, settings: settings}}
	if err := chat.sketchPreview(ctx, path); err != nil {
		fmt.Fprintln(here.Stderr, safeRashText(err.Error(), false))
	}
	return true, nil
}

type powerExhibitOrigin struct {
	Bundle     string            `json:"bundle"`
	BundleHash string            `json:"bundle_sha256"`
	View       string            `json:"authored_view"`
	Camera     string            `json:"camera"`
	Scene      string            `json:"authored_scene"`
	SceneHash  string            `json:"authored_scene_sha256"`
	Files      map[string]string `json:"files_sha256"`
}

// savePowerExhibit copies a checked authored view and its assembly profiles
// into one folder with source and staged digests.
func savePowerExhibit(assets, renders string, view powerExhibit) (_ string, err error) {
	bundle, doc, err := openPowerExhibit(assets)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(renders) {
		return "", fmt.Errorf("set an absolute renders path with %s or the renders key", renderHomeVariable)
	}
	checked, original, camera, err := caprica.RenderSource(doc, view.view)
	if err != nil {
		return "", fmt.Errorf("check the authored %s view: %w", view.title, err)
	}
	scene := doc.Cameras[view.view].Scene
	if scene == "" {
		scene = doc.Scene
	}
	selected := original
	if cameras := checked.Cameras(); len(cameras) == 0 || cameras[0] != camera {
		selected, err = preferPowerCamera(original, camera)
		if err != nil {
			return "", err
		}
	}
	profiles, err := checked.ProfileSources()
	if err != nil {
		return "", err
	}
	folder, err := newRenderFolder(renders, true, "power-exhibit")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(folder)
		}
	}()
	origin := powerExhibitOrigin{Bundle: powerExhibitArchive, BundleHash: fmt.Sprintf("%x", sha256.Sum256(bundle)),
		View: view.view, Camera: camera, Scene: string(scene), SceneHash: fmt.Sprintf("%x", sha256.Sum256(original)),
		Files: map[string]string{}}
	for member, expected := range profiles {
		raw, err := powerMember(doc, authoring.AssetPath(member))
		if err != nil {
			return "", err
		}
		if sha256.Sum256(raw) != expected {
			return "", fmt.Errorf("authored profile %q changed after validation", member)
		}
		if _, err := origin.write(folder, member, raw); err != nil {
			return "", err
		}
	}
	path, err := origin.write(folder, string(scene), selected)
	if err != nil {
		return "", err
	}
	draw, err := readRenderSource(path)
	if err != nil {
		return "", fmt.Errorf("check the copied %s view: %w", view.title, err)
	}
	cameras := draw.scene.Cameras()
	if len(cameras) == 0 || cameras[0] != camera {
		return "", fmt.Errorf("the copied exhibit did not retain its authored %q camera first", camera)
	}
	receipt, err := json.MarshalIndent(origin, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(folder, gadgetSketchReceipt), receipt, fileMode); err != nil {
		return "", err
	}
	return path, nil
}

// openPowerExhibit opens the chosen exhibit and reads its bundled contents.
func openPowerExhibit(assets string) ([]byte, authoring.Document, error) {
	const configure = "set SLAYER_SETS or Slayer's sets key to a local slayer-sets checkout containing " + powerExhibitArchive
	if !filepath.IsAbs(assets) {
		return nil, authoring.Document{}, fmt.Errorf("%s", configure)
	}
	root, err := os.OpenRoot(assets)
	if err != nil {
		return nil, authoring.Document{}, fmt.Errorf("%s: %w", configure, err)
	}
	defer root.Close()
	relative := filepath.FromSlash(powerExhibitArchive)
	info, err := root.Stat(relative)
	if err != nil {
		return nil, authoring.Document{}, fmt.Errorf("%s: %w", configure, err)
	}
	if !info.Mode().IsRegular() || info.Size() > authoring.MaxArchiveBytes {
		return nil, authoring.Document{}, fmt.Errorf("%s needs a regular, bounded YAZ bundle", powerExhibitArchive)
	}
	file, err := root.Open(relative)
	if err != nil {
		return nil, authoring.Document{}, fmt.Errorf("%s: %w", configure, err)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, authoring.MaxArchiveBytes+1))
	if err != nil {
		return nil, authoring.Document{}, err
	}
	// a .yaz is a zip read lazily, so the decoder keeps reading raw as the
	// document's files are opened; raw lives as long as the document
	doc, err := authoring.DecodeYAZ(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, authoring.Document{}, fmt.Errorf("read %s: %w", powerExhibitArchive, err)
	}
	if doc.World != "san-onofre" {
		return nil, authoring.Document{}, fmt.Errorf("%s needs the authored san-onofre world", powerExhibitArchive)
	}
	return raw, doc, nil
}

// powerMember reads one checked member from the authored exhibit.
func powerMember(doc authoring.Document, member authoring.AssetPath) ([]byte, error) {
	file, err := doc.OpenAsset(member, nil)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// write records the original source identity next to the copied scene.
func (origin powerExhibitOrigin) write(folder, member string, raw []byte) (string, error) {
	local, err := filepath.Localize(member)
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, local)
	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, fileMode); err != nil {
		return "", err
	}
	origin.Files[member] = fmt.Sprintf("%x", sha256.Sum256(raw))
	return path, nil
}

// preferPowerCamera makes the chosen authored camera the default while keeping
// every scene value unchanged. Slayer draws the first camera by default.
func preferPowerCamera(original []byte, camera string) ([]byte, error) {
	var tree yaml.Node
	if err := yaml.Unmarshal(original, &tree); err != nil {
		return nil, err
	}
	if len(tree.Content) != 1 {
		return nil, fmt.Errorf("the power exhibit needs one scene document")
	}
	cameras := powerYAMLValue(powerYAMLValue(tree.Content[0], "scene"), "cameras")
	if cameras == nil || cameras.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the power exhibit needs an authored cameras mapping")
	}
	for index := 0; index+1 < len(cameras.Content); index += 2 {
		if cameras.Content[index].Value != camera {
			continue
		}
		key, value := cameras.Content[index], cameras.Content[index+1]
		copy(cameras.Content[2:index+2], cameras.Content[:index])
		cameras.Content[0], cameras.Content[1] = key, value
		return checkedPowerCameraOrder(original, &tree)
	}
	return nil, fmt.Errorf("the power exhibit has no authored camera %q", camera)
}

// powerYAMLValue finds a named key in the exhibit’s YAML mapping.
func powerYAMLValue(node *yaml.Node, name string) *yaml.Node {
	if node != nil && node.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(node.Content); index += 2 {
			if node.Content[index].Value == name {
				return node.Content[index+1]
			}
		}
	}
	return nil
}

// checkedPowerCameraOrder saves the reordered camera document after checking it against the original.
func checkedPowerCameraOrder(original []byte, tree *yaml.Node) ([]byte, error) {
	selected, err := yaml.Marshal(tree)
	if err != nil {
		return nil, err
	}
	before, err := setdoc.NewDocument("power exhibit", original)
	if err != nil {
		return nil, err
	}
	after, err := setdoc.NewDocument("power exhibit", selected)
	if err != nil {
		return nil, err
	}
	changed, err := before.Changed(after)
	if err != nil || len(changed) != 0 {
		return nil, fmt.Errorf("selecting the exhibit camera changed scene values: %v (%v)", changed, err)
	}
	return selected, nil
}
