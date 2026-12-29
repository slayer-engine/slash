package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	yaml "gopkg.in/yaml.v3"
)

type gadgetSpecimen struct {
	ID    string `yaml:"name"`
	Title string `yaml:"title"`
	file  string
}

type gadgetSelection struct {
	chosen  gadgetSpecimen
	choices []gadgetSpecimen
	note    string
	claimed bool
}

// readGadgetInventory lists the native gadget profiles under propulsion in
// the assets, each checked against the name of its file.
func readGadgetInventory(assets fs.FS) ([]gadgetSpecimen, error) {
	entries, err := fs.ReadDir(assets, "propulsion")
	if err != nil {
		return nil, err
	}
	items := make([]gadgetSpecimen, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || path.Ext(entry.Name()) != ".yaml" {
			continue
		}
		file := path.Join("propulsion", entry.Name())
		raw, err := fs.ReadFile(assets, file)
		if err != nil {
			return nil, err
		}
		var metadata struct {
			Version        string `yaml:"version"`
			gadgetSpecimen `yaml:",inline"`
		}
		if err := yaml.Unmarshal(raw, &metadata); err != nil {
			return nil, fmt.Errorf("read gadget catalogue metadata %s: %w", file, err)
		}
		if metadata.Version != "gadget-assembly/v1" {
			continue
		}
		if metadata.ID+".yaml" != entry.Name() || metadata.Title == "" {
			return nil, fmt.Errorf("native gadget metadata does not identify %s", file)
		}
		metadata.file = file
		items = append(items, metadata.gadgetSpecimen)
	}
	return items, nil
}

var gadgetFamilyWords = map[string]string{
	"turbines": "turbine", "gas turbine": "turbine", "gas turbines": "turbine", "turbine engine": "turbine", "marine turbine": "turbine",
	"reciprocating engine": "reciprocating", "reciprocating engines": "reciprocating", "piston engine": "reciprocating", "piston engines": "reciprocating",
	"radial engine": "radial", "radial engines": "radial", "radial piston engine": "radial",
	"rotary engine": "rotary", "rotary engines": "rotary", "wankel": "rotary", "wankel engine": "rotary", "rotary combustion engine": "rotary",
	"nuclear power": "nuclear", "civil nuclear propulsion": "nuclear", "nuclear propulsion": "nuclear", "steam turbine": "nuclear",
	"rockets": "rocket", "rocket exhibits": "rocket", "rocket displays": "rocket", "other displays": "other",
}

var gadgetModelNames = map[string]string{
	"lm2500": "ge-lm2500", "lm500": "ge-lm500", "lm1600": "ge-lm1600", "ct7": "ge-ct7-9c3",
	"ge lm2500 g4": "ge-lm2500-plus-g4", "lm2500 g4": "ge-lm2500-plus-g4",
	"mazda 13b rew": "mazda-13b-power-unit", "mazda 20b rew": "mazda-20b-power-unit",
	"13b": "mazda-13b-power-unit", "20b": "mazda-20b-power-unit", "deltic": "napier-deltic",
	"l28e": "nissan-l28e", "l28et": "nissan-l28et", "ash 73tk": "shvetsov-ash-73tk-power-unit",
	"shvetsov radial": "shvetsov-ash-73tk-power-unit", "savannah": "ns-savannah",
}

// gadgetCatalogSelection resolves a catalogue request to a family or a specific model.
func gadgetCatalogSelection(words string) (gadgetSelection, error) {
	name := gadgetName(gadgetSubject(words))
	if id, requested := rotaryExhibit(words); requested {
		if id == "" {
			return gadgetSelection{claimed: true, note: "No packaged rotary exhibit matches that rotor count. Try 'list rotary engines' to see the two Mazda displays."}, nil
		}
		name = gadgetName(id)
	}
	switch name {
	case "gadget catalog", "gadget catalogue", "browse gadgets", "list gadget families", "list gadget specimens", "list engine specimens", "what gadgets can i open":
		return gadgetSelection{claimed: true, note: gadgetFamilyOverview()}, nil
	case "rotary motor", "electric motor", "electric rotary motor":
		return gadgetSelection{claimed: true, note: "The rotary engine specimens are Mazda Wankel combustion engines. This catalogue has no verified standalone electric motor. Try 'rotary engine' for those Mazda exhibits."}, nil
	case "radial motor":
		return gadgetSelection{claimed: true, note: "If you mean an aircraft piston engine, ask for 'radial engine'. This catalogue has no verified radial motor specimen."}, nil
	}
	family, listing := strings.CutPrefix(name, "list ")
	if canonical := gadgetFamilyWords[family]; canonical != "" {
		family = canonical
	}
	ids := gadgetFamilies[family]
	items, err := gadgetInventory.Specimens()
	if err != nil {
		return gadgetSelection{}, err
	}
	if name == "list all gadget specimens" || name == "list all engine specimens" {
		for _, family := range gadgetPrimaryFamilies {
			ids = append(ids, gadgetFamilies[family]...)
		}
		all, err := catalogueFamilyMembers(items, ids)
		if err != nil {
			return gadgetSelection{}, err
		}
		return gadgetSelection{claimed: true, choices: all,
			note: fmt.Sprintf("%d packaged native propulsion specimens. Use an exact ID to open one. For the gearbox, say 'planetary gearbox'.", len(all))}, nil
	}
	var matches []gadgetSpecimen
	if len(ids) != 0 {
		matches, err = catalogueFamilyMembers(items, ids)
		if err != nil {
			return gadgetSelection{}, err
		}
	} else {
		for _, item := range items {
			if matchesGadgetModel(item, name) {
				matches = append(matches, item)
			}
		}
	}
	switch len(matches) {
	case 0:
		return gadgetSelection{}, nil
	case 1:
		if !listing {
			return gadgetSelection{claimed: true, chosen: matches[0]}, nil
		}
	}
	note := "Choose one authored specimen. Reply with its name or exact ID."
	if label := gadgetFamilyLabels[family]; label != "" {
		note = fmt.Sprintf("%s (%d). %s", label, len(matches), note)
	}
	if family == "nuclear" {
		note = fmt.Sprintf("%d civil nuclear marine propulsion displays. Choose a name below or ask for 'San Onofre' for the land-based station exhibit.", len(matches))
	}
	return gadgetSelection{claimed: true, choices: matches, note: note}, nil
}

// gadgetFamilyOverview formats the catalogue’s supported gadget families.
func gadgetFamilyOverview() string {
	var out strings.Builder
	total := 0
	for _, family := range gadgetPrimaryFamilies {
		total += len(gadgetFamilies[family])
	}
	fmt.Fprintf(&out, "Gadget specimens (%d packaged propulsion profiles)\n", total)
	fmt.Fprintf(&out, "  %-46s '%s'\n", "Gearbox", "planetary gearbox")
	for _, family := range gadgetPrimaryFamilies {
		label := fmt.Sprintf("%s (%d)", gadgetFamilyLabels[family], len(gadgetFamilies[family]))
		fmt.Fprintf(&out, "  %-46s '%s'\n", label, gadgetFamilyCommands[family])
	}
	radial := fmt.Sprintf("%s (%d, included above)", gadgetFamilyLabels["radial"], len(gadgetFamilies["radial"]))
	fmt.Fprintf(&out, "  %-46s 'list radial engines'\n", radial)
	out.WriteString("Type 'list all gadget specimens' for every packaged ID.")
	return out.String()
}

var gadgetFamilyCommands = map[string]string{
	"turbine": "list turbines", "reciprocating": "list reciprocating engines", "rotary": "list rotary engines",
	"nuclear": "nuclear power", "rocket": "list rocket exhibits", "other": "list other displays",
}

// catalogueFamilyMembers returns the requested family members in the authored order.
func catalogueFamilyMembers(items []gadgetSpecimen, ids []string) ([]gadgetSpecimen, error) {
	byID := make(map[string]gadgetSpecimen, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	family := make([]gadgetSpecimen, 0, len(ids))
	for _, id := range ids {
		item, found := byID[id]
		if !found {
			return nil, fmt.Errorf("native gadget catalogue has no authored profile for %s", id)
		}
		family = append(family, item)
	}
	return family, nil
}

// matchesGadgetModel matches known model names and aliases to a catalogue item.
func matchesGadgetModel(item gadgetSpecimen, words string) bool {
	if gadgetModelNames[words] == item.ID || words == gadgetName(item.ID) || words == gadgetName(item.Title) {
		return true
	}
	short := item.ID
	for _, suffix := range []string{"-power-unit", "-display", "-exhibit"} {
		short = strings.TrimSuffix(short, suffix)
	}
	for _, suffix := range []string{" rotary engine", " radial engine", " engine", " turbine"} {
		words = strings.TrimSuffix(words, suffix)
	}
	return words != "" && (words == gadgetName(short) || gadgetModelNames[words] == item.ID)
}

// showGadgetSelection prints a catalogue selection with the supplied output and colour roles.
func showGadgetSelection(out io.Writer, look painter, choice gadgetSelection) {
	for index, line := range strings.Split(choice.note, "\n") {
		switch {
		case index == 0:
			first, more, separated := strings.Cut(line, ". ")
			message := look.rashHints(first, rolePlace)
			if separated {
				message += look.rashHints(". "+more, roleCount)
			}
			fmt.Fprintln(out, message)
		case strings.HasPrefix(line, "  "):
			fmt.Fprintln(out, look.rashHints(line, rolePlace))
		default:
			fmt.Fprintln(out, look.rashHints(line, roleCount))
		}
	}
	for _, item := range choice.choices {
		fmt.Fprintln(out, look.rashSpan(roleCount, "  ")+look.rashSpan(roleItem, item.Title)+
			look.rashSpan(roleCount, "  (")+look.rashSpan(roleMarker, item.ID)+look.rashSpan(roleCount, ")"))
	}
}

// gadgetCatalogueCommand works alongside the current-scene gadget commands.
func (loop *rashLoop) gadgetCatalogueCommand(ctx context.Context, line string) bool {
	choice, err := gadgetCatalogSelection(line)
	if err != nil {
		loop.rashMessage(roleError, err.Error())
		return true
	}
	planetary, _ := gadgetSketch(line)
	if choice.chosen.ID != "" || planetary {
		if loop.startSketch == nil {
			loop.rashMessage(roleStatus, "Open a new local sketch to load that authored specimen.")
			return true
		}
		return loop.startNewSketch(ctx, "new sketch "+line)
	}
	if choice.claimed {
		loop.showGadgetSelection(choice)
	}
	return choice.claimed
}

// showGadgetSelection shows the selected catalogue cards through the active shell.
func (loop *rashLoop) showGadgetSelection(choice gadgetSelection) {
	showGadgetSelection(loop.out, loop.paint, choice)
	loop.completionChoices = choice.choices
}
