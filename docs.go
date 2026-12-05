// Package archanalyser holds the documents embedded in the binary.
package archanalyser

import _ "embed"

// Changelog is the release history shown in the help page.
//
//go:embed CHANGELOG.md
var Changelog string
