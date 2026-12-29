package main

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
)

// The count of sides a study of the mocked builder is asked for.
const mockedSides = 4 // chosen: inside the supported range of three to twelve

// mockedScenes puts a generated mock scene builder in place of the real
// one, and puts the real one back when the test ends. A test that holds it
// does not run in parallel.
func mockedScenes(t *testing.T) *MocksceneBuilder {
	t.Helper()
	builder := NewMocksceneBuilder(gomock.NewController(t))
	real := engineScenes
	engineScenes = builder
	t.Cleanup(func() { engineScenes = real })
	return builder
}

// TestDelticStudyFramesWhatTheSceneBuilderGives
//
//	tests: buildDelticStudy
//	behaviour: the study's scene is what the scene builder returned for it
//	added: 2026-12-11
func TestDelticStudyFramesWhatTheSceneBuilderGives(t *testing.T) {
	scenes := mockedScenes(t)
	scenes.EXPECT().Scene(gomock.Any(), "polygonal-opposed-piston",
		gomock.Any(), gomock.Any()).Return([]byte("a scene"), nil)
	mechanism, scene, err := buildDelticStudy(mockedSides)
	if err != nil || len(mechanism) == 0 || string(scene) != "a scene" {
		t.Errorf("%d bytes, %q, %v", len(mechanism), scene, err)
	}
}

// TestDelticStudyRefusesWhenTheSceneBuilderRefuses
//
//	tests: buildDelticStudy
//	behaviour: a refusal of the scene builder is the study's refusal, with no mechanism or scene
//	added: 2026-12-11
//	anti-test of: TestDelticStudyFramesWhatTheSceneBuilderGives
func TestDelticStudyRefusesWhenTheSceneBuilderRefuses(t *testing.T) {
	// A study that drops the builder's error passes the positive and
	// returns a mechanism here.
	refused := errors.New("the scene builder refuses")
	scenes := mockedScenes(t)
	scenes.EXPECT().Scene(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).Return(nil, refused)
	mechanism, scene, err := buildDelticStudy(mockedSides)
	if !errors.Is(err, refused) || mechanism != nil || scene != nil {
		t.Errorf("%d bytes, %d bytes, %v", len(mechanism), len(scene), err)
	}
}
