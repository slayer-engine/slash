package main

// Highlighting by role. The shell's own output has parts that carry
// structure: the prompt's place, branch, counts and marker, slash's own
// status lines and refusals, the folders and items of a view's ls, and the
// verdicts of a rash turn. Each is a role, and a role has a Charmtone key
// and a weight on a dark ground and another on a light one. Only the
// foreground is ever set.
//
// Text she reads most, the package notes and a
// command's output, is left in the terminal's own ink: colour is for the
// edges. A painter says text in its role, and says it plainly when
// the theme, the terminal or NO_COLOR gives no colour.

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"

	"charm.land/tone"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// role is a part of the shell's output that has its own colour.
type role int

// The roles. roleCount is how many there are, and is no role.
const (
	rolePlace      role = iota // the prompt's place
	roleBranch                 // the prompt's branch
	roleCounts                 // the prompt's behind and clean counts
	roleMarker                 // the prompt's final mark
	roleStatus                 // a line slash says of itself
	roleError                  // a refusal or error slash prints
	roleFolder                 // a taxon in ls inside a view
	roleItem                   // a constructor in ls inside a view
	roleOk                     // a rash verdict: ok
	roleFailed                 // a rash verdict: failed
	roleUnverified             // a rash verdict: not verified
	roleNotRun                 // a rash verdict: not run
	roleCount                  // how many roles there are
)

// roleNames are the words each role is called by, in role order.
var roleNames = [roleCount]string{"place", "branch", "counts", "marker",
	"status", "error", "folder", "item", "ok", "failed", "not verified",
	"not run"}

// unknownRole is what a value that is no role is called.
const unknownRole = "role?"

// String is the role's name.
func (kind role) String() string {
	if kind < 0 || kind >= roleCount {
		return unknownRole
	}
	return roleNames[kind]
}

// ground is whether the terminal's background is dark or light.
type ground int

// The two grounds. A terminal that does not say is taken as dark.
const (
	darkGround ground = iota
	lightGround
)

// weighted is the Charmtone key a role is painted in, and whether it is
// bold.
type weighted struct {
	key  tone.Key
	bold bool
}

// darkRoles are the keys on a dark ground.
var darkRoles = [roleCount]weighted{
	rolePlace:      {key: tone.Malibu, bold: true},
	roleBranch:     {key: tone.Julep},
	roleCounts:     {key: tone.Squid},
	roleMarker:     {key: tone.Hazy, bold: true},
	roleStatus:     {key: tone.Squid},
	roleError:      {key: tone.Coral},
	roleFolder:     {key: tone.Malibu},
	roleItem:       {key: tone.Julep, bold: true},
	roleOk:         {key: tone.Julep},
	roleFailed:     {key: tone.Coral},
	roleUnverified: {key: tone.Mustard},
	roleNotRun:     {key: tone.Squid},
}

// lightRoles are the keys on a light ground: the same roles in darker
// keys, each at least 4.5 to 1 against the ground.
var lightRoles = [roleCount]weighted{
	rolePlace:      {key: tone.Sapphire, bold: true},
	roleBranch:     {key: tone.Spinach},
	roleCounts:     {key: tone.Oyster},
	roleMarker:     {key: tone.Grape, bold: true},
	roleStatus:     {key: tone.Oyster},
	roleError:      {key: tone.Pom},
	roleFolder:     {key: tone.Sapphire},
	roleItem:       {key: tone.Spinach, bold: true},
	roleOk:         {key: tone.Spinach},
	roleFailed:     {key: tone.Pom},
	roleUnverified: {key: tone.Steak},
	roleNotRun:     {key: tone.Oyster},
}

// rolesOn are the keys of every role on a ground.
func rolesOn(under ground) [roleCount]weighted {
	if under == lightGround {
		return lightRoles
	}
	return darkRoles
}

// painter says text in roles. Its roles are the styles of the roles theme,
// and text is the one style a ground theme paints everything in. The zero
// painter says everything as it is.
type painter struct {
	roles   [roleCount]ansi.Style
	text    ansi.Style
	theme   shellTheme
	profile colorprofile.Profile
	under   ground
}

// rolePainter is the painter of the roles theme at a colour profile on a
// ground. Only foregrounds are set.
func rolePainter(profile colorprofile.Profile, under ground) painter {
	var look painter
	for kind, choice := range rolesOn(under) {
		style := ansi.NewStyle()
		if choice.bold {
			style = style.Bold()
		}
		look.roles[kind] = style.ForegroundColor(profileColor(profile,
			choice.key))
	}
	return look
}

// active is whether the roles are painted at all.
func (look painter) active() bool {
	return look.roles[roleError] != nil
}

// paint is text in the role's colour. Text that is empty stays empty.
func (look painter) paint(kind role, text string) string {
	if text == "" {
		return text
	}
	return look.roles[kind].Styled(text)
}

// plain is text in the style of a ground theme, and as it is otherwise.
func (look painter) plain(text string) string {
	return look.text.Styled(text)
}

// line is a whole line in a role: the role's colour in the roles theme,
// the one style in a ground theme.
func (look painter) line(kind role, text string) string {
	if look.active() {
		return look.paint(kind, text)
	}
	return look.plain(text)
}

// verdictPattern finds a check's name and its verdict in a report line:
// a word, then ok, failed, not verified or not run, then the line's end, a
// comma, or the bracket a failure's reason is in.
var verdictPattern = regexp.MustCompile(
	`([a-z]+ )(ok|failed|not verified|not run)(,| \[|$)`)

// verdictRoles is the role each verdict word is painted in.
var verdictRoles = map[string]role{"ok": roleOk, "failed": roleFailed,
	"not verified": roleUnverified, "not run": roleNotRun}

// verdicts is a report line with each verdict in its role.
func (look painter) verdicts(line string) string {
	return verdictPattern.ReplaceAllStringFunc(line, func(found string) string {
		parts := verdictPattern.FindStringSubmatch(found)
		return parts[1] + look.paint(verdictRoles[parts[2]], parts[2]) +
			parts[3]
	})
}

// listing is the text of an ls in a view with each line that ends in a
// slash in the folder role, and each line that names a constructor of the
// view in the item role. Any other line is left as it is.
func (look painter) listing(shown view, text string) string {
	if !look.active() || text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	for at, line := range lines {
		lines[at] = look.listed(shown, line)
	}
	return strings.Join(lines, "\n")
}

// listed is one line of a listing in the role it names.
func (look painter) listed(shown view, line string) string {
	switch {
	case strings.HasSuffix(line, "/"):
		return look.paint(roleFolder, line)
	case len(shown.where(line)) > nothing:
		return look.paint(roleItem, line)
	}
	return line
}

// refused is a writer for what slash's own commands refuse: it writes
// what it is given in the error role, with the line's end outside it.
type refused struct {
	to   io.Writer
	look painter
}

// Write writes p in the error role.
func (writer refused) Write(p []byte) (int, error) {
	text := strings.TrimSuffix(string(p), "\n")
	tail := string(p[len(text):])
	_, err := io.WriteString(writer.to,
		writer.look.paint(roleError, text)+tail)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// refusalsTo is where slash's own commands write what they refuse. At the
// terminal's stderr, with the roles painted, it is a writer that paints the
// error role; anywhere else it is to itself, so a redirect gets no escape.
func (inside *shell) refusalsTo(to io.Writer) io.Writer {
	if file, isFile := to.(*os.File); isFile && file == os.Stderr &&
		inside.paint.active() {
		return refused{to: to, look: inside.paint}
	}
	return to
}

// onScreen is whether out is the shell's own output and the roles are
// painted: output that a pipe or a substitution takes is never painted.
func (inside *shell) onScreen(out io.Writer) bool {
	if !inside.paint.active() || out == nil || inside.out == nil {
		return false
	}
	kind := reflect.TypeOf(out)
	return kind == reflect.TypeOf(inside.out) && kind.Comparable() &&
		out == inside.out
}

// painterFor is the shell's painter for output that goes to out, and the
// painter that paints nothing for any other.
func (inside *shell) painterFor(out io.Writer) painter {
	if inside.onScreen(out) {
		return inside.paint
	}
	return painter{}
}

// sampleTexts are what `slash colours` shows in each role, in role order.
var sampleTexts = [roleCount]string{"taxa/vertebrates",
	"rc-v0.1.10", "2 behind 1 clean to merge", ">",
	"slash: 3 new remote branches; incoming lists them",
	"slash: will not go above the checkout root", "mammals/", "orca", "ok",
	"failed", "not verified", "not run"}

// sampleLine is one line of `slash colours`: the role, the key that
// paints it, and a sample in that role.
func (theme shellTheme) sampleLine(look painter, kind role,
	under ground) string {
	label := fmt.Sprintf(sampleFormat, kind, theme.keyName(kind, under))
	return look.plain(label + look.paint(kind, sampleTexts[kind]))
}

// sampleFormat sets a sample's role and key name in columns.
const sampleFormat = "%-13s%-15s"
