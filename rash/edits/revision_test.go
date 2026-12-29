package edits_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/slayer-engine/slash/rash/check"
	"github.com/slayer-engine/slash/rash/edits"
	"github.com/slayer-engine/slash/rash/setdoc"
	"go.uber.org/mock/gomock"
)

// proposalElapsed is how long the model is said to have taken over a
// whole-set proposal.
const proposalElapsed = 3 * time.Second

// The scenes and words of the proposals that cannot be assessed.
const (
	// schemaBefore and schemaAfter differ in the schema member alone.
	schemaBefore = "$schema: one\nhip: 1\n"
	schemaAfter  = "$schema: two\nhip: 1\n"
	// brokenScene is text that is not YAML.
	brokenScene = "hip: [\n"
	// unreadableValue is YAML whose value does not fit its tag.
	unreadableValue = "hip: !!int abc\n"
	// sketchLine is the line recorded for an accepted proposal.
	sketchLine = "accepted whole-set proposal"
	// deterministicCheckpoint is what a checked change names as its model.
	deterministicCheckpoint = "deterministic"
	// checkedName is the name of the checked change the tests make.
	checkedName = "manual"
	// checkedLine is the line recorded for the checked change.
	checkedLine = "set hip to 1.5"
)

// sketch is a session on the first scene with a proposal of the second
// prepared and waiting.
type sketch struct {
	rig           *fixture
	session       *edits.Session
	first, second *setdoc.Document
	pending       *edits.Revision
}

// prepared is a session with the proposal of secondScene prepared.
func prepared(t *testing.T) *sketch {
	t.Helper()
	rig := newFixture(t)
	first, second := document(t, firstScene), document(t, secondScene)
	session := rig.begin(first)
	report := reportFor(t, first, second, paths("hip"))
	rig.judge.EXPECT().
		Check(is(first), sameHash(second), gomock.Eq(paths("hip"))).
		Return(report, nil)
	pending, err := session.PrepareRevision(hashOf(t, first), askedWords,
		checkpointName, bytesOf(t, second), proposalElapsed)
	if err != nil {
		t.Fatalf("PrepareRevision: %v", err)
	}
	return &sketch{rig: rig, session: session, first: first,
		second: second, pending: pending}
}

// accepting expects the calls of an accepted proposal of made over a
// scene file that holds the scene in hand: the refresh, the copy and
// the scene file, then the record.
func (sk *sketch) accepting(t *testing.T, made *setdoc.Document) {
	t.Helper()
	inOrder(
		sk.rig.read(edits.SceneFile, bytesOf(t, sk.first), nil),
		sk.rig.write(copyPath(hashOf(t, made)), bytesOf(t, made), nil),
		sk.rig.write(edits.SceneFile, bytesOf(t, made), nil),
		sk.rig.add(nil),
	)
}

// TestPrepareRevisionAssessesAChangedScene
//
//	tests: Session.PrepareRevision
//	behaviour: a changed scene is assessed against the judge and a proposal is made, the scene in hand unmoved
//	added: 2026-12-11
func TestPrepareRevisionAssessesAChangedScene(t *testing.T) {
	sk := prepared(t)
	if sk.pending == nil || sk.session.Document() != sk.first {
		t.Fatal("a proposal is made and the scene in hand does not move")
	}
	if len(sk.session.Turns()) != 0 {
		t.Fatal("preparing a proposal must record no turn")
	}
}

// revisionRefusal is one proposal that cannot be assessed: the scene
// the session is on, what is proposed, and what the judge says.
type revisionRefusal struct {
	name     string
	before   string
	data     string
	stale    bool
	judgeErr error
	report   *check.Report
	want     error
	text     string
}

// revisionRefusals are the proposals that cannot be assessed.
func revisionRefusals(cause error) []revisionRefusal {
	return []revisionRefusal{
		{name: "the working set moved", before: firstScene,
			data: secondScene, stale: true, want: edits.ErrStaleRevision},
		{name: "the proposal is not YAML", before: firstScene,
			data: brokenScene},
		{name: "the proposal has a value that will not read",
			before: firstScene, data: unreadableValue,
			text: "not readable"},
		{name: "the proposal changes nothing", before: firstScene,
			data: firstScene, text: "no changes"},
		{name: "the proposal changes only the schema", before: schemaBefore,
			data: schemaAfter, text: "no changes"},
		{name: "the judge cannot check", before: firstScene,
			data: secondScene, judgeErr: cause, want: cause},
		{name: "the judge refuses", before: firstScene, data: secondScene,
			report: check.NewBoundsRefusal("out of range"),
			text:   "refused by Slayer"},
	}
}

// TestPrepareRevisionRefusesWhatItCannotAssess
//
//	tests: Session.PrepareRevision
//	behaviour: a stale source, a bad or empty proposal and a judge failure or refusal each give no proposal
//	added: 2026-12-11
//	anti-test of: TestPrepareRevisionAssessesAChangedScene
func TestPrepareRevisionRefusesWhatItCannotAssess(t *testing.T) {
	cause := errors.New("it broke")
	for _, one := range revisionRefusals(cause) {
		t.Run(one.name, func(t *testing.T) {
			rig := newFixture(t)
			before := document(t, one.before)
			session := rig.begin(before)
			if one.report != nil || one.judgeErr != nil {
				rig.judge.EXPECT().Check(gomock.Any(), gomock.Any(),
					gomock.Any()).Return(one.report, one.judgeErr)
			}
			source := hashOf(t, before)
			if one.stale {
				source = "another-hash"
			}
			pending, err := session.PrepareRevision(source, askedWords,
				checkpointName, raw(one.data), proposalElapsed)
			if err == nil || pending != nil {
				t.Fatalf("got %v, %v, want only an error", pending, err)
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

// TestAcceptRevisionAppliesAPreparedProposal
//
//	tests: Session.AcceptRevision
//	behaviour: an accepted proposal becomes turn one and the scene in hand, without a preserved verdict
//	added: 2026-12-11
func TestAcceptRevisionAppliesAPreparedProposal(t *testing.T) {
	sk := prepared(t)
	sk.accepting(t, sk.second)
	turn, err := sk.session.AcceptRevision(sk.pending)
	if err != nil {
		t.Fatalf("AcceptRevision: %v", err)
	}
	if turn.Number() != 1 || !turn.Applied() || turn.Line() != sketchLine {
		t.Fatalf("turn %d applied %v line %q", turn.Number(),
			turn.Applied(), turn.Line())
	}
	if turn.Checkpoint() != checkpointName || turn.Elapsed() != proposalElapsed {
		t.Fatalf("checkpoint %q elapsed %v", turn.Checkpoint(), turn.Elapsed())
	}
	if strings.Contains(turn.Report().Line(), "preserved") {
		t.Fatalf("a whole-set report claims preservation: %q", turn.Report().Line())
	}
	if sk.session.Document().Hash() != sk.second.Hash() ||
		len(sk.session.Turns()) != 1 {
		t.Fatal("the proposal must be the scene in hand and one turn")
	}
}

// acceptRefusals are the ways a proposal is not accepted, each arranged
// on a session with a proposal prepared.
func acceptRefusals(t *testing.T, cause error) map[string]func(*sketch) (*edits.Session, *edits.Revision, error) {
	return map[string]func(*sketch) (*edits.Session, *edits.Revision, error){
		"there is no proposal": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			return sk.session, nil, nil
		},
		"the proposal is another session's": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			return sk.rig.begin(sk.first), sk.pending, nil
		},
		"the proposal was already accepted": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			sk.accepting(t, sk.second)
			if _, err := sk.session.AcceptRevision(sk.pending); err != nil {
				t.Fatalf("the first AcceptRevision: %v", err)
			}
			return sk.session, sk.pending, nil
		},
		"the scene file will not read": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			sk.rig.read(edits.SceneFile, nil, cause)
			return sk.session, sk.pending, cause
		},
		"a person changed the scene file": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			hand := document(t, handScene)
			inOrder(
				sk.rig.read(edits.SceneFile, raw(handScene), nil),
				sk.rig.write(copyPath(hashOf(t, hand)), bytesOf(t, hand), nil),
				sk.rig.add(nil),
			)
			return sk.session, sk.pending, edits.ErrStaleRevision
		},
		"the store will not take the scene": func(sk *sketch) (*edits.Session, *edits.Revision, error) {
			inOrder(
				sk.rig.read(edits.SceneFile, bytesOf(t, sk.first), nil),
				sk.rig.write(copyPath(hashOf(t, sk.second)),
					bytesOf(t, sk.second), cause),
				sk.rig.write(edits.SceneFile, bytesOf(t, sk.first), nil),
			)
			return sk.session, sk.pending, cause
		},
	}
}

// TestAcceptRevisionRefusesWhatItCannotApply
//
//	tests: Session.AcceptRevision
//	behaviour: no proposal, another session's, a stale or unreadable scene or a failed store each give an error
//	added: 2026-12-11
//	anti-test of: TestAcceptRevisionAppliesAPreparedProposal
func TestAcceptRevisionRefusesWhatItCannotApply(t *testing.T) {
	cause := errors.New("it broke")
	for name, arrange := range acceptRefusals(t, cause) {
		t.Run(name, func(t *testing.T) {
			sk := prepared(t)
			session, pending, want := arrange(sk)
			taken := len(sk.session.Turns())
			turn, err := session.AcceptRevision(pending)
			if err == nil || turn != nil {
				t.Fatalf("got %v, %v, want only an error", turn, err)
			}
			if want != nil && !errors.Is(err, want) {
				t.Fatalf("error %v, want %v", err, want)
			}
			if len(sk.session.Turns()) != taken {
				t.Fatal("a proposal that was not accepted must take no turn")
			}
		})
	}
}
