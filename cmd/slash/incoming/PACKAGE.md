# cmd/slash/incoming

rg search terms: incoming, remote branch watcher, behind, clean to merge, stale, git fetch, merge-tree, quiet, Watcher, CheckInterval, FetchTimeout, incoming-days, SetWindow, LogLimit, incoming --all

**What it is.** The check slash runs in the background to say when the remote has work the checkout lacks. `Watcher.Check` fetches, then works out how far behind the upstream is, which remote branches are new, and for each unmerged branch whether `git merge-tree --write-tree --quiet` merges it cleanly (exit status only). `Suffix` is the prompt's addition, `Announce` the new-branch lines, `Report` the default listing (the upstream, `rc-*` and tips newer than `incoming-days`, set with `SetWindow`) or the `--all` one of the `incoming` command, and `Detail` one branch in full, with the conflicted files from the full `merge-tree --name-only`.

**Where it sits.** Imported by `slash/cmd/slash`, whose startup also reads every remote's addresses through `Git.RemoteList` (what `git remote -v` prints). `Git` is the interface to git, run through os/exec with an argument list; its mock is in `mocks/`. It never pulls, merges, checks out or resets. `merge-tree` can write merge objects to the object store; see `slash/cmd/slash/PACKAGE.md`, "What is written".

**Start reading at.** `watch.go` for the checks, the intervals and the default filter; `git.go` for the git calls.
