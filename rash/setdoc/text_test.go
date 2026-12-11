package setdoc

import (
	"slices"
	"testing"
)

func TestWithTextKeepsOtherAuthoredBytes(t *testing.T) {
	for _, form := range []struct{ label, source, changed string }{
		{"plain", "gadget: {file: parts.yaml, component: assembled} # keep\n", "gadget: {file: parts.yaml, component: \"exploded\"} # keep\n"},
		{"quoted", "gadget:\n  file: parts.yaml\n  component: 'assembled' # keep\n", "gadget:\n  file: parts.yaml\n  component: \"exploded\" # keep\n"},
		{"implicit", "gadget: {file: parts.yaml} # keep\n", "gadget: {component: \"exploded\", file: parts.yaml} # keep\n"},
	} {
		t.Run(form.label, func(t *testing.T) {
			before, err := NewDocument("source.set.yaml", []byte(form.source))
			if err != nil {
				t.Fatal(err)
			}
			path, err := NewPath("gadget", "component")
			if err != nil {
				t.Fatal(err)
			}
			after, err := before.WithText(path, "exploded")
			if err != nil {
				t.Fatal(err)
			}
			changed, err := before.Changed(after)
			if err != nil || string(after.Bytes()) != form.changed || string(before.Bytes()) != form.source ||
				!slices.Equal(changed, []string{"gadget.component"}) {
				t.Fatalf("wrong edit %q, %v: %v", after.Bytes(), changed, err)
			}
		})
	}
}
