package capture

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/embed/js"
	"github.com/Salman-js/skrub-extracts/extract"
	"github.com/Salman-js/skrub-extracts/locale"
	"github.com/Salman-js/skrub-extracts/ssrf"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// ChildStyleKeys are key styles reported for descendants.
var ChildStyleKeys = []string{
	"color", "backgroundColor", "fontFamily", "fontSize", "fontWeight",
	"lineHeight", "letterSpacing", "textTransform", "borderTopLeftRadius",
	"paddingTop", "paddingRight", "paddingBottom", "paddingLeft",
	"gap", "display",
}

const inspectAttr = "data-skrub-inspect"

// InspectFailureKind classifies inspect errors.
type InspectFailureKind string

const (
	InspectNotFound   InspectFailureKind = "not_found"
	InspectSSRF       InspectFailureKind = "ssrf"
	InspectTimeout    InspectFailureKind = "timeout"
	InspectNavigation InspectFailureKind = "navigation"
	InspectInternal   InspectFailureKind = "internal"
)

// InspectError is a typed inspect failure.
type InspectError struct {
	Kind    InspectFailureKind
	Message string
}

func (e *InspectError) Error() string { return e.Message }

// InspectExpectation is capture-time facts used to verify a re-tagged element.
type InspectExpectation struct {
	TagName    *string
	ClassName  *string
	TextSample *string
	Box        *skrubextracts.BoxRect
}

// InspectOptions configures on-demand element inspection.
type InspectOptions struct {
	CaptureID    string
	URL          string
	Viewport     *skrubextracts.Size
	X, Y         *float64
	SkrubID      *string
	Selector     *string
	Expect       *InspectExpectation
	Browser      *rod.Browser
	SettleMs     int
	NavTimeoutMs int
	Deadline     time.Time
	SSRF         *ssrf.Options
}

// InspectResult is the measured component plus optional state screenshots.
type InspectResult struct {
	Component   skrubextracts.Component
	Screenshots map[skrubextracts.ComponentStateName][]byte
}

// InspectedElement is raw element facts before component assembly.
type InspectedElement struct {
	Snapshot       skrubextracts.DomElementSnapshot
	StableSelector string
	TaggedID       *string
	Children       []skrubextracts.ComponentChild
}

// InspectRequest is the untrusted request body shape.
type InspectRequest struct {
	Key      *string
	SkrubID  *string
	X, Y     *float64
	Viewport *skrubextracts.Size
	Expect   *InspectExpectation
}

// ParseInspectRequest validates untrusted request JSON.
func ParseInspectRequest(raw map[string]any) (InspectRequest, error) {
	var req InspectRequest
	if v, ok := raw["skrubId"].(string); ok && strings.TrimSpace(v) != "" {
		s := strings.TrimSpace(v)
		req.SkrubID = &s
	}
	if v, ok := raw["x"].(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		req.X = &v
	}
	if v, ok := raw["y"].(float64); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
		req.Y = &v
	}
	if req.SkrubID == nil && (req.X == nil || req.Y == nil) {
		return req, &InspectError{Kind: InspectNotFound, Message: "request needs skrubId or x/y"}
	}
	if key, ok := raw["key"].(string); ok && strings.TrimSpace(key) != "" {
		k := strings.TrimSpace(key)
		req.Key = &k
	}
	if vp, ok := raw["viewport"].(map[string]any); ok {
		vw, _ := vp["width"].(float64)
		vh, _ := vp["height"].(float64)
		if vw >= 320 && vh >= 320 && vw <= 3840 && vh <= 2400 {
			req.Viewport = &skrubextracts.Size{Width: int(math.Round(vw)), Height: int(math.Round(vh))}
		}
	}
	if ex, ok := raw["expect"].(map[string]any); ok {
		exp := &InspectExpectation{}
		if t, ok := ex["tagName"].(string); ok && strings.TrimSpace(t) != "" {
			s := strings.ToLower(strings.TrimSpace(t))
			exp.TagName = &s
		}
		if c, ok := ex["className"].(string); ok {
			exp.ClassName = &c
		}
		if t, ok := ex["textSample"].(string); ok {
			exp.TextSample = &t
		}
		if b, ok := ex["box"].(map[string]any); ok {
			x, _ := b["x"].(float64)
			y, _ := b["y"].(float64)
			w, _ := b["width"].(float64)
			h, _ := b["height"].(float64)
			exp.Box = &skrubextracts.BoxRect{X: x, Y: y, Width: w, Height: h}
		}
		req.Expect = exp
	}
	return req, nil
}

// ScrollTargetForPoint returns scroll offsets that center a document point.
func ScrollTargetForPoint(x, y float64, viewport skrubextracts.Size) (scrollX, scrollY float64) {
	return math.Max(0, math.Round(x-float64(viewport.Width)/2)),
		math.Max(0, math.Round(y-float64(viewport.Height)/2))
}

// DocumentToClient converts document coordinates to client coordinates.
func DocumentToClient(x, y, scrollX, scrollY float64) (clientX, clientY float64) {
	return x - scrollX, y - scrollY
}

func norm(v *string) string {
	if v == nil {
		return ""
	}
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(*v)), " "))
}

// ScoreCandidate returns confidence that el matches expect.
func ScoreCandidate(el skrubextracts.DomElementSnapshot, expect InspectExpectation) float64 {
	if expect.TagName != nil && !strings.EqualFold(el.TagName, *expect.TagName) {
		return 0
	}
	score := 1.0
	if expect.TextSample != nil && norm(el.TextSample) == norm(expect.TextSample) {
		score += 3
	}
	if expect.ClassName != nil && norm(el.ClassName) == norm(expect.ClassName) {
		score += 2
	}
	if expect.Box != nil {
		dx := math.Abs(el.Box.X - expect.Box.X)
		dy := math.Abs(el.Box.Y - expect.Box.Y)
		if dx <= 8 && dy <= 8 {
			score += 3
		} else if dx <= 60 && dy <= 240 {
			score += 1
		}
	}
	return score
}

// MatchTaggedElement chooses the re-tagged element for skrubId.
func MatchTaggedElement(elements []skrubextracts.DomElementSnapshot, skrubID string, expect *InspectExpectation) *skrubextracts.DomElementSnapshot {
	var nominal *skrubextracts.DomElementSnapshot
	for i := range elements {
		if elements[i].ID == skrubID {
			nominal = &elements[i]
			break
		}
	}
	if expect == nil || (expect.TagName == nil && expect.TextSample == nil && expect.ClassName == nil && expect.Box == nil) {
		return nominal
	}
	if nominal != nil && ScoreCandidate(*nominal, *expect) >= 3 {
		return nominal
	}
	var best *skrubextracts.DomElementSnapshot
	bestScore := 0.0
	for i := range elements {
		s := ScoreCandidate(elements[i], *expect)
		if s > bestScore {
			best = &elements[i]
			bestScore = s
		}
	}
	if best != nil && bestScore >= 4 {
		return best
	}
	return nil
}

// DiffStatesAgainstBaseline keeps only state styles that differ from baseline.
func DiffStatesAgainstBaseline(
	states map[skrubextracts.ComponentStateName]skrubextracts.StyleMap,
	baseline skrubextracts.StyleMap,
) map[skrubextracts.ComponentStateName]skrubextracts.StyleMap {
	out := map[skrubextracts.ComponentStateName]skrubextracts.StyleMap{}
	for name, styles := range states {
		if name == skrubextracts.StateDisabled {
			out[name] = styles
			continue
		}
		changed := skrubextracts.StyleMap{}
		for k, v := range styles {
			if baseline[k] != v {
				changed[k] = v
			}
		}
		if len(changed) > 0 {
			out[name] = changed
		}
	}
	return out
}

// ContentHashID returns a stable id for elements without data-skrub-id.
func ContentHashID(tagName, selector string, className, textSample *string, box skrubextracts.BoxRect) string {
	payload := strings.Join([]string{
		tagName, selector, norm(className), norm(textSample),
		fmt.Sprintf("%d", int(math.Round(box.X))),
		fmt.Sprintf("%d", int(math.Round(box.Y))),
		fmt.Sprintf("%d", int(math.Round(box.Width))),
		fmt.Sprintf("%d", int(math.Round(box.Height))),
	}, "|")
	sum := sha1.Sum([]byte(payload))
	return "ins_" + hex.EncodeToString(sum[:])[:12]
}

// AssembleComponent builds the API Component from measured facts.
func AssembleComponent(el InspectedElement, requestedID *string, stateStyles map[skrubextracts.ComponentStateName]skrubextracts.StyleMap) skrubextracts.Component {
	snap := el.Snapshot
	kind, ok := extract.DetectComponentKind(snap)
	if !ok {
		kind = skrubextracts.KindCustom
	}
	variantHash := extract.StyleVariantHash(snap.Styles)
	id := ""
	if requestedID != nil {
		id = *requestedID
	} else if el.TaggedID != nil {
		id = *el.TaggedID
	} else {
		id = ContentHashID(snap.TagName, el.StableSelector, snap.ClassName, snap.TextSample, snap.Box)
	}
	snippet := snap.HTMLSnippet
	if len(snippet) > 8000 {
		snippet = snippet[:8000]
	}
	sel := el.StableSelector
	return skrubextracts.Component{
		ID:          id,
		ContentHash: extract.ComponentContentHash(kind, snap.TagName, snap.ClassName, variantHash, snap.TextSample),
		Kind:        kind, Name: extract.DefaultName(kind, snap), TagName: strings.ToLower(snap.TagName),
		Selector: &sel, VariantOf: nil, States: extract.BuildStates(snap, stateStyles),
		Box: snap.Box, HTMLSnippet: snippet, ClassName: snap.ClassName, TextSample: snap.TextSample,
		Picked: true, Children: el.Children,
	}
}

// Element inspects a live page element (selector, skrub id, or document x/y).
func Element(ctx context.Context, opts InspectOptions) (*InspectResult, error) {
	viewport := defaultViewport
	if opts.Viewport != nil {
		viewport = *opts.Viewport
	}
	navTimeout := time.Duration(opts.NavTimeoutMs) * time.Millisecond
	if navTimeout == 0 {
		navTimeout = 30 * time.Second
	}

	safeURL, err := ssrf.AssertSafeURL(ctx, opts.URL, opts.SSRF)
	if err != nil {
		return nil, &InspectError{Kind: InspectSSRF, Message: err.Error()}
	}

	owns := opts.Browser == nil
	browser := opts.Browser
	if browser == nil {
		l := launcher.New().Headless(true).Set("disable-dev-shm-usage").Set("no-sandbox")
		if path, ok := launcher.LookPath(); ok {
			l = l.Bin(path)
		}
		u, lerr := l.Launch()
		if lerr != nil {
			return nil, &InspectError{Kind: InspectInternal, Message: lerr.Error()}
		}
		browser = rod.New().ControlURL(u)
		if cerr := browser.Connect(); cerr != nil {
			return nil, &InspectError{Kind: InspectInternal, Message: cerr.Error()}
		}
	}
	if owns {
		defer func() { _ = browser.Close() }()
	}

	page, err := browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return nil, &InspectError{Kind: InspectInternal, Message: err.Error()}
	}
	defer func() { _ = page.Close() }()
	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width: viewport.Width, Height: viewport.Height, DeviceScaleFactor: 1,
	})
	_ = proto.EmulationSetLocaleOverride{Locale: locale.CaptureLocale}.Call(page)

	if err := page.Timeout(navTimeout).Navigate(safeURL); err != nil {
		return nil, &InspectError{Kind: InspectNavigation, Message: err.Error()}
	}
	_ = page.Timeout(5 * time.Second).WaitLoad()
	extract.DismissConsentBanners(ctx, page, 2*time.Second)
	AwakenLazyContent(page)

	selector := ""
	if opts.Selector != nil && *opts.Selector != "" {
		selector = *opts.Selector
	} else if opts.SkrubID != nil && *opts.SkrubID != "" {
		selector = fmt.Sprintf(`[data-skrub-id="%s"]`, *opts.SkrubID)
	} else if opts.X != nil && opts.Y != nil {
		sx, sy := ScrollTargetForPoint(*opts.X, *opts.Y, viewport)
		res, _ := page.Eval(`(sx, sy) => { window.scrollTo(sx, sy); return {scrollX: window.scrollX, scrollY: window.scrollY}; }`, sx, sy)
		scrollX := res.Value.Get("scrollX").Num()
		scrollY := res.Value.Get("scrollY").Num()
		cx, cy := DocumentToClient(*opts.X, *opts.Y, scrollX, scrollY)
		ok, _ := page.Eval(`(cx, cy, attr) => {
			const hit = document.elementFromPoint(cx, cy);
			if (!hit || hit === document.documentElement || hit === document.body) return false;
			document.querySelectorAll('['+attr+']').forEach(n => n.removeAttribute(attr));
			hit.setAttribute(attr, '1');
			return true;
		}`, cx, cy, inspectAttr)
		if !ok.Value.Bool() {
			return nil, &InspectError{Kind: InspectNotFound, Message: "no element at point"}
		}
		selector = fmt.Sprintf(`[%s="1"]`, inspectAttr)
	} else {
		return nil, &InspectError{Kind: InspectNotFound, Message: "request needs skrubId, selector, or x/y"}
	}

	_, err = page.Eval(`() => { ` + js.ReadElement + `; window.__skrubReadElement = readElement; }`)
	if err != nil {
		return nil, &InspectError{Kind: InspectInternal, Message: err.Error()}
	}
	res, err := page.Eval(`(args) => window.__skrubReadElement(args)`, map[string]any{
		"sel": selector, "keys": skrubextracts.StyleKeys, "childKeys": ChildStyleKeys,
		"maxChildren": 12, "maxDepth": 3, "attr": inspectAttr,
	})
	if err != nil || res.Value.Nil() {
		return nil, &InspectError{Kind: InspectNotFound, Message: "element not found"}
	}
	raw, _ := json.Marshal(res.Value)
	var read struct {
		Snapshot       skrubextracts.DomElementSnapshot `json:"snapshot"`
		StableSelector string                           `json:"stableSelector"`
		TaggedID       *string                          `json:"taggedId"`
		Children       []skrubextracts.ComponentChild   `json:"children"`
	}
	if err := json.Unmarshal(raw, &read); err != nil {
		return nil, &InspectError{Kind: InspectInternal, Message: err.Error()}
	}
	inspected := InspectedElement{
		Snapshot: read.Snapshot, StableSelector: read.StableSelector,
		TaggedID: read.TaggedID, Children: read.Children,
	}
	comp := AssembleComponent(inspected, opts.SkrubID, nil)
	return &InspectResult{Component: comp, Screenshots: map[skrubextracts.ComponentStateName][]byte{}}, nil
}
