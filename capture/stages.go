package capture

import "time"

// Stage names match the TypeScript capturePage progress hook.
type Stage string

const (
	StageOpeningPage   Stage = "opening_page"
	StageReadingStyles Stage = "reading_styles"
	StageScreenshots   Stage = "screenshots"
	StageExtracting    Stage = "extracting"
)

// StageTimings maps stage name → duration in milliseconds.
type StageTimings map[string]float64

var stageBudget = map[Stage]time.Duration{
	StageOpeningPage:   45 * time.Second,
	StageReadingStyles: 35 * time.Second,
	StageScreenshots:   25 * time.Second,
	StageExtracting:    40 * time.Second,
}

// MaxScreenshotHeightPx caps full-page screenshot height (CSS px).
const MaxScreenshotHeightPx = 4500
