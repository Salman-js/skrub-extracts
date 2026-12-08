// Package js holds go:embed assets for in-page browser scripts.
package js

import _ "embed"

// CollectPage is the in-page DOM/style collector adapted from skrub-extract.
//
//go:embed collect_page.js
var CollectPage string

// AwakenLazy scrolls the document to force lazy/reveal-on-scroll content to paint.
const AwakenLazy = `(async () => {
  const maxY = Math.min(
    Math.max(
      document.documentElement.scrollHeight,
      document.body?.scrollHeight ?? 0,
    ),
    14000,
  );
  const step = Math.max(600, Math.floor(window.innerHeight * 0.85));
  for (let y = 0; y < maxY; y += step) {
    window.scrollTo(0, y);
    await new Promise((r) => setTimeout(r, 120));
  }
  window.scrollTo(0, 0);
  await new Promise((r) => setTimeout(r, 150));
})()`

// ReadElement is the on-demand inspect element reader (adapted from TS inspect.ts).
//
//go:embed read_element.js
var ReadElement string
