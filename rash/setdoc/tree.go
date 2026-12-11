package setdoc

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	// tagInt is the YAML tag of a whole number.
	tagInt = "!!int"

	// tagFloat is the YAML tag of a number with a fraction or exponent.
	tagFloat = "!!float"

	// flowOpen is the byte that opens a flow mapping.
	flowOpen = '{'

	// pairSeparator sits between a key and its value.
	pairSeparator = ": "

	// flowSeparator sits between the pairs of a flow mapping.
	flowSeparator = ", "
)

// newline ends a line of a source.
var newline = []byte("\n")

// notANumber stands for every NaN when values are compared, because a
// NaN is not equal to itself and two documents that both hold one have
// not changed.
type notANumber struct{}

// topMapping is the mapping a document node holds at its top.
func topMapping(root *yaml.Node) *yaml.Node {
	return root.Content[0]
}

// member is the value under key in the mapping node, and whether the
// key is there. A node that is not a mapping has no members.
func member(node *yaml.Node, key string) (*yaml.Node, bool) {
	if node.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1], true
		}
	}
	return nil, false
}

// lookup is the node reached from node by keys, and whether every key
// was there. No keys reach node itself.
func lookup(node *yaml.Node, keys []string) (*yaml.Node, bool) {
	for _, k := range keys {
		var ok bool
		node, ok = member(node, k)
		if !ok {
			return nil, false
		}
	}
	return node, true
}

// isNumber says whether node is a scalar that YAML reads as a number.
func isNumber(node *yaml.Node) bool {
	tag := node.ShortTag()
	return node.Kind == yaml.ScalarNode && (tag == tagInt || tag == tagFloat)
}

// offset is the byte offset in source where node starts, by its line
// and its column counted in characters, and whether source has that
// place. Lines are counted by newline only, so a source whose lines the
// YAML reader counts otherwise has no place for its later nodes.
func offset(source []byte, node *yaml.Node) (int, bool) {
	lines := bytes.SplitAfter(source, newline)
	if node.Line > len(lines) {
		return 0, false
	}
	start := 0
	for _, line := range lines[:node.Line-1] {
		start += len(line)
	}
	column := 1
	for index := range string(lines[node.Line-1]) {
		if column == node.Column {
			return start + index, true
		}
		column++
	}
	return 0, false
}

// splice is source with the bytes from start up to end replaced by
// text, in a new slice.
func splice(source []byte, start, end int, text string) []byte {
	return slices.Concat(source[:start], []byte(text), source[end:])
}

// replaceNumber is source with the literal of the number node replaced
// by text, or nil when source does not hold that literal where the node
// says it starts.
func replaceNumber(source []byte, node *yaml.Node, text string) []byte {
	start, ok := offset(source, node)
	if !ok || !bytes.HasPrefix(source[start:], []byte(node.Value)) {
		return nil
	}
	return splice(source, start, start+len(node.Value), text)
}

// spellKey is key as it is written in a mapping: in double quotes, as
// JSON writes a string, when quoted, plain otherwise. It says false for
// a key that is not valid text.
func spellKey(key string, quoted bool) (string, bool) {
	if !quoted {
		return key, true
	}
	spelled, err := json.Marshal(key)
	return string(spelled), err == nil
}

// indentAt is the spaces that put a new line under the character of
// source at offset at.
func indentAt(source []byte, at int) string {
	line := source[bytes.LastIndex(source[:at], newline)+1 : at]
	return strings.Repeat(" ", utf8.RuneCount(line))
}

// addKey is source with the pair key and the number spelled text put
// in at the start of the mapping node, written as that mapping is
// written, or nil when that cannot be done.
func addKey(source []byte, parent *yaml.Node, key, text string) []byte {
	if len(parent.Content) == 0 {
		return addToEmpty(source, parent, key, text)
	}
	first := parent.Content[0]
	spelled, ok := spellKey(key, first.Style&yaml.DoubleQuotedStyle != 0)
	at, found := offset(source, first)
	if !ok || !found {
		return nil
	}
	pair := spelled + pairSeparator + text
	if parent.Style&yaml.FlowStyle != 0 {
		return splice(source, at, at, pair+flowSeparator)
	}
	return splice(source, at, at, pair+"\n"+indentAt(source, at))
}

// addToEmpty is source with the pair put just inside the braces of the
// empty flow mapping node, the key in double quotes, or nil when source
// has no brace where the node starts.
func addToEmpty(source []byte, parent *yaml.Node, key, text string) []byte {
	spelled, ok := spellKey(key, true)
	at, found := offset(source, parent)
	if !ok || !found || source[at] != flowOpen {
		return nil
	}
	return splice(source, at+1, at+1, spelled+pairSeparator+text)
}

// held says whether after is before with value at path and nothing
// else changed: no path is changed but path and the mappings above it
// (an empty mapping that gains its first key is a value that changed),
// and the number at path is value.
func held(before, after *Document, path *Path, value float64) bool {
	changed, err := before.Changed(after)
	if err != nil {
		return false
	}
	target := path.String()
	for _, name := range changed {
		if name != target && !strings.HasPrefix(target, name+pathSeparator) {
			return false
		}
	}
	got, err := after.Number(path)
	return err == nil && got == value
}

// values is every value in the document, by dotted path. A mapping
// with keys is not a value of its own; its keys are. Anything else is a
// value at its path, a sequence whole.
func values(document *Document) (map[string]any, error) {
	found := make(map[string]any)
	err := children(topMapping(document.root), "", found)
	if err != nil {
		return nil, err
	}
	return found, nil
}

// children adds the values under each key of the mapping node to out.
func children(node *yaml.Node, prefix string, out map[string]any) error {
	for i := 0; i+1 < len(node.Content); i += 2 {
		name := node.Content[i].Value
		if prefix != "" {
			name = prefix + pathSeparator + name
		}
		err := flatten(node.Content[i+1], name, out)
		if err != nil {
			return err
		}
	}
	return nil
}

// flatten adds the value of node at prefix to out, or, for a mapping
// with keys, the values below it.
func flatten(node *yaml.Node, prefix string, out map[string]any) error {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind == yaml.MappingNode && len(node.Content) > 0 {
		return children(node, prefix, out)
	}
	var value any
	err := node.Decode(&value)
	if err != nil {
		return fmt.Errorf(
			"rash/setdoc: the value at %s is not readable: %w", prefix, err)
	}
	out[prefix] = normal(value)
	return nil
}

// normal is value with every number read as a float64, so that 1 and
// 1.0 compare equal, also inside sequences and mappings.
func normal(value any) any {
	switch x := value.(type) {
	case []any:
		y := make([]any, len(x))
		for i, k := range x {
			y[i] = normal(k)
		}
		return y
	case map[string]any:
		y := make(map[string]any, len(x))
		for k, z := range x {
			y[k] = normal(z)
		}
		return y
	}
	return scalar(value)
}

// scalar is value as a float64 when it is a number, notANumber when it
// is a NaN, and value as it was otherwise.
func scalar(value any) any {
	x := reflect.ValueOf(value)
	switch {
	case x.CanInt():
		return float64(x.Int())
	case x.CanUint():
		return float64(x.Uint())
	case x.CanFloat() && math.IsNaN(x.Float()):
		return notANumber{}
	case x.CanFloat():
		return x.Float()
	}
	return value
}
