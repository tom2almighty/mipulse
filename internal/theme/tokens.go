package theme

import s "github.com/egoist/mygo/style"

// Typography, spacing, and layout metrics shared across all Shadcn / tweakcn themes.
// Color tokens, chart palettes, and corner radii are resolved dynamically from the
// active Shadcn theme (see parser.go and theme.go).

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

	// Default corner radius constants (individual controls may also follow Palette.Radius)
	RadiusSM float32 = 4
	RadiusMD float32 = 6
	RadiusLG float32 = 8
	RadiusXL float32 = 12

	// Default control heights
	ControlSM float32 = 24
	ControlMD float32 = 28
	ControlLG float32 = 34

	// Layout chrome metrics
	SidebarExpandedWidth float32 = 212
	SidebarCompactWidth  float32 = 54
	TitleBarHeight       float32 = 44

	// Monospace family token for IPs, CIDRs, ports, PIDs, and rule payloads.
	MonoFont = "monospace"
)

// Elevation shadows adapt automatically between light and dark windows.
var (
	ShadowSM = s.BoxShadow{X: 0, Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(0, 0, 0, 0.34))}
	ShadowMD = s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.48))}
	ShadowLG = s.BoxShadow{X: 0, Y: 12, Blur: 36, Color: s.LightDark(s.RGBA(0, 0, 0, 0.18), s.RGBA(0, 0, 0, 0.62))}
)
