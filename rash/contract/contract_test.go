package contract_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/mocks"
	"pgregory.net/rapid"
)

// The generated mocks must satisfy the interfaces they stand in for.
var (
	_ contract.Contract = (*mocks.MockContract)(nil)
	_ contract.Action   = (*mocks.MockAction)(nil)
)

// refusalPrefix opens every refusal this package makes.
const refusalPrefix = "rash/contract:"

// emptyObjectHash is the SHA-256 of the two bytes {}, in hex.
const emptyObjectHash = "44136fa355b3678a1146ad16f7e8649e" +
	"94fb4fc21fe77e8310c060f61caaff8a"

// hexDigestLength is the length of a SHA-256 digest written in hex.
const hexDigestLength = 64

// valueLimit bounds the integers the property tests draw, so that
// adding one to a value cannot overflow.
const valueLimit = 1000

// entryLimit bounds how many entries a property test draws for a map.
const entryLimit = 8

// reversedFields declares its fields in the opposite order to sorted.
type reversedFields struct {
	Zeta  int `json:"zeta"`
	Alpha int `json:"alpha"`
}

// threeKeys is a map whose keys, written in sorted order, are alpha,
// mid and zeta; alpha takes the value given.
func threeKeys(alpha int) map[string]int {
	return map[string]int{"zeta": 3, "alpha": alpha, "mid": 2}
}

// notObjects is values that marshal to JSON but not to an object.
func notObjects() []any {
	return []any{nil, 3, "words", true, []int{1, 2}}
}

// objects is values that marshal to a JSON object.
func objects() []any {
	return []any{
		threeKeys(1),
		reversedFields{Zeta: 3, Alpha: 1},
		&reversedFields{Zeta: 3, Alpha: 1},
		noKeys(),
	}
}

// twoKeys is a map of zeta and alpha, which takes the value given.
func twoKeys(alpha int) map[string]int {
	return map[string]int{"zeta": 3, "alpha": alpha}
}

// noKeys is a map with nothing in it.
func noKeys() map[string]int {
	return map[string]int{}
}

// withFunction is a map holding a value that cannot be marshalled.
func withFunction() map[string]any {
	return map[string]any{"field": func() {}}
}

// withText is withFunction with the function replaced by text.
func withText() map[string]any {
	return map[string]any{"field": "text"}
}

// spaced is JSON text, as the replay model reads a recorded state.
func spaced(text string) jsontext.Value {
	return jsontext.Value(text)
}

// mustState makes the state of value, or stops the test.
func mustState(t *testing.T, value any) *contract.State {
	t.Helper()
	state, err := contract.NewState(value)
	if err != nil {
		t.Fatalf("NewState(%v): %v", value, err)
	}
	return state
}

// TestNewStateWritesKeysInSortedOrder
//
//	tests: NewState, State.JSON
//	behaviour: a map's keys are written in sorted order whatever order the map was built in
//	added: 2026-12-09
func TestNewStateWritesKeysInSortedOrder(t *testing.T) {
	got := string(mustState(t, threeKeys(1)).JSON())
	const want = `{"alpha":1,"mid":2,"zeta":3}`
	if got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

// TestNewStateSortsStructFieldsToo
//
//	tests: NewState, State.JSON
//	behaviour: a struct's fields are written sorted by name, not in the order they are declared
//	added: 2026-12-09
//	anti-test of: TestNewStateWritesKeysInSortedOrder
func TestNewStateSortsStructFieldsToo(t *testing.T) {
	// A NewState that sorts a map's keys and writes a struct's fields as
	// declared passes the positive, which holds a map, and fails here.
	state := mustState(t, reversedFields{Zeta: 3, Alpha: 1})
	const want = `{"alpha":1,"zeta":3}`
	if got := string(state.JSON()); got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

// TestNewStateStructAndMapAgree
//
//	tests: NewState, State.Hash
//	behaviour: a struct and a map of one value hash alike, and a map of another value hashes unlike
//	added: 2026-12-09
//	anti-test of: TestStateHashIsSHA256OfJSONInHex
func TestNewStateStructAndMapAgree(t *testing.T) {
	// A NewState that keeps a struct's declared field order gives the
	// struct other bytes than the map, so a Hash that is the SHA-256 of
	// them passes the positive and gives the two unlike hashes here.
	fromStruct := mustState(t, reversedFields{Zeta: 3, Alpha: 1})
	fromMap := mustState(t, twoKeys(1))
	if fromStruct.Hash() != fromMap.Hash() {
		t.Fatalf("struct and map of one value differ in hash")
	}
	other := mustState(t, twoKeys(2))
	if fromStruct.Hash() == other.Hash() {
		t.Fatalf("a different value gave the same hash")
	}
}

// TestNewStateRefusesWhatIsNotAnObject
//
//	tests: NewState
//	behaviour: nil, numbers, text, booleans and lists are refused, with no state given back
//	added: 2026-12-09
//	anti-test of: TestNewStateAcceptsObjects
func TestNewStateRefusesWhatIsNotAnObject(t *testing.T) {
	for _, value := range notObjects() {
		state, err := contract.NewState(value)
		if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
			t.Errorf("NewState(%v) err = %v, want a refusal", value, err)
		}
		if state != nil {
			t.Errorf("NewState(%v) = %v, want nil on a refusal", value, state)
		}
	}
}

// TestNewStateAcceptsObjects
//
//	tests: NewState
//	behaviour: maps, structs, pointers to structs and the empty map each make a state
//	added: 2026-12-09
func TestNewStateAcceptsObjects(t *testing.T) {
	for _, value := range objects() {
		state, err := contract.NewState(value)
		if err != nil || state == nil {
			t.Errorf("NewState(%v) = %v, %v, want a state", value, state, err)
		}
	}
}

// TestNewStateRefusesWhatWillNotMarshal
//
//	tests: NewState
//	behaviour: a value holding a function does not marshal and is refused with no state
//	added: 2026-12-09
//	anti-test of: TestNewStateAcceptsWhatMarshals
func TestNewStateRefusesWhatWillNotMarshal(t *testing.T) {
	state, err := contract.NewState(withFunction())
	if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if state != nil {
		t.Fatalf("state = %v, want nil on a refusal", state)
	}
}

// TestNewStateAcceptsWhatMarshals
//
//	tests: NewState
//	behaviour: a map holding text marshals and makes a state
//	added: 2026-12-09
func TestNewStateAcceptsWhatMarshals(t *testing.T) {
	if _, err := contract.NewState(withText()); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
}

// TestNewStateWritesRawJSONInCanonicalForm
//
//	tests: NewState, State.JSON
//	behaviour: raw JSON with spaces and a long number is written sorted, without spaces, number short
//	added: 2026-12-09
func TestNewStateWritesRawJSONInCanonicalForm(t *testing.T) {
	state := mustState(t, spaced(`{ "b" : 1.0 , "a" : 2 }`))
	const want = `{"a":2,"b":1}`
	if got := string(state.JSON()); got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

// TestNewStateRefusesRawJSONThatRepeatsAKey
//
//	tests: NewState
//	behaviour: raw JSON that says one key twice is refused with no state, not read as the last value
//	added: 2026-12-09
//	anti-test of: TestNewStateWritesRawJSONInCanonicalForm
func TestNewStateRefusesRawJSONThatRepeatsAKey(t *testing.T) {
	// A NewState that decodes raw JSON into a map and writes the map
	// again puts it in canonical form, passes the positive, and keeps
	// the last of the repeated keys here.
	state, err := contract.NewState(spaced(`{ "a" : 1 , "a" : 2 }`))
	if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if state != nil {
		t.Fatalf("state = %v, want nil on a refusal", state)
	}
}

// TestStateJSONIsACopy
//
//	tests: State.JSON
//	behaviour: changing the bytes JSON gave leaves the state's own bytes as they were
//	added: 2026-12-09
func TestStateJSONIsACopy(t *testing.T) {
	state := mustState(t, threeKeys(1))
	first := state.JSON()
	first[0] = 'X'
	if got := string(state.JSON()); !strings.HasPrefix(got, "{") {
		t.Fatalf("changing the returned bytes changed the state: %s", got)
	}
}

// TestStateJSONOfDifferentValuesDiffers
//
//	tests: State.JSON
//	behaviour: two states of different values give different bytes, so the copy holds real content
//	added: 2026-12-09
//	anti-test of: TestStateJSONIsACopy
func TestStateJSONOfDifferentValuesDiffers(t *testing.T) {
	first := string(mustState(t, threeKeys(1)).JSON())
	second := string(mustState(t, threeKeys(2)).JSON())
	if first == second {
		t.Fatalf("different values gave one JSON: %s", first)
	}
}

// TestStateHashIsSHA256OfJSONInHex
//
//	tests: State.Hash
//	behaviour: the hash is the SHA-256 of the state's JSON, written as sixty-four hex digits
//	added: 2026-12-09
func TestStateHashIsSHA256OfJSONInHex(t *testing.T) {
	state := mustState(t, threeKeys(1))
	sum := sha256.Sum256(state.JSON())
	if got, want := state.Hash(), hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("Hash = %s, want %s", got, want)
	}
	if len(state.Hash()) != hexDigestLength {
		t.Fatalf("Hash length = %d, want %d", len(state.Hash()), hexDigestLength)
	}
}

// TestStateHashOfTheEmptyObjectIsKnown
//
//	tests: State.Hash
//	behaviour: the state of the empty map hashes to the known SHA-256 of the two bytes {}
//	added: 2026-12-09
func TestStateHashOfTheEmptyObjectIsKnown(t *testing.T) {
	if got := mustState(t, noKeys()).Hash(); got != emptyObjectHash {
		t.Fatalf("Hash of {} = %s, want %s", got, emptyObjectHash)
	}
}

// TestStateHashOfAnythingElseIsNotTheEmptyObjects
//
//	tests: State.Hash
//	behaviour: a state with keys does not hash to the hash of the empty object
//	added: 2026-12-09
//	anti-test of: TestStateHashOfTheEmptyObjectIsKnown
func TestStateHashOfAnythingElseIsNotTheEmptyObjects(t *testing.T) {
	if got := mustState(t, threeKeys(1)).Hash(); got == emptyObjectHash {
		t.Fatalf("Hash of a full state equals the hash of {}")
	}
}

// inOrder builds a map by inserting the keys of source in the order
// given.
func inOrder(source map[string]int, keys []string) map[string]int {
	built := make(map[string]int, len(keys))
	for _, key := range keys {
		built[key] = source[key]
	}
	return built
}

// drawEntries draws a map of one to entryLimit entries.
func drawEntries(t *rapid.T) map[string]int {
	keys := rapid.String()
	values := rapid.IntRange(-valueLimit, valueLimit)
	return rapid.MapOfN(keys, values, 1, entryLimit).Draw(t, "entries")
}

// TestPropertyInsertionOrderDoesNotChangeTheState
//
//	tests: NewState, State.JSON, State.Hash
//	behaviour: two maps of the same entries give one JSON text and one hash, as maps keep no order
//	added: 2026-12-09
func TestPropertyInsertionOrderDoesNotChangeTheState(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entries := drawEntries(t)
		keys := slices.Sorted(maps.Keys(entries))
		forward := inOrder(entries, keys)
		slices.Reverse(keys)
		backward := inOrder(entries, keys)
		first, err := contract.NewState(forward)
		if err != nil {
			t.Fatal(err)
		}
		second, err := contract.NewState(backward)
		if err != nil {
			t.Fatal(err)
		}
		if string(first.JSON()) != string(second.JSON()) ||
			first.Hash() != second.Hash() {
			t.Fatalf("order changed the state: %s and %s", first.JSON(), second.JSON())
		}
	})
}

// TestPropertyADifferentValueChangesTheHash
//
//	tests: NewState, State.JSON, State.Hash
//	behaviour: adding one to any one value of a map changes both the state's bytes and its hash
//	added: 2026-12-09
//	anti-test of: TestPropertyInsertionOrderDoesNotChangeTheState
func TestPropertyADifferentValueChangesTheHash(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entries := drawEntries(t)
		changed := maps.Clone(entries)
		key := rapid.SampledFrom(slices.Sorted(maps.Keys(entries))).Draw(t, "key")
		changed[key]++
		first, err := contract.NewState(entries)
		if err != nil {
			t.Fatal(err)
		}
		second, err := contract.NewState(changed)
		if err != nil {
			t.Fatal(err)
		}
		if first.Hash() == second.Hash() ||
			string(first.JSON()) == string(second.JSON()) {
			t.Fatalf("changing %q left the state alone: %s", key, first.JSON())
		}
	})
}
