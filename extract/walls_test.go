package extract_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	skrubextracts "github.com/Salman-js/skrub-extracts"
	"github.com/Salman-js/skrub-extracts/extract"
)

func fixtureHTML(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "fixtures", "sites", rel, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func titleOf(html string) string {
	m := regexp.MustCompile(`(?i)<title>([^<]+)</title>`).FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return m[1]
}

func stripTags(html string) string {
	reScript := regexp.MustCompile(`(?is)<script[\s\S]*?</script>`)
	reStyle := regexp.MustCompile(`(?is)<style[\s\S]*?</style>`)
	reComment := regexp.MustCompile(`(?s)<!--[\s\S]*?-->`)
	reTag := regexp.MustCompile(`<[^>]+>`)
	s := reScript.ReplaceAllString(html, " ")
	s = reStyle.ReplaceAllString(s, " ")
	s = reComment.ReplaceAllString(s, " ")
	s = reTag.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

func TestDetectWallStrongBot(t *testing.T) {
	r := extract.DetectWall(extract.WallDetectionInput{
		Title: "Just a moment...", VisibleText: "Checking your browser before accessing example.com",
		Hostname: "example.com",
	})
	if r == nil || r.Kind != skrubextracts.FailureBotProtection {
		t.Fatalf("%#v", r)
	}
}

func TestDetectWallPinterestFixture(t *testing.T) {
	html := fixtureHTML(t, "bot-block-pinterest")
	status := 403
	r := extract.DetectWall(extract.WallDetectionInput{
		Title: titleOf(html), VisibleText: stripTags(html), HTTPStatus: &status, Hostname: "www.pinterest.com",
	})
	if r == nil || r.Kind != skrubextracts.FailureBotProtection {
		t.Fatalf("%#v", r)
	}
	if r.Message != "pinterest.com blocked our capture browser" {
		t.Fatal(r.Message)
	}
}

func TestDetectWallLoginX(t *testing.T) {
	html := fixtureHTML(t, "login-wall-x")
	r := extract.DetectWall(extract.WallDetectionInput{
		Title: titleOf(html), VisibleText: stripTags(html),
		InteractiveInViewport: 2, Hostname: "x.com",
	})
	if r == nil || r.Kind != skrubextracts.FailureLoginWall {
		t.Fatalf("%#v", r)
	}
}

func TestDetectWallFalsePositives(t *testing.T) {
	for _, name := range []string{"fp-forgot-password-modal", "fp-login-title-content", "fp-recaptcha-footer"} {
		html := fixtureHTML(t, name)
		r := extract.DetectWall(extract.WallDetectionInput{
			Title: titleOf(html), VisibleText: stripTags(html), Hostname: "example.com",
			InteractiveInViewport: 6,
		})
		if r != nil {
			t.Fatalf("%s: unexpected %#v", name, r)
		}
	}
}
