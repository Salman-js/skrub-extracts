package capture_test

import (
	"testing"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/capture"
)

func TestScrollAndDocumentToClient(t *testing.T) {
	sx, sy := capture.ScrollTargetForPoint(1000, 800, skrubextracts.Size{Width: 1280, Height: 800})
	if sx != 360 || sy != 400 {
		t.Fatalf("%v %v", sx, sy)
	}
	cx, cy := capture.DocumentToClient(1000, 800, sx, sy)
	if cx != 640 || cy != 400 {
		t.Fatalf("%v %v", cx, cy)
	}
}

func TestScoreAndMatch(t *testing.T) {
	tag := "button"
	text := "Save"
	cls := "btn"
	el := skrubextracts.DomElementSnapshot{
		ID: "el_0", TagName: "button", ClassName: &cls, TextSample: &text,
		Box: skrubextracts.BoxRect{X: 10, Y: 20, Width: 80, Height: 32},
	}
	expect := capture.InspectExpectation{TagName: &tag, TextSample: &text, ClassName: &cls, Box: &el.Box}
	if capture.ScoreCandidate(el, expect) < 5 {
		t.Fatal("expected high score")
	}
	matched := capture.MatchTaggedElement([]skrubextracts.DomElementSnapshot{el}, "el_0", &expect)
	if matched == nil || matched.ID != "el_0" {
		t.Fatal(matched)
	}
}

func TestParseInspectRequest(t *testing.T) {
	_, err := capture.ParseInspectRequest(map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	req, err := capture.ParseInspectRequest(map[string]any{"skrubId": "el_1", "x": 1.0, "y": 2.0})
	if err != nil || req.SkrubID == nil || *req.SkrubID != "el_1" {
		t.Fatal(req, err)
	}
}

func TestContentHashID(t *testing.T) {
	id := capture.ContentHashID("button", "button.primary", nil, nil, skrubextracts.BoxRect{X: 1, Y: 2, Width: 3, Height: 4})
	if len(id) < 5 || id[:4] != "ins_" {
		t.Fatal(id)
	}
}
