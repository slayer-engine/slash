package setdoc

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Text reads a direct string scalar at path.
func (document *Document) Text(path *Path) (string, bool) {
	node, ok := lookup(topMapping(document.root), path.keys)
	if !ok || node.Kind != yaml.ScalarNode || node.ShortTag() != "!!str" {
		return "", false
	}
	return node.Value, true
}

// WithText sets one direct string scalar, or adds it to an existing mapping.
func (document *Document) WithText(path *Path, value string) (*Document, error) {
	last := len(path.keys) - 1
	parent, ok := lookup(topMapping(document.root), path.keys[:last])
	if !ok || parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("rash/setdoc: %s needs an existing mapping at %s", document.name, path)
	}
	spelling := strconv.Quote(value)
	var edited []byte
	if previous, found := member(parent, path.keys[last]); found {
		old, ok := document.Text(path)
		if !ok {
			return nil, fmt.Errorf("rash/setdoc: %s has no direct text at %s", document.name, path)
		}
		if old == value {
			return document, nil
		}
		edited = replaceText(document.source, previous, spelling)
	} else {
		edited = addKey(document.source, parent, path.keys[last], spelling)
	}
	if after, err := NewDocument(document.name, edited); err == nil {
		actual, found := after.Text(path)
		changed, err := document.Changed(after)
		if found && actual == value && err == nil && len(changed) == 1 && changed[0] == path.String() {
			return after, nil
		}
	}
	return nil, fmt.Errorf("rash/setdoc: could not set text at %s in %s without changing other values", path, document.name)
}

// replaceText edits a scalar that can be located exactly in its original spelling.
func replaceText(source []byte, node *yaml.Node, spelling string) []byte {
	old := node.Value
	if node.Anchor != "" || strings.ContainsAny(old, "\r\n") {
		return nil
	}
	switch node.Style {
	case 0:
	case yaml.SingleQuotedStyle:
		old = "'" + strings.ReplaceAll(old, "'", "''") + "'"
	case yaml.DoubleQuotedStyle:
		old = strconv.Quote(old)
	default:
		return nil
	}
	start, found := offset(source, node)
	if !found || !bytes.HasPrefix(source[start:], []byte(old)) {
		return nil
	}
	return splice(source, start, start+len(old), spelling)
}
