package theme

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
)

type PresetMeta struct {
	ID          config.ThemePreset
	LightAccent ui.Color
	DarkAccent  ui.Color
	Swatch      ui.Color
}

var Presets = []PresetMeta{
	{
		ID:          config.PresetPulseCobalt,
		LightAccent: ui.Hex("#2563EB"),
		DarkAccent:  ui.Hex("#60A5FA"),
		Swatch:      ui.Hex("#3B82F6"),
	},
	{
		ID:          config.PresetShadcnZinc,
		LightAccent: ui.Hex("#27272A"),
		DarkAccent:  ui.Hex("#E4E4E7"),
		Swatch:      ui.Hex("#52525B"),
	},
	{
		ID:          config.PresetOceanSlate,
		LightAccent: ui.Hex("#0E7490"),
		DarkAccent:  ui.Hex("#22D3EE"),
		Swatch:      ui.Hex("#0891B2"),
	},
	{
		ID:          config.PresetEmeraldForest,
		LightAccent: ui.Hex("#059669"),
		DarkAccent:  ui.Hex("#34D399"),
		Swatch:      ui.Hex("#10B981"),
	},
	{
		ID:          config.PresetVioletDusk,
		LightAccent: ui.Hex("#6D28D9"),
		DarkAccent:  ui.Hex("#A78BFA"),
		Swatch:      ui.Hex("#7C3AED"),
	},
	{
		ID:          config.PresetWarmAmber,
		LightAccent: ui.Hex("#D97706"),
		DarkAccent:  ui.Hex("#FBBF24"),
		Swatch:      ui.Hex("#EA580C"),
	},
}

func PresetDisplayName(locale string, p config.ThemePreset) string {
	isZh := strings.HasPrefix(strings.ToLower(locale), "zh")
	switch p {
	case config.PresetPulseCobalt:
		if isZh {
			return "脉搏钴蓝"
		}
		return "Pulse Cobalt"
	case config.PresetShadcnZinc:
		if isZh {
			return "石墨锌灰"
		}
		return "Graphite Zinc"
	case config.PresetOceanSlate:
		if isZh {
			return "深海青岚"
		}
		return "Ocean Teal"
	case config.PresetEmeraldForest:
		if isZh {
			return "苍翠森绿"
		}
		return "Emerald"
	case config.PresetVioletDusk:
		if isZh {
			return "暮光紫韵"
		}
		return "Violet Dusk"
	case config.PresetWarmAmber:
		if isZh {
			return "暖石琥珀"
		}
		return "Warm Amber"
	case config.PresetCustom:
		if isZh {
			return "自定义"
		}
		return "Custom"
	default:
		return string(p)
	}
}

type Palette struct {
	UI           *ui.Theme
	Dark         bool
	SidebarBg    ui.Color
	SegmentThumb ui.Color
	TextDim      ui.Color
	Down         ui.Color
	Up           ui.Color
	Chart        [7]ui.Color
	Others       ui.Color
	ChartGrid    ui.Color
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

func AccentFor(cfg config.UiConfig, dark bool) ui.Color {
	if cfg.ThemePreset == config.PresetCustom {
		hex := strings.TrimSpace(cfg.CustomPrimaryHex)
		if hex == "" {
			hex = "#2563EB"
		}
		if !strings.HasPrefix(hex, "#") {
			hex = "#" + hex
		}
		c := ui.Hex(hex)
		if c.A == 0 {
			return ui.Hex("#2563EB")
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
func Resolve(c *ui.Context, cfg config.UiConfig) Palette {
	dark := mygo.Theme.IsDark()
	if cfg.Theme == config.ThemeDark {
		dark = true
	} else if cfg.Theme == config.ThemeLight {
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

	var sidebarBg, segThumb, textDim, down, up, violet, amber, coral, cyan, ind ui.Color
	if dark {
		sidebarBg = ui.Hex("#111214")
		segThumb = ui.Hex("#2A2E38")
		textDim = ui.Hex("#5D6370")

		t.Background = ui.Hex("#151619")
		t.Surface = ui.Hex("#1D1F24")
		t.SurfaceHover = ui.Hex("#252830")
		t.SurfacePressed = ui.Hex("#2C303A")
		t.Border = ui.Hex("#262932")
		t.Text = ui.Hex("#ECEEF2")
		t.TextMuted = ui.Hex("#8A909E")
		t.Success = ui.Hex("#22C55E")
		t.Warning = ui.Hex("#F59E0B")
		t.Danger = ui.Hex("#EF4444")

		down = ui.Hex("#38BDF8")
		up = ui.Hex("#34D399")
		violet = ui.Hex("#A78BFA")
		amber = ui.Hex("#FBBF24")
		coral = ui.Hex("#FB7185")
		cyan = ui.Hex("#22D3EE")
		ind = ui.Hex("#818CF8")
	} else {
		sidebarBg = ui.Hex("#F3F4F6")
		segThumb = ui.Hex("#FFFFFF")
		textDim = ui.Hex("#969CA8")

		t.Background = ui.Hex("#FFFFFF")
		t.Surface = ui.Hex("#EFF1F5")
		t.SurfaceHover = ui.Hex("#E7E9EF")
		t.SurfacePressed = ui.Hex("#DFE2E7")
		t.Border = ui.Hex("#E6E8EC")
		t.Text = ui.Hex("#111318")
		t.TextMuted = ui.Hex("#646A76")
		t.Success = ui.Hex("#16A34A")
		t.Warning = ui.Hex("#D97706")
		t.Danger = ui.Hex("#DC2626")

		down = ui.Hex("#0284C7")
		up = ui.Hex("#059669")
		violet = ui.Hex("#7C3AED")
		amber = ui.Hex("#D97706")
		coral = ui.Hex("#E11D48")
		cyan = ui.Hex("#0891B2")
		ind = ui.Hex("#4F46E5")
	}

	return Palette{
		UI:           t,
		Dark:         dark,
		SidebarBg:    sidebarBg,
		SegmentThumb: segThumb,
		TextDim:      textDim,
		Down:         down,
		Up:           up,
		Chart:        [7]ui.Color{down, up, violet, amber, coral, cyan, ind},
		Others:       t.TextMuted.Alpha(0.45),
		ChartGrid:    t.Border.Alpha(0.65),
	}
}
