package assets

import _ "embed"

//go:embed logo.svg
var LogoSVG []byte

//go:embed tray-stopped.svg
var TrayStoppedSVG []byte

//go:embed tray-running.svg
var TrayRunningSVG []byte

//go:embed tray-active.svg
var TrayActiveSVG []byte
