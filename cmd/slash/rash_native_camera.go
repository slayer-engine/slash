package main

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/slayer-engine/scrith/maths"
	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/dispatch"
)

const authoredCameraInstruction = `Select one existing Slayer camera for the requested framing. The catalog contains native static camera positions and aim points as [east, north, up] in metres. Interpret spatial requests as a search for the best existing alternative. Use names, relative positions and directions as evidence. Compared with the current camera, a lower angle or dock height generally means a lower eye up coordinate. When the artist wants to keep an object or reflection in view, choose the closest evidenced framing and leave visual confirmation to the preview. If no authored camera fits, choose null. Return exactly {"camera":"authored-name"} or {"camera":null}. Do not return a pose, path, lens setting, explanation or new name.`

const (
	authoredCameraMaxOptions = 64
	authoredCameraMaxRequest = 2048
	authoredCameraMaxPrompt  = 16 << 10
	authoredCameraMaxReply   = 2048
	authoredCameraTime       = time.Minute
)

var authoredCameraOpening = regexp.MustCompile(
	`^(?:(?:please|(?:can|could|would) you) )*(?:bring|put|place|move|lower|raise|drop|lift|shift|tilt|aim|point|position|frame|reframe|show|shoot|take|get|change|adjust|switch|use|make|try)\b`,
)
var authoredCameraConstraint = regexp.MustCompile(
	` (?:and |while |but )?(?:keep(?:ing)?|preserve|retain|without changing|do not change|don't change|leave) `,
)
var authoredCameraAttribute = regexp.MustCompile(` (?:and|with) `)

// wantsAuthoredFraming recognizes a request to use an authored view without editing film settings.
func wantsAuthoredFraming(words string) bool {
	line := strings.ToLower(strings.Join(strings.Fields(words), " "))
	if suffix := authoredCameraConstraint.FindStringIndex(line); suffix != nil {
		line = line[:suffix[0]]
	}
	if !authoredCameraOpening.MatchString(line) || mentionsFilmControl(line) {
		return false
	}
	if suffix := authoredCameraAttribute.FindStringIndex(line); suffix != nil {
		line = line[:suffix[0]]
	}
	return dispatch.Mentions(line, "camera", "viewpoint", "framing", "camera angle") ||
		strings.HasPrefix(line, "reframe ") || strings.HasPrefix(line, "frame ") ||
		dispatch.Mentions(line, "lower angle", "higher angle", "ground level angle", "lower view", "higher view", "overhead view") ||
		(dispatch.Mentions(line, "shot") && dispatch.Mentions(line, "from", "closer", "lower", "higher", "overhead"))
}

// mentionsFilmControl finds language about the film and lens controls.
func mentionsFilmControl(line string) bool {
	return dispatch.Mentions(line, "field of view", "fov", "viewing angle", "exposure", "rays", "pixel", "pixels",
		"frame width", "frame height", "frame dimensions", "film width", "film height",
		"resolution", "lens", "focal length", "zoom", "shutter", "aperture")
}

// openAuthoredCameraSelector opens a session for selecting among the active scene’s authored cameras.
func openAuthoredCameraSelector(directory string, settings slayerconfig.Settings, out io.Writer) (rashSession, string, error) {
	settings, err := slayerconfig.ReadNative(settings)
	if err != nil {
		return rashSession{}, "", err
	}
	target, err := nativeLayoutTarget(settings)
	if err != nil {
		return rashSession{}, "", err
	}
	// The layout target is always a loopback standalone one, never a remote service.
	return rashSession{target: target, model: gameNativeModeller{base: newModeller(target), out: out}, readier: localReadier{directory: directory}, out: out},
		target.model, nil
}

// authoredCameraCommand dispatches explicit camera commands and inferred framing requests.
func (loop *rashLoop) authoredCameraCommand(ctx context.Context, words string) bool {
	line := strings.TrimSpace(words)
	lower := strings.ToLower(line)
	list := lower == "cameras" || lower == "list cameras" || lower == "camera"
	direct := strings.HasPrefix(lower, "camera ")
	if direct && mentionsFilmControl(lower) {
		names, _ := cameraNames(loop.session.Document().Bytes())
		direct = slices.Contains(names, cameraCommandName(line))
	}
	if !list && !direct && !wantsAuthoredFraming(line) {
		return false
	}
	if err := loop.handleAuthoredCamera(ctx, line, list, direct); err != nil {
		loop.rashMessage(roleError, safeRashText(err.Error(), false))
	}
	return true
}

// cameraCommandName extracts the quoted or unquoted camera name after the command.
func cameraCommandName(line string) string {
	return strings.Trim(strings.TrimSpace(line[len("camera "):]), `"'`)
}

// handleAuthoredCamera lists, selects or proposes a camera according to the parsed command.
func (loop *rashLoop) handleAuthoredCamera(ctx context.Context, line string, list, direct bool) error {
	if _, err := loop.session.Refresh(); err != nil {
		return err
	}
	source := loop.session.Document()
	// A working scene is one YAML mapping, so its camera names always read.
	names, _ := cameraNames(source.Bytes())
	if len(names) == 0 {
		return fmt.Errorf("this set has no authored cameras to select")
	}
	if list {
		loop.rashMessage(rolePlace, "Authored cameras")
		for index, name := range names {
			label := "  " + safeRashText(name, false)
			if index == 0 {
				label += " (current)"
			}
			loop.rashMessage(roleMarker, label)
		}
		return nil
	}
	if loop.pending != nil {
		return fmt.Errorf("type accept or discard on the current proposal before selecting a camera")
	}

	started := time.Now()
	checkpoint := "authored-camera"
	var name string
	if direct {
		name = cameraCommandName(line)
		if !slices.Contains(names, name) {
			return fmt.Errorf("no authored camera %q. Try cameras to list the available names", name)
		}
	} else {
		var err error
		name, checkpoint, err = loop.suggestAuthoredCamera(ctx, source, names, line)
		if err != nil {
			return err
		}
		if name == "" {
			loop.rashMessage(roleStatus, "No authored camera matched that framing. Type cameras to see available views.")
			return nil
		}
	}
	if names[0] == name {
		loop.rashMessage(roleStatus, "The current camera is "+safeRashText(name, false)+".")
		return nil
	}
	promoted, err := preferAuthoredCamera(source.Bytes(), name)
	if err != nil {
		return err
	}
	pending, candidate, err := loop.session.PrepareCameraSelection(source.Hash(), line, checkpoint,
		name, promoted, time.Since(started))
	if err != nil {
		return err
	}
	loop.pending = pending
	loop.rashMessage(roleStatus, "Proposed authored camera "+safeRashText(name, false)+".")
	loop.drawProposedView(ctx, candidate, "camera")
	fmt.Fprintln(loop.out, "Review the preview. Type accept to use this camera or discard to drop the proposal.")
	return nil
}

type authoredCameraOption struct {
	Name  string     `json:"name"`
	Eye   [3]float64 `json:"eye_enu_m"`
	Aimed [3]float64 `json:"aim_enu_m"`
}

// suggestAuthoredCamera asks the model to choose from the cameras available in the source.
func (loop *rashLoop) suggestAuthoredCamera(ctx context.Context, source *setdoc.Document, names []string, line string) (string, string, error) {
	if len(names) > authoredCameraMaxOptions || len(line) > authoredCameraMaxRequest {
		return "", "", fmt.Errorf("choose an exact camera with camera NAME for this request")
	}
	options, err := authoredCameraCatalog(source, names)
	if err != nil {
		return "", "", err
	}
	if len(options) == 0 {
		return "", "", nil
	}
	payload := struct {
		Request string                 `json:"request"`
		Current string                 `json:"current"`
		Cameras []authoredCameraOption `json:"cameras"`
	}{line, names[0], options}
	// The catalog holds finite numbers the reader range-checked, so Marshal cannot fail.
	prompt, _ := json.Marshal(payload)
	if len(prompt) > authoredCameraMaxPrompt {
		return "", "", fmt.Errorf("the camera catalog is too large for a local comparison. Use camera NAME to select directly")
	}
	if loop.localCamera == nil {
		return "", "", fmt.Errorf("natural camera selection needs the local model. Use cameras and camera NAME to select directly")
	}
	chat, model, err := loop.localCamera()
	if err != nil {
		return "", "", err
	}
	readiness, cancel := context.WithTimeout(ctx, authoredCameraTime)
	err = chat.ready(readiness)
	cancel()
	if err != nil {
		return "", "", err
	}
	reply, err := chat.model.Complete(ctx, authoredCameraInstruction, string(prompt))
	if err != nil {
		return "", "", err
	}
	name, err := readAuthoredCameraChoice(reply, options)
	return name, model, err
}

// Resolve static shots in the native reader locally. No source YAML,
// sidecar bytes, paths, titles or scenery metadata enter the model prompt.
func authoredCameraCatalog(source *setdoc.Document, names []string) ([]authoredCameraOption, error) {
	stage, err := setReader.Read(source.Name(), source.Bytes())
	if err != nil {
		return nil, err
	}
	where := func(string) (maths.Vec, bool) { return maths.Vec{}, false }
	asENU := func(point maths.Vec) [3]float64 { return [3]float64{point.X, -point.Z, point.Y} }
	var result []authoredCameraOption
	for _, name := range names {
		shot, err := stage.Shot(name, where)
		if err == nil {
			result = append(result, authoredCameraOption{name, asENU(shot.Eye().Origin), asENU(shot.Focus())})
		}
	}
	return result, nil
}

// readAuthoredCameraChoice validates that the model’s camera choice names a supplied option.
func readAuthoredCameraChoice(reply string, options []authoredCameraOption) (string, error) {
	var fields map[string]json.RawMessage
	if len(reply) > authoredCameraMaxReply ||
		jsonv2.Unmarshal([]byte(inlineEngineJSON(reply)), &fields) != nil || len(fields) != 1 || fields["camera"] == nil {
		return "", fmt.Errorf("the local model did not return one camera choice. Type cameras to choose an authored view")
	}
	raw := fields["camera"]
	if string(raw) == "null" {
		return "", nil
	}
	var name string
	if json.Unmarshal(raw, &name) != nil ||
		!slices.ContainsFunc(options, func(option authoredCameraOption) bool { return option.Name == name }) {
		return "", fmt.Errorf("the local model chose an unavailable camera. Type cameras to choose an authored view")
	}
	return name, nil
}
