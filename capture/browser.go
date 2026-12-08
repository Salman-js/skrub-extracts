package capture

import (
	"sync"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

// BrowserPool shares one Chromium across jobs. Fresh page/context per job;
// restarts on disconnect.
type BrowserPool struct {
	mu      sync.Mutex
	browser *rod.Browser
}

// Get returns a connected browser, launching headless Chrome if needed.
func (p *BrowserPool) Get() (*rod.Browser, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.browser != nil {
		return p.browser, nil
	}
	l := launcher.New().Headless(true).Set("disable-dev-shm-usage").Set("no-sandbox")
	if path, ok := launcher.LookPath(); ok {
		l = l.Bin(path)
	}
	u, err := l.Launch()
	if err != nil {
		return nil, err
	}
	b := rod.New().ControlURL(u)
	if err := b.Connect(); err != nil {
		return nil, err
	}
	p.browser = b
	return b, nil
}

// Close shuts down the pooled browser.
func (p *BrowserPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.browser
	p.browser = nil
	if b == nil {
		return nil
	}
	return b.Close()
}

// ChromeAvailable reports whether a Chrome/Chromium binary can be launched.
func ChromeAvailable() bool {
	path, exists := launcher.LookPath()
	return exists && path != ""
}
