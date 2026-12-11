package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// smallCheckout is a slayer checkout in miniature: a root with a PACKAGE.md,
// a manufactory with a whale package, and a folder with Go files and no
// PACKAGE.md.
func smallCheckout(t *testing.T) string {
	t.Setenv(checkoutEnvironment, "")
	root := t.TempDir()
	put(t, root, "go.mod", "module "+moduleName+"\n")
	put(t, root, ".git/HEAD", "ref: refs/heads/rc-v0.1.10\n")
	put(t, root, "manufactory/manufacture/PACKAGE.md",
		"# manufacture\n\nrg search terms: manufactory\n\n"+
			"**What it is.** The manufactory makes objects.\n")
	put(t, root, "manufactory/manufacture/animals/whales/PACKAGE.md",
		"# manufacture/animals/whales\n\nrg search terms: whale, "+
			"cetacean\n\n**What it is.** The whale maker.\n")
	put(t, root, "manufactory/manufacture/animals/whales/profiles.yaml",
		"profiles:\n  - kind: orca\n")
	put(t, root, "undocumented/code.go", "package undocumented\n")
	put(t, root, "plain/notes.txt", "no code here\n")
	put(t, root, "sets/README.md", "# sets\n")
	return root
}

// session runs a script through slash from the root and gives its
// transcript.
func session(t *testing.T, root, script string) string {
	t.Helper()
	t.Chdir(root)
	t.Setenv("SLAYER_CONFIG", root+"/no-settings-file")
	var out, errs bytes.Buffer
	status := tool().RunWith([]string{"shell"}, strings.NewReader(script),
		&out, &errs)
	if status != 0 {
		t.Fatalf("slash shell exited %d: %s", status, errs.String())
	}
	return out.String()
}

// TestSessionNotesAndModels walks into a package, reads what it says,
// and asks the manufactory.
func TestSessionNotesAndModels(t *testing.T) {
	out := session(t, smallCheckout(t), strings.Join([]string{
		"cd manufactory/manufacture", "cd animals/whales", "what",
		"which-model cetacean",
		"ls"}, "\n"))
	for _, want := range []string{
		"# The manufactory makes objects.\n",
		"slash (manufacture rc-v0.1.10) > cd animals/whales\n",
		"# The whale maker.\n",
		"slash (whales rc-v0.1.10) > which-model cetacean\n" +
			"animals/whales: has\n- orca\n",
		"rg search terms: whale, cetacean",
		"profiles.yaml",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
}

// TestSessionGapAndSilence: a folder of Go files with no PACKAGE.md says
// so, and one with neither says nothing.
func TestSessionGapAndSilence(t *testing.T) {
	out := session(t, smallCheckout(t),
		"cd undocumented\ncd ..\ncd plain\npwd\n")
	want := "> cd undocumented\n" + gapLine + "\nslash (undocumented"
	if !strings.Contains(out, want) {
		t.Errorf("transcript lacks the gap line:\n%s", out)
	}
	silent := "> cd plain\nslash (plain rc-v0.1.10) > pwd\n"
	if !strings.Contains(out, silent) {
		t.Errorf("transcript says something on entering plain:\n%s", out)
	}
	if strings.Count(out, gapLine) != 1 {
		t.Errorf("the gap was said %d times:\n%s",
			strings.Count(out, gapLine), out)
	}
}

// TestCdAboveRootRefused: no way of going above the root works, and the
// prompt stays at the root throughout. A bare cd goes to the root.
func TestCdAboveRootRefused(t *testing.T) {
	script := strings.Join([]string{"cd .. 2>&1",
		"cd manufactory/manufacture/../../.. 2>&1",
		"cd / 2>&1", "cd manufactory/manufacture", "cd 2>&1", "cd - 2>&1"},
		"\n")
	out := session(t, smallCheckout(t), script)
	if got := strings.Count(out, "will not go above the checkout root"); got != 3 {
		t.Errorf("refused %d times; want 3:\n%s", got, out)
	}
	if got := strings.Count(out, "slash (slayer "); got != 5 {
		t.Errorf("%d prompts at the root; want 5:\n%s", got, out)
	}
}

// TestWhatRefusals: what will not look above the root, and says when a
// folder has no PACKAGE.md.
func TestWhatRefusals(t *testing.T) {
	out := session(t, smallCheckout(t), "what .. 2>&1\nwhat plain 2>&1\n"+
		"what manufactory/manufacture/animals/whales\n")
	for _, want := range []string{"will not look above the checkout root",
		"no PACKAGE.md in ", "**What it is.** The whale maker."} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
}

// TestWhichRefusals: a command with no term, and a term nothing names.
func TestWhichRefusals(t *testing.T) {
	out := session(t, smallCheckout(t), "which-model 2>&1\n"+
		"which-model zeppelin\nwhich-set zeppelin-nowhere\n")
	for _, want := range []string{"usage: which-model TERM",
		`nothing in the manufactory says "zeppelin"`,
		`nothing in the scenes says "zeppelin-nowhere"`} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
}

// TestWhichSetNamedScene asks the real registry for a scene it holds.
func TestWhichSetNamedScene(t *testing.T) {
	out := session(t, smallCheckout(t), "which-set zappy\n")
	if !strings.Contains(out, "scene/named: has\n") ||
		!strings.Contains(out, "- zappy\n") {
		t.Errorf("which-set zappy is %q", out)
	}
}

// TestSlayerNotBuilt says how to build it, and fails.
func TestSlayerNotBuilt(t *testing.T) {
	out := session(t, smallCheckout(t), "slayer draw\necho status $?\n")
	if !strings.Contains(out, notBuilt+"\n") ||
		!strings.Contains(out, "status 127\n") {
		t.Errorf("transcript is %q", out)
	}
}

// TestSlayerFromRoot runs the checkout's bin/slayer from a folder below
// it, hands it its arguments, and gives its exit status.
func TestSlayerFromRoot(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\necho \"slayer said $*\"\nexit 3\n")
	if err := os.Chmod(root+"/bin/slayer", 0o755); err != nil {
		t.Fatal(err)
	}
	out := session(t, root,
		"cd manufactory/manufacture\nslayer list --json\necho $?\n")
	if !strings.Contains(out, "slayer said list --json\nslash (manufacture rc-v0.1.10) > echo $?\n3\n") {
		t.Errorf("transcript is %q", out)
	}
}

// TestSlayerIsNotFromPath: a slayer on PATH is not the checkout's.
func TestSlayerIsNotFromPath(t *testing.T) {
	root, elsewhere := smallCheckout(t), t.TempDir()
	put(t, elsewhere, "slayer", "#!/bin/sh\necho from PATH\n")
	if err := os.Chmod(elsewhere+"/slayer", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", elsewhere+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out := session(t, root, "slayer\n"); strings.Contains(out, "from PATH") {
		t.Errorf("ran the slayer on PATH: %q", out)
	}
}

// TestToolHoldsItsExamples: the verbs' examples are in the tests and print
// what they claim, and each verb that hands its heavy work to another
// process is measured waiting on it. preview runs until a person ends it,
// so it is not run. It runs in a process of its own, as puzzlemouth asks,
// so what one verb's process pays once is measured, whatever ran before.
func TestToolHoldsItsExamples(t *testing.T) {
	if !alone(t, "TestToolHoldsItsExamples") {
		return
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var errs bytes.Buffer
	made := toolFor(workflow{ctx: t.Context(), stderr: &errs})
	if err := made.Examples(os.DirFS(here), handedWorkloads(t)...); err != nil {
		t.Fatal(err, errs.String())
	}
}

// Example_shell shows what slash opens with at the root of a checkout:
// the root's notice, then the prompt; --dry-run runs nothing.
func Example_shell() {
	root, _ := os.MkdirTemp("", "slash-example")
	defer os.RemoveAll(root) //nolint:errcheck // an example has nowhere to say
	here, _ := os.Getwd()
	_ = os.Chdir(root)
	defer os.Chdir(here) //nolint:errcheck // an example has nowhere to say
	_ = os.WriteFile("go.mod", []byte("module "+moduleName+"\n"), 0o644)
	_ = os.WriteFile("PACKAGE.md", []byte("# slayer\n\n"+
		"**What it is.** A small checkout.\n"), 0o644)
	_ = os.Mkdir(".git", 0o755)
	_ = os.WriteFile(".git/HEAD", []byte("ref: refs/heads/example\n"), 0o644)
	fmt.Println(tool().Run([]string{"shell", "--dry-run"}, os.Stdout,
		os.Stderr))
	// Output:
	// # A small checkout.
	// slash (slayer example) >
	// 0
}

func TestPreflightUsesCheckoutSlayerAndForwardsArguments(t *testing.T) {
	root := smallCheckout(t)
	put(t, root, "bin/slayer", "#!/bin/sh\nprintf '%s|%s\\n' \"$1\" \"$2\"\nexit 3\n")
	if err := os.Chmod(root+"/bin/slayer", 0o755); err != nil {
		t.Fatal(err)
	}
	out := session(t, root,
		"cd manufactory/manufacture\npre-flight --dry-run\necho \"$?\"\n")
	if !strings.Contains(out, "pre-flight|--dry-run\n") ||
		!strings.Contains(out, "> echo \"$?\"\n3\n") {
		t.Fatalf("transcript is %q", out)
	}
}

func TestPreflightRefusesMissingCheckoutBinary(t *testing.T) {
	out := session(t, smallCheckout(t), "pre-flight\necho status \"$?\"\n")
	if !strings.Contains(out, notBuilt+"\n") ||
		!strings.Contains(out, "status 127\n") {
		t.Fatalf("transcript is %q", out)
	}
}

func TestPreflightReceivesTheShellsEffectiveEnvironment(t *testing.T) {
	root := smallCheckout(t)
	t.Setenv("SLAYER_CACHE", "/inherited")
	put(t, root, "bin/slayer", "#!/bin/sh\nprintf 'cache=%s\\n' \"${SLAYER_CACHE-unset}\"\n")
	if err := os.Chmod(root+"/bin/slayer", 0o755); err != nil {
		t.Fatal(err)
	}
	out := session(t, root, "unset SLAYER_CACHE\npre-flight\n"+
		"export SLAYER_CACHE=/explicit\npre-flight\n")
	if strings.Contains(out, "cache=/inherited") ||
		!strings.Contains(out, "cache=unset\n") ||
		!strings.Contains(out, "cache=/explicit\n") {
		t.Fatalf("transcript is %q", out)
	}
}

func TestDirectoryCommandsFollowOnlyLinksInsideTheCheckout(t *testing.T) {
	root, outside := smallCheckout(t), t.TempDir()
	put(t, outside, "PACKAGE.md", "# outside\n\n**What it is.** Outside notice.\n")
	for link, destination := range map[string]string{"here": root + "/manufactory/manufacture", "away": outside} {
		if err := os.Symlink(destination, root+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
	out := session(t, root, "what here\ncd here\ncd\nwhat away 2>&1\necho what=$?\ncd away 2>&1\necho cd=$?\n")
	requireTranscript(t, out, "**What it is.** The manufactory makes objects.",
		"# The manufactory makes objects.", "\nwhat=1\n", "\ncd=1\n")
	if strings.Contains(out, "Outside notice.") {
		t.Fatalf("visited a package outside the checkout: %q", out)
	}
}

func TestDirectoryBuiltinAliasesAndStackUseTheSameCheckoutBoundary(t *testing.T) {
	root, outside := smallCheckout(t), t.TempDir()
	script := "command cd plain\npwd\nbuiltin cd ..\n" +
		"pushd manufactory/manufacture\ncommand popd\npwd\n" +
		"command cd '" + outside + "' 2>&1\necho command=$?\n" +
		"builtin cd '" + outside + "' 2>&1\necho builtin=$?\n" +
		"pushd '" + outside + "' 2>&1\necho pushd=$?\n" +
		"pushd -n '" + outside + "'\npopd 2>&1\necho popd=$?\npwd\n"
	out := session(t, root, script)
	requireTranscript(t, out, "/plain\n", "\n"+root+"\n",
		"\ncommand=1\n", "\nbuiltin=1\n", "\npushd=1\n", "\npopd=1\n")
	if !strings.HasSuffix(out, root+"\n") {
		t.Fatalf("shell left the checkout: %q", out)
	}
}

func TestCheckoutCommandsRejectExternalFileTargets(t *testing.T) {
	root, outside := smallCheckout(t), t.TempDir()
	executable(t, root, "bin/local", "#!/bin/sh\nprintf 'local executable ran\\n'\n")
	executable(t, outside, "slayer", "#!/bin/sh\nprintf 'external executable ran\\n'\n")
	put(t, outside, "PACKAGE.md", "# other\n\n**What it is.** Outside document.\n")
	if err := os.Symlink("local", root+"/bin/slayer"); err != nil {
		t.Fatal(err)
	}
	requireTranscript(t, session(t, root, "pre-flight\n"), "\nlocal executable ran\n")
	if err := os.Remove(root + "/bin/slayer"); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"bin/slayer": outside + "/slayer", "plain/PACKAGE.md": outside + "/PACKAGE.md",
	} {
		if err := os.Symlink(target, root+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
	out := session(t, root, "pre-flight 2>&1\necho bin=$?\nwhat plain 2>&1\necho what=$?\ncd plain\n")
	requireTranscript(t, out, "\nbin=1\n", "\nwhat=1\n")
	if strings.Contains(out, "external executable ran") || strings.Contains(out, "Outside document.") {
		t.Fatalf("external target was used: %q", out)
	}
}
