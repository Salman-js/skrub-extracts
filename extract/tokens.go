package extract

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	skrubextracts "github.com/Salman-js/skrub-extracts"
)

// TokenExtractionInput feeds ExtractTokens.
type TokenExtractionInput struct {
	Styles      []skrubextracts.StyleMap
	Stylesheets []string
}

var transparent = map[string]struct{}{
	"transparent":        {},
	"rgba(0, 0, 0, 0)":   {},
	"rgba(0,0,0,0)":      {},
	"hsla(0, 0%, 0%, 0)": {},
	"hsla(0,0%,0%,0)":    {},
}

var noneLike = map[string]struct{}{
	"none": {}, "normal": {}, "0px": {}, "0": {}, "auto": {}, "initial": {}, "inherit": {}, "unset": {},
}

type colorProp struct {
	key  string
	role skrubextracts.ColorRole
}

var colorProps = []colorProp{
	{key: "color", role: skrubextracts.ColorRoleText},
	{key: "backgroundColor", role: skrubextracts.ColorRoleBackground},
	{key: "fill", role: skrubextracts.ColorRoleFill},
	{key: "stroke", role: skrubextracts.ColorRoleFill},
}

type borderColorSide struct {
	color, width, style string
}

var borderColorSides = []borderColorSide{
	{color: "borderTopColor", width: "borderTopWidth", style: "borderTopStyle"},
	{color: "borderRightColor", width: "borderRightWidth", style: "borderRightStyle"},
	{color: "borderBottomColor", width: "borderBottomWidth", style: "borderBottomStyle"},
	{color: "borderLeftColor", width: "borderLeftWidth", style: "borderLeftStyle"},
	{color: "outlineColor", width: "outlineWidth", style: "outlineStyle"},
}

var spacingKeys = []string{
	"paddingTop", "paddingRight", "paddingBottom", "paddingLeft",
	"marginTop", "marginRight", "marginBottom", "marginLeft",
	"gap", "rowGap", "columnGap",
}

var radiusKeys = []string{
	"borderTopLeftRadius", "borderTopRightRadius",
	"borderBottomRightRadius", "borderBottomLeftRadius",
}

var (
	hexColorRE    = regexp.MustCompile(`(?i)^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	rgbRE         = regexp.MustCompile(`(?i)^rgba?\(\s*([.\d]+)\s*,\s*([.\d]+)\s*,\s*([.\d]+)(?:\s*,\s*([.\d]+))?\s*\)$`)
	modernRGBRE   = regexp.MustCompile(`(?i)^rgba?\(\s*([.\d]+)\s+([.\d]+)\s+([.\d]+)(?:\s*/\s*([.\d%]+))?\s*\)$`)
	shadowColorRE = regexp.MustCompile(`(?i)(rgba?\([^)]+\)|hsla?\([^)]+\)|#[0-9a-f]{3,8})`)
	lengthRE      = regexp.MustCompile(`(?i)^(-?\d+(?:\.\d+)?)(px|rem|em|%|vh|vw)$`)
	zeroLengthRE  = regexp.MustCompile(`(?i)^-?0*\.?0*(px|em|rem|%)?$`)
	mediaQueryRE  = regexp.MustCompile(`(?i)@media[^{]*?\((?:min|max)-width\s*:\s*([^)]+)\)`)
	containerRE   = regexp.MustCompile(`(?i)@container[^{]*?\((?:min|max)-width\s*:\s*([^)]+)\)`)
)

// IsBorderSideInvisible reports when width is 0 or style is none/hidden.
func IsBorderSideInvisible(width, style string) bool {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "none" || s == "hidden" {
		return true
	}
	w := strings.ToLower(strings.TrimSpace(width))
	if w != "" && (w == "none" || zeroLengthRE.MatchString(w)) {
		return true
	}
	return false
}

func clamp01(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	if n < 0 {
		return 0
	}
	if n > 1 {
		return 1
	}
	return n
}

func channelToHex(n float64) string {
	v := int(math.Round(clamp01(n/255) * 255))
	return strings.ToLower(strconv.FormatInt(int64(v), 16))
}

func pad2(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

// CanonicalizeColor normalizes color strings to #rrggbb / #rrggbbaa / raw.
func CanonicalizeColor(raw string) (string, bool) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" || value == "currentcolor" {
		return "", false
	}
	if _, ok := transparent[value]; ok {
		return "", false
	}

	if hexColorRE.MatchString(value) {
		if len(value) == 4 {
			r, g, b := string(value[1]), string(value[2]), string(value[3])
			return "#" + r + r + g + g + b + b, true
		}
		if len(value) == 5 {
			r, g, b, a := string(value[1]), string(value[2]), string(value[3]), string(value[4])
			return "#" + r + r + g + g + b + b + a + a, true
		}
		return value, true
	}

	if m := rgbRE.FindStringSubmatch(value); m != nil {
		r, _ := strconv.ParseFloat(m[1], 64)
		g, _ := strconv.ParseFloat(m[2], 64)
		b, _ := strconv.ParseFloat(m[3], 64)
		a := 1.0
		if m[4] != "" {
			a, _ = strconv.ParseFloat(m[4], 64)
		}
		if math.IsNaN(r) || math.IsNaN(g) || math.IsNaN(b) || math.IsNaN(a) {
			return "", false
		}
		if a <= 0 {
			return "", false
		}
		if a >= 1 {
			return "#" + pad2(channelToHex(r)) + pad2(channelToHex(g)) + pad2(channelToHex(b)), true
		}
		aa := pad2(strings.ToLower(strconv.FormatInt(int64(math.Round(clamp01(a)*255)), 16)))
		return "#" + pad2(channelToHex(r)) + pad2(channelToHex(g)) + pad2(channelToHex(b)) + aa, true
	}

	if m := modernRGBRE.FindStringSubmatch(value); m != nil {
		r, _ := strconv.ParseFloat(m[1], 64)
		g, _ := strconv.ParseFloat(m[2], 64)
		b, _ := strconv.ParseFloat(m[3], 64)
		a := 1.0
		if m[4] != "" {
			if strings.HasSuffix(m[4], "%") {
				a, _ = strconv.ParseFloat(strings.TrimSuffix(m[4], "%"), 64)
				a /= 100
			} else {
				a, _ = strconv.ParseFloat(m[4], 64)
			}
		}
		if math.IsNaN(r) || math.IsNaN(g) || math.IsNaN(b) || math.IsNaN(a) {
			return "", false
		}
		if a <= 0 {
			return "", false
		}
		if a >= 1 {
			return "#" + pad2(channelToHex(r)) + pad2(channelToHex(g)) + pad2(channelToHex(b)), true
		}
		aa := pad2(strings.ToLower(strconv.FormatInt(int64(math.Round(clamp01(a)*255)), 16)))
		return "#" + pad2(channelToHex(r)) + pad2(channelToHex(g)) + pad2(channelToHex(b)) + aa, true
	}

	return value, true
}

func extractShadowColors(shadow string) []string {
	var colors []string
	for _, m := range shadowColorRE.FindAllStringSubmatch(shadow, -1) {
		if c, ok := CanonicalizeColor(m[1]); ok {
			colors = append(colors, c)
		}
	}
	return colors
}

func bumpCount(m map[string]int, key string, by int) {
	if key == "" {
		return
	}
	m[key] += by
}

func isUselessLength(value string) bool {
	if value == "" {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(value))
	if _, ok := noneLike[v]; ok {
		return true
	}
	return v == "0px" || v == "0%"
}

func normalizeLength(value string) (string, bool) {
	v := strings.TrimSpace(value)
	if isUselessLength(v) {
		return "", false
	}
	if m := lengthRE.FindStringSubmatch(v); m != nil {
		num, err := strconv.ParseFloat(m[1], 64)
		if err != nil || math.IsInf(num, 0) {
			return "", false
		}
		unit := strings.ToLower(m[2])
		var rounded string
		if num == math.Trunc(num) {
			rounded = strconv.FormatInt(int64(num), 10)
		} else {
			rounded = strconv.FormatFloat(num, 'f', 2, 64)
			rounded = strings.TrimRight(strings.TrimRight(rounded, "0"), ".")
		}
		return rounded + unit, true
	}
	return v, true
}

func primaryFontFamily(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	first := strings.TrimSpace(strings.Split(raw, ",")[0])
	first = strings.Trim(first, `"'`)
	if first == "" || strings.EqualFold(first, "inherit") {
		return "", false
	}
	return first, true
}

// SplitCSSList splits a CSS comma list without breaking parentheses or quotes.
func SplitCSSList(value string) []string {
	var out []string
	if value == "" {
		return out
	}
	depth := 0
	var quote byte
	var cur strings.Builder
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if quote != 0 {
			cur.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
			cur.WriteByte(ch)
		case '(':
			depth++
			cur.WriteByte(ch)
		case ')':
			if depth > 0 {
				depth--
			}
			cur.WriteByte(ch)
		case ',':
			if depth == 0 {
				t := strings.TrimSpace(cur.String())
				if t != "" {
					out = append(out, t)
				}
				cur.Reset()
			} else {
				cur.WriteByte(ch)
			}
		default:
			cur.WriteByte(ch)
		}
	}
	if last := strings.TrimSpace(cur.String()); last != "" {
		out = append(out, last)
	}
	return out
}

func parseTransitionList(duration, timing, delay string) []skrubextracts.MotionToken {
	var out []skrubextracts.MotionToken
	for _, d := range SplitCSSList(duration) {
		if !isUselessLength(d) && d != "0s" && d != "0ms" {
			out = append(out, skrubextracts.MotionToken{Property: "duration", Value: d})
		}
	}
	for _, t := range SplitCSSList(timing) {
		if t != "" && t != "initial" && t != "inherit" && t != "unset" {
			out = append(out, skrubextracts.MotionToken{Property: "timingFunction", Value: t})
		}
	}
	for _, d := range SplitCSSList(delay) {
		if d != "" && d != "0s" && d != "0ms" && !isUselessLength(d) {
			out = append(out, skrubextracts.MotionToken{Property: "delay", Value: d})
		}
	}
	return out
}

func scaleFromMap(m map[string]int) []skrubextracts.ScaleToken {
	out := make([]skrubextracts.ScaleToken, 0, len(m))
	for v, c := range m {
		out = append(out, skrubextracts.ScaleToken{Value: v, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	return out
}

// ExtractBreakpointsFromCSS extracts breakpoints from stylesheet text.
func ExtractBreakpointsFromCSS(cssTexts []string) []skrubextracts.BreakpointToken {
	seen := map[string]skrubextracts.BreakpointToken{}
	for _, css := range cssTexts {
		for _, m := range mediaQueryRE.FindAllStringSubmatch(css, -1) {
			if value, ok := normalizeLength(strings.TrimSpace(m[1])); ok {
				key := "media:" + value
				if _, exists := seen[key]; !exists {
					seen[key] = skrubextracts.BreakpointToken{Value: value, Source: "media_query"}
				}
			}
		}
		for _, m := range containerRE.FindAllStringSubmatch(css, -1) {
			if value, ok := normalizeLength(strings.TrimSpace(m[1])); ok {
				key := "container:" + value
				if _, exists := seen[key]; !exists {
					seen[key] = skrubextracts.BreakpointToken{Value: value, Source: "container"}
				}
			}
		}
	}
	out := make([]skrubextracts.BreakpointToken, 0, len(seen))
	for _, bp := range seen {
		out = append(out, bp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Value < out[j].Value })
	return out
}

func addRole(roles map[string]map[skrubextracts.ColorRole]struct{}, color string, role skrubextracts.ColorRole) {
	if roles[color] == nil {
		roles[color] = map[skrubextracts.ColorRole]struct{}{}
	}
	roles[color][role] = struct{}{}
}

// ExtractTokens builds a DesignTokens inventory from computed styles.
func ExtractTokens(input TokenExtractionInput) skrubextracts.DesignTokens {
	colorCounts := map[string]int{}
	colorRoles := map[string]map[skrubextracts.ColorRole]struct{}{}
	type typoEntry struct {
		token skrubextracts.TypographyToken
		count int
	}
	typographyCounts := map[string]*typoEntry{}
	fontSet := map[string]int{}
	spacing := map[string]int{}
	radii := map[string]int{}
	shadows := map[string]int{}
	borders := map[string]int{}
	motion := map[string]*skrubextracts.MotionToken{}

	for _, style := range input.Styles {
		for _, cp := range colorProps {
			raw := style[cp.key]
			if raw == "" {
				continue
			}
			color, ok := CanonicalizeColor(raw)
			if !ok {
				continue
			}
			bumpCount(colorCounts, color, 1)
			addRole(colorRoles, color, cp.role)
		}
		for _, side := range borderColorSides {
			raw := style[side.color]
			if raw == "" {
				continue
			}
			if IsBorderSideInvisible(style[side.width], style[side.style]) {
				continue
			}
			color, ok := CanonicalizeColor(raw)
			if !ok {
				continue
			}
			bumpCount(colorCounts, color, 1)
			addRole(colorRoles, color, skrubextracts.ColorRoleBorder)
		}
		for _, shadowKey := range []string{"boxShadow", "textShadow"} {
			raw := style[shadowKey]
			if raw == "" || raw == "none" {
				continue
			}
			bumpCount(shadows, raw, 1)
			for _, c := range extractShadowColors(raw) {
				bumpCount(colorCounts, c, 1)
				addRole(colorRoles, c, skrubextracts.ColorRoleShadow)
			}
		}
		if bgImage := style["backgroundImage"]; bgImage != "" && bgImage != "none" {
			for _, c := range extractShadowColors(bgImage) {
				bumpCount(colorCounts, c, 1)
				addRole(colorRoles, c, skrubextracts.ColorRoleBackground)
			}
		}

		fontFamily, ok := primaryFontFamily(style["fontFamily"])
		if ok {
			bumpCount(fontSet, fontFamily, 1)
		}
		fontSize := style["fontSize"]
		fontWeight := style["fontWeight"]
		if ok && fontSize != "" && fontWeight != "" {
			lineHeight := style["lineHeight"]
			if lineHeight == "" {
				lineHeight = "normal"
			}
			letterSpacing := style["letterSpacing"]
			if letterSpacing == "" {
				letterSpacing = "normal"
			}
			typoKey := strings.Join([]string{fontFamily, fontSize, fontWeight, lineHeight, letterSpacing}, "|")
			if existing := typographyCounts[typoKey]; existing != nil {
				existing.count++
			} else {
				typographyCounts[typoKey] = &typoEntry{
					count: 1,
					token: skrubextracts.TypographyToken{
						FontFamily:    fontFamily,
						FontSize:      fontSize,
						FontWeight:    fontWeight,
						LineHeight:    lineHeight,
						LetterSpacing: letterSpacing,
					},
				}
			}
		}

		for _, key := range spacingKeys {
			if n, ok := normalizeLength(style[key]); ok {
				bumpCount(spacing, n, 1)
			}
		}
		for _, key := range radiusKeys {
			if n, ok := normalizeLength(style[key]); ok {
				bumpCount(radii, n, 1)
			}
		}

		sideStyles := []struct{ width, style string }{
			{style["borderTopWidth"], style["borderTopStyle"]},
			{style["borderRightWidth"], style["borderRightStyle"]},
			{style["borderBottomWidth"], style["borderBottomStyle"]},
			{style["borderLeftWidth"], style["borderLeftStyle"]},
		}
		for _, side := range sideStyles {
			borderStyle := strings.ToLower(strings.TrimSpace(side.style))
			if borderStyle == "" || borderStyle == "none" || borderStyle == "hidden" {
				continue
			}
			n, ok := normalizeLength(side.width)
			if !ok || n == "0" || n == "0px" {
				continue
			}
			bumpCount(borders, n, 1)
		}
		outlineStyle := strings.ToLower(strings.TrimSpace(style["outlineStyle"]))
		if outlineStyle != "" && outlineStyle != "none" && outlineStyle != "hidden" {
			if n, ok := normalizeLength(style["outlineWidth"]); ok && n != "0" && n != "0px" {
				bumpCount(borders, n, 1)
			}
		}

		for _, item := range parseTransitionList(style["transitionDuration"], style["transitionTimingFunction"], style["transitionDelay"]) {
			key := item.Property + "|" + item.Value
			if existing := motion[key]; existing != nil {
				existing.Count++
			} else {
				m := item
				m.Count = 1
				motion[key] = &m
			}
		}
		for _, item := range parseTransitionList(style["animationDuration"], style["animationTimingFunction"], style["animationDelay"]) {
			key := item.Property + "|" + item.Value
			if existing := motion[key]; existing != nil {
				existing.Count++
			} else {
				m := item
				m.Count = 1
				motion[key] = &m
			}
		}
	}

	totalColorMentions := 0
	for _, c := range colorCounts {
		totalColorMentions += c
	}
	if totalColorMentions == 0 {
		totalColorMentions = 1
	}

	colors := make([]skrubextracts.ColorToken, 0, len(colorCounts))
	for value, count := range colorCounts {
		rolesSet := colorRoles[value]
		roles := make([]skrubextracts.ColorRole, 0, len(rolesSet))
		if len(rolesSet) == 0 {
			roles = append(roles, skrubextracts.ColorRoleOther)
		} else {
			for r := range rolesSet {
				roles = append(roles, r)
			}
			sort.Slice(roles, func(i, j int) bool { return roles[i] < roles[j] })
		}
		share := float64(count) / float64(totalColorMentions)
		share, _ = strconv.ParseFloat(strconv.FormatFloat(share, 'f', 4, 64), 64)
		colors = append(colors, skrubextracts.ColorToken{
			Value: value, Count: count, UsageShare: share, Roles: roles,
		})
	}
	sort.Slice(colors, func(i, j int) bool {
		if colors[i].Count != colors[j].Count {
			return colors[i].Count > colors[j].Count
		}
		return colors[i].Value < colors[j].Value
	})

	typography := make([]skrubextracts.TypographyToken, 0, len(typographyCounts))
	for _, e := range typographyCounts {
		t := e.token
		t.Count = e.count
		typography = append(typography, t)
	}
	sort.Slice(typography, func(i, j int) bool {
		if typography[i].Count != typography[j].Count {
			return typography[i].Count > typography[j].Count
		}
		return typography[i].FontSize < typography[j].FontSize
	})

	type fontPair struct {
		name  string
		count int
	}
	fonts := make([]fontPair, 0, len(fontSet))
	for name, c := range fontSet {
		fonts = append(fonts, fontPair{name, c})
	}
	sort.Slice(fonts, func(i, j int) bool {
		if fonts[i].count != fonts[j].count {
			return fonts[i].count > fonts[j].count
		}
		return fonts[i].name < fonts[j].name
	})
	fontNames := make([]string, len(fonts))
	for i, f := range fonts {
		fontNames[i] = f.name
	}

	motionTokens := make([]skrubextracts.MotionToken, 0, len(motion))
	for _, m := range motion {
		motionTokens = append(motionTokens, *m)
	}
	sort.Slice(motionTokens, func(i, j int) bool {
		if motionTokens[i].Count != motionTokens[j].Count {
			return motionTokens[i].Count > motionTokens[j].Count
		}
		if motionTokens[i].Property != motionTokens[j].Property {
			return motionTokens[i].Property < motionTokens[j].Property
		}
		return motionTokens[i].Value < motionTokens[j].Value
	})

	shadowTokens := make([]skrubextracts.ShadowToken, 0)
	for _, s := range scaleFromMap(shadows) {
		shadowTokens = append(shadowTokens, skrubextracts.ShadowToken(s))
	}

	return skrubextracts.DesignTokens{
		Colors:      colors,
		Typography:  typography,
		Spacing:     scaleFromMap(spacing),
		Radii:       scaleFromMap(radii),
		Shadows:     shadowTokens,
		Borders:     scaleFromMap(borders),
		Motion:      motionTokens,
		Breakpoints: ExtractBreakpointsFromCSS(input.Stylesheets),
		Fonts:       fontNames,
	}
}
