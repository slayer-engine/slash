package bodyratio

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const (
	// antiTopOfHipRange is the largest hip ratio the manufactory allows.
	antiTopOfHipRange = 1.12 // chosen: the hip's high bound

	// antiPastTheRange is an amount that takes the hip past its range.
	antiPastTheRange = .15 // chosen: 0.98 plus this is 1.13, above 1.12

	// antiBeyondValue is a hip value past the range that the message names.
	antiBeyondValue = 1.14 // chosen: outside the range, unlike 1.13

	// antiNeighbour is a hip value in the range other than 1.04.
	antiNeighbour = 1.05 // chosen: one hundredth above goodReply's value

	// antiShoulder is a shoulder value in the range, one digit from 1.03.
	antiShoulder = 1.05 // chosen: differs from the scene's 1.03 in one digit

	// antiMultiplier is the factor the present-ratio test applies.
	antiMultiplier = 1.05 // chosen: lands inside the hip range

	// antiProduct is 0.98 times antiMultiplier, worked in decimal.
	antiProduct = 1.029 // chosen: the exact decimal product
)

// TestSchemaIsMadeForAStateOfOneField
//
//	tests: Editor.Schema
//	behaviour: a state with one numeric field gets a schema whose enum holds just that field
//	added: 2026-12-11
//	anti-test of: TestSchemaRefusals
func TestSchemaIsMadeForAStateOfOneField(t *testing.T) {
	state := stateOf(t, map[string]float64{"only": 1})
	got, err := NewEditor().Schema(state)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	if !strings.Contains(string(got), `"enum":["only"]`) {
		t.Fatalf("the enum is not the one field: %s", got)
	}
}

// TestParseReadsAReplyAgainstAStateOfNumbers
//
//	tests: Editor.Parse
//	behaviour: the good reply is read when the state holds the field as a number
//	added: 2026-12-11
//	anti-test of: TestParseRefusesAStateWithoutNumbers
func TestParseReadsAReplyAgainstAStateOfNumbers(t *testing.T) {
	state := stateOf(t, map[string]float64{hipWire: 1})
	action, err := NewEditor().Parse([]byte(goodReply), state)
	if err != nil || action == nil || action.Empty() {
		t.Fatalf("got %v and %v", action, err)
	}
}

// TestParseGivesTwoEditsTwoJSONs
//
//	tests: Editor.Parse, Edit.JSON
//	behaviour: two replies that differ in one value are recorded as two different JSON texts
//	added: 2026-12-11
//	anti-test of: TestParseWritesCanonicalJSON
func TestParseGivesTwoEditsTwoJSONs(t *testing.T) {
	state := mustCut(t, loadScene(t))
	first := mustParse(t, state, goodReply)
	other := mustParse(t, state, strings.Replace(goodReply, "1.04",
		"1.05", 1))
	if string(first.JSON()) == string(other.JSON()) {
		t.Fatalf("two different edits gave the same JSON")
	}
}

// TestEmptyEditJSONIsACopy
//
//	tests: Edit.JSON
//	behaviour: changing the bytes the empty edit gave leaves its record as the empty object
//	added: 2026-12-11
//	anti-test of: TestEditJSONIsACopy
func TestEmptyEditJSONIsACopy(t *testing.T) {
	// A JSON that clones the record of an edit but hands out the
	// record of the empty edit itself passes the positive, and fails here.
	action := mustParse(t, mustCut(t, loadScene(t)), `{}`)
	first := action.JSON()
	first[0] = 'x'
	if string(action.JSON()) != `{}` {
		t.Fatalf("the empty edit's bytes changed to %s", action.JSON())
	}
}

// TestAValueAtTheTopOfTheRangeIsNotTooLarge
//
//	tests: Editor.Parse, Editor.Resolve
//	behaviour: a value a float64 holds, at the top of the hip range, is parsed, resolved and written
//	added: 2026-12-11
//	anti-test of: TestTooLargeAValueIsRefused
func TestAValueAtTheTopOfTheRangeIsNotTooLarge(t *testing.T) {
	got, paths := mustResolve(t, loadScene(t),
		replyFor(hipWire, "set", antiTopOfHipRange))
	if len(paths) != 1 || ratioAt(t, got, "hip-breadth") != antiTopOfHipRange {
		t.Fatalf("got %v and %v", paths, ratioAt(t, got, "hip-breadth"))
	}
}

// TestAddJustPastTheRangeIsRefused
//
//	tests: Editor.Resolve
//	behaviour: adding an amount that carries the hip just past its top is refused, nothing written
//	added: 2026-12-11
//	anti-test of: TestAddIsDecimal
func TestAddJustPastTheRangeIsRefused(t *testing.T) {
	got, paths, err := resolveReply(t, loadScene(t),
		replyFor(hipWire, "add", antiPastTheRange))
	refusedWith(t, err, "hip breadth")
	if got != nil || paths != nil {
		t.Fatalf("a refusal gave %v and %v", got, paths)
	}
}

// TestRefusalNamesTheValueGiven
//
//	tests: Editor.Resolve
//	behaviour: the refusal names the result that was asked for, so another value is another message
//	added: 2026-12-11
//	anti-test of: TestRefusalNamesTheRange
func TestRefusalNamesTheValueGiven(t *testing.T) {
	_, _, err := resolveReply(t, loadScene(t),
		replyFor(hipWire, "set", antiBeyondValue))
	refusedWith(t, err, "1.14")
	if strings.Contains(err.Error(), "gives 1.13") {
		t.Fatalf("the refusal names another value: %v", err)
	}
}

// TestPresentRatioStartsFromItsOwnValue
//
//	tests: Editor.Resolve
//	behaviour: a multiply on a ratio the scene holds starts from that value, not from 1
//	added: 2026-12-11
//	anti-test of: TestAbsentRatioStartsFromOne
func TestPresentRatioStartsFromItsOwnValue(t *testing.T) {
	document := mustDocument(t, sceneHead+hipOnly)
	got, _ := mustResolve(t, document,
		replyFor(hipWire, "multiply", antiMultiplier))
	if ratioAt(t, got, "hip-breadth") != antiProduct {
		t.Fatalf("0.98 times 1.05 gave %v", ratioAt(t, got, "hip-breadth"))
	}
}

// TestResolveWorksOnASceneThatHoldsBothRatios
//
//	tests: Editor.Resolve
//	behaviour: a scene with both ratios and a well-formed edit resolve, where the refusals' scenes do not
//	added: 2026-12-11
//	anti-test of: TestResolveRefusals
func TestResolveWorksOnASceneThatHoldsBothRatios(t *testing.T) {
	document := mustDocument(t, sceneHead+bothRatios)
	got, paths, err := NewEditor().Resolve(document, validEdit())
	if err != nil || got == nil || len(paths) != 1 {
		t.Fatalf("got %v %v %v", got, paths, err)
	}
}

// TestResolveAcceptsTheEditItsOwnParseMade
//
//	tests: Editor.Resolve
//	behaviour: an edit this contract's Parse made is resolved, where a foreign action is refused
//	added: 2026-12-11
//	anti-test of: TestResolveRefusesAForeignAction
func TestResolveAcceptsTheEditItsOwnParseMade(t *testing.T) {
	document := loadScene(t)
	action := mustParse(t, mustCut(t, document), goodReply)
	got, paths, err := NewEditor().Resolve(document, action)
	if err != nil || got == nil || len(paths) != 1 {
		t.Fatalf("got %v %v %v", got, paths, err)
	}
}

// TestResolveEditsTheNumberWhereItIs
//
//	tests: Editor.Resolve
//	behaviour: a shoulder edit changes one byte of the shoulder's number and leaves the hip's number
//	added: 2026-12-11
//	anti-test of: TestResolveChangesOnlyTheNumberInTheBytes
func TestResolveEditsTheNumberWhereItIs(t *testing.T) {
	// A Resolve that writes whatever it is asked at the hip's place
	// passes the positive, which edits the hip, and fails here.
	source := loadScene(t)
	got, _ := mustResolve(t, source, replyFor(shoulderWire, "set", antiShoulder))
	before, after := mustBytes(t, source), mustBytes(t, got)
	if len(before) != len(after) || differingBytes(before, after) != 1 {
		t.Fatalf("%d bytes differ, lengths %d and %d",
			differingBytes(before, after), len(before), len(after))
	}
	if ratioAt(t, got, "shoulder-breadth") != antiShoulder ||
		ratioAt(t, got, "hip-breadth") != ratioAt(t, source, "hip-breadth") {
		t.Fatalf("the shoulder is %v and the hip %v",
			ratioAt(t, got, "shoulder-breadth"), ratioAt(t, got, "hip-breadth"))
	}
}

// TestResolveOfAnotherEditGivesOtherBytes
//
//	tests: Editor.Resolve
//	behaviour: two different edits of one scene give two different byte strings
//	added: 2026-12-11
//	anti-test of: TestResolveIsDeterministic
func TestResolveOfAnotherEditGivesOtherBytes(t *testing.T) {
	// A Resolve that ignores its edit and gives one fixed result is
	// deterministic and passes the positive, and fails here.
	source := loadScene(t)
	one, _ := mustResolve(t, source, goodReply)
	other, _ := mustResolve(t, source, replyFor(hipWire, "set", antiNeighbour))
	if mustBytes(t, one) == mustBytes(t, other) {
		t.Fatalf("two edits gave the same bytes")
	}
}

// TestLineOfAnEditNamesItsFieldOperationAndValue
//
//	tests: Edit.Line
//	behaviour: an edit with a field reads as that field, its op and its value, not as no edit
//	added: 2026-12-11
//	anti-test of: TestLineOfTheEmptyEdit
func TestLineOfAnEditNamesItsFieldOperationAndValue(t *testing.T) {
	line := (&Edit{field: hipWire, operation: "add", value: -.5}).Line()
	if line != "hip_breadth_ratio add -0.5" {
		t.Fatalf("got %q", line)
	}
}

// TestPropertyResolveOfDifferentValuesGivesDifferentBytes
//
//	tests: Editor.Resolve
//	behaviour: two different in-range values for one ratio are written as two different byte strings
//	added: 2026-12-11
//	anti-test of: TestPropertyResolveIsDeterministic
func TestPropertyResolveOfDifferentValuesGivesDifferentBytes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		low, high := rangeFor(t, hipWire)
		first := rapid.Float64Range(low, high).Draw(t, "first")
		second := rapid.Float64Range(low, high).Draw(t, "second")
		if first == second {
			t.Skip()
		}
		one, _ := mustResolve(t, loadScene(t), replyFor(hipWire, "set", first))
		two, _ := mustResolve(t, loadScene(t), replyFor(hipWire, "set", second))
		if mustBytes(t, one) == mustBytes(t, two) {
			t.Fatalf("%v and %v gave the same bytes", first, second)
		}
	})
}

// TestPropertyResolveNamesItsPathWhenTheValueDiffers
//
//	tests: Editor.Resolve
//	behaviour: a set to an in-range value other than the current one changes exactly the returned path
//	added: 2026-12-11
//	anti-test of: TestPropertyResolveChangesOnlyItsPath
func TestPropertyResolveNamesItsPathWhenTheValueDiffers(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		low, high := rangeFor(t, hipWire)
		value := rapid.Float64Range(low, high).Draw(t, "value")
		source := loadScene(t)
		if value == ratioAt(t, source, "hip-breadth") {
			t.Skip()
		}
		got, paths, err := resolveReply(t, source,
			replyFor(hipWire, "set", value))
		if err != nil || len(paths) != 1 {
			t.Fatalf("got %v and %v", paths, err)
		}
		changed := changedFrom(t, source, got)
		if len(changed) != 1 || changed[0] != paths[0] {
			t.Fatalf("changed %v, returned %v", changed, paths)
		}
	})
}
