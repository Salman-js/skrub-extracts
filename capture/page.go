package capture

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/extract"
	"github.com/Salman-js/skrub-extracts/locale"
	"github.com/Salman-js/skrub-extracts/ssrf"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Options configures a single-page capture (aligned with TS CapturePageOptions).
type Options struct {
	URL                 string
	SettleMs            int
	NavTimeoutMs        int
	Deadline            time.Time
	Viewport            *skrubextracts.Size
	FullPageScreenshot  *bool
	MaxPseudoCandidates int
	Browser             *rod.Browser
	OnStage             func(Stage)
	SSRF                *ssrf.Options
	DownloadFonts       bool
	FontUserAgent       string
	OnFontFile          func(ctx context.Context, fontURL string) (*extract.FontFile, error)
}

var defaultViewport = skrubextracts.Size{Width: 1280, Height: 800}

type abortError struct{ msg string }

func (e abortError) Error() string { return e.msg }

// Page captures design tokens and components from a live URL using headless Chrome (go-rod).
func Page(ctx context.Context, opts Options) skrubextracts.CaptureOutcome {
	settleMs := opts.SettleMs
	if settleMs == 0 {
		settleMs = envInt("EXTRACT_SETTLE_MS", 1500)
	}
	navTimeoutMs := opts.NavTimeoutMs
	if navTimeoutMs == 0 {
		navTimeoutMs = envInt("EXTRACT_NAV_TIMEOUT_MS", 30_000)
	}
	viewport := defaultViewport
	if opts.Viewport != nil {
		viewport = *opts.Viewport
	}
	maxPseudo := opts.MaxPseudoCandidates
	if maxPseudo == 0 {
		maxPseudo = 60
	}
	preferFullPage := true
	if opts.FullPageScreenshot != nil {
		preferFullPage = *opts.FullPageScreenshot
	}
	deadline := opts.Deadline
	if deadline.IsZero() {
		deadline = time.Now().Add(time.Duration(envInt("EXTRACT_JOB_TIMEOUT_MS", 120_000)) * time.Millisecond)
	}

	fontOpts := extract.ResolveFontFacesOptions{
		FontFetchOptions: extract.FontFetchOptions{UserAgent: opts.FontUserAgent},
		DownloadFonts:    opts.DownloadFonts,
		OnFontFile:       opts.OnFontFile,
	}
	if fontOpts.UserAgent == "" {
		fontOpts.UserAgent = extract.DefaultFontUserAgent
	}

	stageTimings := StageTimings{}
	captureStarted := time.Now()
	degraded := false

	throwIfAborted := func() error {
		select {
		case <-ctx.Done():
			return abortError{msg: "capture aborted"}
		default:
		}
		if time.Now().After(deadline) {
			return abortError{msg: "capture deadline exceeded"}
		}
		return nil
	}
	remaining := func() time.Duration {
		d := time.Until(deadline)
		if d < 0 {
			return 0
		}
		return d
	}

	var stageStarted time.Time
	beginStage := func(stage Stage) {
		stageStarted = time.Now()
		if opts.OnStage != nil {
			opts.OnStage(stage)
		}
	}
	endStage := func(stage Stage) {
		stageTimings[string(stage)] = stageTimings[string(stage)] + float64(time.Since(stageStarted).Milliseconds())
	}

	safeURL, err := ssrf.AssertSafeURL(ctx, opts.URL, opts.SSRF)
	if err != nil {
		kind := skrubextracts.FailureInternal
		var se *ssrf.Error
		if errors.As(err, &se) {
			kind = skrubextracts.FailureSSRF
		}
		return fail(kind, err.Error())
	}

	ownsBrowser := opts.Browser == nil
	browser := opts.Browser
	if browser == nil {
		l := launcher.New().Headless(true).Set("disable-dev-shm-usage").Set("no-sandbox")
		if path, ok := launcher.LookPath(); ok {
			l = l.Bin(path)
		}
		u, lerr := l.Launch()
		if lerr != nil {
			return fail(skrubextracts.FailureInternal, lerr.Error())
		}
		browser = rod.New().ControlURL(u)
		if cerr := browser.Connect(); cerr != nil {
			return fail(skrubextracts.FailureInternal, cerr.Error())
		}
	}
	defer func() {
		if ownsBrowser {
			_ = browser.Close()
		}
	}()

	var page *rod.Page
	cleanup := func() {
		if page != nil {
			_ = page.Close()
			page = nil
		}
	}
	defer cleanup()

	// Cancel closes the page.
	stop := context.AfterFunc(ctx, func() { cleanup() })
	defer stop()

	beginStage(StageOpeningPage)
	if err := throwIfAborted(); err != nil {
		return fail(skrubextracts.FailureTimeout, err.Error())
	}

	page, err = browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		return fail(skrubextracts.FailureInternal, err.Error())
	}
	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:             viewport.Width,
		Height:            viewport.Height,
		DeviceScaleFactor: 1,
		Mobile:            false,
	})
	_ = proto.EmulationSetLocaleOverride{Locale: locale.CaptureLocale}.Call(page)
	headerPairs := make([]string, 0, len(locale.CaptureExtraHeaders)*2)
	for k, v := range locale.CaptureExtraHeaders {
		headerPairs = append(headerPairs, k, v)
	}
	_, _ = page.SetExtraHeaders(headerPairs)
	_ = proto.EmulationSetEmulatedMedia{Features: []*proto.EmulationMediaFeature{
		{Name: "prefers-reduced-motion", Value: "reduce"},
	}}.Call(page)

	var ssrfViolation string
	router := page.HijackRequests()
	defer func() { _ = router.Stop() }()
	router.MustAdd("*", func(ctx *rod.Hijack) {
		req := ctx.Request
		if req.Type() == proto.NetworkResourceTypeDocument {
			if _, err := ssrf.AssertSafeURL(context.Background(), req.URL().String(), opts.SSRF); err != nil {
				ssrfViolation = err.Error()
				ctx.Response.Fail(proto.NetworkErrorReasonBlockedByClient)
				return
			}
		}
		ctx.ContinueRequest(&proto.FetchContinueRequest{})
	})
	go router.Run()

	navTimeout := minDuration(time.Duration(navTimeoutMs)*time.Millisecond, stageBudget[StageOpeningPage], remaining())
	err = page.Timeout(navTimeout).Navigate(safeURL)
	if err != nil {
		if ssrfViolation != "" {
			return fail(skrubextracts.FailureSSRF, ssrfViolation)
		}
		msg := err.Error()
		if errors.As(err, &abortError{}) || containsFold(msg, "timeout") || errors.Is(err, context.DeadlineExceeded) {
			return fail(skrubextracts.FailureTimeout, msg)
		}
		return fail(skrubextracts.FailureNavigation, msg)
	}
	if ssrfViolation != "" {
		return fail(skrubextracts.FailureSSRF, ssrfViolation)
	}

	postNavBudget := minDuration(time.Duration(settleMs+4000)*time.Millisecond, remaining())
	if postNavBudget > 200*time.Millisecond {
		_ = page.Timeout(postNavBudget).WaitLoad()
	}
	idleBudget := minDuration(2*time.Second, remaining())
	if idleBudget > 200*time.Millisecond {
		page.Timeout(idleBudget).WaitRequestIdle(idleBudget/2, nil, nil, nil)()
	}
	fontBudget := minDuration(2500*time.Millisecond, remaining())
	if fontBudget > 100*time.Millisecond {
		_, _ = page.Timeout(fontBudget).Eval(`() => document.fonts?.ready ?? Promise.resolve()`)
	}

	finalURL := page.MustInfo().URL
	if _, err := ssrf.AssertSafeURL(ctx, finalURL, opts.SSRF); err != nil {
		return fail(skrubextracts.FailureSSRF, err.Error())
	}

	extract.DismissConsentBanners(ctx, page, minDuration(2500*time.Millisecond, remaining()))
	AwakenLazyContent(page)
	endStage(StageOpeningPage)

	if err := throwIfAborted(); err != nil {
		return fail(skrubextracts.FailureTimeout, err.Error())
	}
	beginStage(StageReadingStyles)
	collected, err := CollectPageData(page)
	if err != nil {
		return fail(skrubextracts.FailureInternal, err.Error())
	}

	wallHostname := ""
	if u, err := url.Parse(finalURL); err == nil {
		wallHostname = u.Hostname()
	}
	var httpStatus *int
	wall := extract.DetectWall(extract.WallDetectionInput{
		Title:                    collected.Title,
		VisibleText:              collected.VisibleText,
		PasswordFieldsInViewport: collected.PasswordFieldsInViewport,
		InteractiveInViewport:    collected.InteractiveInViewport,
		IframeMarkers:            collected.IframeMarkers,
		HTTPStatus:               httpStatus,
		Hostname:                 wallHostname,
	})
	if wall != nil {
		return fail(wall.Kind, wall.Message)
	}

	tokens := extract.ExtractTokens(extract.TokenExtractionInput{
		Styles:      stylesFromElements(collected.Elements),
		Stylesheets: collected.Stylesheets,
	})
	draftComponents := extract.ExtractComponents(extract.ComponentDetectionInput{Elements: collected.Elements})

	_ = proto.DOMEnable{}.Call(page)
	_ = proto.CSSEnable{}.Call(page)

	interactiveKinds := map[skrubextracts.ComponentKind]struct{}{
		skrubextracts.KindButton: {}, skrubextracts.KindLink: {}, skrubextracts.KindNavItem: {},
		skrubextracts.KindInput: {}, skrubextracts.KindTextarea: {}, skrubextracts.KindSelect: {},
		skrubextracts.KindCheckbox: {}, skrubextracts.KindRadio: {},
	}
	var clusterCanon []skrubextracts.DomElementSnapshot
	for _, c := range draftComponents {
		if c.VariantOf != nil {
			continue
		}
		if _, ok := interactiveKinds[c.Kind]; !ok {
			continue
		}
		for _, e := range collected.Elements {
			if e.ID == c.ID {
				clusterCanon = append(clusterCanon, e)
				break
			}
		}
		if len(clusterCanon) >= maxPseudo {
			break
		}
	}
	pseudoTargets := clusterCanon
	if len(pseudoTargets) == 0 {
		for _, el := range collected.Elements {
			tag := el.TagName
			cls := ""
			if el.ClassName != nil {
				cls = *el.ClassName
			}
			if tag == "button" || tag == "a" || tag == "input" || tag == "textarea" || tag == "select" ||
				containsFold(cls, "btn") {
				pseudoTargets = append(pseudoTargets, el)
			}
			if len(pseudoTargets) >= maxPseudo {
				break
			}
		}
	}

	pseudoBudget := minDuration(stageBudget[StageReadingStyles], remaining()-15*time.Second, 25*time.Second)
	var stateStyles map[string]map[skrubextracts.ComponentStateName]skrubextracts.StyleMap
	if pseudoBudget > 500*time.Millisecond {
		stateStyles = CapturePseudoStates(page, pseudoTargets, pseudoBudget)
	} else {
		degraded = true
		stateStyles = map[string]map[skrubextracts.ComponentStateName]skrubextracts.StyleMap{}
	}
	endStage(StageReadingStyles)

	shot := screenshotResult{
		buffer:      nil,
		contentType: "image/jpeg",
		size:        viewport,
	}
	elementShots := map[string][]byte{}

	if err := throwIfAborted(); err != nil {
		return fail(skrubextracts.FailureTimeout, err.Error())
	}
	if remaining() > 8*time.Second {
		beginStage(StageScreenshots)
		shot = capturePageScreenshot(page, collected.PageSize, viewport, preferFullPage, minDuration(20*time.Second, remaining()))
		if remaining() > 5*time.Second {
			elementShots = captureElementShots(page, collected.Elements, maxElementShots)
		} else {
			degraded = true
		}
		endStage(StageScreenshots)
	} else {
		degraded = true
	}

	beginStage(StageExtracting)
	if remaining() < 3*time.Second {
		endStage(StageExtracting)
		stageTimings["total"] = float64(time.Since(captureStarted).Milliseconds())
		title := collected.Title
		var pageTitle *string
		if title != "" {
			pageTitle = &title
		}
		return skrubextracts.CaptureOutcome{
			OK: true,
			Payload: &skrubextracts.CapturePayload{
				FinalURL: finalURL, PageTitle: pageTitle, Tokens: tokens,
				Components: []skrubextracts.Component{}, Inspector: []skrubextracts.InspectorElement{},
				Viewport: viewport, PageSize: collected.PageSize, ScreenshotSize: shot.size,
				Screenshot: shot.buffer, ScreenshotContentType: shot.contentType,
				ElementShots: map[string][]byte{}, FontAssets: nil,
				StageTimings: map[string]float64(stageTimings), Degraded: true,
			},
		}
	}

	components := extract.ExtractComponents(extract.ComponentDetectionInput{
		Elements: collected.Elements, StateStyles: stateStyles,
	})

	var fontAssets []skrubextracts.FontAsset
	if remaining() > 6*time.Second {
		var faces []extract.RawFontFace
		for _, css := range collected.Stylesheets {
			faces = append(faces, extract.ParseFontFacesFromCSS(css, finalURL)...)
		}
		docFonts := make([]extract.DocumentFont, len(collected.FontMeta.DocumentFonts))
		for i, d := range collected.FontMeta.DocumentFonts {
			docFonts[i] = extract.DocumentFont{Family: d.Family, Weight: d.Weight, Style: d.Style, Status: d.Status}
		}
		inventory := extract.FontInventory{
			Faces: faces, StylesheetURLs: collected.FontMeta.StylesheetURLs,
			UsedFamilies: collected.FontMeta.UsedFamilies, DocumentFonts: docFonts,
		}
		inventory = extract.EnrichFontInventory(ctx, inventory, finalURL, fontOpts.FontFetchOptions)
		fontAssets = extract.ResolveFontFaces(ctx, inventory, fontOpts)
	} else {
		degraded = true
	}
	endStage(StageExtracting)

	inspector := make([]skrubextracts.InspectorElement, 0, len(collected.Elements))
	for _, el := range collected.Elements {
		snippet := el.HTMLSnippet
		inspector = append(inspector, skrubextracts.InspectorElement{
			ID: el.ID, TagName: el.TagName, Box: el.Box, Role: el.Role,
			ClassName: el.ClassName, TextSample: el.TextSample, Depth: el.Depth,
			Styles: el.Styles, HTMLSnippet: &snippet,
		})
	}

	stageTimings["total"] = float64(time.Since(captureStarted).Milliseconds())
	title := collected.Title
	var pageTitle *string
	if title != "" {
		pageTitle = &title
	}
	return skrubextracts.CaptureOutcome{
		OK: true,
		Payload: &skrubextracts.CapturePayload{
			FinalURL: finalURL, PageTitle: pageTitle, Tokens: tokens,
			Components: components, Inspector: inspector,
			Viewport: viewport, PageSize: collected.PageSize, ScreenshotSize: shot.size,
			Screenshot: shot.buffer, ScreenshotContentType: shot.contentType,
			ElementShots: elementShots, FontAssets: fontAssets,
			StageTimings: map[string]float64(stageTimings), Degraded: degraded,
		},
	}
}

func fail(kind skrubextracts.CaptureFailureKind, msg string) skrubextracts.CaptureOutcome {
	return skrubextracts.CaptureOutcome{
		OK:      false,
		Failure: &skrubextracts.CaptureFailure{Kind: kind, Message: msg},
	}
}

func stylesFromElements(els []skrubextracts.DomElementSnapshot) []skrubextracts.StyleMap {
	out := make([]skrubextracts.StyleMap, len(els))
	for i, e := range els {
		out[i] = e.Styles
	}
	return out
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func minDuration(vals ...time.Duration) time.Duration {
	if len(vals) == 0 {
		return 0
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v < m {
			m = v
		}
	}
	if m < 0 {
		return 0
	}
	return m
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(len(s) > 0 && (stringContainsFold(s, sub))))
}

func stringContainsFold(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && containsCI(s, sub))
}

func containsCI(s, sub string) bool {
	return len(s) >= len(sub) && (indexCI(s, sub) >= 0)
}

func indexCI(s, sub string) int {
	// simple ASCII fold
	ls, lsub := []rune(s), []rune(sub)
	for i := 0; i+len(lsub) <= len(ls); i++ {
		ok := true
		for j := 0; j < len(lsub); j++ {
			a, b := ls[i+j], lsub[j]
			if a >= 'A' && a <= 'Z' {
				a += 'a' - 'A'
			}
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

type screenshotResult struct {
	buffer      []byte
	contentType string
	size        skrubextracts.Size
}

func capturePageScreenshot(
	page *rod.Page,
	pageSize, viewport skrubextracts.Size,
	preferFullPage bool,
	timeout time.Duration,
) screenshotResult {
	cappedH := pageSize.Height
	if cappedH < viewport.Height {
		cappedH = viewport.Height
	}
	if cappedH > MaxScreenshotHeightPx {
		cappedH = MaxScreenshotHeightPx
	}
	width := pageSize.Width
	if width == 0 || width > viewport.Width {
		width = viewport.Width
	}

	if preferFullPage && cappedH > viewport.Height+8 {
		_, _ = page.Eval(`() => window.scrollTo(0, 0)`)
		time.Sleep(50 * time.Millisecond)
		q62 := 62
		bin, err := page.Timeout(minDuration(timeout, 20*time.Second)).Screenshot(false, &proto.PageCaptureScreenshot{
			Format:  proto.PageCaptureScreenshotFormatJpeg,
			Quality: &q62,
			Clip: &proto.PageViewport{
				X: 0, Y: 0, Width: float64(width), Height: float64(cappedH), Scale: 1,
			},
		})
		if err == nil && len(bin) > 0 {
			return screenshotResult{buffer: bin, contentType: "image/jpeg", size: skrubextracts.Size{Width: width, Height: cappedH}}
		}
	}

	q80 := 80
	bin, err := page.Timeout(minDuration(timeout, 15*time.Second)).Screenshot(false, &proto.PageCaptureScreenshot{
		Format:  proto.PageCaptureScreenshotFormatJpeg,
		Quality: &q80,
	})
	if err != nil {
		return screenshotResult{buffer: nil, contentType: "image/jpeg", size: viewport}
	}
	return screenshotResult{buffer: bin, contentType: "image/jpeg", size: viewport}
}

func captureElementShots(page *rod.Page, elements []skrubextracts.DomElementSnapshot, maxShots int) map[string][]byte {
	shots := map[string][]byte{}
	ranked := append([]skrubextracts.DomElementSnapshot{}, elements...)
	score := func(el skrubextracts.DomElementSnapshot) int {
		tag := el.TagName
		if tag == "button" || tag == "h1" || tag == "h2" {
			return 0
		}
		cls := ""
		if el.ClassName != nil {
			cls = *el.ClassName
		}
		if containsFold(cls, "btn") {
			return 1
		}
		if tag == "a" || tag == "h3" {
			return 2
		}
		return 5
	}
	for i := 0; i < len(ranked); i++ {
		for j := i + 1; j < len(ranked); j++ {
			if score(ranked[j]) < score(ranked[i]) {
				ranked[i], ranked[j] = ranked[j], ranked[i]
			}
		}
	}
	count := 0
	for _, el := range ranked {
		if count >= maxShots {
			break
		}
		if el.Box.Width < 8 || el.Box.Height < 8 {
			continue
		}
		if el.Box.Width*el.Box.Height > 800_000 {
			continue
		}
		if el.Box.Y > MaxScreenshotHeightPx {
			continue
		}
		elem, err := page.Timeout(2 * time.Second).Element(el.Selector)
		if err != nil || elem == nil {
			continue
		}
		bin, err := elem.Screenshot(proto.PageCaptureScreenshotFormatJpeg, 65)
		if err != nil || len(bin) == 0 {
			continue
		}
		shots[el.ID] = bin
		count++
	}
	return shots
}

// Pages captures several URLs concurrently with a shared browser pool.
// Results preserve input order. Context cancellation aborts in-flight work.
func Pages(ctx context.Context, urls []string, opts Options) []skrubextracts.CaptureOutcome {
	type indexed struct {
		i   int
		out skrubextracts.CaptureOutcome
	}
	ch := make(chan indexed, len(urls))
	pool := &BrowserPool{}
	defer func() { _ = pool.Close() }()

	browser, err := pool.Get()
	if err != nil {
		out := make([]skrubextracts.CaptureOutcome, len(urls))
		for i := range urls {
			out[i] = fail(skrubextracts.FailureInternal, fmt.Sprintf("browser launch: %v", err))
		}
		return out
	}

	sem := make(chan struct{}, 3) // parallel pages
	for i, u := range urls {
		i, u := i, u
		go func() {
			select {
			case <-ctx.Done():
				ch <- indexed{i, fail(skrubextracts.FailureTimeout, ctx.Err().Error())}
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()
			o := opts
			o.URL = u
			o.Browser = browser
			ch <- indexed{i, Page(ctx, o)}
		}()
	}
	results := make([]skrubextracts.CaptureOutcome, len(urls))
	for range urls {
		r := <-ch
		results[r.i] = r.out
	}
	return results
}
