package theme

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
)

type PresetMeta struct {
	ID          config.ThemePreset
	NameKey     string
	LightAccent ui.Color
	DarkAccent  ui.Color
	Swatch      ui.Color
}

var Presets = []PresetMeta{
	{
		ID:          config.PresetPulseCobalt,
		NameKey:     "theme.pulse_cobalt",
		LightAccent: ui.Hex("#34619B"),
		DarkAccent:  ui.Hex("#5B9AF0"),
		Swatch:      ui.Hex("#34619B"),
	},
	{
		ID:          config.PresetShadcnZinc,
		NameKey:     "theme.shadcn_zinc",
		LightAccent: ui.Hex("#27272A"),
		DarkAccent:  ui.Hex("#E4E4E7"),
		Swatch:      ui.Hex("#3F3F46"),
	},
	{
		ID:          config.PresetOceanSlate,
		NameKey:     "theme.ocean_slate",
		LightAccent: ui.Hex("#0E7490"),
		DarkAccent:  ui.Hex("#22D3EE"),
		Swatch:      ui.Hex("#0891B2"),
	},
	{
		ID:          config.PresetEmeraldForest,
		NameKey:     "theme.emerald_forest",
		LightAccent: ui.Hex("#059669"),
		DarkAccent:  ui.Hex("#34D399"),
		Swatch:      ui.Hex("#10B981"),
	},
	{
		ID:          config.PresetVioletDusk,
		NameKey:     "theme.violet_dusk",
		LightAccent: ui.Hex("#6D28D9"),
		DarkAccent:  ui.Hex("#A78BFA"),
		Swatch:      ui.Hex("#7C3AED"),
	},
	{
		ID:          config.PresetWarmAmber,
		NameKey:     "theme.warm_amber",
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
			return "Shadcn 极简锌灰"
		}
		return "Shadcn Zinc"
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
		return "Warm Stone"
	case config.PresetCustom:
		if isZh {
			return "自定义"
		}
		return "Custom"
	default:
		return string(p)
	}
}

type UiMetrics struct {
	CompactBP        float32
	TitlebarHeight   float32
	LogoSize         float32
	PagePad          float32
	CardPad          float32
	SectionGap       float32
	GroupGap         float32
	PageTitleSize    float32
	HeroValueSize    float32
	IconMD           float32
	TabIconSize      float32
	RankRowHeight    float32
	MaxControlRadius float32
	SpacingUnit      float32
	BaseFontSize     float32
}

func MetricsFor(d config.UiDensity) UiMetrics {
	switch d {
	case config.DensityCompact:
		return UiMetrics{
			CompactBP:        760,
			TitlebarHeight:   40,
			LogoSize:         18,
			PagePad:          14,
			CardPad:          12,
			SectionGap:       10,
			GroupGap:         8,
			PageTitleSize:    17,
			HeroValueSize:    16,
			IconMD:           14,
			TabIconSize:      12,
			RankRowHeight:    30,
			MaxControlRadius: 8,
			SpacingUnit:      3.5,
			BaseFontSize:     12.5,
		}
	case config.DensityComfortable:
		return UiMetrics{
			CompactBP:        860,
			TitlebarHeight:   52,
			LogoSize:         22,
			PagePad:          24,
			CardPad:          18,
			SectionGap:       16,
			GroupGap:         12,
			PageTitleSize:    21,
			HeroValueSize:    20,
			IconMD:           16,
			TabIconSize:      14,
			RankRowHeight:    38,
			MaxControlRadius: 12,
			SpacingUnit:      4.5,
			BaseFontSize:     13.5,
		}
	default:
		return UiMetrics{
			CompactBP:        800,
			TitlebarHeight:   46,
			LogoSize:         20,
			PagePad:          18,
			CardPad:          14,
			SectionGap:       12,
			GroupGap:         10,
			PageTitleSize:    19,
			HeroValueSize:    18,
			IconMD:           15,
			TabIconSize:      13,
			RankRowHeight:    34,
			MaxControlRadius: 10,
			SpacingUnit:      4,
			BaseFontSize:     13,
		}
	}
}

type Palette struct {
	UI               *ui.Theme
	Dark             bool
	CardBg           ui.Color
	CardElevated     ui.Color
	SidebarBg        ui.Color
	Info             ui.Color
	Success          ui.Color
	Warning          ui.Color
	Danger           ui.Color
	Violet           ui.Color
	Chart            [7]ui.Color
	Others           ui.Color
	ChartGrid        ui.Color
	ListHover        ui.Color
	ListActive       ui.Color
	ListActiveBorder ui.Color
	RadiusBase       float32
	RadiusLarge      float32
	Metrics          UiMetrics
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
			hex = "#34619B"
		}
		if !strings.HasPrefix(hex, "#") {
			hex = "#" + hex
		}
		c := ui.Hex(hex)
		if c.A == 0 {
			return ui.Hex("#34619B")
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

// Resolve builds the complete theme derived cleanly from MyGo's LightTheme/DarkTheme + WithAccent + WithPreferences.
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
	metrics := MetricsFor(cfg.UiDensity)
	rBase, rLg := cfg.RadiusPreset.ResolvePx(cfg.CustomRadiusPx, metrics.MaxControlRadius)

	t := base.WithPreferences(c.Preferences()).WithAccent(accent)
	t.Radius = rBase
	t.Spacing = metrics.SpacingUnit
	t.FontSize = metrics.BaseFontSize
	if f := strings.TrimSpace(cfg.FontFamily); f != "" {
		t.Font = f
	}
	t.InactiveAccent = t.Accent

	var info, success, warning, danger, violet, cyan, amber, coral, rose, cardBg, cardElev, sidebarBg, chartGrid, listHover ui.Color
	if dark {
		cardBg = ui.Hex("#1A1D24")
		cardElev = ui.Hex("#222631")
		sidebarBg = ui.Hex("#14171D")
		t.Background = ui.Hex("#111318")
		t.Surface = ui.Hex("#1D212A")
		t.SurfaceHover = ui.Hex("#272C37")
		t.SurfacePressed = ui.Hex("#303644")
		t.Border = ui.Hex("#2B313E")
		info = ui.Hex("#3B82F6")
		success = ui.Hex("#22C55E")
		warning = ui.Hex("#F59E0B")
		danger = ui.Hex("#EF4444")
		violet = ui.Hex("#A855F7")
		cyan = ui.Hex("#22D3EE")
		amber = ui.Hex("#FB923C")
		coral = ui.Hex("#F87171")
		rose = ui.Hex("#EC4899")
		chartGrid = t.Border.Alpha(0.55)
		listHover = t.SurfaceHover.Alpha(0.75)
	} else {
		cardBg = ui.Hex("#FFFFFF")
		cardElev = ui.Hex("#F8FAFC")
		sidebarBg = ui.Hex("#F4F6F9")
		t.Background = ui.Hex("#F6F7FB")
		t.Surface = ui.Hex("#FFFFFF")
		t.SurfaceHover = ui.Hex("#F1F4F9")
		t.SurfacePressed = ui.Hex("#E6EBF3")
		t.Border = ui.Hex("#E2E8F0")
		info = ui.Hex("#2563EB")
		success = ui.Hex("#16A34A")
		warning = ui.Hex("#D97706")
		danger = ui.Hex("#DC2626")
		violet = ui.Hex("#9333EA")
		cyan = ui.Hex("#0891B2")
		amber = ui.Hex("#EA580C")
		coral = ui.Hex("#E11D48")
		rose = ui.Hex("#DB2777")
		chartGrid = t.Border.Alpha(0.75)
		listHover = t.SurfaceHover
	}
	t.Danger = danger
	t.Warning = warning
	t.Success = success

	return Palette{
		UI:           t,
		Dark:         dark,
		CardBg:       cardBg,
		CardElevated: cardElev,
		SidebarBg:    sidebarBg,
		Info:         info,
		Success:      success,
		Warning:      warning,
		Danger:       danger,
		Violet:       violet,
		Chart: [7]ui.Color{
			info,
			success,
			violet,
			cyan,
			amber,
			coral,
			rose,
		},
		Others:           t.TextMuted.Alpha(0.50),
		ChartGrid:        chartGrid,
		ListHover:        listHover,
		ListActive:       t.Accent.Alpha(0.15),
		ListActiveBorder: t.Accent.Alpha(0.45),
		RadiusBase:       rBase,
		RadiusLarge:      rLg,
		Metrics:          metrics,
	}
}
