package main

import (
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// TestAPlainPainterKeepsItsRolesAndIsNamedPlain
//
//	tests: painter.rashRoles, painter.rashThemeName
//	behaviour: a painter with no colour theme paints roles as plain text and is named plain
//	added: 2026-12-11
//	anti-test of: TestNamedRashThemesRetainGroundAndCalibratedAccents
func TestAPlainPainterKeepsItsRolesAndIsNamedPlain(t *testing.T) {
	// A roles function that always calibrates colours passes the positive
	// and paints here.
	look := painter{}.rashRoles()
	if got := look.rashSpan(roleMarker, "help"); got != "help" ||
		look.rashThemeName() != plainTheme {
		t.Errorf("%q, %q", got, look.rashThemeName())
	}
}

// TestTheRolesThemeIsNamedByItsDarkGround
//
//	tests: painter.rashThemeName
//	behaviour: the roles theme on a dark ground is named as CharmTone dark
//	added: 2026-12-11
func TestTheRolesThemeIsNamedByItsDarkGround(t *testing.T) {
	theme, err := namedTheme(rolesTheme)
	if err != nil {
		t.Fatal(err)
	}
	look := theme.painter(colorprofile.TrueColor, darkGround)
	if got := look.rashThemeName(); got != "roles (CharmTone dark)" {
		t.Errorf("got %q", got)
	}
}

// TestTheRolesThemeIsNamedByItsLightGround
//
//	tests: painter.rashThemeName
//	behaviour: the roles theme on a light ground is named as CharmTone light
//	added: 2026-12-11
//	anti-test of: TestTheRolesThemeIsNamedByItsDarkGround
func TestTheRolesThemeIsNamedByItsLightGround(t *testing.T) {
	// A namer that always says dark passes the positive and fails this.
	theme, err := namedTheme(rolesTheme)
	if err != nil {
		t.Fatal(err)
	}
	look := theme.painter(colorprofile.TrueColor, lightGround)
	if got := look.rashThemeName(); got != "roles (CharmTone light)" {
		t.Errorf("got %q", got)
	}
}

// TestOrdinaryDynamicTextIsPaintedUnchanged
//
//	tests: painter.rashSpan
//	behaviour: text with no terminal controls keeps its words when painted
//	added: 2026-12-11
//	anti-test of: TestRashSanitizesDynamicTextBeforeApplyingTheme
func TestOrdinaryDynamicTextIsPaintedUnchanged(t *testing.T) {
	// A sanitizer that strips everything passes the positive and loses
	// the words here.
	look := painter{}
	if got := look.rashSpan(roleItem, "Mazda MX-5"); got != "Mazda MX-5" {
		t.Errorf("got %q", got)
	}
}
