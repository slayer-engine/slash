package main

import (
	"fmt"
	"math"
)

var sceneryForms = map[string]func(sceneryShape){
	"box": sceneryShape.block, "path": sceneryShape.block,
	"landform": sceneryShape.landform, "gabled-hall": sceneryShape.hall,
	"arbor": sceneryShape.arbor, "tank": sceneryShape.tank, "stack": sceneryShape.stack,
	"tree": sceneryShape.tree, "pier": sceneryShape.pier, "rock": sceneryShape.rock, "dome": sceneryShape.dome,
	"capsule": sceneryShape.silhouette, "spire": sceneryShape.silhouette,
}

// isScenerySilhouette identifies forms whose initial purpose is their outline.
func isScenerySilhouette(kind string) bool {
	return kind == "capsule" || kind == "spire"
}

// block lays out the main rectilinear mass and its façade details.
func (shape sceneryShape) block() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.box("", 0, 0, 0, w, d, h, shape.Color)
}

// roundCourse constructs an elliptical horizontal cross-section with the
// inline boxes native to set YAML. At distance the short chords read as a
// rounded silhouette, while the profile remains portable without a mesh.
func (shape sceneryShape) roundCourse(part string, z, w, d, h float64, material string) {
	const strips = 19
	strip := w / strips
	for i := range strips {
		mid := float64(2*i+1)/strips - 1
		x := mid * w / 2
		chord := d * math.Sqrt(1-mid*mid)
		shape.box(fmt.Sprintf("%s-%02d", part, i+1), x, 0, z, strip, chord, h, material)
	}
}

// landform builds the terrain shape as stacked contour courses.
func (shape sceneryShape) landform() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.roundCourse("shore", 0, w, d, h*.29, "sand")
	shape.roundCourse("bank", h*.29, w*.92, d*.92, h*.37, "soil")
	shape.roundCourse("top", h*.66, w*.83, d*.83, h*.34, shape.Color)
}

// tank builds the vessel and its base courses.
func (shape sceneryShape) tank() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.roundCourse("base", 0, w, d, h*.095, "slate")
	shape.roundCourse("shell", h*.095, w*.96, d*.96, h*.81, shape.Color)
	shape.roundCourse("rim", h*.905, w, d, h*.055, "steel")
	shape.roundCourse("lid", h*.96, w*.91, d*.91, h*.04, shape.Color)
}

// stack builds the tapered stack above its foot.
func (shape sceneryShape) stack() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.roundCourse("foot", 0, w, d, h*.11, "stone")
	shape.roundCourse("lower", h*.11, w*.78, d*.78, h*.47, shape.Color)
	shape.roundCourse("upper", h*.58, w*.65, d*.65, h*.36, shape.Color)
	shape.roundCourse("collar", h*.94, w*.77, d*.77, h*.049, "steel")
	shape.roundCourse("flue-shadow", h*.989, w*.58, d*.58, h*.011, "slate")
}

// dome builds a scaled curved cap above the dome’s base.
func (shape sceneryShape) dome() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	radius := min(w*.46, d*.46, h*.46)
	shape.roundCourse("drum", 0, w, d, h-radius, shape.Color)
	shape.sphere("cap", 0, 0, h-radius, radius, shape.Color)
	shape.roundCourse("cornice", h-radius-h*.065, w*1.01, d*1.01, h*.07, "slate")
}

// silhouette uses a common centre for the body, trim and fittings, so
// every course touches its neighbours and the exhibit stays a closed solid.
func (shape sceneryShape) silhouette() {
	const courses = 24
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	rise := h / courses
	shoulder := .68
	if shape.Kind == "spire" {
		shoulder = .58
	}
	for index := range courses {
		level := (float64(index) + .5) / courses
		scale := 1.0
		switch {
		case level < .19:
			scale = .70 + .30*math.Sin(level/.19*math.Pi/2)
		case level > shoulder:
			u := (level - shoulder) / (1 - shoulder)
			scale = math.Sqrt(1 - u*u)
			if shape.Kind == "spire" {
				scale = math.Pow(1-u, .72)
			}
		}
		color := shape.Color
		if shape.Accent != "" && (index == 3 || index == 14) {
			color = shape.Accent
		}
		shape.roundCourse(fmt.Sprintf("course-%02d", index+1), float64(index)*rise, w*scale, d*scale, rise, color)
	}
	if shape.Accent != "" {
		radius := min(w*.12, d*.12, h*.075)
		shape.sphere("south-inlay", 0, -d/2+radius*.63, h*.49, radius, "glass")
		shape.sphere("east-inlay", w/2-radius*.63, 0, h*.49, radius, "glass")
	}
}

// hall builds the walls and pitched roof of the hall.
func (shape sceneryShape) hall() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	eave := h * .69
	shape.box("wall", 0, 0, 0, w, d, eave, shape.Color)
	shape.box("stone-course", 0, 0, 0, w*1.012, d*1.012, h*.085, "stone")
	shape.box("eave", 0, 0, eave, w*1.075, d*1.10, h*.047, "slate")
	const risers = 12
	rise := (h - eave) / risers
	for row := range risers {
		width := w * (1.05 - .96*float64(row)/risers)
		shape.box(fmt.Sprintf("roof-%02d", row+1), 0, 0, eave+float64(row)*rise, width, d*1.05, rise, "slate")
	}
	shape.box("door-frame", 0, -d*.503, h*.075, w*.203, d*.035, h*.425, "ivory")
	shape.box("door", 0, -d*.526, h*.075, w*.159, d*.021, h*.365, "wood")
	for index, ratio := range []float64{-.39, -.235, .235, .39} {
		name := fmt.Sprintf("window-%d", index+1)
		shape.box(name+"-frame", w*ratio, -d*.506, h*.30, w*.104, d*.036, h*.22, "ivory")
		shape.box(name, w*ratio, -d*.53, h*.33, w*.077, d*.024, h*.16, "glass")
	}
	for index, ratio := range []float64{-.28, 0, .28} {
		name := fmt.Sprintf("side-light-%d", index+1)
		shape.box(name+"-frame", w*.507, d*ratio, h*.29, w*.034, d*.14, h*.24, "ivory")
		shape.box(name, w*.533, d*ratio, h*.32, w*.025, d*.105, h*.18, "glass")
	}
}

// arbor places the posts and overhead members of the arbor.
func (shape sceneryShape) arbor() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	post := min(w, d, h) * .078
	for i, edgeX := range []float64{-.435 * w, .435 * w} {
		for j, edgeY := range []float64{-.42 * d, .42 * d} {
			shape.box(fmt.Sprintf("post-%d-%d", i+1, j+1), edgeX, edgeY, 0, post, post, h*.918, shape.Color)
		}
		shape.box(fmt.Sprintf("header-%d", i+1), edgeX, 0, h*.885, post*1.22, d, h*.048, shape.Color)
	}
	for i, edgeY := range []float64{-.42 * d, .42 * d} {
		shape.box(fmt.Sprintf("crossbeam-%d", i+1), 0, edgeY, h*.902, w, post*1.23, h*.054, shape.Color)
	}
	for i := range 8 {
		x := w * (-.475 + .95*float64(i)/7)
		shape.box(fmt.Sprintf("slat-depth-%d", i+1), x, 0, h*.949, post*.51, d, h*.028, shape.Color)
	}
	for i := range 5 {
		y := d * (-.47 + .94*float64(i)/4)
		shape.box(fmt.Sprintf("slat-width-%d", i+1), 0, y, h*.975, w, post*.49, h*.025, shape.Color)
	}
}

// tree builds a simplified trunk and crown for massing.
func (shape sceneryShape) tree() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	r := min(w*.31, d*.31, h*.27)
	shape.box("trunk", 0, 0, 0, min(w*.105, r*.4), min(d*.105, r*.4), h-r, "wood")
	shape.sphere("canopy-high", 0, 0, h-r, r, shape.Color)
	shape.sphere("canopy-west", -r*.55, -r*.16, h-r*1.45, r*.85, shape.Color)
	shape.sphere("canopy-east", r*.61, r*.10, h-r*1.6, r*.85, shape.Color)
	shape.sphere("canopy-sun", r*.16, -r*.58, h-r*1.24, r*.82, "green-light")
}

// pier places the deck and its supporting members.
func (shape sceneryShape) pier() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.box("deck", 0, 0, h*.82, w, d, h*.18, shape.Color)
	bents := int(math.Round(d / 2.5))
	bents = min(max(bents, 3), 12)
	for i := range bents {
		y := d * (-.44 + .88*float64(i)/float64(bents-1))
		for j, x := range []float64{-.36 * w, .36 * w} {
			shape.box(fmt.Sprintf("pile-%d-%d", i+1, j+1), x, y, 0, w*.105, d*.033, h*.86, "wood")
		}
	}
}

// rock builds the rock silhouette and its ground scree.
func (shape sceneryShape) rock() {
	w, d, h := shape.Size[0], shape.Size[1], shape.Size[2]
	shape.roundCourse("scree", 0, w, d, h*.37, "stone")
	shape.roundCourse("face", h*.37, w*.78, d*.84, h*.41, shape.Color)
	shape.roundCourse("cap", h*.78, w*.50, d*.59, h*.22, shape.Color)
}
