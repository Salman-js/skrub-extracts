package extract_test

import (
	"testing"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/extract"
)

func el(partial skrubextracts.DomElementSnapshot) skrubextracts.DomElementSnapshot {
	out := skrubextracts.DomElementSnapshot{
		Box: skrubextracts.BoxRect{Width: 120, Height: 40}, Visible: true, Selector: partial.TagName,
		HTMLSnippet: "<" + partial.TagName + ">", Depth: 3, Styles: skrubextracts.StyleMap{},
	}
	out.ID = partial.ID
	out.TagName = partial.TagName
	if partial.Role != nil {
		out.Role = partial.Role
	}
	if partial.ClassName != nil {
		out.ClassName = partial.ClassName
	}
	if partial.Type != nil {
		out.Type = partial.Type
	}
	if partial.TextSample != nil {
		out.TextSample = partial.TextSample
	}
	if partial.Box.Width != 0 || partial.Box.Height != 0 {
		out.Box = partial.Box
	}
	if partial.Styles != nil {
		out.Styles = partial.Styles
	}
	return out
}

func TestDetectComponentKind(t *testing.T) {
	if k, ok := extract.DetectComponentKind(el(skrubextracts.DomElementSnapshot{ID: "h", TagName: "h1"})); !ok || k != skrubextracts.KindHeading {
		t.Fatal(k, ok)
	}
	if k, ok := extract.DetectComponentKind(el(skrubextracts.DomElementSnapshot{ID: "1", TagName: "button"})); !ok || k != skrubextracts.KindButton {
		t.Fatal(k, ok)
	}
	typ := "checkbox"
	if k, ok := extract.DetectComponentKind(el(skrubextracts.DomElementSnapshot{ID: "1", TagName: "input", Type: &typ})); !ok || k != skrubextracts.KindCheckbox {
		t.Fatal(k, ok)
	}
	cls := "btn primary"
	if k, ok := extract.DetectComponentKind(el(skrubextracts.DomElementSnapshot{ID: "1", TagName: "div", ClassName: &cls})); !ok || k != skrubextracts.KindButton {
		t.Fatal(k, ok)
	}
}

func TestExtractComponentsClusters(t *testing.T) {
	styles := skrubextracts.StyleMap{
		"color": "#ecfdf5", "backgroundColor": "#0f766e", "borderTopLeftRadius": "6px",
		"fontSize": "14px", "fontWeight": "600",
		"paddingTop": "10px", "paddingRight": "16px", "paddingBottom": "10px", "paddingLeft": "16px",
	}
	t1 := "Save"
	t2 := "Save"
	comps := extract.ExtractComponents(extract.ComponentDetectionInput{
		Elements: []skrubextracts.DomElementSnapshot{
			el(skrubextracts.DomElementSnapshot{ID: "el_0", TagName: "button", TextSample: &t1, Styles: styles}),
			el(skrubextracts.DomElementSnapshot{ID: "el_1", TagName: "button", TextSample: &t2, Styles: styles}),
		},
	})
	if len(comps) != 2 {
		t.Fatalf("len=%d", len(comps))
	}
	if comps[0].VariantOf != nil {
		t.Fatal("first should be canonical")
	}
	if comps[1].VariantOf == nil || *comps[1].VariantOf != "el_0" {
		t.Fatalf("second variantOf=%v", comps[1].VariantOf)
	}
	if comps[0].ContentHash == "" || comps[0].ContentHash[:4] != "cmp_" {
		t.Fatalf("contentHash %q", comps[0].ContentHash)
	}
}

func TestStyleVariantHashStable(t *testing.T) {
	a := extract.StyleVariantHash(skrubextracts.StyleMap{"color": " #ABC ", "fontSize": "14px"})
	b := extract.StyleVariantHash(skrubextracts.StyleMap{"color": "#abc", "fontSize": "14px"})
	if a != b {
		t.Fatalf("%s != %s", a, b)
	}
}
