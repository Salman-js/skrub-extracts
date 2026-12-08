package capture_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/capture"
	"github.com/Salman-js/skrub-extracts/ssrf"
)

func fixturesRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "fixtures", "sites"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func startFixtureServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(fixturesRoot(t))))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, srv.URL
}

func TestCaptureShowcaseParityShape(t *testing.T) {
	if !capture.ChromeAvailable() {
		t.Skip("Chrome not available")
	}
	_, base := startFixtureServer(t)
	ssrfOpts := ssrf.Options{AllowPrivateURLs: true, FixturesBaseURL: base}
	fullPage := true
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	outcome := capture.Page(ctx, capture.Options{
		URL: base + "/showcase/", FullPageScreenshot: &fullPage, SSRF: &ssrfOpts,
	})
	if !outcome.OK {
		t.Fatalf("capture failed: %#v", outcome.Failure)
	}
	p := outcome.Payload
	if len(p.Tokens.Colors) == 0 {
		t.Fatal("expected colors")
	}
	if len(p.Components) == 0 {
		t.Fatal("expected components")
	}
	if p.PageTitle == nil || *p.PageTitle != "Skrub Showcase" {
		t.Fatalf("title %#v", p.PageTitle)
	}
	foundButton := false
	for _, c := range p.Components {
		if c.Kind == skrubextracts.KindButton {
			foundButton = true
			break
		}
	}
	if !foundButton {
		t.Fatal("expected a button component")
	}
}

func TestCaptureWallFixtures(t *testing.T) {
	if !capture.ChromeAvailable() {
		t.Skip("Chrome not available")
	}
	_, base := startFixtureServer(t)
	ssrfOpts := ssrf.Options{AllowPrivateURLs: true, FixturesBaseURL: base}
	cases := []struct {
		path string
		kind skrubextracts.CaptureFailureKind
	}{
		{"/bot-block-pinterest/", skrubextracts.FailureBotProtection},
		{"/login-wall/", skrubextracts.FailureLoginWall},
		{"/login-wall-x/", skrubextracts.FailureLoginWall},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			fullPage := true
			outcome := capture.Page(ctx, capture.Options{
				URL: base + tc.path, FullPageScreenshot: &fullPage, SSRF: &ssrfOpts,
			})
			if outcome.OK {
				t.Fatal("expected failure")
			}
			if outcome.Failure.Kind != tc.kind {
				t.Fatalf("got %s want %s (%s)", outcome.Failure.Kind, tc.kind, outcome.Failure.Message)
			}
		})
	}
}

func TestParityWithTSCLI(t *testing.T) {
	if !capture.ChromeAvailable() {
		t.Skip("Chrome not available")
	}
	tsRoot := os.Getenv("SKRUB_EXTRACT_TS")
	if tsRoot == "" {
		tsRoot = "/tmp/skrub-extract-ts"
	}
	bin := filepath.Join(tsRoot, "bin", "skrub-extract.js")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("TS skrub-extract not available")
	}
	_, base := startFixtureServer(t)
	ssrfOpts := ssrf.Options{AllowPrivateURLs: true, FixturesBaseURL: base}
	url := base + "/showcase/"

	goOut := t.TempDir()
	tsOut := t.TempDir()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	fullPage := true
	outcome := capture.Page(ctx, capture.Options{
		URL: url, FullPageScreenshot: &fullPage, SSRF: &ssrfOpts,
	})
	if !outcome.OK {
		t.Fatalf("go capture: %#v", outcome.Failure)
	}
	goResult := map[string]any{
		"tokens":     outcome.Payload.Tokens,
		"components": outcome.Payload.Components,
		"pageTitle":  outcome.Payload.PageTitle,
	}
	goBytes, _ := json.Marshal(goResult)
	_ = os.WriteFile(filepath.Join(goOut, "result.json"), goBytes, 0o644)

	cmd := exec.Command("node", bin, url, "--out", tsOut)
	cmd.Env = append(os.Environ(),
		"EXTRACT_ALLOW_PRIVATE_URLS=true",
		"FIXTURES_BASE_URL="+base,
	)
	cmd.Dir = tsRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ts cli: %v\n%s", err, out)
	}
	tsBytes, err := os.ReadFile(filepath.Join(tsOut, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tsResult, goParsed map[string]any
	_ = json.Unmarshal(tsBytes, &tsResult)
	_ = json.Unmarshal(goBytes, &goParsed)

	tsTokens := tsResult["tokens"].(map[string]any)
	goTokens := goParsed["tokens"].(map[string]any)
	tsColors := tsTokens["colors"].([]any)
	goColors := goTokens["colors"].([]any)
	if len(goColors) == 0 || len(tsColors) == 0 {
		t.Fatalf("empty colors go=%d ts=%d", len(goColors), len(tsColors))
	}
	// Compare top color values (order by count should match for same fixture).
	topN := 5
	if len(tsColors) < topN {
		topN = len(tsColors)
	}
	if len(goColors) < topN {
		topN = len(goColors)
	}
	overlap := 0
	tsSet := map[string]struct{}{}
	for i := 0; i < topN; i++ {
		tsSet[tsColors[i].(map[string]any)["value"].(string)] = struct{}{}
	}
	for i := 0; i < topN; i++ {
		if _, ok := tsSet[goColors[i].(map[string]any)["value"].(string)]; ok {
			overlap++
		}
	}
	if overlap < topN/2 {
		t.Fatalf("top color overlap too low: %d/%d\ngo=%v\nts=%v", overlap, topN, goColors[:topN], tsColors[:topN])
	}

	tsComps := tsResult["components"].([]any)
	goComps := goParsed["components"].([]any)
	if abs(len(tsComps)-len(goComps)) > max(3, len(tsComps)/3) {
		t.Fatalf("component count divergence go=%d ts=%d", len(goComps), len(tsComps))
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
