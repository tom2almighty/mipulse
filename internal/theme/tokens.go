package theme

import s "github.com/egoist/mygo/style"

// Typography, spacing, radius, and layout metrics shared across the native
// MyGo desktop UI (calibrated for macOS AppKit 13pt body rhythm).
const (
	// Typography scale (6 steps)
	TextXS   float32 = 11
	TextSM   float32 = 12
	TextBase float32 = 13
	TextMD   float32 = 14
	TextLG   float32 = 16
	TextKPI  float32 = 21

	// Spacing scale (4px base grid)
	Space1 float32 = 4
	Space2 float32 = 8
	Space3 float32 = 12
	Space4 float32 = 16
	Space5 float32 = 20
	Space6 float32 = 24

	// Corner radius scale aligned with MyGo's native Theme.Radius (6)
	RadiusSM float32 = 4
	Radius   float32 = 6
	RadiusLG float32 = 8

	// Layout chrome metrics
	SidebarExpandedWidth float32 = 212
	SidebarCompactWidth  float32 = 54
	TitleBarHeight       float32 = 44

	// Monospace family token for IPs, CIDRs, ports, PIDs, and rule payloads.
	MonoFont = "monospace"
)

// Subtle AppKit elevation shadows adapting automatically between light and dark windows.
var (
	ShadowSM = s.BoxShadow{X: 0, Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.28))}
	ShadowMD = s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(0, 0, 0, 0.42))}
	ShadowLG = s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.56))}
)
