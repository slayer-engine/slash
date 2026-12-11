// Package setdoc holds one set file as its YAML tree, so that an edit
// changes one value and leaves order, comments and every other value as
// they were.
package setdoc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// pathSeparator joins the keys of a path when it is printed.
	pathSeparator = "."

	// floatFormat is the strconv format that never uses an exponent.
	floatFormat = 'f'

	// shortestPrecision asks strconv for the fewest digits that read
	// back to the same float64.
	shortestPrecision = -1

	// floatBits is the width of the float64 a number is read into.
	floatBits = 64
)

// Path names one value in a set file by the mapping keys that lead to
// it, outermost first.
type Path struct {
	keys []string
}

// NewPath makes the path through keys. It refuses no keys at all and
// any empty key.
func NewPath(keys ...string) (*Path, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf(
			"rash/setdoc: path refused, it needs a key")
	}
	if slices.Contains(keys, "") {
		return nil, fmt.Errorf(
			"rash/setdoc: path refused, a key was empty")
	}
	return &Path{keys: slices.Clone(keys)}, nil
}

// String is the path with a dot between its keys, as it is printed and
// recorded.
func (path *Path) String() string {
	return strings.Join(path.keys, pathSeparator)
}

// Document is one set file: the name it was read under, the bytes it
// was read from and their YAML tree. A Document is never changed after
// it is made; an edit gives a new one.
type Document struct {
	name   string
	root   *yaml.Node
	source []byte
}

// NewDocument reads source as the set file called name. It refuses
// source that is not YAML, that holds more than one document, or whose
// top level is not a mapping.
func NewDocument(name string, source []byte) (*Document, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	root := new(yaml.Node)
	err := decoder.Decode(root)
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf(
			"rash/setdoc: %s is empty, a mapping was needed", name)
	}
	if err != nil {
		return nil, fmt.Errorf(
			"rash/setdoc: %s is not YAML: %w", name, err)
	}
	err = decoder.Decode(new(yaml.Node))
	if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf(
			"rash/setdoc: %s holds more than one YAML document, "+
				"one was needed", name)
	}
	if topMapping(root).Kind != yaml.MappingNode {
		return nil, fmt.Errorf(
			"rash/setdoc: %s is not a mapping at its top", name)
	}
	return &Document{
		name: name, root: root, source: slices.Clone(source),
	}, nil
}

// Name is the file name the document was read under.
func (document *Document) Name() string {
	return document.name
}

// Bytes is the document as it is written: the bytes it was read from,
// with each edit put in place and every other byte as it was.
func (document *Document) Bytes() []byte {
	return slices.Clone(document.source)
}

// Hash is the SHA-256 of Bytes, in hex.
func (document *Document) Hash() string {
	sum := sha256.Sum256(document.source)
	return hex.EncodeToString(sum[:])
}

// Has says whether the document holds a value at path.
func (document *Document) Has(path *Path) bool {
	_, ok := lookup(topMapping(document.root), path.keys)
	return ok
}

// Number is the number at path. It refuses a path that is not there and
// a value that is not a number.
func (document *Document) Number(path *Path) (float64, error) {
	node, ok := lookup(topMapping(document.root), path.keys)
	if !ok {
		return 0, fmt.Errorf(
			"rash/setdoc: %s has nothing at %s, a number was needed",
			document.name, path)
	}
	if !isNumber(node) {
		return 0, fmt.Errorf(
			"rash/setdoc: %s at %s is not a number", document.name, path)
	}
	var value float64
	err := node.Decode(&value)
	if err != nil {
		return 0, fmt.Errorf(
			"rash/setdoc: %s at %s is not readable as a number: %w",
			document.name, path, err)
	}
	return value, nil
}

// Keys is the keys of the mapping at path, in the file's own order. It
// refuses a path that is not there and a value that is not a mapping.
func (document *Document) Keys(path *Path) ([]string, error) {
	node, ok := lookup(topMapping(document.root), path.keys)
	if !ok {
		return nil, fmt.Errorf(
			"rash/setdoc: %s has nothing at %s, a mapping was needed",
			document.name, path)
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf(
			"rash/setdoc: %s at %s is not a mapping", document.name, path)
	}
	names := make([]string, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		names = append(names, node.Content[i].Value)
	}
	return names, nil
}

// WithNumber is a copy of the document with value at path. Where the
// last key is absent and its parent mapping is there, the key is added
// at the start of that mapping, written as that mapping is written. It
// refuses a path whose parent is not a mapping, a value already there
// that is not a number, and a number it cannot place without disturbing
// the rest of the file.
func (document *Document) WithNumber(path *Path, value float64) (*Document, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, fmt.Errorf(
			"rash/setdoc: %s at %s refused, %v is not finite",
			document.name, path, value)
	}
	last := len(path.keys) - 1
	parent, ok := lookup(topMapping(document.root), path.keys[:last])
	if !ok || parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf(
			"rash/setdoc: %s at %s refused, its parent is not a mapping",
			document.name, path)
	}
	text := strconv.FormatFloat(
		value, floatFormat, shortestPrecision, floatBits)
	slot, found := member(parent, path.keys[last])
	var spliced []byte
	switch {
	case !found:
		spliced = addKey(document.source, parent, path.keys[last], text)
	case isNumber(slot):
		spliced = replaceNumber(document.source, slot, text)
	default:
		return nil, fmt.Errorf(
			"rash/setdoc: %s at %s refused, the value there is not a number",
			document.name, path)
	}
	return document.placed(spliced, path, value)
}

// placed reads spliced, the document's bytes with an edit put in
// place, as a Document, and gives it only if the edit held: the one
// path changed is path, and the number there is value. A nil spliced is
// an edit that could not be placed; it reads as empty and is refused.
func (document *Document) placed(
	spliced []byte, path *Path, value float64,
) (*Document, error) {
	result, err := NewDocument(document.name, spliced)
	if err == nil && held(document, result, path, value) {
		return result, nil
	}
	return nil, fmt.Errorf(
		"rash/setdoc: %s at %s refused, the number could not be "+
			"placed in the file without disturbing it",
		document.name, path)
}

// Changed is the paths, dotted and sorted, whose values differ between
// the document and other, comparing the values and not the bytes: a key
// in one and not the other, or a scalar that reads differently. Order,
// comments and number spelling (1.0 against 1) are not differences.
func (document *Document) Changed(other *Document) ([]string, error) {
	before, err := values(document)
	if err != nil {
		return nil, err
	}
	after, err := values(other)
	if err != nil {
		return nil, err
	}
	names := slices.Concat(
		slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)),
	)
	slices.Sort(names)
	var changed []string
	for _, name := range slices.Compact(names) {
		x, inBefore := before[name]
		y, inAfter := after[name]
		if inBefore != inAfter || !reflect.DeepEqual(x, y) {
			changed = append(changed, name)
		}
	}
	return changed, nil
}
