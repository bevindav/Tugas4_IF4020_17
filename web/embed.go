package web

import "embed"

//go:embed index.html app.js style.css fonts
var Files embed.FS
