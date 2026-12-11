package setdoc

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"
)

// SequenceNumbers reads the finite numbers in an explicitly written sequence.
func (document *Document) SequenceNumbers(path *Path) ([]float64, error) {
	sequence, ok := lookup(topMapping(document.root), path.keys)
	if !ok || sequence.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("rash/setdoc: %s at %s needs a sequence", document.name, path)
	}
	result := make([]float64, len(sequence.Content))
	for index, node := range sequence.Content {
		if !isNumber(node) || node.Decode(&result[index]) != nil || !finiteSequenceNumber(result[index]) {
			return nil, fmt.Errorf("rash/setdoc: %s at %s needs finite numbers", document.name, path)
		}
	}
	return result, nil
}

// SequenceNumberChange replaces an existing scalar in a numeric sequence.
type SequenceNumberChange struct {
	Path  *Path
	Index int
	Value float64
}

// WithSequenceNumbers applies numeric edits together, preserving every
// byte outside the addressed scalars.
func (document *Document) WithSequenceNumbers(changes []SequenceNumberChange) (*Document, error) {
	type slot struct {
		start, end int
		value      float64
	}
	slots := make([]slot, 0, len(changes))
	for _, change := range changes {
		if change.Path == nil || !finiteSequenceNumber(change.Value) {
			return nil, fmt.Errorf("rash/setdoc: a sequence edit needs a path and finite number")
		}
		sequence, ok := lookup(topMapping(document.root), change.Path.keys)
		if !ok || sequence.Kind != yaml.SequenceNode || change.Index < 0 || change.Index >= len(sequence.Content) {
			return nil, fmt.Errorf("rash/setdoc: no sequence slot %d at %s", change.Index, change.Path)
		}
		node := sequence.Content[change.Index]
		start, written := offset(document.source, node)
		if !written || !isNumber(node) || !bytes.HasPrefix(document.source[start:], []byte(node.Value)) {
			return nil, fmt.Errorf("rash/setdoc: the slot at %s is not a written number", change.Path)
		}
		slots = append(slots, slot{start, start + len(node.Value), change.Value})
	}
	slices.SortFunc(slots, func(a, b slot) int { return cmp.Compare(a.start, b.start) })
	var revised bytes.Buffer
	revised.Grow(len(document.source))
	at := 0
	for _, item := range slots {
		if item.start < at {
			return nil, fmt.Errorf("rash/setdoc: sequence edits address the same slot")
		}
		revised.Write(document.source[at:item.start])
		revised.WriteString(strconv.FormatFloat(item.value, floatFormat, shortestPrecision, floatBits))
		at = item.end
	}
	revised.Write(document.source[at:])
	return NewDocument(document.name, revised.Bytes())
}

// finiteSequenceNumber excludes infinities and NaN from sequence edit values.
func finiteSequenceNumber(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
