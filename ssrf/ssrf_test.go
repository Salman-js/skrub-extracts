package ssrf_test

import (
	"context"
	"testing"

	"github.com/Salman-js/skrub-extracts/ssrf"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.0.0.5", "192.168.1.1", "169.254.169.254", "172.16.0.1", "::1", "fc00::1"}
	for _, ip := range blocked {
		if !ssrf.IsBlockedIP(ip) {
			t.Fatalf("%s should be blocked", ip)
		}
	}
	if ssrf.IsBlockedIP("8.8.8.8") {
		t.Fatal("8.8.8.8 should be public")
	}
}

func TestAssertSafeURLPrivate(t *testing.T) {
	_, err := ssrf.AssertSafeURL(context.Background(), "http://127.0.0.1:4099/", &ssrf.Options{})
	if err == nil {
		t.Fatal("expected block")
	}
	href, err := ssrf.AssertSafeURL(context.Background(), "http://127.0.0.1:4099/x", &ssrf.Options{AllowPrivateURLs: true})
	if err != nil {
		t.Fatal(err)
	}
	if href == "" {
		t.Fatal("empty href")
	}
}

func TestAssertSafeURLScheme(t *testing.T) {
	_, err := ssrf.AssertSafeURL(context.Background(), "file:///etc/passwd", nil)
	if err == nil {
		t.Fatal("expected scheme error")
	}
}
