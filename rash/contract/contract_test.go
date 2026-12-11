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

func TestNewStateWritesKeysInSortedOrder(t *testing.T) {
	got := string(mustState(t, threeKeys(1)).JSON())
	const want = `{"alpha":1,"mid":2,"zeta":3}`
	if got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestNewStateKeysFollowTheValueNotTheOrder(t *testing.T) {
	got := string(mustState(t, threeKeys(9)).JSON())
	const unchanged = `{"alpha":1,"mid":2,"zeta":3}`
	if got == unchanged || !strings.Contains(got, `"alpha":9`) {
		t.Fatalf("JSON = %s after alpha changed to 9", got)
	}
}

func TestNewStateSortsStructFieldsToo(t *testing.T) {
	state := mustState(t, reversedFields{Zeta: 3, Alpha: 1})
	const want = `{"alpha":1,"zeta":3}`
	if got := string(state.JSON()); got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestNewStateStructAndMapAgree(t *testing.T) {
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

func TestNewStateAcceptsObjects(t *testing.T) {
	for _, value := range objects() {
		state, err := contract.NewState(value)
		if err != nil || state == nil {
			t.Errorf("NewState(%v) = %v, %v, want a state", value, state, err)
		}
	}
}

func TestNewStateRefusesWhatWillNotMarshal(t *testing.T) {
	state, err := contract.NewState(withFunction())
	if err == nil || !strings.HasPrefix(err.Error(), refusalPrefix) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if state != nil {
		t.Fatalf("state = %v, want nil on a refusal", state)
	}
}

func TestNewStateAcceptsWhatMarshals(t *testing.T) {
	if _, err := contract.NewState(withText()); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
}

func TestNewStateWritesRawJSONInCanonicalForm(t *testing.T) {
	state := mustState(t, spaced(`{ "b" : 1.0 , "a" : 2 }`))
	const want = `{"a":2,"b":1}`
	if got := string(state.JSON()); got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestNewStateRawJSONOfAnotherValueIsAnotherState(t *testing.T) {
	first := mustState(t, spaced(`{ "b" : 1.0 , "a" : 2 }`))
	second := mustState(t, spaced(`{ "b" : 1.5 , "a" : 2 }`))
	if first.Hash() == second.Hash() {
		t.Fatalf("different raw values gave one hash")
	}
}

func TestStateJSONIsACopy(t *testing.T) {
	state := mustState(t, threeKeys(1))
	first := state.JSON()
	first[0] = 'X'
	if got := string(state.JSON()); !strings.HasPrefix(got, "{") {
		t.Fatalf("changing the returned bytes changed the state: %s", got)
	}
}

func TestStateJSONOfDifferentValuesDiffers(t *testing.T) {
	first := string(mustState(t, threeKeys(1)).JSON())
	second := string(mustState(t, threeKeys(2)).JSON())
	if first == second {
		t.Fatalf("different values gave one JSON: %s", first)
	}
}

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

func TestStateHashOfTheEmptyObjectIsKnown(t *testing.T) {
	if got := mustState(t, noKeys()).Hash(); got != emptyObjectHash {
		t.Fatalf("Hash of {} = %s, want %s", got, emptyObjectHash)
	}
}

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
