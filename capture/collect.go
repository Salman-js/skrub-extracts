package capture

import (
	"encoding/json"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/embed/js"
	"github.com/go-rod/rod"
)

const (
	maxElements     = 1500
	maxPreviewHTML  = 6000
	maxPreviewDepth = 5
	maxRichPreviews = 80
	maxElementShots = 8
)

// PreviewStyleKeys is the lean style set for descendant preview HTML.
var PreviewStyleKeys = []string{
	"color", "backgroundColor", "backgroundImage",
	"borderTopColor", "borderRightColor", "borderBottomColor", "borderLeftColor",
	"borderTopWidth", "borderRightWidth", "borderBottomWidth", "borderLeftWidth",
	"borderTopStyle", "borderRightStyle", "borderBottomStyle", "borderLeftStyle",
	"borderTopLeftRadius", "borderTopRightRadius", "borderBottomRightRadius", "borderBottomLeftRadius",
	"boxShadow", "fontFamily", "fontSize", "fontWeight", "fontStyle", "lineHeight", "letterSpacing",
	"textTransform", "textDecorationLine",
	"paddingTop", "paddingRight", "paddingBottom", "paddingLeft",
	"gap", "opacity", "display", "width", "height", "minWidth", "minHeight", "maxWidth",
	"boxSizing", "whiteSpace", "textAlign", "flexDirection", "justifyContent", "alignItems",
	"flexGrow", "flexShrink", "overflow", "visibility",
}

// CollectedPageData is the structured result of the in-page collector.
type CollectedPageData struct {
	Title                    string                             `json:"title"`
	VisibleText              string                             `json:"visibleText"`
	BodyHTML                 string                             `json:"bodyHtml"`
	PasswordFieldsInViewport int                                `json:"passwordFieldsInViewport"`
	InteractiveInViewport    int                                `json:"interactiveInViewport"`
	IframeMarkers            []string                           `json:"iframeMarkers"`
	Stylesheets              []string                           `json:"stylesheets"`
	Elements                 []skrubextracts.DomElementSnapshot `json:"elements"`
	PageSize                 skrubextracts.Size                 `json:"pageSize"`
	FontMeta                 FontMeta                           `json:"fontMeta"`
}

// FontMeta is font-related data collected in-page.
type FontMeta struct {
	StylesheetURLs []string            `json:"stylesheetUrls"`
	UsedFamilies   []string            `json:"usedFamilies"`
	DocumentFonts  []DocumentFontEntry `json:"documentFonts"`
}

// DocumentFontEntry mirrors document.fonts.
type DocumentFontEntry struct {
	Family string `json:"family"`
	Weight string `json:"weight"`
	Style  string `json:"style"`
	Status string `json:"status"`
}

// CollectPageData runs the embedded in-page collector.
func CollectPageData(page *rod.Page) (*CollectedPageData, error) {
	args := map[string]any{
		"keys":            skrubextracts.StyleKeys,
		"previewKeys":     PreviewStyleKeys,
		"maxElements":     maxElements,
		"maxPreviewHtml":  maxPreviewHTML,
		"maxPreviewDepth": maxPreviewDepth,
		"maxRichPreviews": maxRichPreviews,
	}
	// Inject function, then invoke.
	_, err := page.Eval(`() => { ` + js.CollectPage + `; window.__skrubCollectPageData = collectPageData; }`)
	if err != nil {
		return nil, err
	}
	res, err := page.Eval(`(args) => window.__skrubCollectPageData(args)`, args)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(res.Value)
	if err != nil {
		return nil, err
	}
	var out CollectedPageData
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Elements == nil {
		out.Elements = []skrubextracts.DomElementSnapshot{}
	}
	if out.Stylesheets == nil {
		out.Stylesheets = []string{}
	}
	if out.IframeMarkers == nil {
		out.IframeMarkers = []string{}
	}
	return &out, nil
}

// AwakenLazyContent scrolls the document to force lazy content to paint.
func AwakenLazyContent(page *rod.Page) {
	_, _ = page.Evaluate(rod.Eval(js.AwakenLazy).ByPromise())
}
