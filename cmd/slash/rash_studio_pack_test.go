package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const subjectTestAnchor = `{"scene":{"name":"studio","setting":"space","light":"none","film":{"width":320,"height":192,"rays":2,"wide":46,"exposure":1},"cameras":{"studio":{"location":{"at":[7,-13,6]},"orientation":{"look_at":[0,0,1.1]}}},"set":{"things":{}},"world":{"unit":1,"materials":{"blue":{"colour":{"srgb_linear":[0.05,0.16,0.55]},"source":"eye"}},"boxes":{},"spheres":{},"lamps":{"key":{"at":[-4,-5,7],"temperature":4900,"strength":65,"radius":0.5,"source":"eye"}}}}}`
const subjectTestReply = `{"things":{},"boxes":{"stand":{"middle":[0,0,0.5],"size":[4,3,1],"material":"blue","source":"eye"}},"spheres":{},"cannot_express":["sound"]}`

// anchorFolder is a studio pack folder holding the text as its anchor, and
// the digest of that text.
func anchorFolder(t *testing.T, text string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "data/studio-anchor.json", text)
	return dir, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

// TestAnAnchorThatIsMissingUnreadableOrNotAStudioSceneIsRefused
//
//	tests: openStudioAnchor, studioAnchor.fields
//	behaviour: no file, a list, null, another schema, no set or world and a bad scene each refuse
//	added: 2026-12-11
//	anti-test of: TestStudioSubjectPackKeepsThePinnedSceneAcrossTurns
func TestAnAnchorThatIsMissingUnreadableOrNotAStudioSceneIsRefused(t *testing.T) {
	// A pack that opened any anchor whose digest matched passes the pinned
	// scene test and fails here.
	if _, err := openStudioAnchor(t.TempDir(), "digest"); err == nil {
		t.Error("a missing anchor was opened")
	}
	for name, text := range map[string]string{
		"list":         `[]`,
		"null":         `null`,
		"other schema": `{"` + schemaKey + `":"https://example.invalid/other.json","scene":{}}`,
		"no set":       `{"scene":{"name":"x"}}`,
		"unreadable":   `{"scene":{"set":{},"world":{},"bogus":1}}`,
	} {
		dir, digest := anchorFolder(t, text)
		if _, err := openStudioAnchor(dir, digest); err == nil {
			t.Errorf("%s: the anchor was opened", name)
		}
	}
}

// TestStudioSubjectPackKeepsThePinnedSceneAcrossTurns
//
//	tests: openStudioAnchor, studioAnchor.compose
//	behaviour: a digest-checked anchor takes each turn's subjects afresh and refuses extra branches
//	added: 2026-12-11
func TestStudioSubjectPackKeepsThePinnedSceneAcrossTurns(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "data/studio-anchor.json", subjectTestAnchor)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(subjectTestAnchor)))
	if _, err := openStudioAnchor(dir, "wrong"); err == nil {
		t.Fatal("changed studio accepted")
	}
	anchor, err := openStudioAnchor(dir, digest)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stand", "block"} {
		body, err := anchor.compose(strings.Replace(subjectTestReply, "stand", name, 1))
		if err != nil {
			t.Fatal(err)
		}
		answer, omissions, err := (rashSession{}).check(body, request{})
		if err != nil || len(omissions) != 1 {
			t.Fatal(omissions, err)
		}
		wants(t, answer, name+":", "studio:", "key:", "width: 320")
		if name == "block" && strings.Contains(answer, "stand:") {
			t.Fatal("previous turn leaked into the studio")
		}
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(subjectTestReply), &fields); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"lamps", "materials", "film", "cameras", "world", "set"} {
		fields[forbidden] = map[string]any{}
		raw, _ := json.Marshal(fields)
		if _, err := anchor.compose(string(raw)); err == nil {
			t.Fatal("accepted extra " + forbidden)
		}
		delete(fields, forbidden)
	}
	for _, raw := range []string{subjectTestReply + " extra", strings.Replace(subjectTestReply, `"things":{}`, `"things":{},"things":{}`, 1), strings.Replace(subjectTestReply, `["sound"]`, `[null]`, 1), strings.Replace(subjectTestReply, `"things":{}`, `"things":null`, 1)} {
		if _, err := anchor.compose(raw); err == nil {
			t.Fatal(raw)
		}
	}
}

// TestSpheresAndMetricPlacedThingsAreTakenIntoTheStudio
//
//	tests: studioAnchor.compose, studioSubjectFields
//	behaviour: a named sphere and a thing placed in metres on all three axes are composed into the scene
//	added: 2026-12-11
//	anti-test of: TestStudioSubjectPackLimitsChangesToNamedStaticGeometry
func TestSpheresAndMetricPlacedThingsAreTakenIntoTheStudio(t *testing.T) {
	// A pack that took no subject passes the limits test and fails here.
	anchor := &studioAnchor{raw: []byte(subjectTestAnchor)}
	sphere := strings.Replace(subjectTestReply, `"spheres":{}`,
		`"spheres":{"ball":{"middle":[0,0,1],"radius":1,"material":"blue","source":"eye"}}`, 1)
	body, err := anchor.compose(sphere)
	if err != nil || !strings.Contains(body, `"spheres":{"ball"`) {
		t.Fatalf("a sphere gave %q, %v", body, err)
	}
	const metres = `{"unit":"m","value":0}`
	thing := strings.Replace(subjectTestReply, `"things":{}`,
		`"things":{"art":{"kind":"pebble","seed":1,"position":{"east":`+metres+`,"north":`+metres+`,"up":`+metres+`}}}`, 1)
	if body, err := anchor.compose(thing); err != nil || !strings.Contains(body, `"art"`) {
		t.Fatalf("a thing gave %q, %v", body, err)
	}
	for name, bad := range map[string]string{
		"empty thing":    `"things":{"art":{}}`,
		"thing in feet":  `"things":{"art":{"kind":"pebble","seed":1,"position":{"east":{"unit":"ft","value":0},"north":` + metres + `,"up":` + metres + `}}}`,
		"missing marker": `"things":{"art":{"kind":"pebble","seed":1,"position":{"east":{"unit":"m"},"north":` + metres + `,"up":` + metres + `}}}`,
	} {
		if _, err := anchor.compose(strings.Replace(subjectTestReply, `"things":{}`, bad, 1)); err == nil {
			t.Errorf("%s was composed", name)
		}
	}
}

// TestStudioSubjectPackLimitsChangesToNamedStaticGeometry
//
//	tests: studioAnchor.compose, studioSubjectFields
//	behaviour: extra placement fields, unknown materials, repeated names and moved things are refused
//	added: 2026-12-11
func TestStudioSubjectPackLimitsChangesToNamedStaticGeometry(t *testing.T) {
	anchor := &studioAnchor{raw: []byte(subjectTestAnchor)}
	for _, raw := range []string{
		strings.Replace(subjectTestReply, `"source":"eye"`, `"source":"eye","heading":1`, 1),
		strings.Replace(subjectTestReply, `"material":"blue"`, `"material":"unknown"`, 1),
		strings.Replace(subjectTestReply, `"spheres":{}`, `"spheres":{"stand":{"middle":[0,0,1],"radius":1,"material":"blue","source":"eye"}}`, 1),
		strings.Replace(subjectTestReply, `"things":{}`, `"things":{"art":{"kind":"pebble","seed":1,"position":{"east":{"unit":"mm","value":2}}}}`, 1),
	} {
		if _, err := anchor.compose(raw); err == nil {
			t.Fatal(raw)
		}
	}
	occupied := &studioAnchor{raw: []byte(strings.Replace(subjectTestAnchor, `"things":{}`, `"things":{"existing":{}}`, 1))}
	if _, err := occupied.compose(subjectTestReply); err == nil {
		t.Fatal("occupied anchor silently overwritten")
	}
}
