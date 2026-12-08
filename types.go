package skrubextracts

// CaptureStatus is the lifecycle state of a capture job (API-aligned).
type CaptureStatus string

const (
	CaptureQueued    CaptureStatus = "queued"
	CaptureRunning   CaptureStatus = "running"
	CaptureSucceeded CaptureStatus = "succeeded"
	CaptureFailed    CaptureStatus = "failed"
	CaptureExpired   CaptureStatus = "expired"
)

// CaptureFailureKind classifies why a capture did not succeed.
type CaptureFailureKind string

const (
	FailureSSRF          CaptureFailureKind = "ssrf"
	FailureBotProtection CaptureFailureKind = "bot_protection"
	FailureLoginWall     CaptureFailureKind = "login_wall"
	FailureTimeout       CaptureFailureKind = "timeout"
	FailureNavigation    CaptureFailureKind = "navigation"
	FailureInternal      CaptureFailureKind = "internal"
	FailureRateLimited   CaptureFailureKind = "rate_limited"
)

// ColorRole describes how a color token was observed.
type ColorRole string

const (
	ColorRoleBackground ColorRole = "background"
	ColorRoleText       ColorRole = "text"
	ColorRoleBorder     ColorRole = "border"
	ColorRoleFill       ColorRole = "fill"
	ColorRoleShadow     ColorRole = "shadow"
	ColorRoleOther      ColorRole = "other"
)

// ColorToken is a canonical color with usage statistics.
type ColorToken struct {
	Value      string      `json:"value"`
	UsageShare float64     `json:"usageShare"`
	Count      int         `json:"count"`
	Roles      []ColorRole `json:"roles,omitempty"`
}

// TypographyToken is a font combination seen on the page.
type TypographyToken struct {
	FontFamily    string `json:"fontFamily"`
	FontSize      string `json:"fontSize"`
	FontWeight    string `json:"fontWeight"`
	LineHeight    string `json:"lineHeight"`
	LetterSpacing string `json:"letterSpacing"`
	Count         int    `json:"count"`
}

// ScaleToken is a length-like token (spacing, radii, borders).
type ScaleToken struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// ShadowToken is a box/text shadow value.
type ShadowToken struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// MotionToken is a transition/animation timing value.
type MotionToken struct {
	Property string `json:"property"` // duration | timingFunction | delay
	Value    string `json:"value"`
	Count    int    `json:"count"`
}

// BreakpointToken is a media/container query width.
type BreakpointToken struct {
	Value  string `json:"value"`
	Source string `json:"source"` // media_query | container | inferred
}

// DesignTokens is the full token inventory for a capture.
type DesignTokens struct {
	Colors      []ColorToken      `json:"colors"`
	Typography  []TypographyToken `json:"typography"`
	Spacing     []ScaleToken      `json:"spacing"`
	Radii       []ScaleToken      `json:"radii"`
	Shadows     []ShadowToken     `json:"shadows"`
	Borders     []ScaleToken      `json:"borders"`
	Motion      []MotionToken     `json:"motion"`
	Breakpoints []BreakpointToken `json:"breakpoints"`
	Fonts       []string          `json:"fonts"`
}

// ComponentKind is a heuristic component classification.
type ComponentKind string

const (
	KindButton   ComponentKind = "button"
	KindInput    ComponentKind = "input"
	KindTextarea ComponentKind = "textarea"
	KindSelect   ComponentKind = "select"
	KindCard     ComponentKind = "card"
	KindLink     ComponentKind = "link"
	KindBadge    ComponentKind = "badge"
	KindNavItem  ComponentKind = "nav_item"
	KindCheckbox ComponentKind = "checkbox"
	KindRadio    ComponentKind = "radio"
	KindHeading  ComponentKind = "heading"
	KindCustom   ComponentKind = "custom"
)

// ComponentStateName is an interactive style state.
type ComponentStateName string

const (
	StateDefault      ComponentStateName = "default"
	StateHover        ComponentStateName = "hover"
	StateFocus        ComponentStateName = "focus"
	StateFocusVisible ComponentStateName = "focus_visible"
	StateActive       ComponentStateName = "active"
	StateDisabled     ComponentStateName = "disabled"
)

// StyleMap is a camelCase computed CSS property map.
type StyleMap map[string]string

// BoxRect is a CSS-pixel box in document coordinates.
type BoxRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// ComponentState holds styles for one interactive state.
type ComponentState struct {
	Name          ComponentStateName `json:"name"`
	Styles        StyleMap           `json:"styles"`
	ScreenshotURL *string            `json:"screenshotUrl,omitempty"`
}

// ComponentChild summarizes a descendant for on-demand inspect.
type ComponentChild struct {
	TagName    string   `json:"tagName"`
	TextSample *string  `json:"textSample,omitempty"`
	ClassName  *string  `json:"className,omitempty"`
	Box        BoxRect  `json:"box"`
	Styles     StyleMap `json:"styles"`
}

// Component is a detected UI component cluster member.
type Component struct {
	ID          string           `json:"id"`
	ContentHash string           `json:"contentHash,omitempty"`
	Kind        ComponentKind    `json:"kind"`
	Name        string           `json:"name"`
	TagName     string           `json:"tagName"`
	Selector    *string          `json:"selector,omitempty"`
	VariantOf   *string          `json:"variantOf"`
	States      []ComponentState `json:"states"`
	Box         BoxRect          `json:"box"`
	HTMLSnippet string           `json:"htmlSnippet"`
	ClassName   *string          `json:"className,omitempty"`
	TextSample  *string          `json:"textSample,omitempty"`
	Picked      bool             `json:"picked"`
	Children    []ComponentChild `json:"children,omitempty"`
}

// InspectorElement is an overlay/click-to-pick candidate.
type InspectorElement struct {
	ID            string   `json:"id"`
	TagName       string   `json:"tagName"`
	Box           BoxRect  `json:"box"`
	Role          *string  `json:"role,omitempty"`
	ClassName     *string  `json:"className,omitempty"`
	TextSample    *string  `json:"textSample,omitempty"`
	Depth         int      `json:"depth,omitempty"`
	Styles        StyleMap `json:"styles,omitempty"`
	HTMLSnippet   *string  `json:"htmlSnippet,omitempty"`
	ScreenshotURL *string  `json:"screenshotUrl,omitempty"`
}

// FontFaceSource classifies where a font URL comes from.
type FontFaceSource string

const (
	FontSourceStored     FontFaceSource = "stored"
	FontSourceGoogle     FontFaceSource = "google"
	FontSourceFontsource FontFaceSource = "fontsource"
)

// FontFace is a resolved web font reference.
type FontFace struct {
	Family       string         `json:"family"`
	Weight       string         `json:"weight"`
	Style        string         `json:"style"`
	UnicodeRange *string        `json:"unicodeRange,omitempty"`
	URL          string         `json:"url"`
	Source       FontFaceSource `json:"source"`
	Used         bool           `json:"used"`
}

// CaptureResult is the persisted/CLI JSON shape (without binary buffers).
type CaptureResult struct {
	CaptureID      string             `json:"captureId"`
	Tokens         DesignTokens       `json:"tokens"`
	Components     []Component        `json:"components"`
	Inspector      []InspectorElement `json:"inspector"`
	Viewport       Size               `json:"viewport"`
	PageSize       *Size              `json:"pageSize,omitempty"`
	ScreenshotSize *Size              `json:"screenshotSize,omitempty"`
	ScreenshotURL  *string            `json:"screenshotUrl,omitempty"`
	PageTitle      *string            `json:"pageTitle,omitempty"`
	FontFaces      []FontFace         `json:"fontFaces,omitempty"`
	StageTimings   map[string]float64 `json:"stageTimings,omitempty"`
	Degraded       bool               `json:"degraded,omitempty"`
	FinalURL       string             `json:"finalUrl,omitempty"`
}

// Size is a width/height pair in CSS pixels.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// FontAsset pairs a face with an optional downloaded buffer.
type FontAsset struct {
	Face        FontFace
	Buffer      []byte
	ContentType string
	KeyExt      string
}

// CapturePayload is the in-memory capture outcome before persistence.
type CapturePayload struct {
	FinalURL              string
	PageTitle             *string
	Tokens                DesignTokens
	Components            []Component
	Inspector             []InspectorElement
	Viewport              Size
	PageSize              Size
	ScreenshotSize        Size
	Screenshot            []byte
	ScreenshotContentType string
	ElementShots          map[string][]byte
	FontAssets            []FontAsset
	StageTimings          map[string]float64
	Degraded              bool
}

// CaptureFailure describes a non-ok capture.
type CaptureFailure struct {
	Kind    CaptureFailureKind `json:"kind"`
	Message string             `json:"message"`
}

// CaptureOutcome is either a successful payload or a typed failure.
type CaptureOutcome struct {
	OK      bool
	Payload *CapturePayload
	Failure *CaptureFailure
}

// DomElementSnapshot is a measured DOM node collected in-page.
type DomElementSnapshot struct {
	ID            string   `json:"id"`
	TagName       string   `json:"tagName"`
	Role          *string  `json:"role"`
	ClassName     *string  `json:"className"`
	IDAttr        *string  `json:"idAttr"`
	Type          *string  `json:"type"`
	NameAttr      *string  `json:"nameAttr"`
	Href          *string  `json:"href"`
	TextSample    *string  `json:"textSample"`
	HTMLSnippet   string   `json:"htmlSnippet"`
	Depth         int      `json:"depth"`
	Box           BoxRect  `json:"box"`
	Styles        StyleMap `json:"styles"`
	Disabled      bool     `json:"disabled"`
	Visible       bool     `json:"visible"`
	Selector      string   `json:"selector"`
	BackendNodeID int      `json:"backendNodeId,omitempty"`
}

// StyleKeys lists computed CSS properties collected from getComputedStyle / CDP.
var StyleKeys = []string{
	"color",
	"backgroundColor",
	"backgroundImage",
	"borderTopColor",
	"borderRightColor",
	"borderBottomColor",
	"borderLeftColor",
	"borderTopWidth",
	"borderRightWidth",
	"borderBottomWidth",
	"borderLeftWidth",
	"borderTopStyle",
	"borderRightStyle",
	"borderBottomStyle",
	"borderLeftStyle",
	"borderTopLeftRadius",
	"borderTopRightRadius",
	"borderBottomRightRadius",
	"borderBottomLeftRadius",
	"boxShadow",
	"textShadow",
	"fontFamily",
	"fontSize",
	"fontWeight",
	"fontStyle",
	"lineHeight",
	"letterSpacing",
	"textTransform",
	"textDecorationLine",
	"paddingTop",
	"paddingRight",
	"paddingBottom",
	"paddingLeft",
	"marginTop",
	"marginRight",
	"marginBottom",
	"marginLeft",
	"gap",
	"rowGap",
	"columnGap",
	"opacity",
	"transform",
	"transitionDuration",
	"transitionTimingFunction",
	"transitionDelay",
	"transitionProperty",
	"animationDuration",
	"animationTimingFunction",
	"animationDelay",
	"animationName",
	"outlineColor",
	"outlineWidth",
	"outlineStyle",
	"outlineOffset",
	"display",
	"position",
	"width",
	"height",
	"minWidth",
	"minHeight",
	"maxWidth",
	"maxHeight",
	"overflow",
	"overflowX",
	"overflowY",
	"cursor",
	"zIndex",
	"boxSizing",
	"whiteSpace",
	"textAlign",
	"verticalAlign",
	"flexDirection",
	"flexWrap",
	"justifyContent",
	"alignItems",
	"alignContent",
	"alignSelf",
	"flexGrow",
	"flexShrink",
	"flexBasis",
	"order",
	"gridTemplateColumns",
	"gridTemplateRows",
	"gridColumn",
	"gridRow",
	"placeItems",
	"placeContent",
	"objectFit",
	"objectPosition",
	"backgroundSize",
	"backgroundPosition",
	"backgroundRepeat",
	"visibility",
	"pointerEvents",
}
