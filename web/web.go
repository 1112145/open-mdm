// Package web embeds the built Vue app. Run "pnpm build" in this directory
// first; without it the binary serves only the API.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
