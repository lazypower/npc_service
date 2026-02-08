// Package asterineide provides embedded static files for the Asterine IDE.
package asterineide

import "embed"

// Build contains the static files from the SvelteKit build output.
// This will be empty if `npm run build` hasn't been run.
//
//go:embed all:build
var Build embed.FS
