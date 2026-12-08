// Package skrubextracts is a headless-Chrome design-token and component capture
// engine. It is an idiomatic Go port of the TypeScript package skrub-extract
// (https://github.com/Salman-js/skrub-extract), preserving the same JSON output
// schema and CLI flags so results are interchangeable.
//
// Typical library usage:
//
//	outcome, err := capture.Page(ctx, capture.Options{URL: "https://example.com"})
//	if err != nil { /* … */ }
//	if !outcome.OK {
//	    log.Fatal(outcome.Failure)
//	}
//	fmt.Println(len(outcome.Payload.Tokens.Colors))
//
// The CLI binary is skrub-extracts (see cmd/skrub-extracts).
package skrubextracts
