# Slash test coverage

Cover the command, including the process entry point, scripted sessions
and the real PTY reader. Use disposable checkouts and the real Turtle
middleware. No smoke invokes a Slayer render.

Pair each success with a distinct refusal or non-effect. Check directory
discovery against another module, document reading against missing or
malformed files, scene searches against misleading matches, shell
navigation against paths outside the checkout, and Slayer execution
against a missing checkout binary and changes to the shell environment.

Check terminal color against plain streams and disabled color. Exercise
Turtle composition against command failures and filesystem non-effects.

Measure package statements with Game and require every covered block to
have a nonzero count. The coverage number is for cmd/slash. Turtle's own
module suites are outside that package.

## Success and anti-test pairs

Each row is one contract. Exact-result assertions exercise both sides
where the cases share a fixture. An anti-test checks a refusal, an
omission, a non-effect or precedence over a plausible alternative.

| Success case | Anti-test | Test names |
| --- | --- | --- |
| Discover Slayer above a nested start | Refuse a tree that names another module | TestFindRootWalksUp, TestFindRootRefusesOtherModule |
| Walk past another module to Slayer | Leave the nested module unselected | TestFindRootSkipsNestedModule |
| Report an attached branch or detached commit | Use the fallback when HEAD is missing | TestBranch |
| Allow the checkout and descendants | Refuse parents, siblings and prefix-only matches | TestWithin |
| Read and enter a link to an internal directory | Refuse a link to an external directory | TestDirectoryCommandsFollowOnlyLinksInsideTheCheckout |
| Navigate inside via builtin aliases and the directory stack | Refuse external destinations via command cd, builtin cd, pushd and popd | TestDirectoryBuiltinAliasesAndStackUseTheSameCheckoutBoundary |
| Follow a checkout-owned executable link | Refuse external Slayer executable and package document links | TestCheckoutCommandsRejectExternalFileTargets |
| Parse a full package document | Leave missing markers empty | TestParseDocument, TestParseDocumentLacking |
| Wrap a long notice between words | Leave a single overwide word intact | TestCommentWraps, TestCommentDoesNotSplitAnOverwideWord |
| Show a package summary | Report a missing summary in an existing package document | TestNotice |
| Report missing documentation for Go sources | Leave directories with no local Go source silent | TestNotice, TestNoticeGapIsOnlyGoFiles |
| Read an existing package notice | Leave a missing directory silent | TestReadFailuresReachTheCaller |
| Match a package by search terms | Omit an equally matching testdata package | TestModelsByTerms, TestModelsNothing |
| Match by a kind name within a profile book | Exclude unrelated kinds from a kind-only match | TestModelsByKind |
| Return a matching registered kind | Omit nonmatching registered kinds | TestModelsKindNames |
| Read an authored profile book | Refuse broken YAML rather than report an empty book | TestProfileBooksReadKindsAndRejectUnreadablePaths, TestModelsBadBook |
| Read a profile path as a file | Reject a directory at the book path and an invalid glob | TestProfileBooksReadKindsAndRejectUnreadablePaths |
| List matching report items | Distinguish a matched package with no kinds from a search with no matches | TestRender, TestModelsNothing |
| Find set files by name and initial comment | Exclude plain text and testdata | TestSetFilesByNameAndComment |
| Read multiline comments from a set | Exclude comments after data and fail a missing file | TestTopCommentStops, TestReadFailuresReachTheCaller |
| Find a registered smoke by name or number | Leave unmatched smokes out | TestSmokeLines |
| Find a named scene by name | Leave scene descriptions unread | TestNamedMatches |
| Return the matching scene source | Omit sources with no matches | TestScenesLeavesOutEmptyPlaces |
| Open a shell in a checkout | Refuse extra operands, another module, and an unavailable directory | TestShellEntryAcceptsOnlyAUsableCheckout |
| Walk into documented directories and return to root | Refuse paths above root | TestSessionNotesAndModels, TestCdAboveRootRefused |
| Show an existing package via what | Refuse absent docs, surplus arguments and external paths | TestWhatRefusals, TestShellReportsEachLookupRefusal |
| Search the real named registry and the model fixture | Report bad operands, unavailable sources and empty results | TestWhichSetNamedScene, TestSessionNotesAndModels, TestWhichRefusals, TestShellReportsEachLookupRefusal |
| Execute complete multiline input | Leave an incomplete command unexecuted | TestShellRunsCompleteMultilineCommandAndLeavesUnfinishedInputAlone |
| Continue processing valid input | Report syntax and cancellation errors | TestShellRunsCompleteMultilineCommandAndLeavesUnfinishedInputAlone, TestExecuteRejectsSyntaxAndReportsCancellation |
| Run the Puzzlemouth dry-run example and exit successfully | Return failure from the process entry point when given an extra operand | Example_shell, TestToolHoldsItsExamples, TestProcessHandsTheToolStatusToTheExitFunction |
| Run a themed session at a PTY | Refuse raw reading on a regular file | TestTerminalRunsThemedInputAndRefusesANonTTYReader |
| Emit theme color and reset on supported terminals | Keep plain and limited terminals unstyled | TestCharmtoneThemesSetAndResetPromptColours, TestPlainAndLimitedTerminalsKeepAnUnstyledPrompt |
| Accept a named theme | Refuse an unknown name before reading commands | TestThemeDoesNotColourAScript, TestUnknownThemeIsRefused |
| Style the requested interactive theme | Keep a script or nonempty NO_COLOR plain | TestTerminalRunsThemedInputAndRefusesANonTTYReader, TestThemeDoesNotColourAScript, TestNonemptyNoColorDisablesTheTheme |
| Run the checkout's Slayer and return its exit status | Refuse a PATH copy or report a missing checkout binary | TestSlayerFromRoot, TestSlayerIsNotFromPath, TestSlayerNotBuilt |
| Pass pre-flight arguments to the checkout binary | Report a missing checkout binary | TestPreflightUsesCheckoutSlayerAndForwardsArguments, TestPreflightRefusesMissingCheckoutBinary |
| Pass a value exported inside Slash | Do not revive the inherited value after unset | TestPreflightReceivesTheShellsEffectiveEnvironment |
| Dispatch a known utility to Turtle and an unknown utility to PATH | Refuse a missing executable and leave a Turtle homonym on PATH untouched | TestTurtleUtilityWinsOverPATHAndUnknownNameFallsThrough |
| Pipe through Turtle into Slayer and redirect both output streams | Preserve a failing last command and keep its diagnostic separate | TestTurtlePipelinesForwardStreamsAndPreserveFailure |
| Hand env, xargs and find commands back to Slash | Keep the PATH homonym from starting and keep an unset value absent | TestNestedTurtleCommandsUseTheSameCheckoutHandoff |
| Copy, move, read and remove files relative to the shell | Fail an absent remove and leave the parent file unchanged | TestTurtleFileOperationsUseShellDirectory |
| Pass an internal working directory from find -execdir | Refuse a handoff with an external working directory | TestNestedTurtleDirectoryChangeKeepsSlayerInTheCheckout |
| Enumerate the full effective environment | Stop enumeration when the consumer refuses further entries | TestEffectiveEnvironmentEachCanStopAtTheFirstEntry |
| Run a nested command with an exact environment and reported exit | Preserve failure translation and refuse a nonexistent nested executable | TestTurtleNestedProgramsPreserveExitAndRefuseMissingCommands |
| Keep shell builtins and pass input through a nested Turtle utility | Refuse an invalid working directory before starting the child | TestTurtleKeepsTheShellBuiltinsAndHandlesNestedUtilityInput |

The interpreter uses directory search permission for indirect navigation.
Slash therefore reports outside directories as non-traversable in shell
permission checks as well.

## Turtle version limit

Turtle coreutils v0.1.0 accepts a valid directory in env -C but omits
the directory from the execution request it hands to its shell adapter.
The child therefore keeps the original directory. The find -execdir
cases exercise directory forwarding through the adapter with both an
allowed and a refused directory. Coverage of cmd/slash measures our
side of the boundary and leaves Turtle's separate suites to Turtle.

## Measure

```sh
export GOWORK=off
report=$(mktemp)
cd slash
game test -- ./cmd/slash -count=1 -covermode=count -coverprofile="$report"
go tool cover -func="$report"
awk 'NR > 1 && $3 == 0 { print; missed = 1 } END { exit missed }' "$report"
rm "$report"
```

The boundary suite covers direct and nested dispatch, priority, streams,
redirection, argument and environment forwarding, exit status, working
directory, cancellation, and file effects. Three deliberate source faults
were caught by assertions: removing the nested Slash handoff, passing the
unprocessed environment overlay to Turtle, and checking directory
containment by path spelling alone.
