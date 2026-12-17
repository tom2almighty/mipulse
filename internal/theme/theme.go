package theme

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
)

type PresetMeta struct {
	ID          config.ThemePreset
	LightAccent s.Color
	DarkAccent  s.Color
	Swatch      s.Color
}

var Presets = []PresetMeta{
	{
		ID:          config.PresetPulseCobalt,
		LightAccent: s.Hex("#2563EB"),
		DarkAccent:  s.Hex("#60A5FA"),
		Swatch:      s.Hex("#3B82F6"),
	},
	{
		ID:          config.PresetShadcnZinc,
		LightAccent: s.Hex("#27272A"),
		DarkAccent:  s.Hex("#E4E4E7"),
		Swatch:      s.Hex("#52525B"),
	},
	{
		ID:          config.PresetOceanSlate,
		LightAccent: s.Hex("#0E7490"),
		DarkAccent:  s.Hex("#22D3EE"),
		Swatch:      s.Hex("#0891B2"),
	},
	{
		ID:          config.PresetEmeraldForest,
		LightAccent: s.Hex("#059669"),
		DarkAccent:  s.Hex("#34D399"),
		Swatch:      s.Hex("#10B981"),
	},
	{
		ID:          config.PresetVioletDusk,
		LightAccent: s.Hex("#6D28D9"),
		DarkAccent:  s.Hex("#A78BFA"),
		Swatch:      s.Hex("#7C3AED"),
	},
	{
		ID:          config.PresetWarmAmber,
		LightAccent: s.Hex("#D97706"),
		DarkAccent:  s.Hex("#FBBF24"),
		Swatch:      s.Hex("#EA580C"),
	},
}

type Palette struct {
	UI           *ui.Theme
	Dark         bool
	SidebarBg    s.Color
	SegmentThumb s.Color
	TextDim      s.Color
	Down         s.Color
	Up           s.Color
	Chart        [7]s.Color
	Others       s.Color
	ChartGrid    s.Color
}

func SyncSource(mode config.ThemeSetting) {
	switch mode {
	case config.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case config.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func AccentFor(cfg config.UiConfig, dark bool) s.Color {
	if cfg.ThemePreset == config.PresetCustom {
		hex := strings.TrimSpace(cfg.CustomPrimaryHex)
		if hex == "" {
			hex = "#2563EB"
		}
		if !strings.HasPrefix(hex, "#") {
			hex = "#" + hex
		}
		c := s.Hex(hex)
		if c.A == 0 {
			return s.Hex("#2563EB")
		}
		return c
	}
	for _, p := range Presets {
		if p.ID == cfg.ThemePreset {
			if dark {
				return p.DarkAccent
			}
			return p.LightAccent
		}
	}
	if dark {
		return Presets[0].DarkAccent
	}
	return Presets[0].LightAccent
}

// Resolve builds a restrained, flat neutral palette on top of MyGo's native ui.Theme.
func Resolve(cfg config.UiConfig) Palette {
	c := ui.Current()
	dark := mygo.Theme.IsDark()
	switch cfg.Theme {
	case config.ThemeDark:
		dark = true
	case config.ThemeLight:
		dark = false
	}

	var base *ui.Theme
	if dark {
		base = ui.DarkTheme()
	} else {
		base = ui.LightTheme()
	}

	accent := AccentFor(cfg, dark)
	t := base.WithPreferences(c.Preferences()).WithAccent(accent)
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = 13
	if f := strings.TrimSpace(cfg.FontFamily); f != "" {
		t.Font = f
	}
	t.InactiveAccent = t.Accent

	var sidebarBg, segThumb, textDim, down, up, violet, amber, coral, cyan, ind s.Color
	if dark {
		sidebarBg = s.Hex("#111214")
		segThumb = s.Hex("#2A2E38")
		textDim = s.Hex("#5D6370")

		t.Background = s.Hex("#151619")
		t.Surface = s.Hex("#1D1F24")
		t.SurfaceHover = s.Hex("#252830")
		t.SurfacePressed = s.Hex("#2C303A")
		t.Border = s.Hex("#262932")
		t.Text = s.Hex("#ECEEF2")
		t.TextMuted = s.Hex("#8A909E")
		t.Success = s.Hex("#22C55E")
		t.Warning = s.Hex("#F59E0B")
		t.Danger = s.Hex("#EF4444")

		down = s.Hex("#38BDF8")
		up = s.Hex("#34D399")
		violet = s.Hex("#A78BFA")
		amber = s.Hex("#FBBF24")
		coral = s.Hex("#FB7185")
		cyan = s.Hex("#22D3EE")
		ind = s.Hex("#818CF8")
	} else {
		sidebarBg = s.Hex("#F3F4F6")
		segThumb = s.Hex("#FFFFFF")
		textDim = s.Hex("#969CA8")

		t.Background = s.Hex("#FFFFFF")
		t.Surface = s.Hex("#EFF1F5")
		t.SurfaceHover = s.Hex("#E7E9EF")
		t.SurfacePressed = s.Hex("#DFE2E7")
		t.Border = s.Hex("#E6E8EC")
		t.Text = s.Hex("#111318")
		t.TextMuted = s.Hex("#646A76")
		t.Success = s.Hex("#16A34A")
		t.Warning = s.Hex("#D97706")
		t.Danger = s.Hex("#DC2626")

		down = s.Hex("#0284C7")
		up = s.Hex("#059669")
		violet = s.Hex("#7C3AED")
		amber = s.Hex("#D97706")
		coral = s.Hex("#E11D48")
		cyan = s.Hex("#0891B2")
		ind = s.Hex("#4F46E5")
	}

	return Palette{
		UI:           t,
		Dark:         dark,
		SidebarBg:    sidebarBg,
		SegmentThumb: segThumb,
		TextDim:      textDim,
		Down:         down,
		Up:           up,
		Chart:        [7]s.Color{down, up, violet, amber, coral, cyan, ind},
		Others:       t.TextMuted.Alpha(0.45),
		ChartGrid:    t.Border.Alpha(0.65),
	}
}
