package model_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/slayer-engine/slash/rash/model"
	modelmocks "github.com/slayer-engine/slash/rash/model/mocks"
	"go.uber.org/mock/gomock"
	"pgregory.net/rapid"
)

// manifestPath is the manifest of the documented shape. It is also the
// file name every refusal must carry.
const manifestPath = "testdata/body-ratio.manifest.yaml"

// checkpointName, gatePath and contractVersion are what the manifest in
// testdata says.
const (
	checkpointName  = "qwen35-4b-body-ratio"
	gatePath        = "/gates/body-ratio.json"
	contractVersion = 1
)

// adapterFile and readoutFile are the two pinned files, and adapterPin
// the real SHA-256 digest of the first, in hex.
const (
	adapterFile = "/weights/adapter.safetensors"
	readoutFile = "/weights/readout.safetensors"
	adapterPin  = "dd57b004e67b3efcdfb1bf5a879d4660" +
		"7d9e607b3c4d9032413802a03e1cf7c9"
)

// The lines of the manifest in testdata that the faults below change.
const (
	nameLine          = "name: qwen35-4b-body-ratio\n"
	contractLine      = "contract: body-ratio\n"
	versionLine       = "version: 1\n"
	commandLine       = "command: [game, run, native-human-action]\n"
	directoryLine     = "directory: /checkout\n"
	environmentLine   = "  ADAPTER_MODE: eval\n"
	adapterFileLine   = "file: /weights/adapter.safetensors"
	adapterDigestLine = "    sha256: " + adapterPin + "\n"
	gateLine          = "gate: /gates/body-ratio.json\n"
)

// pinnedHead is the top of a manifest the Command tests build, up to
// its environment.
const pinnedHead = "name: checkpoint-one\ncontract: body-ratio\n" +
	"version: 1\ncommand: [game, run, native-human-action]\n" +
	"directory: /checkout\n"

// defaultEnvironment is an environment written out of order on purpose.
const defaultEnvironment = "  B: two\n  A: one\n"

// adapterContent and readoutContent are the bytes the pinned manifests
// of the tests are pinned to.
const (
	adapterContent = "adapter"
	readoutContent = "readout"
)

// privateMode is the mode a test writes a file with.
const privateMode = 0o600

// goodSource is the manifest of the documented shape, as written.
func goodSource(t *testing.T) []byte {
	t.Helper()
	source, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("reading %s: %v", manifestPath, err)
	}
	return source
}

// manifestOf reads source as a manifest or stops the test.
func manifestOf(t *testing.T, source []byte) *model.Manifest {
	t.Helper()
	manifest, err := model.NewManifest(manifestPath, source)
	if err != nil {
		t.Fatalf("NewManifest: %v", err)
	}
	return manifest
}

// digest is the SHA-256 of content, in hex.
func digest(content []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(content))
}

// mutated is the manifest in testdata with its one copy of old written
// as replacement.
func mutated(t *testing.T, old, replacement string) []byte {
	t.Helper()
	good := string(goodSource(t))
	if strings.Count(good, old) != 1 {
		t.Fatalf("%q is not found once in %s", old, manifestPath)
	}
	return bytesOf(strings.Replace(good, old, replacement, 1))
}

// pinnedSource is a manifest of the given environment, with one pin for
// each pair of a file and a digest in pins.
func pinnedSource(environment string, pins ...string) []byte {
	var source strings.Builder
	source.WriteString(pinnedHead)
	if environment != "" {
		source.WriteString("environment:\n" + environment)
	}
	if len(pins) > 0 {
		source.WriteString("pins:\n")
	}
	for i := 0; i < len(pins); i += 2 {
		fmt.Fprintf(&source, "  - file: %s\n    sha256: %s\n",
			pins[i], pins[i+1])
	}
	return bytesOf(source.String())
}

// pinnedAs is the two-file manifest pinned to adapter and readout bytes,
// with the environment given.
func pinnedAs(t *testing.T, environment string) *model.Manifest {
	t.Helper()
	return manifestOf(t, pinnedSource(environment,
		adapterFile, digest(bytesOf(adapterContent)),
		readoutFile, digest(bytesOf(readoutContent))))
}

// pinnedManifest is the manifest pinned to the two contents given.
func pinnedManifest(t *testing.T, adapter, readout string) *model.Manifest {
	t.Helper()
	return manifestOf(t, pinnedSource(defaultEnvironment,
		adapterFile, digest(bytesOf(adapter)),
		readoutFile, digest(bytesOf(readout))))
}

// stream is an opened file that holds content and notes its closing.
type stream struct {
	reader   io.Reader
	closeErr error
	closed   int
}

// Read reads from the content.
func (held *stream) Read(buffer []byte) (int, error) {
	return held.reader.Read(buffer)
}

// Close notes that the stream was closed and gives its fixed result.
func (held *stream) Close() error {
	held.closed++
	return held.closeErr
}

// streamOf is a stream that reads content and closes cleanly.
func streamOf(content string) *stream {
	return &stream{reader: strings.NewReader(content)}
}

// shelf is an Opener over bytes held in memory, by file name.
type shelf map[string][]byte

// Open opens the bytes held under name.
func (held shelf) Open(name string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(held[name])), nil
}

// openerOf is a mock Opener that fails the test on any call it was not
// told to expect.
func openerOf(t *testing.T) *modelmocks.MockOpener {
	t.Helper()
	return modelmocks.NewMockOpener(gomock.NewController(t))
}

// expectBoth makes opener give the two files, in order, once each.
func expectBoth(
	opener *modelmocks.MockOpener, adapter, readout io.ReadCloser,
) {
	gomock.InOrder(
		opener.EXPECT().Open(adapterFile).Return(adapter, nil),
		opener.EXPECT().Open(readoutFile).Return(readout, nil))
}

// manifestFault is one change to the manifest in testdata that must
// make it refused, and the one change to the same place that mends it.
type manifestFault struct {
	name   string
	old    string
	bad    string
	mended string
}

// swap is a fault: old, written as bad, is refused; written as mended,
// it is not.
func swap(name, old, bad, mended string) manifestFault {
	return manifestFault{name: name, old: old, bad: bad, mended: mended}
}

// requiredLines is the lines a manifest cannot do without.
func requiredLines() []string {
	return []string{
		nameLine, contractLine, versionLine, commandLine, directoryLine,
	}
}

// missingFaults is each required line taken out.
func missingFaults() []manifestFault {
	var faults []manifestFault
	for _, line := range requiredLines() {
		faults = append(faults,
			swap("missing "+strings.TrimSpace(line), line, "", line))
	}
	return faults
}

// keyFaults is keys the manifest has no place for.
func keyFaults() []manifestFault {
	return []manifestFault{
		swap("unknown key", gateLine, gateLine+"gait: x\n", gateLine),
		swap("unknown key in a pin", adapterDigestLine,
			adapterDigestLine+"    extra: 1\n", adapterDigestLine),
		swap("key written twice", versionLine,
			versionLine+"version: 2\n", "version: 2\n"),
	}
}

// valueFaults is values of the wrong kind or below the bound.
func valueFaults() []manifestFault {
	return []manifestFault{
		swap("version zero", versionLine, "version: 0\n", versionLine),
		swap("version negative", versionLine, "version: -1\n", versionLine),
		swap("version a word", versionLine, "version: one\n", versionLine),
		swap("blank name", nameLine, "name: \"\"\n", nameLine),
		swap("blank contract", contractLine, "contract: \"\"\n", contractLine),
		swap("blank directory", directoryLine, "directory: \"\"\n",
			directoryLine),
	}
}

// commandFaults is commands that name no program.
func commandFaults() []manifestFault {
	return []manifestFault{
		swap("empty command", commandLine, "command: []\n", commandLine),
		swap("empty word in command", commandLine,
			"command: [game, \"\", run]\n", "command: [game, x, run]\n"),
	}
}

// pathFaults is paths that are not absolute.
func pathFaults() []manifestFault {
	return []manifestFault{
		swap("relative directory", directoryLine, "directory: checkout\n",
			directoryLine),
		swap("relative pinned file", adapterFileLine,
			"file: weights/adapter.safetensors", adapterFileLine),
		swap("empty pinned file", adapterFileLine, "file: \"\"",
			adapterFileLine),
	}
}

// digestFaults is digests that are not 64 hex digits.
func digestFaults() []manifestFault {
	const head = "    sha256: "
	return []manifestFault{
		swap("short digest", adapterDigestLine,
			head+adapterPin[1:]+"\n", adapterDigestLine),
		swap("long digest", adapterDigestLine,
			head+adapterPin+"0\n", adapterDigestLine),
		swap("digest that is not hex", adapterDigestLine,
			head+"g"+adapterPin[1:]+"\n", head+"f"+adapterPin[1:]+"\n"),
		swap("empty digest", adapterDigestLine, head+"\"\"\n",
			adapterDigestLine),
		swap("missing digest", adapterDigestLine, "", adapterDigestLine),
	}
}

// environmentFaults is environment names that cannot be one.
func environmentFaults() []manifestFault {
	return []manifestFault{
		swap("empty environment name", environmentLine, "  \"\": eval\n",
			"  \"A\": eval\n"),
		swap("environment name with an equals sign", environmentLine,
			"  \"A=B\": eval\n", "  \"AB\": eval\n"),
	}
}

// manifestFaults is every refusal NewManifest lists, one case each.
func manifestFaults() []manifestFault {
	return slices.Concat(missingFaults(), keyFaults(), valueFaults(),
		commandFaults(), pathFaults(), digestFaults(), environmentFaults())
}

// wantRefusedManifest stops the test unless the manifest was refused,
// with a plain refusal that names the file, and nil was returned.
func wantRefusedManifest(
	t *testing.T, manifest *model.Manifest, err error,
) {
	t.Helper()
	if !refused(err) || !strings.Contains(err.Error(), manifestPath) {
		t.Fatalf("err = %v, want a refusal naming %s", err, manifestPath)
	}
	if manifest != nil {
		t.Fatalf("manifest = %v, want nil on a refusal", manifest)
	}
}

// TestNewManifestRefusesEachFault checks each listed fault is refused.
func TestNewManifestRefusesEachFault(t *testing.T) {
	for _, flaw := range manifestFaults() {
		t.Run(flaw.name, func(t *testing.T) {
			source := mutated(t, flaw.old, flaw.bad)
			manifest, err := model.NewManifest(manifestPath, source)
			wantRefusedManifest(t, manifest, err)
		})
	}
}

// TestNewManifestAcceptsEachFaultMended is the anti-test: the one place
// each fault changed is written well and the manifest is accepted.
func TestNewManifestAcceptsEachFaultMended(t *testing.T) {
	for _, flaw := range manifestFaults() {
		t.Run(flaw.name, func(t *testing.T) {
			source := mutated(t, flaw.old, flaw.mended)
			manifest, err := model.NewManifest(manifestPath, source)
			if err != nil || manifest == nil {
				t.Fatalf("NewManifest = %v, %v, want a manifest", manifest, err)
			}
		})
	}
}

// notManifests is text that is YAML or nearly, but not a manifest.
func notManifests(t *testing.T) map[string]string {
	return map[string]string{
		"a list":           "- a\n- b\n",
		"a word":           "just words\n",
		"nothing":          "",
		"only a comment":   "# nothing here\n",
		"not YAML":         "name: [unclosed\n",
		"a second section": string(goodSource(t)) + "---\nname: other\n",
	}
}

// TestNewManifestRefusesWhatIsNotAManifest checks text of the wrong
// shape is refused.
func TestNewManifestRefusesWhatIsNotAManifest(t *testing.T) {
	for name, source := range notManifests(t) {
		t.Run(name, func(t *testing.T) {
			manifest, err := model.NewManifest(manifestPath, bytesOf(source))
			wantRefusedManifest(t, manifest, err)
		})
	}
}

// TestNewManifestReadsTheDocumentedShape checks each thing the manifest
// in testdata says comes back.
func TestNewManifestReadsTheDocumentedShape(t *testing.T) {
	source := goodSource(t)
	manifest := manifestOf(t, source)
	if manifest.Name() != checkpointName ||
		manifest.Contract() != contractName ||
		manifest.Version() != contractVersion {
		t.Fatalf("name, contract, version = %q, %q, %d",
			manifest.Name(), manifest.Contract(), manifest.Version())
	}
	if manifest.Gate() != gatePath || !manifest.Qualified() {
		t.Fatalf("gate = %q, qualified = %v, want %q and true",
			manifest.Gate(), manifest.Qualified(), gatePath)
	}
	if manifest.Hash() != digest(source) {
		t.Fatalf("Hash = %s, want %s", manifest.Hash(), digest(source))
	}
}

// TestNewManifestWithoutAGateIsUnqualified is the anti-test of the
// gate: the same manifest with its gate line removed names none.
func TestNewManifestWithoutAGateIsUnqualified(t *testing.T) {
	manifest := manifestOf(t, mutated(t, gateLine, ""))
	if manifest.Gate() != "" || manifest.Qualified() {
		t.Fatalf("gate = %q, qualified = %v, want none",
			manifest.Gate(), manifest.Qualified())
	}
}

// TestNewManifestAcceptsUpperCaseDigits checks a digest written in
// capitals is a digest.
func TestNewManifestAcceptsUpperCaseDigits(t *testing.T) {
	upper := "    sha256: " + strings.ToUpper(adapterPin) + "\n"
	manifestOf(t, mutated(t, adapterDigestLine, upper))
}

// TestHashFollowsTheSourceBytes checks one extra comment, which changes
// nothing a manifest says, changes its hash, and the same bytes do not.
func TestHashFollowsTheSourceBytes(t *testing.T) {
	good := goodSource(t)
	first := manifestOf(t, append(slices.Clone(good), bytesOf("# a\n")...))
	again := manifestOf(t, append(slices.Clone(good), bytesOf("# a\n")...))
	second := manifestOf(t, append(slices.Clone(good), bytesOf("# b\n")...))
	if first.Hash() != again.Hash() {
		t.Fatalf("the same bytes gave %s and %s", first.Hash(), again.Hash())
	}
	if first.Hash() == second.Hash() {
		t.Fatalf("different bytes gave the one hash %s", first.Hash())
	}
}

// TestHashIsOfTheSourceExactly is the property: for any comment tacked
// on, the hash is the SHA-256 of all the bytes, so it differs exactly when
// the bytes do.
func TestHashIsOfTheSourceExactly(t *testing.T) {
	good := goodSource(t)
	rapid.Check(t, func(test *rapid.T) {
		letters := rapid.StringMatching(`[a-z ]{0,12}`)
		first := "# " + letters.Draw(test, "first") + "\n"
		second := "# " + letters.Draw(test, "second") + "\n"
		one := append(slices.Clone(good), bytesOf(first)...)
		other := append(slices.Clone(good), bytesOf(second)...)
		got, want := manifestOf(t, one).Hash(), manifestOf(t, other).Hash()
		if got != digest(one) || (got == want) != (first == second) {
			test.Fatalf("hashes %s, %s for comments %q, %q", got, want, first,
				second)
		}
	})
}

// TestNewFilesOpensWhatIsOnDisk checks the Opener of the disk reads a
// real file.
func TestNewFilesOpensWhatIsOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weights.bin")
	if err := os.WriteFile(path, bytesOf("on disk"), privateMode); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	opened, err := model.NewFiles().Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer opened.Close()
	if content, _ := io.ReadAll(opened); string(content) != "on disk" {
		t.Fatalf("read %q, want %q", content, "on disk")
	}
}

// TestNewFilesRefusesAFileThatIsNotThere is the anti-test: the same
// folder with no file written.
func TestNewFilesRefusesAFileThatIsNotThere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weights.bin")
	opened, err := model.NewFiles().Open(path)
	if err == nil || opened != nil {
		t.Fatalf("Open = %v, %v, want an error and nothing", opened, err)
	}
}

// onDisk is the manifest pinned to a real file with content in it, and
// that file's path.
func onDisk(t *testing.T, content string) (*model.Manifest, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "weights.bin")
	if err := os.WriteFile(path, bytesOf(content), privateMode); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	source := pinnedSource("", path, digest(bytesOf("on disk")))
	return manifestOf(t, source), path
}

// TestVerifyPassesAFileOnDisk checks the pin against a real file.
func TestVerifyPassesAFileOnDisk(t *testing.T) {
	manifest, _ := onDisk(t, "on disk")
	if err := manifest.Verify(model.NewFiles()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// TestVerifyRefusesAChangedFileOnDisk is the anti-test: one byte of the
// real file differs.
func TestVerifyRefusesAChangedFileOnDisk(t *testing.T) {
	manifest, path := onDisk(t, "on disc")
	err := manifest.Verify(model.NewFiles())
	if !refused(err) || !strings.Contains(err.Error(), path) {
		t.Fatalf("Verify = %v, want a refusal naming %s", err, path)
	}
}

// TestVerifyPassesWhenEveryFileHashesToItsPin checks both files are
// opened in file order, read and closed.
func TestVerifyPassesWhenEveryFileHashesToItsPin(t *testing.T) {
	opener := openerOf(t)
	adapter, readout := streamOf(adapterContent), streamOf(readoutContent)
	expectBoth(opener, adapter, readout)
	manifest := pinnedManifest(t, adapterContent, readoutContent)
	if err := manifest.Verify(opener); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if adapter.closed != 1 || readout.closed != 1 {
		t.Fatalf("closed %d and %d times, want once each",
			adapter.closed, readout.closed)
	}
}

// TestVerifyComparesWithoutRegardForCase checks a pin written in
// capitals matches the same digest found in lower case.
func TestVerifyComparesWithoutRegardForCase(t *testing.T) {
	opener := openerOf(t)
	expectBoth(opener, streamOf(adapterContent), streamOf(readoutContent))
	upper := strings.ToUpper(digest(bytesOf(adapterContent)))
	manifest := manifestOf(t, pinnedSource("", adapterFile, upper,
		readoutFile, digest(bytesOf(readoutContent))))
	if err := manifest.Verify(opener); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// differingParts is what the refusal for a changed adapter must hold:
// the file, the hash wanted and the hash found.
func differingParts() []string {
	return []string{adapterFile, digest(bytesOf(adapterContent)),
		digest(bytesOf("adapter!"))}
}

// TestVerifyRefusesTheFirstFileThatDiffers checks the refusal names the
// file, the hash wanted and the hash found, and that the second file
// is never opened.
func TestVerifyRefusesTheFirstFileThatDiffers(t *testing.T) {
	opener := openerOf(t)
	opener.EXPECT().Open(adapterFile).Return(streamOf("adapter!"), nil)
	manifest := pinnedManifest(t, adapterContent, readoutContent)
	err := manifest.Verify(opener)
	if !refused(err) {
		t.Fatalf("Verify = %v, want a refusal", err)
	}
	for _, want := range differingParts() {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to hold %s", err, want)
		}
	}
}

// TestVerifyNamesTheSecondFileWhenOnlyItDiffers is the anti-test: the
// first file is right, so the second is opened and named.
func TestVerifyNamesTheSecondFileWhenOnlyItDiffers(t *testing.T) {
	opener := openerOf(t)
	expectBoth(opener, streamOf(adapterContent), streamOf("readout!"))
	manifest := pinnedManifest(t, adapterContent, readoutContent)
	err := manifest.Verify(opener)
	if !refused(err) || !strings.Contains(err.Error(), readoutFile) ||
		strings.Contains(err.Error(), adapterFile) {
		t.Fatalf("Verify = %v, want a refusal naming only %s", err,
			readoutFile)
	}
}

// TestVerifyRefusesAFileThatWillNotOpen checks the cause is wrapped and
// the file named, and nothing after it is opened.
func TestVerifyRefusesAFileThatWillNotOpen(t *testing.T) {
	opener := openerOf(t)
	cause := errors.New("no such file")
	opener.EXPECT().Open(adapterFile).Return(nil, cause)
	err := pinnedManifest(t, adapterContent, readoutContent).Verify(opener)
	if !refused(err) || !errors.Is(err, cause) ||
		!strings.Contains(err.Error(), adapterFile) {
		t.Fatalf("Verify = %v, want a refusal naming %s wrapping %v", err,
			adapterFile, cause)
	}
}

// TestVerifyRefusesAFileThatFailsPartWay checks the cause is wrapped,
// the file named, and the stream still closed.
func TestVerifyRefusesAFileThatFailsPartWay(t *testing.T) {
	opener := openerOf(t)
	cause := errors.New("disk went away")
	broken := &stream{reader: io.MultiReader(strings.NewReader("part"),
		iotest.ErrReader(cause))}
	opener.EXPECT().Open(adapterFile).Return(broken, nil)
	err := pinnedManifest(t, adapterContent, readoutContent).Verify(opener)
	if !refused(err) || !errors.Is(err, cause) ||
		!strings.Contains(err.Error(), adapterFile) || broken.closed != 1 {
		t.Fatalf("Verify = %v, closed %d, want a refusal naming %s "+
			"wrapping %v", err, broken.closed, adapterFile, cause)
	}
}

// TestVerifyRefusesAFileThatWillNotClose checks a right hash is not
// enough when the close fails; the anti-test is the passing test above,
// whose streams close cleanly.
func TestVerifyRefusesAFileThatWillNotClose(t *testing.T) {
	opener := openerOf(t)
	cause := errors.New("close failed")
	stuck := streamOf(adapterContent)
	stuck.closeErr = cause
	opener.EXPECT().Open(adapterFile).Return(stuck, nil)
	err := pinnedManifest(t, adapterContent, readoutContent).Verify(opener)
	if !refused(err) || !errors.Is(err, cause) ||
		!strings.Contains(err.Error(), adapterFile) {
		t.Fatalf("Verify = %v, want a refusal naming %s wrapping %v", err,
			adapterFile, cause)
	}
}

// TestVerifyOpensNothingWhereNothingIsPinned checks a manifest with no
// pins passes without the opener, which would fail the test if called.
func TestVerifyOpensNothingWhereNothingIsPinned(t *testing.T) {
	manifest := manifestOf(t, pinnedSource(""))
	if err := manifest.Verify(openerOf(t)); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// TestVerifyRefusesNoOpener is the anti-test of the one above: a
// manifest with a pin and no way to open it is refused.
func TestVerifyRefusesNoOpener(t *testing.T) {
	manifest := pinnedManifest(t, adapterContent, readoutContent)
	if err := manifest.Verify(nil); !refused(err) {
		t.Fatalf("Verify = %v, want a refusal", err)
	}
}

// TestVerifyPassesExactlyWhenTheBytesHashToThePin is the property: each
// file opened is the pinned bytes or other bytes, and Verify passes
// exactly when both are the pinned bytes.
func TestVerifyPassesExactlyWhenTheBytesHashToThePin(t *testing.T) {
	rapid.Check(t, func(test *rapid.T) {
		anyBytes := rapid.SliceOf(rapid.Byte())
		adapterPinned := anyBytes.Draw(test, "adapter pinned")
		readoutPinned := anyBytes.Draw(test, "readout pinned")
		adapterOpened := rapid.OneOf(rapid.Just(adapterPinned),
			anyBytes).Draw(test, "adapter opened")
		readoutOpened := rapid.OneOf(rapid.Just(readoutPinned),
			anyBytes).Draw(test, "readout opened")
		manifest := manifestOf(t, pinnedSource("",
			adapterFile, digest(adapterPinned),
			readoutFile, digest(readoutPinned)))
		files := shelf{adapterFile: adapterOpened, readoutFile: readoutOpened}
		same := bytes.Equal(adapterPinned, adapterOpened) &&
			bytes.Equal(readoutPinned, readoutOpened)
		if err := manifest.Verify(files); (err == nil) != same {
			test.Fatalf("Verify = %v, bytes equal = %v", err, same)
		}
	})
}
