package capture

import (
	"time"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

var pseudoMap = []struct {
	Name skrubextracts.ComponentStateName
	CDP  string
}{
	{skrubextracts.StateHover, "hover"},
	{skrubextracts.StateFocus, "focus"},
	{skrubextracts.StateFocusVisible, "focus-visible"},
	{skrubextracts.StateActive, "active"},
}

func focusOutlineMeaningful(styles skrubextracts.StyleMap) bool {
	outlineStyle := styles["outlineStyle"]
	if outlineStyle == "" || outlineStyle == "none" {
		return false
	}
	width := styles["outlineWidth"]
	if width == "" {
		width = "0px"
	}
	if width == "0px" || width == "0" {
		return false
	}
	return true
}

func stripNonMeaningfulFocus(styles, baseline skrubextracts.StyleMap) skrubextracts.StyleMap {
	out := make(skrubextracts.StyleMap, len(styles))
	for k, v := range styles {
		out[k] = v
	}
	if !focusOutlineMeaningful(out) {
		delete(out, "outlineColor")
		delete(out, "outlineWidth")
		delete(out, "outlineStyle")
		delete(out, "outlineOffset")
	}
	changed := false
	for k, v := range out {
		if baseline[k] != v {
			changed = true
			break
		}
	}
	if !changed {
		return skrubextracts.StyleMap{}
	}
	return out
}

// ResolveBackendNodeID resolves a CSS selector to a CDP backend node id.
func intPtr(v int) *int { return &v }

func ResolveBackendNodeID(page *rod.Page, selector string) (proto.DOMBackendNodeID, error) {
	doc, err := proto.DOMGetDocument{Depth: intPtr(0)}.Call(page)
	if err != nil {
		return 0, err
	}
	q, err := proto.DOMQuerySelector{NodeID: doc.Root.NodeID, Selector: selector}.Call(page)
	if err != nil || q.NodeID == 0 {
		return 0, err
	}
	desc, err := proto.DOMDescribeNode{NodeID: q.NodeID}.Call(page)
	if err != nil {
		return 0, err
	}
	return desc.Node.BackendNodeID, nil
}

// ReadComputedViaCDP reads computed styles for a DOM node via CDP.
func ReadComputedViaCDP(page *rod.Page, nodeID proto.DOMNodeID, keys []string) skrubextracts.StyleMap {
	_, _ = proto.CSSGetMatchedStylesForNode{NodeID: nodeID}.Call(page)
	res, err := proto.CSSGetComputedStyleForNode{NodeID: nodeID}.Call(page)
	if err != nil {
		return skrubextracts.StyleMap{}
	}
	m := map[string]string{}
	for _, e := range res.ComputedStyle {
		m[e.Name] = e.Value
	}
	out := skrubextracts.StyleMap{}
	for _, key := range keys {
		cssKey := camelToKebab(key)
		if val, ok := m[cssKey]; ok && val != "" {
			out[key] = val
		}
	}
	return out
}

func camelToKebab(key string) string {
	var b []byte
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c >= 'A' && c <= 'Z' {
			b = append(b, '-', c+'a'-'A')
		} else {
			b = append(b, c)
		}
	}
	return string(b)
}

// CapturePseudoStates force-applies pseudo classes and reads computed styles.
func CapturePseudoStates(
	page *rod.Page,
	candidates []skrubextracts.DomElementSnapshot,
	budget time.Duration,
) map[string]map[skrubextracts.ComponentStateName]skrubextracts.StyleMap {
	stateStyles := map[string]map[skrubextracts.ComponentStateName]skrubextracts.StyleMap{}
	deadline := time.Now().Add(budget)

	_, _ = page.Eval(`() => {
      const s = document.createElement('style');
      s.textContent = '*,*::before,*::after{transition:none!important;animation:none!important;}';
      document.documentElement.appendChild(s);
    }`)

	_ = proto.DOMEnable{}.Call(page)
	_ = proto.CSSEnable{}.Call(page)

	for _, el := range candidates {
		if time.Now().After(deadline) {
			break
		}
		doc, err := proto.DOMGetDocument{Depth: intPtr(0)}.Call(page)
		if err != nil {
			continue
		}
		q, err := proto.DOMQuerySelector{NodeID: doc.Root.NodeID, Selector: el.Selector}.Call(page)
		if err != nil || q.NodeID == 0 {
			continue
		}
		nodeID := q.NodeID
		perState := map[skrubextracts.ComponentStateName]skrubextracts.StyleMap{}
		baseline := el.Styles

		for _, pseudo := range pseudoMap {
			if time.Now().After(deadline) {
				break
			}
			err := proto.CSSForcePseudoState{
				NodeID:              nodeID,
				ForcedPseudoClasses: []string{pseudo.CDP},
			}.Call(page)
			if err != nil {
				_ = proto.CSSForcePseudoState{NodeID: nodeID, ForcedPseudoClasses: []string{}}.Call(page)
				continue
			}
			time.Sleep(16 * time.Millisecond)
			styles := ReadComputedViaCDP(page, nodeID, skrubextracts.StyleKeys)
			if pseudo.Name == skrubextracts.StateFocus || pseudo.Name == skrubextracts.StateFocusVisible {
				styles = stripNonMeaningfulFocus(styles, baseline)
				if len(styles) > 0 {
					bgOnly := true
					for k := range styles {
						if k != "backgroundColor" && k != "backgroundImage" && k != "color" {
							bgOnly = false
							break
						}
					}
					if bgOnly && !focusOutlineMeaningful(styles) {
						if styles["backgroundColor"] != baseline["backgroundColor"] {
							styles = skrubextracts.StyleMap{}
						}
					}
				}
			}
			if len(styles) > 0 {
				perState[pseudo.Name] = styles
			}
			_ = proto.CSSForcePseudoState{NodeID: nodeID, ForcedPseudoClasses: []string{}}.Call(page)
		}

		if el.Disabled {
			perState[skrubextracts.StateDisabled] = cloneStyleMap(el.Styles)
		}
		if len(perState) > 0 {
			stateStyles[el.ID] = perState
		}
	}
	return stateStyles
}

func cloneStyleMap(src skrubextracts.StyleMap) skrubextracts.StyleMap {
	out := make(skrubextracts.StyleMap, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
