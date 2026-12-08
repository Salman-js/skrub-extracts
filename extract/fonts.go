package extract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	skrubextracts "github.com/Salman-js/skrub-extracts"
)

// RawFontFace is a parsed @font-face before resolution.
type RawFontFace struct {
	Family       string
	Weight       string
	Style        string
	UnicodeRange *string
	SrcURLs      []string
}

// FontInventory collects font faces and usage hints from a page.
type FontInventory struct {
	Faces          []RawFontFace
	StylesheetURLs []string
	UsedFamilies   []string
	DocumentFonts  []DocumentFont
}

// DocumentFont mirrors document.fonts entries.
type DocumentFont struct {
	Family string
	Weight string
	Style  string
	Status string
}

// FontFetchOptions configures stylesheet / font HTTP fetches.
type FontFetchOptions struct {
	UserAgent string
}

// ResolveFontFacesOptions controls CDN references vs opt-in downloads.
type ResolveFontFacesOptions struct {
	FontFetchOptions
	DownloadFonts bool
	OnFontFile    func(ctx context.Context, fontURL string) (*FontFile, error)
}

// FontFile is a downloaded font binary.
type FontFile struct {
	Buffer      []byte
	ContentType string
	Ext         string
}

const (
	maxFileBytes  = 2 * 1024 * 1024
	maxTotalBytes = 12 * 1024 * 1024
	maxFaces      = 48
	fetchTimeout  = 12 * time.Second
)

// DefaultFontUserAgent is used when none is provided.
const DefaultFontUserAgent = "Mozilla/5.0 (compatible; skrub-extract/0.1)"

var (
	fontFaceRE = regexp.MustCompile(`(?is)@font-face\s*\{(.*?)\}`)
	fontExtRE  = regexp.MustCompile(`(?i)\.(woff2|woff|ttf|otf)(?:$|\?)`)
	// Go RE2 has no backreferences — parse url()/format() in a small scanner.
	srcURLPieceRE   = regexp.MustCompile(`(?i)url\(\s*(?:'([^']+)'|"([^"]+)"|([^)]+))\s*\)(?:\s*format\(\s*(?:'([^']*)'|"([^"]*)"|([^)]*))\s*\))?`)
	fontFormatOrder = []string{"woff2", "woff", "truetype", "opentype"}
)

var fontsourceIDs = map[string]string{
	"inter": "inter", "geist": "geist-sans", "geist sans": "geist-sans", "geistsans": "geist-sans",
	"geist mono": "geist-mono", "geistmono": "geist-mono", "roboto": "roboto",
	"open sans": "open-sans", "opensans": "open-sans", "lato": "lato", "montserrat": "montserrat",
	"poppins": "poppins", "nunito": "nunito", "source sans 3": "source-sans-3",
	"source sans pro": "source-sans-3", "ibm plex sans": "ibm-plex-sans",
	"ibm plex mono": "ibm-plex-mono", "space grotesk": "space-grotesk", "dm sans": "dm-sans",
	"manrope": "manrope", "outfit": "outfit", "fig tree": "figtree", "figtree": "figtree",
	"plus jakarta sans": "plus-jakarta-sans",
}

func normalizeFamily(family string) string {
	f := strings.Trim(family, `"'`)
	return strings.Join(strings.Fields(f), " ")
}

func familyKey(family string) string {
	return strings.ToLower(normalizeFamily(family))
}

func normalizeWeight(weight string) string {
	w := strings.ToLower(strings.TrimSpace(weight))
	if w == "" {
		return "400"
	}
	if w == "normal" {
		return "400"
	}
	if w == "bold" {
		return "700"
	}
	parts := strings.Fields(w)
	if len(parts) == 2 {
		if _, err1 := strconv.Atoi(parts[0]); err1 == nil {
			if _, err2 := strconv.Atoi(parts[1]); err2 == nil {
				return parts[0] + " " + parts[1]
			}
		}
	}
	if n, err := strconv.Atoi(w); err == nil {
		return strconv.Itoa(n)
	}
	if n, err := strconv.ParseFloat(w, 64); err == nil {
		return strconv.Itoa(int(n))
	}
	re := regexp.MustCompile(`\d{1,4}`)
	if m := re.FindString(w); m != "" {
		return m
	}
	return w
}

func discreteWeight(weight string) string {
	w := normalizeWeight(weight)
	if matched, _ := regexp.MatchString(`^\d{1,4}\s+\d{1,4}$`, w); matched {
		return "400"
	}
	if n, err := strconv.Atoi(strings.Fields(w)[0]); err == nil {
		return strconv.Itoa(n)
	}
	return "400"
}

func normalizeStyle(style string) string {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		return "normal"
	}
	if s == "oblique" {
		return "italic"
	}
	return s
}

func faceKey(family, weight, style string) string {
	return familyKey(family) + "|" + normalizeWeight(weight) + "|" + normalizeStyle(style)
}

func propFromBody(body, name string) string {
	re := regexp.MustCompile(`(?i)` + name + `\s*:\s*([^;]+);`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func extractSrcURLs(srcValue, baseURL string) []string {
	type entry struct {
		url    string
		format string
		order  int
	}
	var entries []entry
	idx := 0
	for _, m := range srcURLPieceRE.FindAllStringSubmatch(srcValue, -1) {
		raw := strings.TrimSpace(firstNonEmpty(m[1], m[2], m[3]))
		if raw == "" || strings.HasPrefix(raw, "data:") {
			continue
		}
		format := strings.ToLower(firstNonEmpty(m[4], m[5], m[6]))
		abs := raw
		if baseURL != "" {
			if u, err := url.Parse(baseURL); err == nil {
				if ref, err2 := url.Parse(raw); err2 == nil {
					abs = u.ResolveReference(ref).String()
				} else {
					continue
				}
			}
		} else {
			if _, err := url.ParseRequestURI(raw); err != nil {
				if u, err2 := url.Parse(raw); err2 != nil || u.Scheme == "" {
					continue
				} else {
					abs = u.String()
				}
			}
		}
		entries = append(entries, entry{url: abs, format: format, order: idx})
		idx++
	}
	rank := func(format, u string) int {
		for i, f := range fontFormatOrder {
			if strings.Contains(format, f) {
				return i
			}
		}
		ext := ""
		if m := fontExtRE.FindStringSubmatch(u); m != nil {
			ext = strings.ToLower(m[1])
		}
		order := []string{"woff2", "woff", "ttf", "otf"}
		for i, e := range order {
			if e == ext {
				return 100 + i
			}
		}
		return 199
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return rank(entries[i].format, entries[i].url) < rank(entries[j].format, entries[j].url)
	})
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.url
	}
	return out
}

// ParseFontFacesFromCSS parses @font-face blocks from CSS text.
func ParseFontFacesFromCSS(css, baseURL string) []RawFontFace {
	var out []RawFontFace
	for _, m := range fontFaceRE.FindAllStringSubmatch(css, -1) {
		body := m[1]
		familyRaw := propFromBody(body, "font-family")
		if familyRaw == "" {
			continue
		}
		family := normalizeFamily(familyRaw)
		if family == "" {
			continue
		}
		weight := normalizeWeight(propFromBody(body, "font-weight"))
		style := normalizeStyle(propFromBody(body, "font-style"))
		var unicodeRange *string
		if ur := propFromBody(body, "unicode-range"); ur != "" {
			unicodeRange = &ur
		}
		src := propFromBody(body, "src")
		srcURLs := extractSrcURLs(src, baseURL)
		if len(srcURLs) == 0 {
			continue
		}
		out = append(out, RawFontFace{
			Family: family, Weight: weight, Style: style,
			UnicodeRange: unicodeRange, SrcURLs: srcURLs,
		})
	}
	return out
}

func isFontURL(u string) bool {
	if fontExtRE.MatchString(u) {
		return true
	}
	return regexp.MustCompile(`(?i)fonts\.gstatic\.com/s/`).MatchString(u)
}

func contentTypeForExt(ext string) string {
	switch ext {
	case "woff2":
		return "font/woff2"
	case "woff":
		return "font/woff"
	case "ttf":
		return "font/ttf"
	case "otf":
		return "font/otf"
	default:
		return "application/octet-stream"
	}
}

func extFromURLOrType(u, contentType string) string {
	if m := fontExtRE.FindStringSubmatch(u); m != nil {
		return strings.ToLower(m[1])
	}
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "woff2"):
		return "woff2"
	case strings.Contains(ct, "woff"):
		return "woff"
	case strings.Contains(ct, "ttf"), strings.Contains(ct, "truetype"):
		return "ttf"
	case strings.Contains(ct, "otf"), strings.Contains(ct, "opentype"):
		return "otf"
	default:
		return "woff2"
	}
}

func looksLikeFontBuffer(buf []byte) bool {
	if len(buf) < 4 {
		return false
	}
	if buf[0] == 0x77 && buf[1] == 0x4f && buf[2] == 0x46 && buf[3] == 0x32 {
		return true // woff2
	}
	if buf[0] == 0x77 && buf[1] == 0x4f && buf[2] == 0x46 && buf[3] == 0x46 {
		return true // woff
	}
	if buf[0] == 0x4f && buf[1] == 0x54 && buf[2] == 0x54 && buf[3] == 0x4f {
		return true // otf
	}
	if buf[0] == 0x00 && buf[1] == 0x01 && buf[2] == 0x00 && buf[3] == 0x00 {
		return true // ttf
	}
	if buf[0] == 0x74 && buf[1] == 0x72 && buf[2] == 0x75 && buf[3] == 0x65 {
		return true // true
	}
	return false
}

// LookupFontsourceID resolves a CSS family name to a Fontsource package id.
func LookupFontsourceID(family string) (string, bool) {
	key := familyKey(family)
	if id, ok := fontsourceIDs[key]; ok {
		return id, true
	}
	stripped := strings.TrimSpace(regexp.MustCompile(`(?i)\s+variable$`).ReplaceAllString(key, ""))
	if id, ok := fontsourceIDs[stripped]; ok {
		return id, true
	}
	compact := strings.ReplaceAll(stripped, " ", "")
	if id, ok := fontsourceIDs[compact]; ok {
		return id, true
	}
	return "", false
}

func fontsourceURL(family, weight, style string) (string, bool) {
	id, ok := LookupFontsourceID(family)
	if !ok {
		return "", false
	}
	w := discreteWeight(weight)
	s := "normal"
	if normalizeStyle(style) == "italic" {
		s = "italic"
	}
	return "https://cdn.jsdelivr.net/fontsource/fonts/" + id + "@latest/latin-" + w + "-" + s + ".woff2", true
}

func isGoogleFontURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "fonts.gstatic.com" || strings.HasSuffix(host, ".gstatic.com")
}

func fetchText(ctx context.Context, raw, userAgent string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("Accept", "text/css,*/*;q=0.1")
	req.Header.Set("User-Agent", userAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode < 200 || res.StatusCode >= 300 {
		if res != nil {
			_ = res.Body.Close()
		}
		return "", false
	}
	defer func() { _ = res.Body.Close() }()
	ct := res.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(ct), "image/") ||
		strings.HasPrefix(strings.ToLower(ct), "video/") ||
		strings.HasPrefix(strings.ToLower(ct), "audio/") {
		return "", false
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2_000_000))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func fetchFontFile(ctx context.Context, raw, userAgent string) (*FontFile, error) {
	if !isFontURL(raw) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, nil
	}
	req.Header.Set("Accept", "font/woff2,font/woff,application/font-woff,application/octet-stream,*/*;q=0.1")
	req.Header.Set("User-Agent", userAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, nil
	}
	ct := res.Header.Get("Content-Type")
	lct := strings.ToLower(ct)
	if strings.HasPrefix(lct, "image/") || strings.HasPrefix(lct, "video/") || strings.HasPrefix(lct, "audio/") {
		return nil, nil
	}
	if cl := res.Header.Get("Content-Length"); cl != "" {
		if n, err := strconv.Atoi(cl); err == nil && n > maxFileBytes {
			return nil, nil
		}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxFileBytes+1))
	if err != nil || len(b) == 0 || len(b) > maxFileBytes {
		return nil, nil
	}
	if !looksLikeFontBuffer(b) {
		return nil, nil
	}
	ext := extFromURLOrType(raw, ct)
	return &FontFile{Buffer: b, ContentType: contentTypeForExt(ext), Ext: ext}, nil
}

func mergeFaces(faces []RawFontFace) []RawFontFace {
	m := map[string]*RawFontFace{}
	order := []string{}
	for _, face := range faces {
		key := faceKey(face.Family, face.Weight, face.Style)
		if existing, ok := m[key]; ok {
			seen := map[string]struct{}{}
			for _, u := range existing.SrcURLs {
				seen[u] = struct{}{}
			}
			for _, u := range face.SrcURLs {
				if _, ok := seen[u]; !ok {
					existing.SrcURLs = append(existing.SrcURLs, u)
					seen[u] = struct{}{}
				}
			}
			if existing.UnicodeRange == nil && face.UnicodeRange != nil {
				existing.UnicodeRange = face.UnicodeRange
			}
			continue
		}
		cp := face
		cp.SrcURLs = append([]string{}, face.SrcURLs...)
		m[key] = &cp
		order = append(order, key)
	}
	out := make([]RawFontFace, 0, len(order))
	for _, k := range order {
		out = append(out, *m[k])
	}
	return out
}

func markUsed(face RawFontFace, usedFamilies map[string]struct{}, documentFonts []DocumentFont) bool {
	fam := familyKey(face.Family)
	if _, ok := usedFamilies[fam]; ok {
		return true
	}
	for _, df := range documentFonts {
		if familyKey(df.Family) != fam {
			continue
		}
		if df.Status != "" && df.Status != "loaded" && df.Status != "loading" {
			continue
		}
		w := normalizeWeight(df.Weight)
		s := normalizeStyle(df.Style)
		if w == face.Weight && s == face.Style {
			return true
		}
		if df.Status == "loaded" {
			return true
		}
	}
	_, ok := usedFamilies[fam]
	return ok
}

// EnrichFontInventory fetches cross-origin stylesheet CSS to expand @font-face inventory.
func EnrichFontInventory(ctx context.Context, inventory FontInventory, pageURL string, opts FontFetchOptions) FontInventory {
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = DefaultFontUserAgent
	}
	faces := append([]RawFontFace{}, inventory.Faces...)
	seenSheets := map[string]struct{}{}
	base, _ := url.Parse(pageURL)
	for _, href := range inventory.StylesheetURLs {
		var abs string
		if base != nil {
			if ref, err := url.Parse(href); err == nil {
				abs = base.ResolveReference(ref).String()
			} else {
				continue
			}
		} else {
			abs = href
		}
		if _, ok := seenSheets[abs]; ok {
			continue
		}
		seenSheets[abs] = struct{}{}
		css, ok := fetchText(ctx, abs, userAgent)
		if !ok {
			continue
		}
		faces = append(faces, ParseFontFacesFromCSS(css, abs)...)
	}
	inventory.Faces = mergeFaces(faces)
	return inventory
}

// ResolveFontFaces resolves faces to CDN URLs or (opt-in) downloaded assets.
func ResolveFontFaces(ctx context.Context, inventory FontInventory, opts ResolveFontFacesOptions) []skrubextracts.FontAsset {
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = DefaultFontUserAgent
	}
	onFontFile := opts.OnFontFile
	if onFontFile == nil {
		onFontFile = func(ctx context.Context, fontURL string) (*FontFile, error) {
			return fetchFontFile(ctx, fontURL, userAgent)
		}
	}
	usedFamilies := map[string]struct{}{}
	for _, f := range inventory.UsedFamilies {
		usedFamilies[familyKey(f)] = struct{}{}
	}
	faces := mergeFaces(inventory.Faces)
	if len(faces) > maxFaces {
		faces = faces[:maxFaces]
	}
	var out []skrubextracts.FontAsset
	totalBytes := 0
	for _, raw := range faces {
		used := markUsed(raw, usedFamilies, inventory.DocumentFonts)
		var preferred string
		for _, u := range raw.SrcURLs {
			if isFontURL(u) {
				preferred = u
				break
			}
		}
		if preferred == "" && len(raw.SrcURLs) > 0 {
			preferred = raw.SrcURLs[0]
		}
		if preferred != "" && isGoogleFontURL(preferred) {
			out = append(out, skrubextracts.FontAsset{
				Face: skrubextracts.FontFace{
					Family: raw.Family, Weight: raw.Weight, Style: raw.Style,
					UnicodeRange: raw.UnicodeRange, URL: preferred,
					Source: skrubextracts.FontSourceGoogle, Used: used,
				},
			})
			continue
		}
		if fsURL, ok := fontsourceURL(raw.Family, raw.Weight, raw.Style); ok {
			out = append(out, skrubextracts.FontAsset{
				Face: skrubextracts.FontFace{
					Family: raw.Family, Weight: raw.Weight, Style: raw.Style,
					UnicodeRange: raw.UnicodeRange, URL: fsURL,
					Source: skrubextracts.FontSourceFontsource, Used: used,
				},
			})
			continue
		}
		if !opts.DownloadFonts || totalBytes >= maxTotalBytes {
			continue
		}
		var downloaded *FontFile
		for _, src := range raw.SrcURLs {
			if !isFontURL(src) {
				continue
			}
			f, _ := onFontFile(ctx, src)
			if f != nil {
				downloaded = f
				break
			}
		}
		if downloaded == nil {
			continue
		}
		if totalBytes+len(downloaded.Buffer) > maxTotalBytes {
			continue
		}
		totalBytes += len(downloaded.Buffer)
		sum := sha256.Sum256(downloaded.Buffer)
		hash := hex.EncodeToString(sum[:])[:16]
		out = append(out, skrubextracts.FontAsset{
			Face: skrubextracts.FontFace{
				Family: raw.Family, Weight: raw.Weight, Style: raw.Style,
				UnicodeRange: raw.UnicodeRange,
				URL:          "pending://" + hash + "." + downloaded.Ext,
				Source:       skrubextracts.FontSourceStored, Used: used,
			},
			Buffer: downloaded.Buffer, ContentType: downloaded.ContentType, KeyExt: downloaded.Ext,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return boolToInt(out[i].Face.Used) > boolToInt(out[j].Face.Used)
	})
	return out
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
