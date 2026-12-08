// Package locale forces English captures so text/fonts/layout stay stable.
package locale

// CaptureLocale is the browser locale for capture and inspect.
const CaptureLocale = "en-US"

// CaptureAcceptLanguage is the Accept-Language header value.
const CaptureAcceptLanguage = "en-US,en;q=0.9"

// CaptureExtraHeaders are HTTP headers applied to every capture context.
var CaptureExtraHeaders = map[string]string{
	"Accept-Language": CaptureAcceptLanguage,
}
