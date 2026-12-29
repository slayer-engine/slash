package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slayer/door/bench"
	benchmocks "github.com/slayer-engine/slayer/door/bench/mocks"
	"go.uber.org/mock/gomock"
)

// The numbers the draw tests use: a job's sequence in the queue, and
// the size of a preview the session chose.
const (
	queuedSequence = 7
	chosenWide     = 249
	chosenHigh     = 320
)

// drawRig is a set file with a picture path beside it, a mock queue,
// and a drawer that sends to that queue.
type drawRig struct {
	folder  string
	set     string
	picture string
	queue   *MockpreviewQueue
	drawer  queueDrawer
}

// newDrawRig is a drawRig in a new temporary folder, over the clay ball.
func newDrawRig(t *testing.T) *drawRig {
	t.Helper()
	clay, err := os.ReadFile(filepath.Join("testdata", "clay-ball.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	put(t, folder, "clay.yaml", string(clay))
	queue := NewMockpreviewQueue(gomock.NewController(t))
	found := func(slayerconfig.Settings) (previewQueue, error) {
		return queue, nil
	}
	return &drawRig{folder: folder, set: filepath.Join(folder, "clay.yaml"),
		picture: filepath.Join(folder, "preview.png"), queue: queue,
		drawer: queueDrawer{root: folder, queueOf: found}}
}

// submitsReceipt expects one submit, keeps the plan it was given in
// plan, and answers with receipt and err.
func (rig *drawRig) submitsReceipt(plan *renderPlan, receipt renderReceipt,
	err error) {
	rig.queue.EXPECT().submit(gomock.Any(), rig.folder, gomock.Any(),
		gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _ string,
		_ renderSource, given renderPlan, _ string) (renderReceipt, error) {
		*plan = given
		return receipt, err
	})
}

// TestQueuedBenchAssessesACandidateAgainstTheAuthoredSource
//
//	tests: queuedBench.Assess
//	behaviour: a candidate beside a source record is assessed from the authored file
//	added: 2026-12-11
func TestQueuedBenchAssessesACandidateAgainstTheAuthoredSource(t *testing.T) {
	folder := t.TempDir()
	original := filepath.Join(t.TempDir(), "authored.set.yaml")
	if err := rememberSource(folder, original); err != nil {
		t.Fatal(err)
	}
	candidate := filepath.Join(folder, candidateFile)
	slayer := benchmocks.NewMockSlayer(gomock.NewController(t))
	slayer.EXPECT().AssessFrom(gomock.Any(), candidate, original).Return(nil)
	held := queuedBench{Slayer: slayer}
	if err := held.Assess(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
}

// TestQueuedBenchRefusesACandidateWhoseSourceRecordIsBad
//
//	tests: queuedBench.Assess
//	behaviour: a source record that is not an absolute path is refused and nothing is assessed
//	added: 2026-12-11
//	anti-test of: TestQueuedBenchAssessesACandidateAgainstTheAuthoredSource
func TestQueuedBenchRefusesACandidateWhoseSourceRecordIsBad(t *testing.T) {
	// A broken Assess that falls back to assessing the candidate against
	// itself when the record is bad passes the positive and asks the
	// mock here, which has no expectation, so it fails.
	folder := t.TempDir()
	put(t, folder, sourceRecord, `"relative/authored.set.yaml"`)
	slayer := benchmocks.NewMockSlayer(gomock.NewController(t))
	held := queuedBench{Slayer: slayer}
	err := held.Assess(t.Context(), filepath.Join(folder, candidateFile))
	failWith(t, err, "needs an absolute authored path")
}

// TestQueuedBenchDrawsAtTheSizeTheSessionChose
//
//	tests: queuedBench.Draw
//	behaviour: a draw is queued at the width, height and rays of the size it was given
//	added: 2026-12-11
func TestQueuedBenchDrawsAtTheSizeTheSessionChose(t *testing.T) {
	rig := newDrawRig(t)
	size, err := bench.NewSize(chosenWide, chosenHigh, previewRays)
	if err != nil {
		t.Fatal(err)
	}
	var plan renderPlan
	rig.submitsReceipt(&plan, renderReceipt{Sequence: queuedSequence,
		State: "queued"}, nil)
	held := queuedBench{drawer: rig.drawer}
	err = held.Draw(t.Context(), rig.set, rig.picture, size)
	var queued queuedPreview
	if !errors.As(err, &queued) || queued.receipt.Sequence != queuedSequence {
		t.Fatalf("got %v, want the queued receipt", err)
	}
	want := []string{"--width", "249", "--height", "320", "--rays", "2"}
	if !slices.Equal(plan.flags[:len(want)], want) {
		t.Errorf("flags %q, want them to begin %q", plan.flags, want)
	}
}

// TestQueuedBenchRefusesADrawWithNoSize
//
//	tests: queuedBench.Draw
//	behaviour: a draw with no size is refused before the queue is asked
//	added: 2026-12-11
//	anti-test of: TestQueuedBenchDrawsAtTheSizeTheSessionChose
func TestQueuedBenchRefusesADrawWithNoSize(t *testing.T) {
	// A broken Draw that dereferences the size, or draws at a fixed size
	// when it is nil, passes the positive; here the mock queue has no
	// expectation, so a draw that reaches it fails.
	rig := newDrawRig(t)
	held := queuedBench{drawer: rig.drawer}
	err := held.Draw(t.Context(), rig.set, rig.picture, nil)
	failWith(t, err, "a preview size is required")
}

// TestQueueDrawerGivesTheReceiptOfAQueuedPreview
//
//	tests: queueDrawer.Draw, queueDrawer.preview, queueDrawer.queue
//	behaviour: an acknowledged preview comes back as its receipt, picture path and any warning
//	added: 2026-12-11
func TestQueueDrawerGivesTheReceiptOfAQueuedPreview(t *testing.T) {
	for name, warning := range map[string]error{
		"no warning": nil, "a dispatch warning": errors.New("wake failed"),
	} {
		t.Run(name, func(t *testing.T) {
			rig := newDrawRig(t)
			var plan renderPlan
			rig.submitsReceipt(&plan, renderReceipt{Sequence: queuedSequence,
				State: "queued"}, warning)
			err := rig.drawer.Draw(t.Context(), rig.set, rig.picture)
			var queued queuedPreview
			if !errors.As(err, &queued) ||
				queued.receipt.Sequence != queuedSequence ||
				!errors.Is(queued.warning, warning) {
				t.Fatalf("got %v, want receipt %d and warning %v", err,
					queuedSequence, warning)
			}
			if filepath.Base(queued.path) != "preview.png" ||
				!strings.HasPrefix(filepath.Base(filepath.Dir(queued.path)),
					"preview-") {
				t.Errorf("picture path %q", queued.path)
			}
			if !slices.Contains(plan.outputs, queued.path) {
				t.Errorf("outputs %q lack %q", plan.outputs, queued.path)
			}
		})
	}
}

// TestQueueDrawerRefusesWhatCannotBeQueued
//
//	tests: queueDrawer.Draw, queueDrawer.preview, queueDrawer.queue
//	behaviour: each failure on the way to the queue, and an unacknowledged submit, is a refusal
//	added: 2026-12-11
//	anti-test of: TestQueueDrawerGivesTheReceiptOfAQueuedPreview
func TestQueueDrawerRefusesWhatCannotBeQueued(t *testing.T) {
	// A broken preview that gives a queuedPreview whatever the queue said
	// passes the positive, and fails each case here.
	cases := []struct {
		name  string
		build func(t *testing.T, rig *drawRig)
		want  string
	}{
		{"a set file that is not there", func(t *testing.T, rig *drawRig) {
			rig.set = filepath.Join(rig.folder, "none.yaml")
		}, "no such file"},
		{"no queue configured", func(t *testing.T, rig *drawRig) {
			t.Setenv(queueVariable, "")
			rig.drawer.queueOf = nil
		}, errNoRenderQueue.Error()},
		{"a queue that cannot be found", func(t *testing.T, rig *drawRig) {
			rig.drawer.queueOf = func(slayerconfig.Settings) (previewQueue,
				error) {
				return nil, errors.New("the ledger is gone")
			}
		}, "the ledger is gone"},
		{"a picture folder that is not there", func(t *testing.T,
			rig *drawRig) {
			rig.picture = filepath.Join(rig.folder, "none", "preview.png")
		}, "no such file"},
		{"a film job", func(t *testing.T, rig *drawRig) {
			put(t, rig.folder, "film.yaml", renderFilm(""))
			rig.set = filepath.Join(rig.folder, "film.yaml")
		}, "use final for films"},
		{"a submit that was refused", func(t *testing.T, rig *drawRig) {
			var plan renderPlan
			rig.submitsReceipt(&plan, renderReceipt{},
				errors.New("the queue is closed"))
		}, "the queue is closed"},
		{"a submit nobody acknowledged", func(t *testing.T, rig *drawRig) {
			var plan renderPlan
			rig.submitsReceipt(&plan, renderReceipt{}, nil)
		}, "no preview acknowledgement from Azazel"},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			rig := newDrawRig(t)
			each.build(t, rig)
			err := rig.drawer.Draw(t.Context(), rig.set, rig.picture)
			var queued queuedPreview
			if errors.As(err, &queued) {
				t.Fatalf("got a queued preview %v, want a refusal", err)
			}
			failWith(t, err, each.want)
		})
	}
}
