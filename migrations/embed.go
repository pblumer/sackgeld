// Package migrations embeds the versioned SQL schema migrations.
package migrations

import "embed"

// FS contains all migration files named NNNN_description.sql.
//
//go:embed *.sql
var FS embed.FS
