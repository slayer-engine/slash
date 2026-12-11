// Package contract says what a contract is: one narrow kind of edit a
// model may be asked for, with the state it is shown, the shape its
// answer must have, and the code that applies the answer to a scene.
package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// objectOpen is the byte every JSON object begins with.
const objectOpen = '{'

// State is the small piece of a scene a model is shown, as canonical
// JSON: the same value always gives the same bytes.
type State struct {
	wire []byte
}

// NewState makes the state from value, which must marshal to a JSON
// object. Keys are written in sorted order.
func NewState(value any) (*State, error) {
	wire, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("rash/contract: the state value did not "+
			"marshal to JSON, which was needed: %w", err)
	}
	canonical := jsontext.Value(wire)
	if canonical.Canonicalize() != nil || canonical[0] != objectOpen {
		return nil, fmt.Errorf("rash/contract: the state value marshalled to "+
			"%.20s, but a canonical JSON object was needed", wire)
	}
	return &State{wire: canonical}, nil
}

// JSON is the state's bytes, as sent to a model and as recorded.
func (state *State) JSON() []byte {
	return slices.Clone(state.wire)
}

// Hash is the SHA-256 of JSON, in hex.
func (state *State) Hash() string {
	sum := sha256.Sum256(state.wire)
	return hex.EncodeToString(sum[:])
}

// Action is one edit a model proposed under a contract, already parsed,
// or the empty action.
type Action interface {
	// Empty says the model declined: the request was a question, or
	// there was nothing to change.
	Empty() bool
	// Line is the action in one line, for a person to read.
	Line() string
	// JSON is the action as it is recorded.
	JSON() []byte
}

// Contract is one kind of edit.
type Contract interface {
	// Name is the contract's name, as recorded with every action.
	Name() string
	// Version is the version of the action's shape. A changed shape is
	// a new version.
	Version() int
	// Instruction is the fixed text a model is given before the state.
	Instruction() string
	// Cut is the state of document that a model is shown. It refuses a
	// scene the contract cannot edit.
	Cut(document *setdoc.Document) (*State, error)
	// Schema is the JSON schema of an answer, cut to state: a model can
	// name only what state holds.
	Schema(state *State) ([]byte, error)
	// Parse reads a model's reply as exactly one action against state.
	// A reply of any other shape is refused.
	Parse(reply []byte, state *State) (Action, error)
	// Resolve applies action to document. It gives the new document and
	// the dotted set paths the action was allowed to change there; an
	// action knows the model's names for things, and only a document
	// says where they are. It does all arithmetic and refuses a result
	// outside the contract's bounds. The empty action gives document
	// back and no paths.
	Resolve(document *setdoc.Document, action Action) (*setdoc.Document, []string, error)
}
