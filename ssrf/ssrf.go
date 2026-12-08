// Package ssrf guards capture URLs against private / metadata targets.
package ssrf

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// Error is raised when a URL fails the SSRF policy.
type Error struct {
	Message string
}

func (e *Error) Error() string { return e.Message }

// Options configure fixture/dev escape hatches.
type Options struct {
	AllowPrivateURLs  bool
	AllowPrivateHosts []string
	FixturesBaseURL   string
}

// IsBlockedIP reports whether addr must not be fetched by the capture worker.
func IsBlockedIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return true
	}
	if v4 := parsed.To4(); v4 != nil {
		a, b, c := int(v4[0]), int(v4[1]), int(v4[2])
		switch {
		case a == 0:
			return true
		case a == 10:
			return true
		case a == 127:
			return true
		case a == 169 && b == 254:
			return true
		case a == 172 && b >= 16 && b <= 31:
			return true
		case a == 192 && b == 168:
			return true
		case a == 100 && b >= 64 && b <= 127:
			return true
		case a == 192 && b == 0 && c == 0:
			return true
		case a == 192 && b == 0 && c == 2:
			return true
		case a == 198 && b == 51 && c == 100:
			return true
		case a == 203 && b == 0 && c == 113:
			return true
		case a == 198 && (b == 18 || b == 19):
			return true
		case a >= 224:
			return true
		}
		return false
	}

	if parsed.IsLoopback() || parsed.IsUnspecified() {
		return true
	}
	if parsed.IsLinkLocalUnicast() || parsed.IsLinkLocalMulticast() || parsed.IsMulticast() {
		return true
	}
	if len(parsed) == net.IPv6len && (parsed[0]&0xfe) == 0xfc {
		return true
	}
	if len(parsed) == net.IPv6len {
		mapped := true
		for i := 0; i < 10; i++ {
			if parsed[i] != 0 {
				mapped = false
				break
			}
		}
		if mapped && parsed[10] == 0xff && parsed[11] == 0xff {
			return IsBlockedIP(fmt.Sprintf("%d.%d.%d.%d", parsed[12], parsed[13], parsed[14], parsed[15]))
		}
		if parsed[0] == 0x20 && parsed[1] == 0x01 && parsed[2] == 0x0d && parsed[3] == 0xb8 {
			return true
		}
		if parsed[0] == 0x01 && parsed[1] == 0x00 {
			zero := true
			for i := 2; i < 8; i++ {
				if parsed[i] != 0 {
					zero = false
					break
				}
			}
			if zero {
				return true
			}
		}
	}
	return false
}

func assertHTTPURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, &Error{Message: fmt.Sprintf("Invalid URL: %s", raw)}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, &Error{Message: fmt.Sprintf("Only http/https URLs are allowed (got %s:)", u.Scheme)}
	}
	if u.User != nil {
		return nil, &Error{Message: "URLs with credentials are not allowed"}
	}
	if u.Hostname() == "" {
		return nil, &Error{Message: "URL hostname is required"}
	}
	return u, nil
}

func splitHosts(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		h := strings.ToLower(strings.TrimSpace(p))
		if h != "" {
			out = append(out, h)
		}
	}
	return out
}

// DefaultOptions builds Options from environment (CLI / fixtures).
func DefaultOptions() Options {
	return Options{
		AllowPrivateURLs:  os.Getenv("EXTRACT_ALLOW_PRIVATE_URLS") == "true",
		AllowPrivateHosts: splitHosts(os.Getenv("EXTRACT_ALLOW_PRIVATE_HOSTS")),
		FixturesBaseURL:   os.Getenv("FIXTURES_BASE_URL"),
	}
}

func isPrivateHostAllowed(hostname string, opts Options) bool {
	allowed := map[string]struct{}{}
	for _, h := range opts.AllowPrivateHosts {
		allowed[strings.ToLower(h)] = struct{}{}
	}
	if opts.FixturesBaseURL != "" {
		if u, err := url.Parse(opts.FixturesBaseURL); err == nil {
			allowed[strings.ToLower(u.Hostname())] = struct{}{}
		}
	}
	if opts.AllowPrivateURLs {
		return true
	}
	_, ok := allowed[strings.ToLower(hostname)]
	return ok
}

func resolveHostAddresses(ctx context.Context, hostname string) ([]string, error) {
	if ip := net.ParseIP(hostname); ip != nil {
		return []string{ip.String()}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, hostname)
	if err != nil {
		return nil, &Error{Message: fmt.Sprintf("DNS lookup failed for %s: %v", hostname, err)}
	}
	if len(addrs) == 0 {
		return nil, &Error{Message: fmt.Sprintf("DNS lookup returned no addresses for %s", hostname)}
	}
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP.String())
	}
	return out, nil
}

// AssertSafeURL validates scheme and ensures every resolved address is public
// (unless private hosts are allowlisted). Returns the normalized href.
func AssertSafeURL(ctx context.Context, raw string, opts *Options) (string, error) {
	parsed, err := assertHTTPURL(raw)
	if err != nil {
		return "", err
	}
	host := parsed.Hostname()

	blockedHosts := map[string]struct{}{
		"metadata.google.internal": {},
		"metadata":                 {},
		"kubernetes.default":       {},
		"kubernetes.default.svc":   {},
	}
	if _, ok := blockedHosts[strings.ToLower(host)]; ok {
		return "", &Error{Message: fmt.Sprintf("Blocked hostname: %s", host)}
	}

	var o Options
	if opts != nil {
		o = *opts
		if len(o.AllowPrivateHosts) == 0 {
			o.AllowPrivateHosts = splitHosts(os.Getenv("EXTRACT_ALLOW_PRIVATE_HOSTS"))
		}
		if o.FixturesBaseURL == "" {
			o.FixturesBaseURL = os.Getenv("FIXTURES_BASE_URL")
		}
	} else {
		o = DefaultOptions()
	}

	allowPrivate := isPrivateHostAllowed(host, o)
	addresses, err := resolveHostAddresses(ctx, host)
	if err != nil {
		return "", err
	}
	for _, addr := range addresses {
		if IsBlockedIP(addr) && !allowPrivate {
			return "", &Error{Message: fmt.Sprintf("Blocked address %s for host %s (private/loopback/link-local)", addr, host)}
		}
	}
	return parsed.String(), nil
}
