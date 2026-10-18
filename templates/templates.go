// Package templates contains the HTML templates embedded in the application.
package templates

import "embed"

// FS contains all page and partial templates.
//
//go:embed *.html
var FS embed.FS
