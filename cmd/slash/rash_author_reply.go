package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/stage"
)

// exactAuthorAnswer reads the two required fields of a cloud reply.
func exactAuthorAnswer(text string) (rashReply, bool) {
	decoder := json.NewDecoder(strings.NewReader(text))
	if start, err := decoder.Token(); err != nil || start != json.Delim('{') {
		return rashReply{}, false
	}
	fields, err := authorFields(decoder)
	if err != nil || len(fields) != 2 {
		return rashReply{}, false
	}
	var answer rashReply
	setErr := json.Unmarshal(fields["set"], &answer.Set)
	cannot, valid := authorOmissions(fields["cannot_express"])
	if setErr != nil || answer.Set == nil || !valid {
		return rashReply{}, false
	}
	answer.Cannot = cannot
	return answer, true
}

// authorOmissions accepts a list of strings, including an empty list.
func authorOmissions(raw json.RawMessage) ([]string, bool) {
	var entries []*string
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, false
	}
	text := make([]string, len(entries))
	for index, entry := range entries {
		if entry == nil {
			return nil, false
		}
		text[index] = *entry
	}
	return text, true
}

// authorFields requires each key once and no data after the object.
func authorFields(decoder *json.Decoder) (map[string]json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		key, err := decoder.Token()
		name, stringKey := key.(string)
		if err != nil || !stringKey {
			return nil, errors.New("invalid render reply key")
		}
		if _, exists := fields[name]; exists {
			return nil, errors.New("repeated render reply key")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[name] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("more than one render reply")
	}
	return fields, nil
}

// assetBranches are scene branches that can have the renderer open a
// separate file or shelf dataset. Other profile references go through
// the isolated reader's loader.
var assetBranches = [][]string{
	{"terrain", "file"}, {"terrain", "from"}, {"globe"},
	{"moon", "face"}, {"sky", "stars"}, {"climate-normals"},
	{"world", "imports"}, {"world", "voxels"}, {"hud", "theme"},
}

// checkAuthoredSet accepts one self-contained scene. The larger Slayer
// format also knows about jobs, edits and timelines, which are outside
// the scene-set reader used here.
func checkAuthoredSet(fields map[string]any, raw []byte) error {
	if scene, ok := fields["scene"].(map[string]any); ok {
		for _, path := range assetBranches {
			if hasAuthoredPath(scene, path) {
				return fmt.Errorf("external asset reference at scene.%s", strings.Join(path, "."))
			}
		}
	}
	read, err := set.ReadWithProfileAssets(setFileName, raw, denyAuthorAsset)
	if err != nil {
		return err
	}
	if err := checkAuthorTextFonts(read.Texts()); err != nil {
		return err
	}
	_, terrain := read.Ground()
	_, planet := read.Planet()
	_, air := read.GroundlessAir()
	if !read.InSpace() && !terrain && !planet && !air && (!stage.WorldOnly(read) || len(read.Texts()) > 0) {
		return errors.New("this ground scene needs scene.terrain. For an indoor or flat studio with an inline floor, use scene.setting space and place its subjects in metres")
	}
	if undrawn := read.Unrendered(); len(undrawn) > nothing {
		return fmt.Errorf("the renderer cannot draw %s", undrawn[nothing])
	}
	return nil
}

// checkAuthorTextFonts allows only built-in Go fonts for extruded letters.
func checkAuthorTextFonts(text []set.Text) error {
	for _, item := range text {
		switch item.Font() {
		case "go", "go-bold", "go-italic", "go-medium", "go-mono":
		default:
			return errors.New("external asset reference in a text font")
		}
	}
	return nil
}

// denyAuthorAsset is the isolated reader's profile loader.
func denyAuthorAsset(string) (string, []byte, error) {
	return "", nil, errors.New("external assets are outside render authoring")
}

// hasAuthoredPath finds a structural field without matching names of
// scene entities that happen to spell a field in another context.
func hasAuthoredPath(table map[string]any, keys []string) bool {
	for index, key := range keys {
		value, found := table[key]
		if !found {
			return false
		}
		if index == len(keys)-1 {
			return true
		}
		table, _ = value.(map[string]any)
	}
	return false
}

// safeRashText removes terminal control characters from model output.
func safeRashText(text string, multiline bool) string {
	return strings.Map(func(char rune) rune {
		if multiline && (char == '\n' || char == '\t') || !unicode.IsControl(char) {
			return char
		}
		return -1
	}, text)
}
