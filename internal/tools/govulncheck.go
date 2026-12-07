//go:build tools

// Pinned govulncheck tool: golang.org/x/vuln is a direct require in go.mod
// so `make vuln` runs the exact version go.sum verified, never a floating
// @latest fetch. Build-tagged out of every shipped binary.
package tools

import _ "golang.org/x/vuln/cmd/govulncheck"
