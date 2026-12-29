package edits_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// otherSceneName is a scene name that is not the fixture's.
const otherSceneName = "other.set.yaml"

// TestApplyCheckedChangeRecordsAChangeAsATurn
//
//	tests: Session.ApplyCheckedChange
//	behaviour: a change the judge passes becomes turn one under its own name, line and a fixed checkpoint
//	added: 2026-12-11
func TestApplyCheckedChangeRecordsAChangeAsATurn(t *testing.T) {
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	report := reportFor(t, first, second, paths("hip"))
	inOrder(
		rig.check(first, second, paths("hip"), report, nil),
		rig.read(edits.SceneFile, bytesOf(t, first), nil),
		rig.write(copyPath(hashOf(t, second)), bytesOf(t, second), nil),
		rig.write(edits.SceneFile, bytesOf(t, second), nil),
		rig.add(nil),
	)
	turn, err := session.ApplyCheckedChange(hashOf(t, first), askedWords,
		checkedName, checkedLine, second, paths("hip"))
	if err != nil {
		t.Fatalf("ApplyCheckedChange: %v", err)
	}
	if turn.Number() != 1 || !turn.Applied() || turn.Line() != checkedLine ||
		turn.Checkpoint() != deterministicCheckpoint {
		t.Fatalf("turn %d applied %v line %q checkpoint %q", turn.Number(),
			turn.Applied(), turn.Line(), turn.Checkpoint())
	}
	if session.Document() != second || !strings.Contains(rig.last(), checkedName) {
		t.Fatal("the change is the scene in hand and its name is recorded")
	}
}

// checkedRefusal is one checked change that is refused: how it differs
// from the one that is taken, and what the judge says.
type checkedRefusal struct {
	name      string
	stale     bool
	withoutIt bool
	renamed   bool
	allowed   []string
	judgeErr  error
	report    *check.Report
	want      error
	text      string
}

// checkedRefusals are the checked changes that are refused.
func checkedRefusals(cause error) []checkedRefusal {
	hip := paths("hip")
	return []checkedRefusal{
		{name: "the working set moved", stale: true, allowed: hip,
			want: edits.ErrStaleRevision},
		{name: "there is no candidate", withoutIt: true, allowed: hip,
			text: "needs a candidate"},
		{name: "the candidate is another scene's", renamed: true,
			allowed: hip, text: "needs a candidate"},
		{name: "no path is allowed", text: "needs a candidate"},
		{name: "the judge cannot check", allowed: hip, judgeErr: cause,
			want: cause},
		{name: "the judge refuses", allowed: hip,
			report: check.NewBoundsRefusal("out of range"),
			text:   checkedName + " edit refused by Slayer"},
	}
}

// candidateFor is the scene a refused checked change offers.
func candidateFor(t *testing.T, one checkedRefusal, second *setdoc.Document) *setdoc.Document {
	t.Helper()
	switch {
	case one.withoutIt:
		return nil
	case one.renamed:
		other, err := setdoc.NewDocument(otherSceneName, bytesOf(t, second))
		if err != nil {
			t.Fatalf("NewDocument: %v", err)
		}
		return other
	}
	return second
}

// TestApplyCheckedChangeRefusesWhatItCannotAssess
//
//	tests: Session.ApplyCheckedChange
//	behaviour: a stale source, a missing or foreign candidate, no allowed path or a judge failure is refused
//	added: 2026-12-11
//	anti-test of: TestApplyCheckedChangeRecordsAChangeAsATurn
func TestApplyCheckedChangeRefusesWhatItCannotAssess(t *testing.T) {
	cause := errors.New("it broke")
	for _, one := range checkedRefusals(cause) {
		t.Run(one.name, func(t *testing.T) {
			rig := newFixture(t)
			first, second := document(t, firstScene), document(t, secondScene)
			session := rig.begin(first)
			if one.report != nil || one.judgeErr != nil {
				rig.judge.EXPECT().Check(gomock.Any(), gomock.Any(),
					gomock.Any()).Return(one.report, one.judgeErr)
			}
			source := hashOf(t, first)
			if one.stale {
				source = "another-hash"
			}
			turn, err := session.ApplyCheckedChange(source, askedWords,
				checkedName, checkedLine, candidateFor(t, one, second),
				one.allowed)
			if err == nil || turn != nil {
				t.Fatalf("got %v, %v, want only an error", turn, err)
			}
			if one.want != nil && !errors.Is(err, one.want) {
				t.Fatalf("error %v, want %v", err, one.want)
			}
			if !strings.Contains(err.Error(), one.text) {
				t.Fatalf("error %v, want it to say %q", err, one.text)
			}
		})
	}
}
