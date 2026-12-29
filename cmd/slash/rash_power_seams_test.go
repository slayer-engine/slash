package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/slayer-engine/slayer/set"
	"github.com/slayer-engine/slayer/vaults/authoring"
	"go.uber.org/mock/gomock"
)

// powerProfile is the profile member the fixture bundle carries.
const powerProfile = "scenes/profiles/gallery.yaml"

// mockedVault replaces the power vault with a generated mock that does
// what the real one does until a test says otherwise, and puts the real
// one back when the test ends. A test that uses it does not use
// t.Parallel.
func mockedVault(t *testing.T) *MockpowerVault {
	t.Helper()
	mock := NewMockpowerVault(gomock.NewController(t))
	was := vault
	vault = mock
	t.Cleanup(func() { vault = was })
	return mock
}

// delegating makes the mock do what the real vault does for every call
// no earlier expectation took.
func delegating(mock *MockpowerVault) {
	actual := ownVault{}
	mock.EXPECT().RenderSource(gomock.Any(), gomock.Any()).DoAndReturn(actual.RenderSource).AnyTimes()
	mock.EXPECT().ProfileSources(gomock.Any()).DoAndReturn(actual.ProfileSources).AnyTimes()
	mock.EXPECT().ReadAll(gomock.Any()).DoAndReturn(actual.ReadAll).AnyTimes()
}

// TestAnExhibitIsReadThroughTheVaultItIsGiven
//
//	tests: savePowerExhibit
//	behaviour: a view of the bundle is copied with its profile when the vault answers as the real one does
//	added: 2026-12-11
func TestAnExhibitIsReadThroughTheVaultItIsGiven(t *testing.T) {
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	delegating(mockedVault(t))
	path, err := savePowerExhibit(assets, t.TempDir(), powerExhibit{"turbine", "turbine"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(path)), filepath.FromSlash(powerProfile))); err != nil {
		t.Fatal(err)
	}
}

// TestAnExhibitTheVaultOrTheDiskCannotSettleIsGivenBackAndNothingIsStaged
//
//	tests: savePowerExhibit, openPowerExhibit
//	behaviour: a refused source, profile list, read or copy and a view that comes out wrong each stop it
//	added: 2026-12-11
//	anti-test of: TestAnExhibitIsReadThroughTheVaultItIsGiven
func TestAnExhibitTheVaultOrTheDiskCannotSettleIsGivenBackAndNothingIsStaged(t *testing.T) {
	// A copier that trusted the vault's answers passes the positive test and
	// fails here.
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	actual := ownVault{}
	for _, trial := range []struct {
		name    string
		view    powerExhibit
		arrange func(t *testing.T, mock *MockpowerVault)
		message string
	}{
		{"source refused", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().RenderSource(gomock.Any(), gomock.Any()).Return(set.Set{}, nil, "", errBookRefused)
		}, "check the authored turbine view"},
		{"profiles refused", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().ProfileSources(gomock.Any()).Return(nil, errBookRefused)
		}, errBookRefused.Error()},
		{"original unreadable", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().RenderSource(gomock.Any(), gomock.Any()).DoAndReturn(
				func(doc authoring.Document, view string) (set.Set, []byte, string, error) {
					checked, _, camera, err := actual.RenderSource(doc, view)
					return checked, []byte("a: ["), camera, err
				})
		}, "yaml"},
		{"profile missing", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().ProfileSources(gomock.Any()).Return(map[string][32]byte{"absent.yaml": {}}, nil)
		}, "absent.yaml"},
		{"profile changed", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().ProfileSources(gomock.Any()).Return(map[string][32]byte{powerProfile: {1}}, nil)
		}, "changed after validation"},
		{"profile lost in the copy", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			forgetfulDisk(t, "gallery")
		}, "check the copied"},
		{"camera not first", powerExhibit{"site", "site"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().RenderSource(gomock.Any(), gomock.Any()).DoAndReturn(
				func(doc authoring.Document, view string) (set.Set, []byte, string, error) {
					checked, original, camera, err := actual.RenderSource(doc, view)
					if err != nil {
						return checked, original, camera, err
					}
					moved, err := preferPowerCamera(original, "turbine")
					return checked, moved, camera, err
				})
		}, "did not retain its authored"},
		{"bundle unreadable", powerExhibit{"turbine", "turbine"}, func(t *testing.T, mock *MockpowerVault) {
			mock.EXPECT().ReadAll(gomock.Any()).Return(nil, errBookRefused)
		}, errBookRefused.Error()},
	} {
		t.Run(trial.name, func(t *testing.T) {
			mock := mockedVault(t)
			trial.arrange(t, mock)
			delegating(mock)
			renders := t.TempDir()
			_, err := savePowerExhibit(assets, renders, trial.view)
			if err == nil || !strings.Contains(err.Error(), trial.message) {
				t.Fatalf("got %v, want %q", err, trial.message)
			}
			if left, _ := filepath.Glob(filepath.Join(renders, "*", "*")); len(left) != 0 {
				t.Fatalf("a refused exhibit left %v", left)
			}
		})
	}
}

// TestAMemberTheBundleLacksOrOutsideTheFolderIsRefused
//
//	tests: powerMember, powerExhibitOrigin.write
//	behaviour: a member the bundle lacks is not read, and a member named outside the folder not written
//	added: 2026-12-11
//	anti-test of: TestAMemberOfTheBundleIsReadWholeAndWrittenBesideItsDigest
func TestAMemberTheBundleLacksOrOutsideTheFolderIsRefused(t *testing.T) {
	// A reader that gave back an empty member for any name passes the
	// positive test and fails here.
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	_, document, err := openPowerExhibit(assets)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := powerMember(document, "absent.yaml"); err == nil {
		t.Error("a member the bundle lacks was read")
	}
	if _, err := (powerExhibitOrigin{Files: map[string]string{}}).write(t.TempDir(), "../escape.yaml", nil); err == nil {
		t.Error("a member outside the folder was written")
	}
}

// TestAMemberOfTheBundleIsReadWholeAndWrittenBesideItsDigest
//
//	tests: powerMember, powerExhibitOrigin.write
//	behaviour: a member is read whole from the bundle and written into the folder with its digest kept
//	added: 2026-12-11
func TestAMemberOfTheBundleIsReadWholeAndWrittenBesideItsDigest(t *testing.T) {
	assets := t.TempDir()
	fixturePowerBundle(t, assets)
	_, document, err := openPowerExhibit(assets)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := powerMember(document, powerProfile)
	if err != nil || string(raw) != testPowerProfile {
		t.Fatalf("read %q: %v", raw, err)
	}
	origin := powerExhibitOrigin{Files: map[string]string{}}
	path, err := origin.write(t.TempDir(), powerProfile, raw)
	if err != nil || origin.Files[powerProfile] == "" {
		t.Fatalf("wrote %q, digests %v: %v", path, origin.Files, err)
	}
}
