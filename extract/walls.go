package extract

import (
	"regexp"
	"strings"

	skrubextracts "github.com/Salman-js/skrub-extracts"
)

// WallDetectionInput is the visible-signal snapshot used for wall detection.
type WallDetectionInput struct {
	Title                    string
	VisibleText              string
	PasswordFieldsInViewport int
	InteractiveInViewport    int
	IframeMarkers            []string
	HTTPStatus               *int
	Hostname                 string
}

// WallDetectionResult is a bot-protection or login-wall failure.
type WallDetectionResult struct {
	Kind    skrubextracts.CaptureFailureKind
	Message string
}

// LowContentChars is the visible-text threshold for sparse pages.
const LowContentChars = 480

var (
	strongBotTitle = []*regexp.Regexp{
		regexp.MustCompile(`(?i)just a moment`),
		regexp.MustCompile(`(?i)attention required`),
		regexp.MustCompile(`(?i)access denied`),
		regexp.MustCompile(`(?i)\bforbidden\b`),
		regexp.MustCompile(`(?i)uh oh!?\s*access denied`),
		regexp.MustCompile(`(?i)checking your browser`),
		regexp.MustCompile(`(?i)verify you are (?:a )?human`),
		regexp.MustCompile(`(?i)are you a (human|robot)`),
		regexp.MustCompile(`(?i)cf-browser-verification`),
		regexp.MustCompile(`(?i)ddos protection`),
	}
	strongBotText = []*regexp.Regexp{
		regexp.MustCompile(`(?i)checking your browser before accessing`),
		regexp.MustCompile(`(?i)enable javascript and cookies to continue`),
		regexp.MustCompile(`(?i)verify you are (?:a )?human`),
		regexp.MustCompile(`(?i)complete the security check`),
		regexp.MustCompile(`(?i)why have i been blocked`),
		regexp.MustCompile(`(?i)performing security verification`),
		regexp.MustCompile(`(?i)access denied`),
		regexp.MustCompile(`(?i)don'?t have permission to access`),
		regexp.MustCompile(`(?i)do not have permission to access`),
		regexp.MustCompile(`(?i)permission to access this page`),
		regexp.MustCompile(`(?i)your (?:\w+\s+)?request id\s*:`),
		regexp.MustCompile(`(?i)ray id\s*[#:]`),
	}
	strongBotIframe = []string{
		"challenges.cloudflare.com",
		"cf-challenge",
		"newassets.hcaptcha.com",
		"google.com/recaptcha",
		"recaptcha/api",
		"geo.captcha-delivery.com",
		"datadome",
		"funcaptcha",
		"arkoselabs",
	}
	softBotTitle = []*regexp.Regexp{
		regexp.MustCompile(`(?i)security check`),
		regexp.MustCompile(`(?i)captcha`),
		regexp.MustCompile(`(?i)please wait`),
		regexp.MustCompile(`(?i)bot detection`),
	}
	softBotText = []*regexp.Regexp{
		regexp.MustCompile(`(?i)hcaptcha`),
		regexp.MustCompile(`(?i)recaptcha`),
		regexp.MustCompile(`(?i)datadome`),
		regexp.MustCompile(`(?i)perimeter[\s_-]?x`),
		regexp.MustCompile(`(?i)kasada`),
		regexp.MustCompile(`(?i)akamai\s*bot`),
		regexp.MustCompile(`(?i)cdn-cgi\/challenge`),
	}
	strongLoginTitle = []*regexp.Regexp{
		regexp.MustCompile(`(?i)sign\s*in\s+to\s+continue`),
		regexp.MustCompile(`(?i)log\s*in\s+to\s+(?:continue|access|view)`),
		regexp.MustCompile(`(?i)authentication\s+required`),
		regexp.MustCompile(`(?i)auth\s+required`),
	}
	strongLoginText = []*regexp.Regexp{
		regexp.MustCompile(`(?i)sign in to continue`),
		regexp.MustCompile(`(?i)log in to (?:continue|access|view)`),
		regexp.MustCompile(`(?i)please (?:log|sign) in`),
		regexp.MustCompile(`(?i)enter your (?:password|credentials)`),
	}
	softLoginTitle = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^\s*(log\s*in|sign\s*in|login|welcome back)\s*$`),
	}
	softLoginText = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\blog\s*in\b`),
		regexp.MustCompile(`(?i)\bsign\s*up\b`),
		regexp.MustCompile(`(?i)\bsign\s*in\b`),
		regexp.MustCompile(`(?i)create (?:an )?account`),
		regexp.MustCompile(`(?i)forgot (?:your )?password`),
	}
)

func matchesAny(text string, patterns []*regexp.Regexp) bool {
	for _, re := range patterns {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

func countMatches(text string, patterns []*regexp.Regexp) int {
	n := 0
	for _, re := range patterns {
		if re.MatchString(text) {
			n++
		}
	}
	return n
}

func hasIframeMarker(markers []string, list []string) bool {
	if len(markers) == 0 {
		return false
	}
	joined := strings.ToLower(strings.Join(markers, " "))
	for _, m := range list {
		if strings.Contains(joined, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

func displayHost(hostname string) string {
	h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hostname)), "www.")
	if h == "" {
		return "This site"
	}
	return h
}

func isBlockStatus(status *int) bool {
	if status == nil {
		return false
	}
	return *status == 403 || *status == 429 || *status == 503
}

func isLowContent(text string) bool {
	return len(strings.TrimSpace(text)) < LowContentChars
}

// DetectWall detects bot-protection / login walls from visible signals only.
func DetectWall(input WallDetectionInput) *WallDetectionResult {
	title := input.Title
	text := input.VisibleText
	lowContent := isLowContent(text)
	blockStatus := isBlockStatus(input.HTTPStatus)

	strongBot := matchesAny(title, strongBotTitle) ||
		matchesAny(text, strongBotText) ||
		hasIframeMarker(input.IframeMarkers, strongBotIframe)
	if strongBot {
		return &WallDetectionResult{
			Kind:    skrubextracts.FailureBotProtection,
			Message: displayHost(input.Hostname) + " blocked our capture browser",
		}
	}

	botSignals := 0
	if blockStatus {
		botSignals++
	}
	if matchesAny(title, softBotTitle) {
		botSignals++
	}
	if countMatches(text, softBotText) > 0 {
		botSignals++
	}
	if hasIframeMarker(input.IframeMarkers, []string{"hcaptcha.com", "recaptcha", "geetest"}) {
		botSignals++
	}
	if blockStatus && lowContent {
		botSignals++
	}
	if blockStatus && matchesAny(title, []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bforbidden\b`),
		regexp.MustCompile(`(?i)denied`),
		regexp.MustCompile(`(?i)blocked`),
		regexp.MustCompile(`(?i)error`),
	}) {
		botSignals++
	}
	if botSignals >= 2 {
		return &WallDetectionResult{
			Kind:    skrubextracts.FailureBotProtection,
			Message: displayHost(input.Hostname) + " blocked our capture browser",
		}
	}

	passwordCount := input.PasswordFieldsInViewport
	interactive := input.InteractiveInViewport
	if interactive == 0 {
		interactive = passwordCount
	}
	passwordDominates := passwordCount >= 1 && (passwordCount >= interactive || len(text) < 800)

	strongLogin := matchesAny(title, strongLoginTitle) ||
		matchesAny(text, strongLoginText) ||
		passwordDominates
	if strongLogin {
		return &WallDetectionResult{
			Kind:    skrubextracts.FailureLoginWall,
			Message: displayHost(input.Hostname) + " requires a login to view",
		}
	}

	loginSignals := 0
	if matchesAny(title, softLoginTitle) {
		loginSignals++
	}
	if lowContent && matchesAny(text, softLoginText) {
		loginSignals++
	}
	if passwordCount >= 1 && lowContent {
		loginSignals++
	}
	if lowContent && input.InteractiveInViewport <= 4 && matchesAny(text, []*regexp.Regexp{
		regexp.MustCompile(`(?i)\blog\s*in\b`),
		regexp.MustCompile(`(?i)\bsign\s*(?:in|up)\b`),
	}) {
		loginSignals++
	}
	if loginSignals >= 2 {
		return &WallDetectionResult{
			Kind:    skrubextracts.FailureLoginWall,
			Message: displayHost(input.Hostname) + " requires a login to view",
		}
	}
	return nil
}
