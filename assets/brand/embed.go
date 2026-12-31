// Package brand embeds the tray icons for programs outside the root package.
package brand

import _ "embed"

//go:embed tray-light.ico
var TrayLight []byte

//go:embed tray-dark.ico
var TrayDark []byte
