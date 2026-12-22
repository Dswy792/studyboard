// Package assets holds the compiled frontend. Embed patterns are relative to
// this package directory, so web/dist lives here (see web/vite.config.mjs).
package assets

import "embed"

// Dist is the built frontend. The web build outputs here so the embed picks it up.
//
//go:embed all:web/dist
var Dist embed.FS
