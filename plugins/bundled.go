// Package plugins contains the built-in pack, also available without filesystem assets.
package plugins

import (
	"embed"
	"strconv"
)

const BuiltinVersion = 4

func BuiltinPath() string { return "builtin/" + strconv.Itoa(BuiltinVersion) }

//go:embed builtin/4
var Builtin embed.FS
