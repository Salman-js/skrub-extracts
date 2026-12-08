# skrub-extracts

[![CI](https://github.com/Salman-js/skrub-extracts/actions/workflows/ci.yml/badge.svg)](https://github.com/Salman-js/skrub-extracts/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Idiomatic **Go** port of [`skrub-extract`](https://github.com/Salman-js/skrub-extract) — a headless-Chrome engine that measures a site’s design tokens, components, fonts, and hover/focus styles.

The TypeScript package remains the **source of truth**. This repo mirrors its capture pipeline, CLI flags, and JSON output schema so results are interchangeable for the [skrub](https://github.com/Salman-js) product surface.

```bash
go install github.com/Salman-js/skrub-extracts/cmd/skrub-extracts@latest
skrub-extracts https://example.com
```

## Relation to skrub-extract

| | TypeScript (`skrub-extract`) | This repo (`skrub-extracts`) |
|---|---|---|
| Runtime | Node ≥ 22 + Playwright | Go 1.23+ + **go-rod** |
| CLI binary | `skrub-extract` | `skrub-extracts` |
| In-page logic | Playwright `page.evaluate` | Same JS, embedded via `go:embed` |
| Output | `result.json` + optional JPEG | Same schema |
| Fonts | CDN refs by default | Same policy |

## Why go-rod (not chromedp)

We picked **[go-rod](https://github.com/go-rod/rod)** because its Page / Element / Hijack model maps closely onto Playwright (navigation, evaluate, screenshots, CDP sessions). That kept the port faithful: pseudo-state forcing via CDP, clipped JPEG screenshots, and request interception for SSRF all translate with less boilerplate than chromedp’s action-list style. chromedp remains excellent for low-level CDP scripting; rod is the better Playwright stand-in for this engine.

## Install

```bash
# Library + CLI from source
git clone https://github.com/Salman-js/skrub-extracts
cd skrub-extracts
go build -o skrub-extracts ./cmd/skrub-extracts

# Or
go install github.com/Salman-js/skrub-extracts/cmd/skrub-extracts@latest
```

Requires a Chrome/Chromium binary on `PATH` (or go-rod’s downloaded browser). Integration tests skip gracefully when Chrome is missing.

## CLI

```bash
skrub-extracts https://example.com --out ./out
skrub-extracts https://example.com --download-fonts   # YOU own licenses
skrub-extracts --help
```

Flags match the TypeScript CLI where sensible:

| Flag | Meaning |
|---|---|
| `--out <dir>` | Output directory (default `./skrub-extract-out`) |
| `--format <name>` | Reserved for `skrub-exporters` companion (not bundled) |
| `--download-fonts` | Opt-in font binary download |
| `-h, --help` | Help |

Environment:

```bash
EXTRACT_ALLOW_PRIVATE_URLS=true FIXTURES_BASE_URL=http://127.0.0.1:4099 \
  skrub-extracts http://127.0.0.1:4099/showcase/ --out ./out
```

Sample progress:

```text
Capturing http://127.0.0.1:4099/showcase/ …
  stage: opening_page
  stage: reading_styles
  stage: screenshots
  stage: extracting
Wrote ./out/result.json
Wrote ./out/screenshot.jpg
Done: 12 colors, 18 components
```

## Library

```go
package main

import (
	"context"
	"fmt"

	"github.com/Salman-js/skrub-extracts/capture"
	"github.com/Salman-js/skrub-extracts/ssrf"
)

func main() {
	fullPage := true
	ssrfOpts := ssrf.DefaultOptions()
	outcome := capture.Page(context.Background(), capture.Options{
		URL:                "https://example.com",
		FullPageScreenshot: &fullPage,
		SSRF:               &ssrfOpts,
		OnStage:            func(s capture.Stage) { fmt.Println(s) },
	})
	if !outcome.OK {
		panic(outcome.Failure)
	}
	fmt.Println(len(outcome.Payload.Tokens.Colors), "colors")
	fmt.Println(len(outcome.Payload.Components), "components")
}
```

Capture several pages in parallel (Go-native concurrency) without changing per-page results:

```go
outcomes := capture.Pages(ctx, []string{urlA, urlB, urlC}, capture.Options{SSRF: &ssrfOpts})
```

Pure helpers (`extract.ExtractTokens`, `extract.DetectWall`, `ssrf.AssertSafeURL`, inspect scoring) are unit-tested without a browser.

## Architecture

```text
┌─────────────────┐     navigate / CDP      ┌──────────────────┐
│  cmd/skrub-     │ ───────────────────────►│  headless Chrome │
│  extracts       │                         │  (go-rod)        │
└────────┬────────┘                         └────────┬─────────┘
         │                                           │
         ▼                                           ▼
┌─────────────────┐   go:embed JS    ┌──────────────────────────┐
│  capture.Page   │◄────────────────│  embed/js/collect_page.js │
│  · stages       │                 │  (from TS collector)      │
│  · screenshots  │                 └──────────────────────────┘
│  · pseudo CSS   │
└────────┬────────┘
         │
         ├─► extract.DetectWall
         ├─► extract.ExtractTokens
         ├─► extract.ExtractComponents
         └─► extract.ResolveFontFaces ──► result.json (+ screenshot.jpg)
```

## Design notes (TS → Go)

- **Schema parity** — `CaptureResult` / token / component shapes use the same JSON field names (`usageShare`, `contentHash`, `variantOf`, …).
- **In-page JS stays JS** — DOM walking, rich HTML previews, and stylesheet harvesting are too browser-specific to rewrite in Go; we embed the compiled collector from `skrub-extract`.
- **Pure logic in Go** — colour canonicalisation, wall detection, component clustering, font-face parsing, and SSRF checks are native Go for speed and easy unit tests.
- **Concurrency** — `capture.Pages` runs up to three captures against a shared browser pool with context cancellation; single-URL semantics are unchanged.
- **SSRF** — same private/metadata IP policy and `EXTRACT_ALLOW_PRIVATE_URLS` / `FIXTURES_BASE_URL` escape hatches as TS.
- **Fonts** — default is Google/Fontsource URL references only; binaries download only with `--download-fonts`.

## Development

```bash
go test ./...
go vet ./...
golangci-lint run
goreleaser release --snapshot --clean --skip=publish
```

CI installs Chrome, runs vet + golangci-lint + tests, and dry-runs GoReleaser (no publish).

## License

MIT — same as [`skrub-extract`](https://github.com/Salman-js/skrub-extract).
