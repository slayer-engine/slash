package main

import (
	"errors"
	"testing"

	"github.com/slayer-engine/scrith/maths"
	"go.uber.org/mock/gomock"
)

// mockedRotary puts a generated mock manufacturer in place of the real
// one, and puts the real one back when the test ends. A test that holds it
// does not run in parallel.
func mockedRotary(t *testing.T) *MockrotaryManufacturer {
	t.Helper()
	maker := NewMockrotaryManufacturer(gomock.NewController(t))
	real := rotaryManufacture
	rotaryManufacture = maker
	t.Cleanup(func() { rotaryManufacture = real })
	return maker
}

// The count of rotors a mocked study is asked for.
const mockedRotors = 3 // chosen: any count the mock accepts

// TestRotaryStudyFramesWhatTheSceneBuilderGives
//
//	tests: buildRotaryStudy
//	behaviour: a built and measured assembly is framed as the scene the builder returned
//	added: 2026-12-11
func TestRotaryStudyFramesWhatTheSceneBuilderGives(t *testing.T) {
	maker, scenes := mockedRotary(t), mockedScenes(t)
	maker.EXPECT().Build(mockedRotors).Return([]byte("raw"), nil)
	maker.EXPECT().Bounds([]byte("raw"), mockedRotors).Return(
		maths.Box{Min: maths.V(0, 0, 0), Max: maths.V(1, 1, 1)}, nil)
	scenes.EXPECT().Scene(gomock.Any(), "rotary-study", gomock.Any(),
		gomock.Any()).Return([]byte("a scene"), nil)
	mechanism, scene, err := buildRotaryStudy(mockedRotors)
	if err != nil || string(mechanism) != "raw" || string(scene) != "a scene" {
		t.Errorf("%q, %q, %v", mechanism, scene, err)
	}
}

// TestRotaryStudyRefusesWhenTheSceneBuilderRefuses
//
//	tests: buildRotaryStudy
//	behaviour: a refusal of the scene builder is the study's refusal, with no mechanism or scene
//	added: 2026-12-11
//	anti-test of: TestRotaryStudyFramesWhatTheSceneBuilderGives
func TestRotaryStudyRefusesWhenTheSceneBuilderRefuses(t *testing.T) {
	// A study that drops the builder's error passes the positive and
	// returns a mechanism here.
	refused := errors.New("the scene builder refuses")
	maker, scenes := mockedRotary(t), mockedScenes(t)
	maker.EXPECT().Build(mockedRotors).Return([]byte("raw"), nil)
	maker.EXPECT().Bounds(gomock.Any(), mockedRotors).Return(
		maths.Box{Min: maths.V(0, 0, 0), Max: maths.V(1, 1, 1)}, nil)
	scenes.EXPECT().Scene(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).Return(nil, refused)
	mechanism, scene, err := buildRotaryStudy(mockedRotors)
	if !errors.Is(err, refused) || mechanism != nil || scene != nil {
		t.Errorf("%q, %q, %v", mechanism, scene, err)
	}
}

// TestRotaryStudyRefusesAnAssemblyThatDoesNotMeasure
//
//	tests: buildRotaryStudy, checkRotaryStudy
//	behaviour: an assembly manufactory built but will not measure is refused with no scene made
//	added: 2026-12-11
//	anti-test of: TestRotaryStudyStagesSixteenConnectedAndMovingRotors
func TestRotaryStudyRefusesAnAssemblyThatDoesNotMeasure(t *testing.T) {
	// A study that frames an assembly without checking it passes the
	// positive and asks the scene builder, which the mock does not allow.
	refused := errors.New("the assembly does not measure")
	maker := mockedRotary(t)
	mockedScenes(t)
	maker.EXPECT().Build(mockedRotors).Return([]byte("raw"), nil)
	maker.EXPECT().Bounds([]byte("raw"), mockedRotors).Return(maths.Box{},
		refused)
	mechanism, scene, err := buildRotaryStudy(mockedRotors)
	if !errors.Is(err, refused) || mechanism != nil || scene != nil {
		t.Errorf("%q, %q, %v", mechanism, scene, err)
	}
}

// TestRotaryStudyRefusesWhatManufactoryCannotBuild
//
//	tests: buildRotaryStudy
//	behaviour: an assembly manufactory will not build is refused before it is measured or framed
//	added: 2026-12-11
//	anti-test of: TestRotaryStudyBuildsExactlyTheRequestedNativeModules
func TestRotaryStudyRefusesWhatManufactoryCannotBuild(t *testing.T) {
	// A study that measures whatever Build gave passes the positive and
	// asks Bounds, which the mock does not allow.
	refused := errors.New("manufactory cannot build it")
	maker := mockedRotary(t)
	maker.EXPECT().Build(mockedRotors).Return(nil, refused)
	mechanism, scene, err := buildRotaryStudy(mockedRotors)
	if !errors.Is(err, refused) || mechanism != nil || scene != nil {
		t.Errorf("%q, %q, %v", mechanism, scene, err)
	}
}
