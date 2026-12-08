package extract

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"

	skrubextracts "github.com/Salman-js/skrub-extracts"
)

// ComponentDetectionInput feeds ExtractComponents.
type ComponentDetectionInput struct {
	Elements    []skrubextracts.DomElementSnapshot
	StateStyles map[string]map[skrubextracts.ComponentStateName]skrubextracts.StyleMap
}

var styleHashKeys = []string{
	"color",
	"backgroundColor",
	"borderTopColor",
	"borderTopWidth",
	"borderTopStyle",
	"borderTopLeftRadius",
	"boxShadow",
	"fontFamily",
	"fontSize",
	"fontWeight",
	"lineHeight",
	"letterSpacing",
	"paddingTop",
	"paddingRight",
	"paddingBottom",
	"paddingLeft",
	"textTransform",
	"opacity",
}

func normalizeClassName(className *string) string {
	if className == nil {
		return ""
	}
	return strings.ToLower(*className)
}

func hasClassHint(className string, hints []string) bool {
	for _, h := range hints {
		if strings.Contains(className, h) {
			return true
		}
	}
	return false
}

func area(box skrubextracts.BoxRect) float64 {
	w, h := box.Width, box.Height
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return w * h
}

func strPtrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// DetectComponentKind heuristically classifies a DOM snapshot.
func DetectComponentKind(el skrubextracts.DomElementSnapshot) (skrubextracts.ComponentKind, bool) {
	tag := strings.ToLower(el.TagName)
	role := strings.ToLower(strPtrVal(el.Role))
	cls := normalizeClassName(el.ClassName)
	typ := strings.ToLower(strPtrVal(el.Type))

	if tag == "h1" || tag == "h2" || tag == "h3" || tag == "h4" || tag == "h5" || tag == "h6" || role == "heading" {
		return skrubextracts.KindHeading, true
	}
	if tag == "button" || role == "button" || typ == "button" || typ == "submit" {
		return skrubextracts.KindButton, true
	}
	if tag == "input" {
		switch typ {
		case "checkbox":
			return skrubextracts.KindCheckbox, true
		case "radio":
			return skrubextracts.KindRadio, true
		case "submit", "button", "reset":
			return skrubextracts.KindButton, true
		case "hidden", "file":
			return "", false
		default:
			return skrubextracts.KindInput, true
		}
	}
	if tag == "textarea" {
		return skrubextracts.KindTextarea, true
	}
	if tag == "select" || role == "listbox" {
		return skrubextracts.KindSelect, true
	}
	if role == "combobox" && tag != "input" && tag != "button" {
		return skrubextracts.KindSelect, true
	}
	if tag == "a" || role == "link" {
		if hasClassHint(cls, []string{"nav-item", "navitem", "menu-item", "menuitem"}) || role == "menuitem" {
			return skrubextracts.KindNavItem, true
		}
		return skrubextracts.KindLink, true
	}
	if role == "menuitem" || hasClassHint(cls, []string{"nav-item", "navitem", "menu-item"}) {
		return skrubextracts.KindNavItem, true
	}
	if role == "badge" || (hasClassHint(cls, []string{"badge", "chip", "tag", "pill"}) &&
		el.Box.Height > 0 && el.Box.Height <= 40 && el.Box.Width <= 220) {
		return skrubextracts.KindBadge, true
	}
	if tag == "article" || role == "article" || (hasClassHint(cls, []string{"card", "panel", "tile"}) && area(el.Box) >= 12000) {
		return skrubextracts.KindCard, true
	}
	if hasClassHint(cls, []string{"btn", "button"}) && role != "link" {
		return skrubextracts.KindButton, true
	}
	if hasClassHint(cls, []string{"input", "form-control", "textfield"}) && tag != "button" {
		return skrubextracts.KindInput, true
	}
	return "", false
}

// DefaultName builds a human-readable component name.
func DefaultName(kind skrubextracts.ComponentKind, el skrubextracts.DomElementSnapshot) string {
	text := strings.Join(strings.Fields(strings.TrimSpace(strPtrVal(el.TextSample))), " ")
	if len(text) > 40 {
		text = text[:40]
	}
	if text != "" {
		return string(kind) + ": " + text
	}
	if el.IDAttr != nil && *el.IDAttr != "" {
		return string(kind) + ": #" + *el.IDAttr
	}
	if el.ClassName != nil {
		parts := strings.Fields(*el.ClassName)
		if len(parts) > 0 {
			return string(kind) + ": ." + parts[0]
		}
	}
	return string(kind)
}

// ComponentContentHash returns a stable content identity (cmp_…).
func ComponentContentHash(kind skrubextracts.ComponentKind, tagName string, className *string, styleVariantHash string, textSample *string) string {
	text := strings.Join(strings.Fields(strings.TrimSpace(strPtrVal(textSample))), " ")
	if len(text) > 200 {
		text = text[:200]
	}
	payload := strings.Join([]string{
		string(kind),
		strings.ToLower(tagName),
		normalizeClassName(className),
		styleVariantHash,
		text,
	}, "|")
	sum := sha1.Sum([]byte(payload))
	return "cmp_" + hex.EncodeToString(sum[:])[:12]
}

// StyleVariantHash returns a stable hash of normalized style keys.
func StyleVariantHash(styles skrubextracts.StyleMap) string {
	parts := make([]string, 0, len(styleHashKeys))
	for _, key := range styleHashKeys {
		raw := styles[key]
		normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), " ")
		parts = append(parts, key+"="+normalized)
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])[:12]
}

func cloneStyles(src skrubextracts.StyleMap) skrubextracts.StyleMap {
	out := make(skrubextracts.StyleMap, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func mergeStyles(base, over skrubextracts.StyleMap) skrubextracts.StyleMap {
	out := cloneStyles(base)
	for k, v := range over {
		out[k] = v
	}
	return out
}

// BuildStates attaches default + pseudo states for a component.
func BuildStates(el skrubextracts.DomElementSnapshot, stateStyles map[skrubextracts.ComponentStateName]skrubextracts.StyleMap) []skrubextracts.ComponentState {
	states := []skrubextracts.ComponentState{
		{Name: skrubextracts.StateDefault, Styles: cloneStyles(el.Styles)},
	}
	order := []skrubextracts.ComponentStateName{
		skrubextracts.StateHover,
		skrubextracts.StateFocus,
		skrubextracts.StateFocusVisible,
		skrubextracts.StateActive,
		skrubextracts.StateDisabled,
	}
	for _, name := range order {
		styles := stateStyles[name]
		if len(styles) == 0 {
			continue
		}
		changed := false
		for k, v := range styles {
			if el.Styles[k] != v {
				changed = true
				break
			}
		}
		if !changed && name != skrubextracts.StateDisabled {
			continue
		}
		states = append(states, skrubextracts.ComponentState{
			Name:   name,
			Styles: mergeStyles(el.Styles, styles),
		})
	}
	if el.Disabled {
		hasDisabled := false
		for _, s := range states {
			if s.Name == skrubextracts.StateDisabled {
				hasDisabled = true
				break
			}
		}
		if !hasDisabled {
			states = append(states, skrubextracts.ComponentState{
				Name:   skrubextracts.StateDisabled,
				Styles: cloneStyles(el.Styles),
			})
		}
	}
	return states
}

// ExtractComponents detects components, clusters near-duplicates, attaches states.
func ExtractComponents(input ComponentDetectionInput) []skrubextracts.Component {
	type cand struct {
		el   skrubextracts.DomElementSnapshot
		kind skrubextracts.ComponentKind
		hash string
	}
	var candidates []cand
	for _, el := range input.Elements {
		if !el.Visible {
			continue
		}
		if el.Box.Width < 4 || el.Box.Height < 4 {
			continue
		}
		kind, ok := DetectComponentKind(el)
		if !ok {
			continue
		}
		candidates = append(candidates, cand{el: el, kind: kind, hash: StyleVariantHash(el.Styles)})
	}

	canonicalByCluster := map[string]string{}
	components := make([]skrubextracts.Component, 0, len(candidates))
	for _, c := range candidates {
		clusterKey := string(c.kind) + ":" + c.hash
		existingCanonical, exists := canonicalByCluster[clusterKey]
		isCanonical := !exists
		if isCanonical {
			canonicalByCluster[clusterKey] = c.el.ID
		}

		var stateStyles map[skrubextracts.ComponentStateName]skrubextracts.StyleMap
		if input.StateStyles != nil {
			stateStyles = input.StateStyles[c.el.ID]
		}
		states := BuildStates(c.el, stateStyles)

		snippet := c.el.HTMLSnippet
		if len(snippet) > 8000 {
			snippet = snippet[:8000]
		}
		sel := c.el.Selector
		var variantOf *string
		if !isCanonical {
			v := existingCanonical
			variantOf = &v
		} else {
			variantOf = nil
		}
		// JSON null for canonical — use typed nil pointer; marshal as null via pointer
		comp := skrubextracts.Component{
			ID:          c.el.ID,
			ContentHash: ComponentContentHash(c.kind, c.el.TagName, c.el.ClassName, c.hash, c.el.TextSample),
			Kind:        c.kind,
			Name:        DefaultName(c.kind, c.el),
			TagName:     strings.ToLower(c.el.TagName),
			Selector:    &sel,
			VariantOf:   variantOf,
			States:      states,
			Box:         c.el.Box,
			HTMLSnippet: snippet,
			ClassName:   c.el.ClassName,
			TextSample:  c.el.TextSample,
			Picked:      false,
		}
		components = append(components, comp)
	}
	return components
}
