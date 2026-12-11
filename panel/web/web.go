// Package web embeds the panel's static frontend.
package web

import "embed"

//go:embed index.html app.js style.css manifest.webmanifest sw.js icon-192.png icon-512.png icon-180.png
var FS embed.FS
