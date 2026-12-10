// Package web embeds the panel's static frontend.
package web

import "embed"

//go:embed index.html app.js style.css
var FS embed.FS
