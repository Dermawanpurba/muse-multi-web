package web

import "embed"

// DistFS embeds the compiled React/Vite frontend bundle into the Go binary.
//
//go:embed all:dist
var DistFS embed.FS
