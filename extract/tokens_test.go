package extract_test

import (
	"testing"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/extract"
)

func TestCanonicalizeColor(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"rgb(15, 118, 110)", "#0f766e", true},
		{"#0f7", "#00ff77", true},
		{"transparent", "", false},
		{"rgba(0, 0, 0, 0)", "", false},
		{"rgb(15 118 110 / 50%)", "#0f766e80", true},
	}
	for _, tc := range cases {
		got, ok := extract.CanonicalizeColor(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("%q: got (%q,%v) want (%q,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSplitCSSList(t *testing.T) {
	got := extract.SplitCSSList(`0.18s, cubic-bezier(0.22, 1, 0.36, 1)`)
	if len(got) != 2 {
		t.Fatalf("len=%d %#v", len(got), got)
	}
}

func TestExtractTokens(t *testing.T) {
	buttonPrimary := skrubextracts.StyleMap{
		"color": "rgb(236, 253, 245)", "backgroundColor": "rgb(15, 118, 110)",
		"borderTopColor": "rgba(0, 0, 0, 0)", "borderTopWidth": "1px", "borderTopStyle": "solid",
		"borderTopLeftRadius": "6px", "borderTopRightRadius": "6px",
		"borderBottomRightRadius": "6px", "borderBottomLeftRadius": "6px",
		"boxShadow":  "rgba(15, 118, 110, 0.35) 0px 1px 0px 0px",
		"fontFamily": `"IBM Plex Sans", "Segoe UI", sans-serif`,
		"fontSize":   "14px", "fontWeight": "600", "lineHeight": "20px", "letterSpacing": "normal",
		"paddingTop": "10px", "paddingRight": "16px", "paddingBottom": "10px", "paddingLeft": "16px",
		"marginTop": "0px", "transitionDuration": "0.18s",
		"transitionTimingFunction": "cubic-bezier(0.22, 1, 0.36, 1)", "transitionDelay": "0s",
	}
	noBorderMedium := skrubextracts.StyleMap{
		"color": "rgb(28, 25, 23)", "backgroundColor": "rgb(255, 255, 255)",
		"borderTopWidth": "3px", "borderRightWidth": "3px", "borderBottomWidth": "3px", "borderLeftWidth": "3px",
		"borderTopStyle": "none", "borderRightStyle": "none", "borderBottomStyle": "none", "borderLeftStyle": "none",
		"outlineWidth": "3px", "outlineStyle": "none",
	}
	tokens := extract.ExtractTokens(extract.TokenExtractionInput{
		Styles:      []skrubextracts.StyleMap{buttonPrimary, noBorderMedium},
		Stylesheets: []string{`@media (min-width: 720px) { .x {} }`},
	})
	if len(tokens.Colors) == 0 {
		t.Fatal("expected colors")
	}
	foundTeal := false
	for _, c := range tokens.Colors {
		if c.Value == "#0f766e" {
			foundTeal = true
		}
	}
	if !foundTeal {
		t.Fatalf("missing #0f766e in %#v", tokens.Colors)
	}
	for _, b := range tokens.Borders {
		if b.Value == "3px" {
			t.Fatal("should not count medium border with style none")
		}
	}
	if len(tokens.Breakpoints) != 1 || tokens.Breakpoints[0].Value != "720px" {
		t.Fatalf("breakpoints %#v", tokens.Breakpoints)
	}
	if len(tokens.Fonts) == 0 || tokens.Fonts[0] != "IBM Plex Sans" {
		t.Fatalf("fonts %#v", tokens.Fonts)
	}
}

func TestIsBorderSideInvisible(t *testing.T) {
	if !extract.IsBorderSideInvisible("0px", "solid") {
		t.Fatal("0px should be invisible")
	}
	if !extract.IsBorderSideInvisible("1px", "none") {
		t.Fatal("none should be invisible")
	}
	if extract.IsBorderSideInvisible("1px", "solid") {
		t.Fatal("solid 1px should be visible")
	}
}
