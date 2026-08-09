// Package migrations embeds the SQL schema migrations so the server binary
// can run them at startup — and TestService.Reset can re-run them — without
// shipping loose files alongside the binary (spec §9, milestone 0).
//
// This file only exposes the embedded FS; the .sql files are the migrations
// and are never edited retroactively.
package migrations

import "embed"

// FS holds every versioned migration at the FS root, e.g. "0001_schema.sql".
//
//go:embed *.sql
var FS embed.FS
