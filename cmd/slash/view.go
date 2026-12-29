package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	turtle "charm.land/turtle/coreutils"
	"charm.land/turtle/coreutils/programs/ls"
	"charm.land/turtle/fsx"
	"mvdan.cc/sh/v3/interp"
)

// The permission bits a view's directories and items show.
const (
	directoryMode = fs.ModeDir | 0o555 // defined: a directory that is read and entered
	itemMode      = 0o444              // defined: an item that is read, not run by ls
)

// listCommand is the name of the command a view lists with.
const listCommand = "ls"

// longFlag is the letter that asks ls for the long form.
const longFlag = "l"

// classifyFlag has ls write a slash after each directory.
const classifyFlag = "-p"

// itemPrefix is how a command names an item of the view it stands in.
const itemPrefix = "./"

// detailIndent is what an item's detail lines are indented by.
const detailIndent = "  "

// view is a place the shell can stand in that is not on disk: a tree of
// directories and items, found by a word typed in the shell. The shell
// makes it a directory under "/" and the word, and holds cd, ls and the
// prompt to it. A directory is named by its path below the top, with
// slashes and no leading one; the top is the empty path.
type view interface {
	// title is the word that enters the view, and the top's name.
	title() string
	// list is the entries of the directory at dir, or why it is not one.
	list(dir string) ([]viewEntry, error)
	// note is what the directory says of itself, in words.
	note(dir string) string
	// where is the directories that hold an item of this name, anywhere
	// in the view, in order.
	where(item string) []string
	// detail is the lines ls -l adds below an item.
	detail(dir, item string) ([]string, error)
	// run runs an item with its arguments, writing to here's streams.
	run(here interp.HandlerContext, dir, item string, args []string) error
}

// viewEntry is one thing a view lists: a directory or an item. It is what
// the file system is told of it.
type viewEntry struct {
	name string
	dir  bool
}

// Name is the name of the entry.
func (entry viewEntry) Name() string { return entry.name }

// IsDir reports whether the entry is a directory.
func (entry viewEntry) IsDir() bool { return entry.dir }

// Type is the type bits of the entry's mode.
func (entry viewEntry) Type() fs.FileMode {
	return entry.Mode().Type()
}

// Info is the entry itself, which also holds its information.
func (entry viewEntry) Info() (fs.FileInfo, error) { return entry, nil }

// Size is zero, as an entry has no content.
func (entry viewEntry) Size() int64 { return 0 }

// ModTime is the zero time, as an entry has no modification time.
func (entry viewEntry) ModTime() time.Time { return time.Time{} }

// Sys is nil, as an entry has no underlying data source.
func (entry viewEntry) Sys() any { return nil }

// Mode is the permission a directory or an item shows.
func (entry viewEntry) Mode() fs.FileMode {
	if entry.dir {
		return directoryMode
	}
	return itemMode
}

// mount is the path the shell gives the view's top.
func mount(shown view) string { return "/" + shown.title() }

// viewAt is the view whose tree holds dir, and the path of dir below its
// top.
func (inside *shell) viewAt(dir string) (view, string, bool) {
	for _, shown := range inside.views {
		top := mount(shown)
		if dir == top {
			return shown, "", true
		}
		if below, found := strings.CutPrefix(dir, top+"/"); found {
			return shown, below, true
		}
	}
	return nil, "", false
}

// viewNamed is the view a word enters, or nil.
func (inside *shell) viewNamed(word string) view {
	for _, shown := range inside.views {
		if shown.title() == word {
			return shown
		}
	}
	return nil
}

// parent is the directory of a path below a view's top.
func parent(below string) string {
	if dir := path.Dir(below); dir != "." {
		return dir
	}
	return ""
}

// lookup is the entry at a path below a view's top. The top is a
// directory called by the view's title.
func lookup(shown view, below string) (viewEntry, error) {
	if below == "" {
		return viewEntry{name: shown.title(), dir: true}, nil
	}
	entries, err := shown.list(parent(below))
	if err != nil {
		return viewEntry{}, err
	}
	for _, entry := range entries {
		if entry.name == path.Base(below) {
			return entry, nil
		}
	}
	return viewEntry{}, fs.ErrNotExist
}

// stat is the interpreter's stat, answered from the view for a path in
// one, so its own cd goes into the view.
func (inside *shell) stat(ctx context.Context, name string,
	follow bool) (fs.FileInfo, error) {
	if shown, below, found := inside.viewAt(name); found {
		entry, err := lookup(shown, below)
		return entry, err
	}
	return interp.DefaultStatHandler()(ctx, name, follow)
}

// access is the interpreter's access check: everything in a view may be
// entered and read; any other path goes to directoryAccess, which keeps
// the checkout's confinement.
func (inside *shell) access(ctx context.Context, name string,
	mode interp.AccessMode) error {
	if _, _, found := inside.viewAt(name); found {
		return nil
	}
	return inside.directoryAccess(ctx, name, mode)
}

// readDir is the interpreter's directory read, for a view's directory the
// view's entries.
func (inside *shell) readDir(ctx context.Context,
	name string) ([]fs.DirEntry, error) {
	shown, below, found := inside.viewAt(name)
	if !found {
		return interp.DefaultReadDirHandler2()(ctx, name)
	}
	entries, err := shown.list(below)
	listed := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		listed = append(listed, entry)
	}
	return listed, err
}

// enter is the command that takes the shell into a view: a cd to its top,
// after remembering where the shell was so that leaving can go back.
func (inside *shell) enter(here interp.HandlerContext, shown view) []string {
	if _, _, inView := inside.viewAt(here.Dir); !inView {
		inside.saved = here.Dir
	}
	if taxa, isTaxa := shown.(*taxaView); isTaxa {
		taxa.lookup.tell(inside.refusalsTo(here.Stderr))
	}
	return []string{changeDirectory, mount(shown)}
}

// leaving is whether a cd to target, from a directory in a view, goes
// above the view's top.
func (inside *shell) leaving(from, target string) bool {
	shown, _, inView := inside.viewAt(from)
	return inView && target == path.Dir(mount(shown))
}

// viewList is ls in a view. Without a long flag it is turtle's ls over
// the view as a file system, asking for a slash after each directory; with
// one it is the view's own long form.
func (inside *shell) viewList(ctx context.Context, here interp.HandlerContext,
	shown view, args []string) error {
	if longAsked(args) {
		return inside.viewLong(here, shown, operands(args))
	}
	runtime := turtle.SystemRuntime(here.Dir)
	runtime.FS = viewFS{shown: shown}
	var listing bytes.Buffer
	look := inside.painterFor(here.Stdout)
	runtime.Stdin, runtime.Stdout, runtime.Stderr = here.Stdin, &listing,
		here.Stderr
	runtime.Exec = nil
	err := ls.New(runtime).Run(ctx, append([]string{classifyFlag}, args...)...)
	_, _ = io.WriteString(here.Stdout, look.listing(shown, listing.String()))
	var failure *turtle.ExitError
	if errors.As(err, &failure) {
		return interp.ExitStatus(failure.Code)
	}
	return err
}

// longAsked is whether the arguments ask ls for its long form.
func longAsked(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") &&
			strings.Contains(arg, longFlag) {
			return true
		}
	}
	return false
}

// operands are the arguments that are not flags.
func operands(args []string) []string {
	var named []string
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			named = append(named, arg)
		}
	}
	return named
}

// viewLong lists each named place in the view, or here: a directory by
// its entries, and each item with the view's detail below it.
func (inside *shell) viewLong(here interp.HandlerContext, shown view,
	named []string) error {
	_, at, _ := inside.viewAt(here.Dir)
	if len(named) == 0 {
		named = []string{"."}
	}
	status := error(nil)
	look := inside.painterFor(here.Stdout)
	for _, name := range named {
		below := path.Clean(path.Join(at, name))
		if below == "." {
			below = ""
		}
		if err := longOf(here.Stdout, look, shown, below); err != nil {
			fmt.Fprintln(here.Stderr, "ls:", name+":", err)
			status = interp.ExitStatus(statusFailed)
		}
	}
	return status
}

// longOf writes the long form of the place at below: for a directory its
// entries, each with its detail, and for an item the item alone.
func longOf(out io.Writer, look painter, shown view, below string) error {
	entry, err := lookup(shown, below)
	if err != nil {
		return err
	}
	if !entry.dir {
		return writeItem(out, look, shown, parent(below), entry)
	}
	entries, err := shown.list(below)
	for _, each := range entries {
		if err := writeItem(out, look, shown, below, each); err != nil {
			return err
		}
	}
	return err
}

// writeItem writes an entry's name, a slash after a directory's, and the
// detail lines of an item below it. A directory is in the folder role and
// an item in the item role.
func writeItem(out io.Writer, look painter, shown view, dir string,
	entry viewEntry) error {
	if entry.dir {
		fmt.Fprintln(out, look.paint(roleFolder, entry.name+"/"))
		return nil
	}
	lines, err := shown.detail(dir, entry.name)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, look.paint(roleItem, entry.name))
	for _, line := range lines {
		fmt.Fprintln(out, detailIndent+line)
	}
	return nil
}

// viewRun runs the item a command names, "./NAME" or "./dir/NAME" from
// the shell's place in the view.
func (inside *shell) viewRun(here interp.HandlerContext, shown view,
	at string, args []string) error {
	below := path.Join(at, strings.TrimPrefix(args[0], itemPrefix))
	entry, err := lookup(shown, below)
	switch {
	case err != nil:
		return fail(here, args[0]+": no such item in "+shown.title())
	case entry.dir:
		return fail(here, args[0]+" is a directory")
	}
	return shown.run(here, parent(below), entry.name, args[1:])
}

// viewOnce runs an item of a view from outside it: args are the view's
// word, the item's name and the item's arguments. The item is found
// anywhere in the view; a name that is in none, or in several, is refused.
// The shell stays where it is.
func (inside *shell) viewOnce(here interp.HandlerContext, shown view,
	args []string) error {
	dirs := shown.where(args[1])
	switch len(dirs) {
	case nothing:
		return fail(here, "no "+shown.title()+" item "+args[1]+". Try "+shown.title()+" search TERM")
	case 1:
		return shown.run(here, dirs[nothing], args[1], args[2:])
	}
	var places []string
	for _, dir := range dirs {
		places = append(places, path.Join(shown.title(), dir, args[1]))
	}
	return fail(here, args[1]+" is ambiguous: "+strings.Join(places, ", "))
}

// noticeOf is what the shell says on entering dir: the view's note for a
// place in one, and the directory's PACKAGE.md otherwise.
func (inside *shell) noticeOf(dir string) string {
	shown, below, found := inside.viewAt(dir)
	if !found {
		return notice(inside.root, dir)
	}
	if said := shown.note(below); said != "" {
		return comment(said)
	}
	return ""
}

// errReadOnly is what a write to a view says.
var errReadOnly = fmt.Errorf("a view is read-only: %w", fs.ErrPermission)

// viewFS gives a view to turtle's utilities as a file system, in which the
// view's top is at its mount point. It only reads.
type viewFS struct{ shown view }

var _ fsx.FS = viewFS{}

// below is a name's path below the view's top.
func (fsys viewFS) below(name string) (string, error) {
	top := mount(fsys.shown)
	clean := path.Clean("/" + strings.TrimPrefix(name, "/"))
	if clean == top {
		return "", nil
	}
	if below, found := strings.CutPrefix(clean, top+"/"); found {
		return below, nil
	}
	return "", fs.ErrNotExist
}

// Stat is the information of the entry at name.
func (fsys viewFS) Stat(name string) (fs.FileInfo, error) {
	below, err := fsys.below(name)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	entry, err := lookup(fsys.shown, below)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return entry, nil
}

// Lstat is Stat: nothing in a view is a link.
func (fsys viewFS) Lstat(name string) (fs.FileInfo, error) {
	return fsys.Stat(name)
}

// ReadLink says there are no links.
func (fsys viewFS) ReadLink(name string) (string, error) {
	return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
}

// ReadDir is the entries of the directory at name.
func (fsys viewFS) ReadDir(name string) ([]fs.DirEntry, error) {
	below, err := fsys.below(name)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	entries, err := fsys.shown.list(below)
	listed := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		listed = append(listed, entry)
	}
	return listed, err
}

// Open is the entry at name, as a file with no bytes whose directories
// list their entries.
func (fsys viewFS) Open(name string) (fs.File, error) {
	info, err := fsys.Stat(name)
	if err != nil {
		return nil, err
	}
	opened := &viewFile{info: info}
	if info.IsDir() {
		opened.entries, err = fsys.ReadDir(name)
	}
	return opened, err
}

// viewFile is an open entry of a view.
type viewFile struct {
	info    fs.FileInfo
	entries []fs.DirEntry
}

// Stat is the entry's information.
func (file *viewFile) Stat() (fs.FileInfo, error) { return file.info, nil }

// Read finds no bytes.
func (file *viewFile) Read([]byte) (int, error) { return 0, io.EOF }

// Close has nothing to close.
func (file *viewFile) Close() error { return nil }

// ReadDir gives the next n entries, or all that remain when n is not
// above nought.
func (file *viewFile) ReadDir(count int) ([]fs.DirEntry, error) {
	if count <= 0 || count >= len(file.entries) {
		rest := file.entries
		file.entries = nil
		return rest, nil
	}
	taken := file.entries[:count]
	file.entries = file.entries[count:]
	return taken, nil
}

// OpenFile refuses: a view is read-only.
func (fsys viewFS) OpenFile(string, int, fs.FileMode) (fsx.File, error) {
	return nil, errReadOnly
}

// Chtimes refuses: a view is read-only.
func (fsys viewFS) Chtimes(string, time.Time, time.Time) error {
	return errReadOnly
}

// Chmod refuses: a view is read-only.
func (fsys viewFS) Chmod(string, fs.FileMode) error { return errReadOnly }

// Mkdir refuses: a view is read-only.
func (fsys viewFS) Mkdir(string, fs.FileMode) error { return errReadOnly }

// Remove refuses: a view is read-only.
func (fsys viewFS) Remove(string) error { return errReadOnly }

// Rename refuses: a view is read-only.
func (fsys viewFS) Rename(string, string) error { return errReadOnly }

// Link refuses: a view is read-only.
func (fsys viewFS) Link(string, string) error { return errReadOnly }

// Symlink refuses: a view is read-only.
func (fsys viewFS) Symlink(string, string) error { return errReadOnly }
