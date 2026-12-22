// Package assets holds the embedded runtime resources. Embed patterns are
// resolved relative to this package directory, so the resources live here.
package assets

import "embed"

// Dist is the built frontend. The web build outputs here (see
// web/vite.config.mjs outDir) so the embed can pick it up.
//
//go:embed all:web/dist
var Dist embed.FS

// Roles are the agent role templates.
//
//go:embed core/templates/*.md
var Roles embed.FS

// Starter is the starter vault copied by -init.
//
//go:embed all:vault-template
var Starter embed.FS
