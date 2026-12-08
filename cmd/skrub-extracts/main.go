// Command skrub-extracts captures design tokens from a live URL into local JSON.
//
// Font binaries are never downloaded by this CLI unless --download-fonts is set.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/capture"
	"github.com/Salman-js/skrub-extracts/ssrf"
)

type cliArgs struct {
	url           string
	outDir        string
	format        string
	downloadFonts bool
	help          bool
}

func printHelp() {
	fmt.Print(`skrub-extracts — capture design tokens from a live URL

Usage:
  skrub-extracts <url> [--out dir] [--format <name>] [--download-fonts]

Options:
  --out <dir>         Output directory (default: ./skrub-extract-out)
  --format <name>     Also write skrub-exporters output when that package
                      is installed: tailwind-v4 | tailwind-v3 | css-variables |
                      dtcg | cva-react
  --download-fonts    Opt-in: download unknown font files (YOU own licenses)
  -h, --help          Show this help

Environment:
  EXTRACT_ALLOW_PRIVATE_URLS=true   Allow loopback/private hosts (fixtures)
  FIXTURES_BASE_URL                 Allowlist that host for SSRF checks

By default fonts are reported as Google/Fontsource URL references only —
binaries are not redistributed.
`)
}

func parseArgs(argv []string) (cliArgs, error) {
	args := cliArgs{outDir: "./skrub-extract-out"}
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		switch {
		case a == "-h" || a == "--help":
			args.help = true
		case a == "--out":
			i++
			if i >= len(argv) {
				return args, fmt.Errorf("--out requires a directory")
			}
			args.outDir = argv[i]
		case strings.HasPrefix(a, "--out="):
			args.outDir = strings.TrimPrefix(a, "--out=")
		case a == "--format":
			i++
			if i >= len(argv) {
				return args, fmt.Errorf("--format requires a name")
			}
			args.format = argv[i]
		case strings.HasPrefix(a, "--format="):
			args.format = strings.TrimPrefix(a, "--format=")
		case a == "--download-fonts":
			args.downloadFonts = true
		case strings.HasPrefix(a, "-"):
			return args, fmt.Errorf("Unknown flag: %s", a)
		default:
			if args.url != "" {
				return args, fmt.Errorf("Unexpected argument: %s", a)
			}
			args.url = a
		}
	}
	return args, nil
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	args, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		printHelp()
		return 2
	}
	if args.help || args.url == "" {
		printHelp()
		if args.help {
			return 0
		}
		return 2
	}

	outDir, err := filepath.Abs(args.outDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	fmt.Fprintf(os.Stderr, "Capturing %s …\n", args.url)
	ssrfOpts := ssrf.DefaultOptions()
	fullPage := true
	outcome := capture.Page(context.Background(), capture.Options{
		URL:                args.url,
		DownloadFonts:      args.downloadFonts,
		FullPageScreenshot: &fullPage,
		SSRF:               &ssrfOpts,
		OnStage: func(stage capture.Stage) {
			fmt.Fprintf(os.Stderr, "  stage: %s\n", stage)
		},
	})

	if !outcome.OK {
		fmt.Fprintf(os.Stderr, "Capture failed (%s): %s\n", outcome.Failure.Kind, outcome.Failure.Message)
		return 1
	}

	payload := outcome.Payload
	inspector := make([]skrubextracts.InspectorElement, 0, len(payload.Inspector))
	for _, el := range payload.Inspector {
		el.ScreenshotURL = nil
		inspector = append(inspector, el)
	}
	fontFaces := make([]skrubextracts.FontFace, 0, len(payload.FontAssets))
	for _, a := range payload.FontAssets {
		fontFaces = append(fontFaces, a.Face)
	}

	result := skrubextracts.CaptureResult{
		CaptureID:      "local",
		Tokens:         payload.Tokens,
		Components:     payload.Components,
		Inspector:      inspector,
		Viewport:       payload.Viewport,
		PageSize:       &payload.PageSize,
		ScreenshotSize: &payload.ScreenshotSize,
		PageTitle:      payload.PageTitle,
		FontFaces:      fontFaces,
		StageTimings:   payload.StageTimings,
		Degraded:       payload.Degraded,
		FinalURL:       payload.FinalURL,
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resultPath := filepath.Join(outDir, "result.json")
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := os.WriteFile(resultPath, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "Wrote %s\n", resultPath)

	if len(payload.Screenshot) > 0 {
		shotPath := filepath.Join(outDir, "screenshot.jpg")
		if err := os.WriteFile(shotPath, payload.Screenshot, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "Wrote %s\n", shotPath)
	}

	if args.format != "" {
		fmt.Fprintln(os.Stderr, "Format export requires skrub-exporters (TypeScript companion); not bundled in this binary.")
		return 1
	}

	degraded := ""
	if result.Degraded {
		degraded = " (degraded)"
	}
	fmt.Fprintf(os.Stderr, "Done: %d colors, %d components%s\n",
		len(result.Tokens.Colors), len(result.Components), degraded)
	return 0
}
