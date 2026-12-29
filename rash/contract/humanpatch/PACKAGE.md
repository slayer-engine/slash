# rash/contract/humanpatch

The downloaded Qwen3.5-4B extractor proposes absolute adult human
constructor dimensions as a closed JSON object. `human-patch` version 1
checks the proposal and edits one native human recipe in a Slayer set.
`{}` is a declined edit.

`stature_m` is in metres. `shoulder_breadth_ratio`, `hip_breadth_ratio`
and `nasal_breadth_ratio` are factors against the reference dimensions.
`reference_chart_diameter_mm`, `left_reference_chart_diameter_mm` and
`right_reference_chart_diameter_mm` are canonical chart diameters in
millimetres.

The constructor stores chart radii in metres before stature scaling.
The editor divides each confirmed diameter by 2000 when it writes the
corresponding `human.chest` control. Anatomical sides map to the
constructor's `left` and `right` keys.

Read the actual native constructor, including its named defaults, and
provide fields with an existing, addressable parent mapping. A shared
chart value is eligible when both sides inherit its radius. Slash
refuses a proposal combining the shared value and either side.

When the shared value is writable and the current sides differ, `Cut`
reports null for the shared value. Each side's current diameter still
has its own value where its mapping is writable. Choices and bounds are
part of the schema and checked again by the editor.

Resolve rechecks the working set, applies permitted numeric changes
through setdoc and rereads the candidate through the editor's `Reader`.
An `Editor{}` reads with Slayer's own typed set reader,
`set.DefaultReader()`; a test gives it a `set/mocks.MockReader` to make the
reread refuse.

The caller receives the exact changed paths and the conserved YAML. A
refused proposal leaves its source and all other constructors alone.
Rash reports inferred meaning separately from these mechanical checks.

The breadth controls take their ranges from the constructor's own
proportions, by name, when the package loads. A name the constructor no
longer holds panics then, so a rename in manufactory stops slash at
start-up instead of giving a control whose range is 0 to 0.

The target guard checks literal requests with one named dimension and
number per clause. It accepts metric units for stature and chart diameter,
and factors for breadth. A changed field needs a matching literal request
and anatomical side. Use a separate sentence or clause for each dimension.
