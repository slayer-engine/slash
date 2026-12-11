package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/slayer-engine/scrith/slayerconfig"
	"github.com/slayer-engine/slash/rash/contract"
	"github.com/slayer-engine/slash/rash/contract/bodyratio"
	"github.com/slayer-engine/slash/rash/contract/camerafilm"
	"github.com/slayer-engine/slash/rash/contract/humanpatch"
	"github.com/slayer-engine/slash/rash/setdoc"
	"github.com/slayer-engine/slayer/door/dispatch"
)

// editRoutes keeps each verified command for the lifetime of this
// interactive session. Each inference still uses the shared GPU lane.
type editRoutes struct {
	settings slayerconfig.Settings
	tools    loopTools
	replay   *answerer
	loaded   map[string]*answerer
}

// answer finds and verifies the checkpoint once per session and contract.
func (r *editRoutes) answer(agreement contract.Contract) (*answerer, error) {
	if r.replay != nil {
		return r.replay, nil
	}
	if source := r.loaded[agreement.Name()]; source != nil {
		return source, nil
	}
	source, err := configuredAnswerer(agreement, r.settings, r.tools)
	if err == nil {
		r.loaded[agreement.Name()] = source
	}
	return source, err
}

var errUnknownEdit = errors.New("rash: specify a film setting or an explicit human dimension for this checked edit")

// explicitDimension allows a numeric absolute request to reach the extraction model.
func explicitDimension(words string) bool {
	if strings.IndexFunc(words, unicode.IsDigit) < 0 || strings.ContainsAny(words, "?%") {
		return false
	}
	return !dispatch.Mentions(words, "what", "why", "unchanged figure", "do not change the figure", "instead of", "percent", "percentage", "double", "halve", "increase", "decrease", "broader", "narrower", "wider", "by", "if", "unless")
}

// An installation with the two distributed packs can fulfill an explicit
// hip or shoulder target through the absolute extractor. Relative edits
// require the separately configured stateful operator.
func (r *editRoutes) forTurn(agreement contract.Contract, words string) (contract.Contract, *answerer, error) {
	source, err := r.answer(agreement)
	if errors.Is(err, errNoCheckpoint) && agreement.Name() == bodyratio.Name && explicitDimension(words) {
		agreement = humanpatch.Editor{}
		source, err = r.answer(agreement)
	}
	return agreement, source, err
}

// requestContract selects a trained control family. A word such as
// "width" alone could refer to the film or the subject.
func requestContract(words string) (contract.Contract, error) {
	body := dispatch.Mentions(words, "hip", "hips", "shoulder", "shoulders", "eye", "eyes")
	absolute := dispatch.Mentions(words, "stature", "nasal", "nose", "chart", "charts", "areola", "areolar")
	film := dispatch.Mentions(words, "exposure", "rays", "pixel", "pixels", "frame width", "frame height", "frame dimensions", "field of view", "fov", "viewing angle", "film width", "film height", "resolution")
	if (body || absolute) && film {
		return nil, fmt.Errorf("rash: that names body and film controls; which change comes first?")
	}
	if film && dispatch.Mentions(words, "if", "otherwise", "unless", "depending on") {
		return nil, fmt.Errorf("rash: the film checkpoint missed conditional edits in testing; give the film adjustment directly")
	}
	if absolute && !explicitDimension(words) {
		return nil, fmt.Errorf("rash: give an absolute human dimension or ratio for this model")
	}
	switch {
	case film:
		return camerafilm.Editor{}, nil
	case absolute:
		return humanpatch.Editor{}, nil
	case body:
		return bodyratio.NewEditor(), nil
	}
	return nil, errUnknownEdit
}

// initial opens the first applicable contract available for this working set.
func (r *editRoutes) initial(document *setdoc.Document, words string) (contract.Contract, *answerer, error) {
	agreement := initialContract(document, words)
	selected, source, err := r.forTurn(agreement, words)
	if words != "" || !errors.Is(err, errNoCheckpoint) {
		return selected, source, err
	}
	for _, alternative := range []contract.Contract{humanpatch.Editor{}, camerafilm.Editor{}} {
		if alternative.Name() == agreement.Name() {
			continue
		}
		if _, cutErr := alternative.Cut(document); cutErr != nil {
			continue
		}
		candidate, altErr := r.answer(alternative)
		if altErr == nil {
			return alternative, candidate, nil
		}
		if !errors.Is(altErr, errNoCheckpoint) {
			return nil, nil, altErr
		}
	}
	return selected, source, err
}

// installedCheckpoints discovers the known local packs beside the active
// config. An explicit checkpoint list replaces discovery in its entirety.
func installedCheckpoints(settings slayerconfig.Settings) (slayerconfig.Settings, error) {
	if len(settings.RashCheckpoints) > 0 {
		return settings, nil
	}
	config, err := slayerconfig.Path()
	if err != nil {
		return settings, err
	}
	for _, name := range []string{camerafilm.Name, bodyratio.Name, humanpatch.Name} {
		path := filepath.Join(filepath.Dir(config), "models", name+".yaml")
		_, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return settings, err
		}
		settings.RashCheckpoints = append(settings.RashCheckpoints, slayerconfig.CheckpointPath{Path: path})
	}
	return settings, nil
}

// initialContract picks a starting contract from the one-shot request,
// or from the shape of the set when opening an interactive session.
func initialContract(document *setdoc.Document, words string) contract.Contract {
	if words != "" {
		if selected, err := requestContract(words); err == nil {
			return selected
		}
	}
	if _, err := bodyratio.NewEditor().Cut(document); err == nil {
		return bodyratio.NewEditor()
	}
	return camerafilm.Editor{}
}

// engineeringTopics maps explicit implementation questions to guides
// relative to the Slayer checkout root.
var engineeringTopics = []struct {
	docs      string
	questions []string
}{
	{
		docs: "doc/azazel.md",
		questions: []string{
			"how does slayer's render queue work",
			"how does the slayer render queue work",
			"how does the azazel render queue work",
			"how does slayer schedule render jobs",
			"where is the code for azazel",
			"how is slayer's render queue implemented",
			"explain how slayer's render queue works",
		},
	},
	{
		docs: "doc/renderer.md and PACKAGES.md",
		questions: []string{
			"which go package implements slayer's renderer",
			"which package implements slayer's renderer",
			"which go package implements the slayer renderer",
			"what go package implements slayer's renderer",
			"where is slayer's renderer implemented",
			"how does slayer's renderer work",
			"how does the slayer renderer work",
			"how is slayer's renderer implemented",
			"how does slayer render under the hood",
			"what is the architecture of slayer's renderer",
		},
	},
	{
		docs: "PACKAGES.md and doc/developing.md",
		questions: []string{
			"what is slayer's software architecture",
			"explain slayer's software architecture",
			"how is slayer's source organized",
			"where is slayer's source code",
			"where are slayer's package boundaries",
		},
	},
}

// engineeringQuestion redirects a leading question about Slayer itself.
// Later words can quote an engineering question as part of scene content.
func engineeringQuestion(words string) error {
	fields := strings.Fields(words)
	if len(fields) > 0 && strings.EqualFold(strings.TrimSuffix(fields[0], ","), "please") {
		fields = fields[1:]
	}
	for _, topic := range engineeringTopics {
		for _, question := range topic.questions {
			if leadsWithQuestion(fields, question) {
				return fmt.Errorf("rash: take this question to the engineering conversation. "+
					"Read %s from the Slayer checkout root", topic.docs)
			}
		}
	}
	return nil
}

// leadsWithQuestion matches only the opening words. An opening quote
// stays distinct from a person asking the question directly.
func leadsWithQuestion(fields []string, question string) bool {
	prefix := strings.Fields(question)
	return len(fields) >= len(prefix) && strings.EqualFold(fields[0], prefix[0]) &&
		dispatch.Mentions(strings.Join(fields[:len(prefix)], " "), question)
}
