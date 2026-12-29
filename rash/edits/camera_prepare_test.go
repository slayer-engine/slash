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

// The authored cameras a selection is prepared on, and the same scene
// with the camera named cameraChosen made first.
const (
	cameraBefore = "scene:\n  cameras:\n    high: {height: 8}\n" +
		"    low: {height: 2}\n"
	cameraAfter = "scene:\n  cameras:\n    low: {height: 2}\n" +
		"    high: {height: 8}\n"
	cameraChosen = "low"
	// cameraNotYAML is a scene that cannot be read.
	cameraNotYAML = "a: [\n"
)

// cameraElapsed is how long the model is said to have taken.
const cameraElapsed = 4 * time.Second

// sameHash matches the one document that has the hash of want.
func sameHash(want *setdoc.Document) gomock.Matcher {
	return gomock.Cond(func(x *setdoc.Document) bool {
		return x.Hash() == want.Hash()
	})
}

// TestPrepareCameraSelectionAssessesAPromotion
//
//	tests: Session.PrepareCameraSelection
//	behaviour: an exact promotion is assessed and handed back, with the scene in hand left as it was
//	added: 2026-12-11
func TestPrepareCameraSelectionAssessesAPromotion(t *testing.T) {
	rig := newFixture(t)
	before, after := document(t, cameraBefore), document(t, cameraAfter)
	session := rig.begin(before)
	rig.read(edits.SceneFile, bytesOf(t, before), nil)
	report := reportFor(t, before, before, nil)
	rig.judge.EXPECT().Check(is(before), sameHash(after), gomock.Nil()).
		Return(report, nil)
	pending, got, err := session.PrepareCameraSelection(hashOf(t, before),
		askedWords, checkpointName, cameraChosen, bytesOf(t, after),
		cameraElapsed)
	if err != nil || pending == nil {
		t.Fatalf("PrepareCameraSelection = %v, %v", pending, err)
	}
	if got.Hash() != after.Hash() || session.Document() != before {
		t.Fatal("the promotion is handed back and the scene in hand is not moved")
	}
}

// cameraRefusal is one way a camera selection cannot be prepared: what
// the call is given, and what the mocks say.
type cameraRefusal struct {
	name     string
	stale    bool
	data     string
	readErr  error
	judgeErr error
	report   *check.Report
	want     error
	text     string
}

// cameraRefusals are the ways a camera selection cannot be prepared.
func cameraRefusals(cause error) []cameraRefusal {
	return []cameraRefusal{
		{name: "the working set moved", stale: true, data: cameraAfter,
			want: edits.ErrStaleRevision},
		{name: "the scene file will not read", data: cameraAfter,
			readErr: cause, want: cause},
		{name: "the result is not YAML", data: cameraNotYAML},
		{name: "the result is not a promotion", data: cameraBefore,
			text: "must move only camera"},
		{name: "the judge cannot check", data: cameraAfter,
			judgeErr: cause, want: cause},
		{name: "the judge refuses", data: cameraAfter,
			report: check.NewDeclined(), text: "refused by Slayer"},
	}
}

// TestPrepareCameraSelectionRefusesWhatItCannotAssess
//
//	tests: Session.PrepareCameraSelection
//	behaviour: a moved working set, a bad result, a judge failure or refusal each gives an error and no proposal
//	added: 2026-12-11
//	anti-test of: TestPrepareCameraSelectionAssessesAPromotion
func TestPrepareCameraSelectionRefusesWhatItCannotAssess(t *testing.T) {
	cause := errors.New("it broke")
	for _, one := range cameraRefusals(cause) {
		t.Run(one.name, func(t *testing.T) {
			rig := newFixture(t)
			before := document(t, cameraBefore)
			session := rig.begin(before)
			rig.read(edits.SceneFile, bytesOf(t, before), one.readErr)
			if one.report != nil || one.judgeErr != nil {
				rig.judge.EXPECT().Check(gomock.Any(), gomock.Any(),
					gomock.Nil()).Return(one.report, one.judgeErr)
			}
			source := hashOf(t, before)
			if one.stale {
				source = "another-hash"
			}
			pending, got, err := session.PrepareCameraSelection(source,
				askedWords, checkpointName, cameraChosen, raw(one.data),
				cameraElapsed)
			if err == nil || pending != nil || got != nil {
				t.Fatalf("got %v, %v, %v, want only an error", pending, got, err)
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
