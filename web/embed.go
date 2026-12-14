// Package web embeds templates, static assets and locale files.
package web

import "embed"

// Templates contains the HTML templates.
//
//go:embed templates
var Templates embed.FS

// Static contains static assets served under /static/.
//
//go:embed static
var Static embed.FS

// Locales contains translation files.
//
//go:embed locales/*.json
var Locales embed.FS
