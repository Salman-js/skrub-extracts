package extract

import (
	"context"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// Common CMP root / accept selectors — best-effort, short budget.
var cmpSelectors = []string{
	"#onetrust-accept-btn-handler",
	"#onetrust-banner-sdk .onetrust-close-btn-handler",
	"#CybotCookiebotDialogBodyLevelButtonLevelOptinAllowAll",
	"#CybotCookiebotDialogBodyButtonAccept",
	"#didomi-notice-agree-button",
	".didomi-continue-without-agreeing",
	"#qc-cmp2-ui button[mode='primary']",
	".qc-cmp2-summary-buttons button[mode='primary']",
	"#truste-consent-button",
	".trustarc-agree-btn",
	"#usercentrics-root [data-testid='uc-accept-all-button']",
	"button#accept-cookies",
	`button[aria-label*='Accept' i]`,
	`button[aria-label*='Agree' i]`,
}

const acceptTextSource = `^(accept( all)?|agree( and (?:proceed|continue))?|allow( all)?|got it|i agree|ok(ay)?|consent)$`

// DismissConsentBanners dismisses cookie / consent banners when present.
// Never panics; capped budget.
func DismissConsentBanners(ctx context.Context, page *rod.Page, budget time.Duration) {
	if budget <= 0 {
		budget = 2500 * time.Millisecond
	}
	deadline := time.Now().Add(budget)
	_ = ctx

	for _, sel := range cmpSelectors {
		if time.Now().After(deadline) {
			return
		}
		el, err := page.Timeout(800 * time.Millisecond).Element(sel)
		if err != nil || el == nil {
			continue
		}
		vis, err := el.Visible()
		if err != nil || !vis {
			continue
		}
		if err := el.Click(proto.InputMouseButtonLeft, 1); err == nil {
			time.Sleep(150 * time.Millisecond)
			return
		}
	}

	if time.Now().After(deadline) {
		return
	}
	_, _ = page.Eval(`(patternSource) => {
      const re = new RegExp(patternSource, "i");
      const buttons = Array.from(document.querySelectorAll("button, [role='button'], a"));
      for (const el of buttons) {
        const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
        if (!text || text.length > 40) continue;
        if (!re.test(text)) continue;
        const rect = el.getBoundingClientRect();
        if (rect.bottom < 0 || rect.top > window.innerHeight) continue;
        if (rect.width < 2 || rect.height < 2) continue;
        el.click();
        return;
      }
    }`, acceptTextSource)
}
