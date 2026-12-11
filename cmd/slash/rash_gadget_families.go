package main

// gadgetPrimaryFamilies partitions the packaged propulsion profiles by the
// subject actually depicted. A rotary engine belongs to the Wankel family.
// An exterior-only or conceptual study can have its own display category.
var gadgetPrimaryFamilies = []string{"turbine", "reciprocating", "rotary", "nuclear", "rocket", "other"}

// gadgetFamilies lists verified native specimens. Keep civil/industrial
// turbine and road/rail piston exhibits first in their browsing order.
var gadgetFamilies = map[string][]string{
	"turbine": {
		"ge-genx-2b-display", "rolls-royce-trent-900-display",
		"ge-lm2500", "ge-lm2500-plus-g4", "ge-lm500", "ge-lm1600", "ge-ct7-9c3",
		"allison-t56", "double-mamba", "europrop-tp400-d6", "f110-power-unit",
		"f119-power-unit", "f135-power-unit", "garrett-t76", "ge-f404-display", "ge-j79-display",
		"ge-t64-sea-dragon-display", "ge-t700-401c-display", "j58-power-unit",
		"klimov-rd-33-display", "klimov-tv3-117vma-display", "kuznetsov-nk-12-power-unit",
		"pratt-whitney-t34-p3", "pwa-f100-eagle-display", "pwa-tf30-tomcat-display", "pwa-yf119-display",
		"pwc-pt6a-68", "pwc-pw127g", "rolls-royce-ae2100d2", "rolls-royce-ae2100d3",
		"rolls-royce-dart", "rolls-royce-mt30", "rolls-royce-tyne-mk22", "saturn-al-31f-display",
		"saturn-al-41f1-display", "soloviev-d30f6-display", "tumansky-r15b-300-display", "yj93-power-unit",
	},
	"reciprocating": {
		"nissan-l28e", "napier-deltic", "nissan-l28et", "nissan-vr30ddtt", "nissan-vr38dett-nismo",
		"toyota-1jz-fse", "toyota-1jz-ge", "toyota-1jz-gte", "toyota-2jz-fse", "toyota-2jz-ge", "toyota-2jz-gte",
		"rb26dett-power-unit", "sr20det-power-unit", "honda-k20c1-atom-display", "desmosedici-stradale-power-unit",
		"auto-union-type-c-v16-display", "fiat-s76-four-display", "mercedes-f3-power-display",
		"shadow-chevrolet-v8-display", "nhra-top-fuel-500", "packard-mavis-v12-display", "mercury-qc4-1100", "mercury-qc4-1550",
		"detroit-diesel-8v-71-power-unit", "caterpillar-c15-hemtt-display", "kamaz-740662-display",
		"mercedes-om934-display", "paccar-mx13-display", "scania-dc13-display", "tatra-t3c928-display",
		"merlin-v12-power-unit", "shvetsov-ash-73tk-power-unit",
	},
	"radial":  {"shvetsov-ash-73tk-power-unit"},
	"rotary":  {"mazda-13b-power-unit", "mazda-20b-power-unit"},
	"nuclear": {"ns-savannah", "mutsu", "otto-hahn", "arktika-ok900a", "arktika-ritm200", "lenin-ok150", "lenin-ok900", "sevmorput", "taymyr-klt40m"},
	"rocket":  {"xlr11-display", "xlr99-display"},
	"other":   {"dobrynin-vd-7-display", "williams-f107-exhibit", "xa102-power-unit"},
}

var gadgetFamilyLabels = map[string]string{
	"turbine": "Gas turbine displays", "reciprocating": "Reciprocating engine displays",
	"radial": "Radial piston studies", "rotary": "Rotary combustion engine displays",
	"nuclear": "Civil nuclear marine propulsion displays", "rocket": "Inert rocket casing exhibits",
	"other": "Other casing and concept displays",
}
