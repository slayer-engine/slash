package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/slayer/set"
	yaml "gopkg.in/yaml.v3"
)

const (
	nativeSet          = "set"
	nativeVehicle      = "vehicle"
	nativeConstructor  = "constructor"
	nativeCatalogFiles = 2048
	nativeCatalogBytes = 256 << 10
)

// nativeEvidence is one locally discovered handle. Source is for the
// executor and the local receipt, not for the model.
type nativeEvidence struct {
	ID, Kind, Name, Domain, Source, Example string
	Summary, PlacementNotes                 string
	Terms, Cameras                          []string
	Landmarks                               []nativeLandmark
	CameraViews                             []nativeCameraView
	SizeMetres                              []float64
	Environment                             *nativeEnvironmentFacts
	Instances                               []nativeInstance
	RecipeKeys                              []string
	Waterline                               *float64
}

type nativeLandmark struct {
	Name  string  `json:"name" yaml:"name"`
	East  float64 `json:"east" yaml:"east"`
	North float64 `json:"north" yaml:"north"`
	Up    float64 `json:"up" yaml:"up"`
	Note  string  `json:"note,omitempty" yaml:"note"`
}

type nativeCameraView struct {
	Name   string    `json:"name"`
	Title  string    `json:"title,omitempty"`
	Eye    []float64 `json:"eye,omitempty"`
	Target []float64 `json:"target,omitempty"`
	Wide   float64   `json:"film_wide_degrees,omitempty"`
}

// nativeVehicleFolder is where the manufactory module keeps its built-in
// vehicle sources, below the module's own folder.
var nativeVehicleFolder = filepath.Join("manufacture", "vehicles")

// discoverNativeEvidence collects usable local scenes and constructor
// evidence for native composition. The built-in vehicles are found in the
// manufactory module the checkout requires, wherever the go command
// says that module is, and not at a fixed place in the checkout.
func discoverNativeEvidence(ctx context.Context, checkout string,
	lookup *manufactoryLookup, configuredSets string) ([]nativeEvidence, error) {
	manufactoryDirectory, err := lookup.where()
	if err != nil {
		return nil, err
	}
	kinds := manufacture.KindOwners()
	for name, owner := range set.SpeciesOwners() {
		if _, found := kinds[name]; !found {
			kinds[name] = owner
		}
	}
	evidence := make([]nativeEvidence, 0, len(kinds))
	for name, owner := range kinds {
		domain := strings.TrimPrefix(owner, moduleName+"/")
		evidence = append(evidence, nativeEvidence{
			ID: "constructor/" + name, Kind: nativeConstructor, Name: name, Domain: domain,
		})
	}
	for _, collection := range []struct{ root, name string }{
		{filepath.Join(checkout, "sets"), "shipped"},
		{filepath.Join(checkout, "set", testdataFolder), "examples"},
		{filepath.Join(checkout, "session", testdataFolder), "staged-examples"},
		{filepath.Join(manufactoryDirectory, nativeVehicleFolder), "built-in-vehicle"},
		{configuredSets, "authored"},
	} {
		entries, err := nativeCollection(ctx, collection.root, collection.name, kinds)
		if err != nil {
			return nil, err
		}
		evidence = append(evidence, entries...)
	}
	slices.SortFunc(evidence, func(a, b nativeEvidence) int { return strings.Compare(a.ID, b.ID) })
	return evidence, nil
}

// nativeCollection reads scene metadata from regular source files in a
// caller-selected root. A discovery pass never loads profile sidecars.
func nativeCollection(ctx context.Context, directory, label string, kinds map[string]string) ([]nativeEvidence, error) {
	if directory == "" {
		return nil, nil
	}
	root, err := os.OpenRoot(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open %s capability collection: %w", label, err)
	}
	defer root.Close()
	var result []nativeEvidence
	files := 0
	err = fs.WalkDir(root.FS(), ".", func(relative string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if entry.IsDir() && relative != "." && strings.HasPrefix(entry.Name(), ".") {
			return fs.SkipDir
		}
		if !entry.Type().IsRegular() || !slices.Contains([]string{".yaml", ".yml"}, path.Ext(entry.Name())) {
			return nil
		}
		files++
		if files > nativeCatalogFiles {
			return fs.SkipAll
		}
		if card, found := nativeCard(root, directory, label, relative, kinds); found {
			result = append(result, card)
		}
		return nil
	})
	return result, err
}

type nativeSceneMetadata struct {
	Schema string    `yaml:"$schema"`
	Name   string    `yaml:"name"`
	Title  string    `yaml:"title"`
	Kind   string    `yaml:"kind"`
	Parts  yaml.Node `yaml:"parts"`
	Scene  struct {
		Name    string `yaml:"name"`
		Title   string `yaml:"title"`
		Setting string `yaml:"setting"`
		Light   string `yaml:"light"`
		Sun     struct {
			Altitude *float64 `yaml:"altitude"`
		} `yaml:"sun"`
		Terrain yaml.Node                       `yaml:"terrain"`
		Cameras map[string]yaml.Node            `yaml:"cameras"`
		Film    map[string]yaml.Node            `yaml:"film"`
		Recipes map[string]map[string]yaml.Node `yaml:"recipes"`
		World   map[string]yaml.Node            `yaml:"world"`
		Set     struct {
			Things map[string]map[string]yaml.Node `yaml:"things"`
			Stands map[string]map[string]yaml.Node `yaml:"stands"`
		} `yaml:"set"`
	} `yaml:"scene"`
}

// nativeCard reads one source scene into a bounded evidence card.
func nativeCard(root *os.Root, directory, label, relative string, kinds map[string]string) (nativeEvidence, bool) {
	raw, ok := readNativeEvidenceFile(root, relative, nativeCatalogBytes)
	if !ok {
		return nativeEvidence{}, false
	}
	var metadata nativeSceneMetadata
	if yaml.Unmarshal(raw, &metadata) != nil {
		return nativeEvidence{}, false
	}
	stem := strings.TrimSuffix(relative, path.Ext(relative))
	card := nativeEvidence{
		ID: label + "/" + stem, Source: filepath.Join(directory, filepath.FromSlash(relative)),
		Name: strings.ReplaceAll(path.Base(stem), "-", " "), Domain: path.Dir(relative),
	}
	switch {
	case (strings.HasSuffix(stem, ".vehicle") || label == "built-in-vehicle") &&
		metadata.Name != "" && metadata.Parts.Kind == yaml.SequenceNode:
		card.Kind = nativeVehicle
		card.ID = label + "/vehicle/" + strings.TrimSuffix(stem, ".vehicle")
		card.Name = nativeLabel(metadata.Title, metadata.Name, strings.TrimSuffix(card.Name, ".vehicle"))
		card.Terms = append(card.Terms, metadata.Kind, nativeVehicle)
	case metadata.Scene.Name != "" && (metadata.Schema == schemaURL ||
		metadata.Scene.Set.Things != nil || metadata.Scene.World != nil || metadata.Scene.Terrain.Kind != 0):
		card.Kind = nativeSet
		card.Name = nativeLabel(metadata.Scene.Title, metadata.Scene.Name, card.Name)
		card.Terms = nativeSceneTerms(metadata, kinds)
		facts := authoredNativeEnvironment(metadata)
		card.Environment = &facts
		card.Instances = authoredNativeInstances(metadata)
		card.RecipeKeys = nativeRecipeKeys(metadata)
		card.Waterline = authoredNativeWaterline(metadata)
		if facts.OpenWater {
			card.Terms = append(card.Terms, "open sea", "open water")
		}
		if facts.DryStudio {
			card.Terms = append(card.Terms, "dry studio")
		}
		if facts.Light != "" {
			card.Terms = append(card.Terms, facts.Light)
		}
		for name := range metadata.Scene.Cameras {
			card.Cameras = append(card.Cameras, name)
		}
		slices.Sort(card.Cameras)
		card.Cameras = card.Cameras[:min(len(card.Cameras), 32)]
		var filmWide float64
		if node := metadata.Scene.Film["wide"]; node.Kind == yaml.ScalarNode {
			_ = node.Decode(&filmWide)
		}
		for _, name := range card.Cameras {
			node := metadata.Scene.Cameras[name]
			card.CameraViews = append(card.CameraViews, authoredCameraView(name, &node, filmWide))
		}
	default:
		return nativeEvidence{}, false
	}
	if card.Domain == "." {
		card.Domain = nativeSet
		if card.Kind == nativeVehicle {
			card.Domain = nativeVehicle
		}
	}
	extendNativeCard(root, stem, &card)
	return card, true
}

// authoredCameraView extracts the authored camera information available to the planner.
func authoredCameraView(name string, node *yaml.Node, filmWide float64) nativeCameraView {
	view := nativeCameraView{Name: name}
	var raw struct {
		Title    string `yaml:"title"`
		Location struct {
			At []float64 `yaml:"at"`
		} `yaml:"location"`
		Orientation struct {
			LookAt []float64 `yaml:"look_at"`
		} `yaml:"orientation"`
	}
	if node.Decode(&raw) == nil {
		view.Title = nativeLabel(raw.Title)
		view.Eye, view.Target = finiteNativeTriple(raw.Location.At), finiteNativeTriple(raw.Orientation.LookAt)
	}
	if filmWide > 0 && filmWide < 360 {
		view.Wide = filmWide
	}
	return view
}

// finiteNativeTriple accepts a coordinate triple only within the planner’s magnitude limit.
func finiteNativeTriple(values []float64) []float64 {
	if len(values) == 3 && math.Abs(values[0]) <= 1e9 && math.Abs(values[1]) <= 1e9 && math.Abs(values[2]) <= 1e9 {
		return values
	}
	return nil
}

// readNativeEvidenceFile reads a regular file under the evidence root within the byte limit.
func readNativeEvidenceFile(root *os.Root, name string, limit int64) ([]byte, bool) {
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, false
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	return raw, err == nil && int64(len(raw)) <= limit
}

// extendNativeCard adds optional accompanying evidence to an existing card.
func extendNativeCard(root *os.Root, stem string, card *nativeEvidence) {
	raw, ok := readNativeEvidenceFile(root, stem+".native.yaml", 8<<10)
	if !ok {
		return
	}
	var note struct {
		Summary        string           `yaml:"summary"`
		Tags           []string         `yaml:"tags"`
		PlacementNotes string           `yaml:"placement_notes"`
		Landmarks      []nativeLandmark `yaml:"landmarks"`
		SizeMetres     []float64        `yaml:"size_m"`
	}
	if yaml.Unmarshal(raw, &note) != nil {
		return
	}
	card.Summary = nativeText(note.Summary, 280)
	card.PlacementNotes = nativeText(note.PlacementNotes, 700)
	if size := finiteNativeTriple(note.SizeMetres); len(size) == 3 && size[0] > 0 && size[1] > 0 && size[2] > 0 {
		card.SizeMetres = size
	}
	for _, term := range note.Tags[:min(len(note.Tags), 16)] {
		card.Terms = append(card.Terms, nativeLabel(term))
	}
	for _, mark := range note.Landmarks[:min(len(note.Landmarks), 12)] {
		mark.Name, mark.Note = nativeLabel(mark.Name), nativeText(mark.Note, 220)
		if mark.Name != "" && math.Abs(mark.East) <= 1e8 && math.Abs(mark.North) <= 1e8 && math.Abs(mark.Up) <= 1e8 {
			card.Landmarks = append(card.Landmarks, mark)
		}
	}
}

// nativeLabel chooses the first nonempty trimmed label.
func nativeLabel(values ...string) string {
	for _, value := range values {
		if words := strings.TrimSpace(value); words != "" {
			return nativeText(words, 120)
		}
	}
	return ""
}

// nativeText normalizes and limits text before sending it to the model.
func nativeText(value string, limit int) string {
	words := strings.Join(strings.Fields(value), " ")
	runes := []rune(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return -1
		}
		return char
	}, words))
	return string(runes[:min(len(runes), limit)])
}

// nativeSceneTerms derives scene search terms from authored metadata and known kinds.
func nativeSceneTerms(metadata nativeSceneMetadata, kinds map[string]string) []string {
	terms := []string{metadata.Scene.Setting}
	if metadata.Scene.Terrain.Kind != 0 {
		terms = append(terms, "terrain")
	}
	for _, parts := range []map[string]map[string]yaml.Node{
		metadata.Scene.Recipes, metadata.Scene.Set.Things, metadata.Scene.Set.Stands,
	} {
		for name, fields := range parts {
			terms = append(terms, nativeLabel(name))
			for _, key := range []string{"kind", "recipe"} {
				if field := fields[key]; field.Kind == yaml.ScalarNode {
					terms = append(terms, nativeLabel(field.Value))
					if owner := kinds[field.Value]; owner != "" {
						terms = append(terms, strings.TrimPrefix(owner, moduleName+"/"))
					}
				}
			}
		}
	}
	for _, key := range []string{"ocean", "water", "spheres", "boxes", "voxels"} {
		if _, present := metadata.Scene.World[key]; present {
			terms = append(terms, key)
		}
	}
	slices.Sort(terms)
	return slices.Compact(terms)
}
