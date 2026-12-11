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
