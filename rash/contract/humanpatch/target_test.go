package humanpatch

import "testing"

func TestLiteralTargetsConfirmCompoundDimensionsAndAnatomicalSides(t *testing.T) {
	doc, editor := source(t, humanFixture), Editor{}
	cases := []struct {
		words, wire string
		refused     bool
	}{
		{"For the nose, the breadth multiplier is 1.09. Use 1.54 m from sole to crown.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, false},
		{"Set the adult stature to 154 centimetres and nasal breadth to 1.09.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, false},
		{"Set the left chart diameter to 4.3 cm.", `{"left_reference_chart_diameter_mm":43}`, false},
		{"Set the left chart diameter to 43 mm.", `{"right_reference_chart_diameter_mm":43}`, true},
		{"Set the nose breadth to 1.09.", `{"nasal_breadth_ratio":1.08}`, true},
		{"Set the nose breadth to 1.09.", `{"nasal_breadth_ratio":1.09,"stature_m":1.54}`, true},
		{"Set the nose breadth to 1.09 and stature to 1.54 m.", `{"nasal_breadth_ratio":1.09}`, true},
		{"Is the stature 1.54 m?", `{"stature_m":1.54}`, true},
		{"Set the stature to 1.54.", `{"stature_m":1.54}`, true},
		{"Use stature 1.54 m or 1.56 m.", `{"stature_m":1.54}`, true},
		{"Use shoulder depth 1.05.", `{"shoulder_breadth_ratio":1.05}`, true},
		{"Use nasal breadth 1.09%.", `{"nasal_breadth_ratio":1.09}`, true},
	}
	for _, one := range cases {
		action, err := editor.Parse([]byte(one.wire), nil)
		if err != nil {
			t.Fatal(err)
		}
		after, _, err := editor.Resolve(doc, action)
		if err != nil {
			t.Fatal(err)
		}
		if err := editor.CheckTarget(one.words, doc, after); (err != nil) != one.refused {
			t.Errorf("%q with %s, refused %t, got %v", one.words, one.wire, one.refused, err)
		}
	}
}
