package edits

import (
	"fmt"
	"slices"
	"time"

	"github.com/slayer-engine/slash/rash/setdoc"
	yaml "gopkg.in/yaml.v3"
)

// PrepareCameraSelection checks an exact move-to-first of one authored camera.
// Native stills use that order. Other order-only edits do not pass this check.
func (session *Session) PrepareCameraSelection(source, words, model, name string, data []byte, elapsed time.Duration) (*Revision, *setdoc.Document, error) {
	if _, err := session.Refresh(); err != nil {
		return nil, nil, err
	}
	before := session.document
	if before.Hash() != source {
		return nil, nil, ErrStaleRevision
	}
	after, err := setdoc.NewDocument(before.Name(), data)
	if err != nil {
		return nil, nil, err
	}
	if err := checkCameraSelection(before.Bytes(), after.Bytes(), name); err != nil {
		return nil, nil, err
	}
	report, err := session.judge.Check(before, after, nil)
	if err != nil {
		return nil, nil, err
	}
	if !report.Applied() {
		return nil, nil, fmt.Errorf("camera selection refused by Slayer: %s", report.Line())
	}
	turn := &Turn{words: words, contract: RevisionName, version: 1, checkpoint: model,
		state: source, before: source, after: after.Hash(), line: "selected authored camera " + name,
		report: report, elapsed: elapsed}
	pending := &Revision{session: session, turn: turn, found: &finding{after: after, report: report}}
	return pending, after, nil
}

// checkCameraSelection checks that the authored camera edit changed only the requested selection.
func checkCameraSelection(before, after []byte, name string) error {
	var expected, actual yaml.Node
	if err := yaml.Unmarshal(before, &expected); err != nil {
		return err
	}
	if err := yaml.Unmarshal(after, &actual); err != nil {
		return err
	}
	if len(expected.Content) != 1 || len(actual.Content) != 1 {
		return fmt.Errorf("a camera selection needs one scene document")
	}
	cameras := authoredCameraNode(authoredCameraNode(expected.Content[0], "scene"), "cameras")
	if cameras == nil || cameras.Kind != yaml.MappingNode {
		return fmt.Errorf("the source has no authored cameras")
	}
	index := -1
	keys := map[string]bool{}
	for i := 0; i < len(cameras.Content); i += 2 {
		key := cameras.Content[i].Value
		if keys[key] {
			return fmt.Errorf("the source has an ambiguous authored camera %q", key)
		}
		keys[key] = true
		if key == name {
			index = i
		}
	}
	if index < 0 {
		return fmt.Errorf("the source has no authored camera %q", name)
	}
	if index == 0 {
		return fmt.Errorf("camera %q is already first", name)
	}
	key, value := cameras.Content[index], cameras.Content[index+1]
	copy(cameras.Content[2:index+2], cameras.Content[:index])
	cameras.Content[0], cameras.Content[1] = key, value
	if !sameAuthoredTree(&expected, &actual) {
		return fmt.Errorf("the selection must move only camera %q to the first position", name)
	}
	return nil
}

// authoredCameraNode finds an authored camera member in its YAML mapping.
func authoredCameraNode(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}

// Compare ordered YAML data while ignoring the writer's formatting.
func sameAuthoredTree(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Value == b.Value && a.Anchor == b.Anchor &&
		slices.EqualFunc(a.Content, b.Content, sameAuthoredTree)
}
