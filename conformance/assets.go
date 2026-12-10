package conformance

import "embed"

// EmbeddedTestdata holds the golden LEDES protocol conformance fixtures.
//
//go:embed all:testdata
var EmbeddedTestdata embed.FS
