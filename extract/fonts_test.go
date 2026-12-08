package extract_test

import (
	"testing"

	"github.com/Salman-js/skrub-extracts/extract"
)

func TestParseFontFacesFromCSS(t *testing.T) {
	css := `
	@font-face {
	  font-family: "Inter";
	  font-weight: 400;
	  font-style: normal;
	  src: url("https://fonts.gstatic.com/s/inter/v1/x.woff2") format("woff2");
	}`
	faces := extract.ParseFontFacesFromCSS(css, "https://example.com/")
	if len(faces) != 1 {
		t.Fatalf("%#v", faces)
	}
	if faces[0].Family != "Inter" || faces[0].Weight != "400" {
		t.Fatalf("%#v", faces[0])
	}
}

func TestLookupFontsourceID(t *testing.T) {
	id, ok := extract.LookupFontsourceID("IBM Plex Sans")
	if !ok || id != "ibm-plex-sans" {
		t.Fatal(id, ok)
	}
	id, ok = extract.LookupFontsourceID("Inter Variable")
	if !ok || id != "inter" {
		t.Fatal(id, ok)
	}
}
