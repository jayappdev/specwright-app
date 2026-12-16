//go:build !production

package features

// production is false in development (`wails dev`), `go run` and tests:
// with no feature list, every feature is on.
const production = false
