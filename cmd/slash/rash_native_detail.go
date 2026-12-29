package main

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/slayer-engine/manufactory/manufacture"
	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/set"
)

const nativeDetailCheckpoint = "native-representation"

var (
	detailPoliteness = regexp.MustCompile(`(?i)^(?:(?:please|(?:can|could|would) you) )+`)
	detailFor        = regexp.MustCompile(`(?i)^(?:use|try) (?:the )?(.+?)(?: detail| representation)? (?:for|on) (.+)$`)
	detailTo         = regexp.MustCompile(`(?i)^(?:set|change|switch) (?:the )?(?:(?:detail|representation) (?:of|for|on) )?(.+?) to (.+?)(?: detail| representation)?$`)
	detailRelative   = regexp.MustCompile(`(?i)^(?:give|show|make) (.+?) (more|less|finer|coarser) (?:detail|detailed)$`)
	detailAdjust     = regexp.MustCompile(`(?i)^(increase|decrease|raise|lower) (?:the )?detail (?:of|for|on) (.+)$`)
)

type nativeDetailRequest struct {
	target string
	level  string
	step   int
}

// cameraInstruction normalizes spacing and drops sentence punctuation for view edits.
func cameraInstruction(words string) string {
	clean := strings.TrimRight(strings.TrimSpace(words), ".!?")
	return strings.Join(strings.Fields(clean), " ")
}

// parseNativeDetail recognizes absolute or relative detail commands and their target.
func parseNativeDetail(line string) (nativeDetailRequest, bool) {
	line = cameraInstruction(line)
	line = detailPoliteness.ReplaceAllString(line, "")
	switch {
	case detailRelative.MatchString(line):
		parts := detailRelative.FindStringSubmatch(line)
		return nativeDetailRequest{target: parts[1], step: detailStep(parts[2])}, true
	case detailAdjust.MatchString(line):
		parts := detailAdjust.FindStringSubmatch(line)
		return nativeDetailRequest{target: parts[2], step: detailStep(parts[1])}, true
	case detailFor.MatchString(line):
		parts := detailFor.FindStringSubmatch(line)
		return explicitDetail(parts[2], parts[1], line)
	case detailTo.MatchString(line):
		parts := detailTo.FindStringSubmatch(line)
		return explicitDetail(parts[1], parts[2], line)
	default:
		return nativeDetailRequest{}, false
	}
}

// detailStep maps a comparative request to one coarser or finer detail step.
func detailStep(word string) int {
	switch strings.ToLower(word) {
	case "less", "coarser", "decrease", "lower":
		return -1
	default:
		return 1
	}
}

// explicitDetail recognizes an absolute detail level for the named target.
func explicitDetail(target, level, line string) (nativeDetailRequest, bool) {
	level, line = strings.ToLower(level), strings.ToLower(line)
	switch level {
	case "more", "less":
		if strings.Contains(line, " detail ") || strings.HasSuffix(line, " detail") {
			return nativeDetailRequest{target: target, step: detailStep(level)}, true
		}
	}
	return nativeDetailRequest{target: target, level: level},
		slices.Contains(manufacture.Complexities(), level) ||
			strings.Contains(line, " detail ") || strings.HasSuffix(line, " detail") ||
			strings.Contains(line, " representation ") || strings.HasSuffix(line, " representation")
}

type nativeDetailSubject struct {
	name, branch, current string
	labels, rungs         []string
	position              *maths.Vec
}

// nativeDetailCommand dispatches a detail request and reports whether it consumed the input.
func (loop *rashLoop) nativeDetailCommand(ctx context.Context, words string) bool {
	ask, handled := parseNativeDetail(words)
	if !handled {
		return false
	}
	if err := loop.proposeNativeDetail(ctx, words, ask); err != nil {
		loop.rashMessage(roleError, err.Error())
	}
	return true
}

// proposeNativeDetail checks the requested detail edit before adding it to session history.
func (loop *rashLoop) proposeNativeDetail(ctx context.Context, words string, ask nativeDetailRequest) error {
	if loop.pending != nil {
		return fmt.Errorf("type accept or discard on the current proposal before changing detail")
	}
	started := time.Now()
	if _, err := loop.session.Refresh(); err != nil {
		return err
	}
	source := loop.session.Document()
	scene, err := setReader.Read(source.Name(), source.Bytes())
	if err != nil {
		return err
	}
	candidate, changes, err := editNativeDetail(source, scene, ask)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		note := "The matching subjects already have the requested detail."
		if ask.step > 0 {
			note = "The matching subjects already use their finest native detail."
		} else if ask.step < 0 {
			note = "The matching subjects already use their coarsest native detail."
		}
		loop.rashMessage(roleStatus, note)
		return nil
	}
	pending, err := loop.session.PrepareRevision(source.Hash(), words, nativeDetailCheckpoint, candidate.Bytes(), time.Since(started))
	if err != nil {
		return err
	}
	loop.pending = pending
	loop.rashMessage(roleStatus, "Checked native detail proposal")
	for _, change := range changes {
		loop.rashMessage(roleMarker, "  "+change)
	}
	loop.drawProposedView(ctx, candidate, "native-detail")
	fmt.Fprintln(loop.out, "Type accept to use this detail or discard to drop the proposal.")
	return nil
}

// editNativeDetail applies allowed representation changes to the selected scene subjects.
func editNativeDetail(source *setdoc.Document, scene set.Set, ask nativeDetailRequest) (*setdoc.Document, []string, error) {
	if ask.step == 0 && !slices.Contains(manufacture.Complexities(), ask.level) {
		return nil, nil, fmt.Errorf("choose a native detail level from %s", strings.Join(manufacture.Complexities(), ", "))
	}
	selected, err := selectDetailSubjects(scene, detailSubjects(scene), ask.target)
	if err != nil {
		return nil, nil, err
	}
	candidate := source
	var changes []string
	for _, subject := range selected {
		level, err := subject.requestedLevel(ask)
		if err != nil {
			return nil, nil, err
		}
		if level == subject.current {
			continue
		}
		path, err := setdoc.NewPath("scene", "set", subject.branch, subject.name, "complexity")
		if err != nil {
			return nil, nil, err
		}
		candidate, err = candidate.WithText(path, level)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, fmt.Sprintf("%s  %s → %s", subject.name, subject.current, level))
	}
	return candidate, changes, nil
}

// requestedLevel resolves a requested level or adjacent step against the subject’s allowed levels.
func (subject nativeDetailSubject) requestedLevel(ask nativeDetailRequest) (string, error) {
	if ask.step == 0 && ask.level == subject.current {
		return subject.current, nil
	}
	if ask.step != 0 {
		if len(subject.rungs) == 1 {
			return "", fmt.Errorf("%q offers only %s native detail", subject.name, subject.rungs[0])
		}
		if at := slices.Index(subject.rungs, subject.current); at >= 0 {
			return subject.rungs[max(0, min(len(subject.rungs)-1, at+ask.step))], nil
		}
		return "", fmt.Errorf("%q uses %s. Choose one of its fixed detail levels: %s", subject.name,
			subject.current, strings.Join(subject.rungs, ", "))
	}
	if !slices.Contains(subject.rungs, ask.level) {
		return "", fmt.Errorf("%q offers these native detail levels: %s", subject.name, strings.Join(subject.rungs, ", "))
	}
	return ask.level, nil
}

// detailSubjects uses checked recipes and their actual constructor capabilities.
// Imported meshes and scenery shapes have no placement detail rung here.
func detailSubjects(scene set.Set) []nativeDetailSubject {
	var found []nativeDetailSubject
	appendSubject := func(branch, name, kind, recipeName, level string, position *maths.Vec) {
		labels := []string{kind, recipeName}
		var construction *manufacture.Kind
		if recipe, ok := scene.Recipe(recipeName); ok {
			construction, _ = recipe.Construction()
			labels = append(labels, recipe.PlantFamily(), recipe.PlantSpecies(), recipe.AnimalFamily(), recipe.AnimalSpecies(), recipe.AlgaSpecies())
			if recipe.IsPlant() {
				labels = append(labels, "plant")
			}
			if recipe.IsAnimal() {
				labels = append(labels, "animal")
			}
		} else if row, err := manufacture.KindNamed(kind); err == nil {
			construction = &row
		}
		if construction == nil {
			return
		}
		if family, _, _ := manufacture.LadderOf(*construction); family == "trees" {
			labels = append(labels, "tree", "conifer", "plant")
		}
		found = append(found, nativeDetailSubject{name: name, branch: branch, current: level,
			labels: labels, rungs: manufacture.RungsOf(*construction), position: position})
	}
	for _, thing := range scene.Things() {
		var where *maths.Vec
		if at, ok := thing.Position(); ok && thing.Body() == "" {
			point := maths.V(at.East(), at.Up(), -at.North())
			where = &point
		}
		appendSubject("things", thing.Name(), thing.Kind(), thing.Recipe(), thing.Complexity(), where)
	}
	for _, stand := range scene.Stands() {
		appendSubject("stands", stand.Name(), stand.Kind(), stand.Recipe(), stand.Complexity(), nil)
	}
	return found
}

// selectDetailSubjects resolves a detail target through exact, group and spatial matches.
func selectDetailSubjects(scene set.Set, subjects []nativeDetailSubject, target string) ([]nativeDetailSubject, error) {
	actual := strings.Trim(target, `"'`)
	if article, name, found := strings.Cut(actual, " "); found && strings.EqualFold(article, "the") {
		actual = strings.Trim(name, `"'`)
	}
	var exact []nativeDetailSubject
	for _, subject := range subjects {
		if subject.name == actual {
			exact = append(exact, subject)
		}
	}
	if len(exact) != 0 {
		return detailRequireOne(exact, actual)
	}
	target = strings.TrimPrefix(detailLabel(target), "the ")
	if matches := detailExactNames(subjects, target); len(matches) != 0 {
		return detailRequireOne(matches, target)
	}
	mode, noun, space := strings.Cut(target, " ")
	switch mode {
	case "nearest", "closest", "farthest", "furthest", "foreground", "background":
		if space {
			return spatialDetailSubjects(scene, subjects, noun, mode)
		}
	}
	matches, plural := detailMatches(subjects, target)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no native subject matches %q%s", target, detailChoices(subjects))
	}
	if plural {
		return matches, nil
	}
	return detailRequireOne(matches, target)
}

// detailLabel normalizes a placement label for matching.
func detailLabel(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), " ")
}

// detailExactNames collects subjects whose names match the requested normalized name.
func detailExactNames(subjects []nativeDetailSubject, target string) []nativeDetailSubject {
	var matches []nativeDetailSubject
	for _, subject := range subjects {
		if detailLabel(subject.name) == target {
			matches = append(matches, subject)
		}
	}
	return matches
}

// detailMatches finds candidates and indicates whether the request targets them all.
func detailMatches(subjects []nativeDetailSubject, target string) ([]nativeDetailSubject, bool) {
	target, all := strings.CutPrefix(target, "all ")
	var matches []nativeDetailSubject
	plural := all
	for _, row := range subjects {
		for _, label := range append(slices.Clone(row.labels), row.name) {
			label = detailLabel(label)
			if label == "" {
				continue
			}
			many := target == label+"s" || target == label+"es"
			if many || target == label {
				matches = append(matches, row)
				plural = plural || many
				break
			}
		}
	}
	return matches, plural
}

// detailRequireOne refuses an absent or ambiguous single-placement target.
func detailRequireOne(matches []nativeDetailSubject, target string) ([]nativeDetailSubject, error) {
	if len(matches) == 1 {
		return matches, nil
	}
	return nil, fmt.Errorf("%q matches several native subjects%s", target, detailChoices(matches))
}

// detailChoices formats a bounded list of possible placement names.
func detailChoices(subjects []nativeDetailSubject) string {
	var names []string
	for _, subject := range subjects[:min(len(subjects), 8)] {
		names = append(names, subject.name)
	}
	if len(names) == 0 {
		return ". Imported meshes have no native placement detail"
	}
	return ". Try an exact name such as " + strings.Join(names, ", ")
}

type viewedDetailSubject struct {
	row             nativeDetailSubject
	depth, distance float64
}

// spatialDetailSubjects ranks candidate subjects by camera depth for spatial requests.
func spatialDetailSubjects(scene set.Set, subjects []nativeDetailSubject, noun, mode string) ([]nativeDetailSubject, error) {
	matches, _ := detailMatches(subjects, noun)
	if len(matches) == 0 {
		return nil, fmt.Errorf("no native subject matches %q%s", noun, detailChoices(subjects))
	}
	cameras := scene.Cameras()
	if len(cameras) == 0 {
		return nil, fmt.Errorf("choose exact subject names%s", detailChoices(matches))
	}
	shot, err := scene.Shot(cameras[0], func(name string) (maths.Vec, bool) {
		for _, row := range subjects {
			if row.name == name && row.position != nil {
				return *row.position, true
			}
		}
		return maths.Vec{}, false
	})
	if err != nil {
		return nil, fmt.Errorf("the current camera does not have a static view%s", detailChoices(matches))
	}
	var viewed []viewedDetailSubject
	for _, row := range matches {
		if row.position == nil {
			return nil, fmt.Errorf("the camera-relative position of %q is unresolved%s", row.name, detailChoices(matches))
		}
		eye := shot.Eye()
		if depth := -eye.In(*row.position).Z; depth > 0 {
			viewed = append(viewed, viewedDetailSubject{row, depth, row.position.Sub(eye.Origin).Len()})
		}
	}
	if len(viewed) == 0 {
		return nil, fmt.Errorf("none of the matching positions are in front of camera %q%s", shot.Name(), detailChoices(matches))
	}
	if mode == "foreground" || mode == "background" {
		return detailDepthGroup(viewed, matches, mode)
	}
	slices.SortFunc(viewed, func(a, b viewedDetailSubject) int {
		return detailRank(a.distance, b.distance, mode == "farthest" || mode == "furthest")
	})
	if len(viewed) > 1 && nearlySameDetailDepth(viewed[0].distance, viewed[1].distance) {
		return nil, fmt.Errorf("several subjects are equally %s to camera %q%s", mode, shot.Name(), detailChoices(matches))
	}
	return []nativeDetailSubject{viewed[0].row}, nil
}

// detailRank orders depths in the requested direction.
func detailRank(a, b float64, reverse bool) int {
	if reverse {
		a, b = b, a
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// nearlySameDetailDepth groups depths within a small relative tolerance.
func nearlySameDetailDepth(a, b float64) bool {
	return math.Abs(a-b) <= 1e-6*max(1, a, b)
}

// Split only on an evidenced gap. An evenly distributed group has no
// particular natural foreground/background boundary.
func detailDepthGroup(viewed []viewedDetailSubject, matches []nativeDetailSubject, mode string) ([]nativeDetailSubject, error) {
	slices.SortFunc(viewed, func(a, b viewedDetailSubject) int { return detailRank(a.depth, b.depth, false) })
	var largest, next float64
	cut := 0
	for i := 1; i < len(viewed); i++ {
		gap := viewed[i].depth - viewed[i-1].depth
		if gap > largest {
			largest, next, cut = gap, largest, i
		} else {
			next = max(next, gap)
		}
	}
	if cut == 0 || nearlySameDetailDepth(viewed[cut-1].depth, viewed[cut].depth) || largest < 1.5*next {
		return nil, fmt.Errorf("the current camera gives no clear %s group%s", mode, detailChoices(matches))
	}
	if mode == "background" {
		viewed = viewed[cut:]
	} else {
		viewed = viewed[:cut]
	}
	group := make([]nativeDetailSubject, 0, len(viewed))
	for _, row := range viewed {
		group = append(group, row.row)
	}
	return group, nil
}
