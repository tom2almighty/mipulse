package theme

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/assets"
	"github.com/tom2almighty/mipulse/internal/config"
)

//go:embed presets/*.json
var presetFS embed.FS

// WindowsFlagFontFamily is the internal family name registered for the embedded
// Twemoji COLR/CPAL country-flag subset on Windows.
const WindowsFlagFontFamily = "Twemoji Flags"

var registerFontsOnce sync.Once

// EnsurePlatformFonts registers embedded platform fallback fonts once.
// On Windows this registers the Twemoji COLR/CPAL flag subset so regional
// indicator flag emojis (e.g. 🇯🇵, 🇺🇸, 🇩🇪, 🇳🇱, 🇸🇬) render in color.
func EnsurePlatformFonts() {
	registerFontsOnce.Do(func() {
		if runtime.GOOS == "windows" && len(assets.TwemojiFlagsTTF) > 0 {
			_ = ui.RegisterFont(assets.TwemojiFlagsTTF, WindowsFlagFontFamily)
		}
	})
}

// ResolveFontStack builds the effective Theme.Font string.
// User font selection is preserved; theme JSON font declarations are never applied.
// On Windows, DirectWrite custom font fallback requires a non-empty primary
// family followed by the registered fallback family name.
func ResolveFontStack(userFont string) string {
	f := strings.TrimSpace(userFont)
	if runtime.GOOS != "windows" || len(assets.TwemojiFlagsTTF) == 0 {
		return f
	}
	if f == "" {
		return "Segoe UI, " + WindowsFlagFontFamily
	}
	if strings.Contains(strings.ToLower(f), strings.ToLower(WindowsFlagFontFamily)) {
		return f
	}
	return f + ", " + WindowsFlagFontFamily
}

type builtInSpec struct {
	id       config.ThemePreset
	file     string
	name     string
	subtitle string
}

var builtInSpecs = []builtInSpec{
	{id: config.PresetDefault, file: "presets/default.json", name: "Default", subtitle: "Shadcn Neutral"},
	{id: config.PresetClaude, file: "presets/claude.json", name: "Claude", subtitle: "tweakcn"},
	{id: config.PresetModernMinimal, file: "presets/modern-minimal.json", name: "Modern Minimal", subtitle: "tweakcn"},
	{id: config.PresetVercel, file: "presets/vercel.json", name: "Vercel", subtitle: "tweakcn"},
	{id: config.PresetTwitter, file: "presets/twitter.json", name: "Twitter", subtitle: "tweakcn"},
}

// BuiltInThemes holds the 5 embedded official Shadcn / tweakcn themes in display order.
var BuiltInThemes []ShadcnTheme

func init() {
	BuiltInThemes = make([]ShadcnTheme, 0, len(builtInSpecs))
	for _, spec := range builtInSpecs {
		raw, err := presetFS.ReadFile(spec.file)
		if err != nil {
			panic(fmt.Sprintf("theme: missing embedded preset %s: %v", spec.file, err))
		}
		parsed, err := ParseTheme(string(raw), spec.name)
		if err != nil {
			panic(fmt.Sprintf("theme: invalid embedded preset %s: %v", spec.file, err))
		}
		parsed.ID = spec.id
		parsed.Name = spec.name
		parsed.Subtitle = spec.subtitle
		parsed.BuiltIn = true
		BuiltInThemes = append(BuiltInThemes, parsed)
	}
}

// AllThemes returns the built-in Shadcn/tweakcn presets followed by any valid user-imported themes.
func AllThemes(custom []config.CustomTheme) []ShadcnTheme {
	out := make([]ShadcnTheme, 0, len(BuiltInThemes)+len(custom))
	out = append(out, BuiltInThemes...)
	for _, ct := range custom {
		parsed, err := ParseTheme(ct.Raw, ct.Name)
		if err != nil {
			continue
		}
		parsed.ID = config.ThemePreset(ct.ID)
		if strings.TrimSpace(ct.Name) != "" {
			parsed.Name = strings.TrimSpace(ct.Name)
		}
		parsed.Subtitle = "Custom"
		if ct.SourceURL != "" {
			parsed.Subtitle = "tweakcn URL"
		}
		parsed.SourceURL = ct.SourceURL
		parsed.BuiltIn = false
		out = append(out, parsed)
	}
	return out
}

// FindTheme locates the active theme by ID across built-in and custom themes,
// falling back to Default (Shadcn Neutral).
func FindTheme(id config.ThemePreset, custom []config.CustomTheme) ShadcnTheme {
	for _, t := range BuiltInThemes {
		if t.ID == id {
			return t
		}
	}
	for _, ct := range custom {
		if config.ThemePreset(ct.ID) == id {
			if parsed, err := ParseTheme(ct.Raw, ct.Name); err == nil {
				parsed.ID = config.ThemePreset(ct.ID)
				if strings.TrimSpace(ct.Name) != "" {
					parsed.Name = strings.TrimSpace(ct.Name)
				}
				parsed.Subtitle = "Custom"
				if ct.SourceURL != "" {
					parsed.Subtitle = "tweakcn URL"
				}
				parsed.SourceURL = ct.SourceURL
				parsed.BuiltIn = false
				return parsed
			}
		}
	}
	return BuiltInThemes[0]
}

// Key uniquely identifies the resolved appearance inputs so memos can skip
// redundant ui.SetTheme calls on unrelated state updates.
type Key struct {
	Dark       bool
	Preset     config.ThemePreset
	CustomHash string
	Font       string
	Prefs      ui.Preferences
}

// Palette exposes all resolved Shadcn UI tokens, fixed semantic status colors,
// chart palette, and theme-driven corner radii for custom drawing and components.
type Palette struct {
	UI      *ui.Theme
	Key     Key
	Dark    bool
	ThemeID config.ThemePreset

	// Core Shadcn tokens
	Background    s.Color
	Foreground    s.Color
	CardBg        s.Color
	CardFg        s.Color
	PopoverBg     s.Color
	PopoverFg     s.Color
	Primary       s.Color
	PrimaryFg     s.Color
	Secondary     s.Color
	SecondaryFg   s.Color
	Muted         s.Color
	MutedFg       s.Color
	Accent        s.Color
	AccentFg      s.Color
	Destructive   s.Color
	DestructiveFg s.Color
	Border        s.Color
	Input         s.Color
	Ring          s.Color

	// Sidebar tokens
	SidebarBg        s.Color
	SidebarFg        s.Color
	SidebarPrimary   s.Color
	SidebarPrimaryFg s.Color
	SidebarAccent    s.Color
	SidebarAccentFg  s.Color
	SidebarBorder    s.Color
	SidebarRing      s.Color

	// Derived structural surfaces
	InspectorBg  s.Color
	SegmentTrack s.Color
	SegmentThumb s.Color
	TextDim      s.Color

	// Fixed semantic status tokens (Success / Warning / Info + Destructive as Danger)
	Success s.Color
	Warning s.Color
	Info    s.Color
	Danger  s.Color

	// Chart tokens (--chart-1 .. --chart-5)
	Chart     [5]s.Color
	Down      s.Color
	Up        s.Color
	Others    s.Color
	ChartGrid s.Color

	// Theme-driven corner radii (from --radius) & density control height
	RadiusSM float32
	Radius   float32
	RadiusLG float32
	ControlH float32
}

// ChartColor returns a stable series color for arbitrary series indices:
// indices 0..4 use Shadcn --chart-1..--chart-5; 5..7 use fixed semantic Info/Success/Warning.
func (p Palette) ChartColor(idx int) s.Color {
	if idx < 0 {
		idx = 0
	}
	ext := [8]s.Color{
		p.Chart[0], p.Chart[1], p.Chart[2], p.Chart[3], p.Chart[4],
		p.Info, p.Success, p.Warning,
	}
	return ext[idx%len(ext)]
}

func resolveRadii(radiusPx float32) (sm, base, lg float32) {
	if radiusPx <= 0.5 {
		return 0, 0, 0
	}
	lg = clampFloat32(radiusPx, 2, 18)
	base = clampFloat32(radiusPx-2, 2, 12)
	sm = clampFloat32(radiusPx-4, 2, 8)
	return sm, base, lg
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SyncSource pushes the user's light/dark/system mode choice to the MyGo OS appearance bridge.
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

// Resolve computes the active MyGo ui.Theme and Shadcn Palette from the current UI context and config.
func Resolve(cfg config.UiConfig) Palette {
	var dark bool
	switch cfg.Theme {
	case config.ThemeDark:
		dark = true
	case config.ThemeLight:
		dark = false
	default:
		dark = mygo.Theme.IsDark()
	}

	var prefs ui.Preferences
	if c := ui.Current(); c != nil {
		prefs = c.Preferences()
	}
	return ResolveForMode(cfg, dark, prefs)
}

// ResolveForMode computes the Palette deterministically for a given dark mode and OS preferences.
func ResolveForMode(cfg config.UiConfig, dark bool, prefs ui.Preferences) Palette {
	st := FindTheme(cfg.ThemePreset, cfg.CustomThemes)
	tone := st.Light
	base := ui.LightTheme()
	if dark {
		tone = st.Dark
		base = ui.DarkTheme()
	}

	radSM, radBase, radLG := resolveRadii(tone.RadiusPx)

	// Spacing & control height follow the active theme's --spacing token (default 0.25rem = 4px -> 28px controls).
	spacing := clampFloat32(tone.SpacingPx, 3, 5)
	controlH := clampFloat32(spacing*7, 26, 32)

	t := base.WithPreferences(prefs).WithAccent(tone.Primary)

	// MyGo native widget palette mapped directly from Shadcn tokens:
	// - Surface = --muted (balanced neutral surface in both light & dark)
	// - SurfaceHover = --accent (Shadcn hover/subtle highlight fill)
	// - Accent = --primary (Shadcn brand/CTA primary)
	surfaceHover := tone.Accent
	surfacePressed := blendColors(tone.Accent, tone.Foreground, 0.10)
	borderStrong := tone.Input
	if sameRGB(borderStrong, tone.Border) && borderStrong.A == tone.Border.A {
		borderStrong = blendColors(tone.Border, tone.Foreground, 0.14)
	}

	t.Background = tone.Background
	t.Surface = tone.Muted
	t.SurfaceHover = surfaceHover
	t.SurfacePressed = surfacePressed
	t.Border = tone.Border
	t.BorderStrong = borderStrong
	t.Text = tone.Foreground
	t.TextMuted = tone.MutedForeground
	t.Accent = tone.Primary
	t.AccentText = tone.PrimaryForeground
	t.InactiveAccent = tone.Primary
	t.Danger = tone.Destructive
	t.Success = tone.Success
	t.Warning = tone.Warning
	t.Inverse = tone.Foreground
	t.InverseText = tone.Background
	t.Scrollbar = tone.MutedForeground.Alpha(0.22)
	t.ScrollbarWidth = 4
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 8,
		ThumbWidth: 4,
		MinLength:  28,
		Thumb:      tone.MutedForeground.Alpha(0.22),
		Hover:      tone.MutedForeground.Alpha(0.46),
		Active:     tone.MutedForeground.Alpha(0.66),
	}
	t.Radius = radBase
	t.Spacing = spacing
	t.FontSize = TextBase
	t.Font = ResolveFontStack(cfg.FontFamily)

	inspectorBg := blendColors(tone.Background, tone.Muted, 0.45)
	segThumb := tone.Card
	if sameRGB(segThumb, tone.Muted) {
		segThumb = tone.Background
	}
	chartGrid := tone.Border.Alpha(0.55)
	if dark && tone.Border.A < 255 {
		chartGrid = tone.Border
	}

	var customHash string
	for _, ct := range cfg.CustomThemes {
		if config.ThemePreset(ct.ID) == cfg.ThemePreset {
			sum := sha256.Sum256([]byte(ct.Raw))
			customHash = hex.EncodeToString(sum[:6])
			break
		}
	}

	return Palette{
		UI: t,
		Key: Key{
			Dark:       dark,
			Preset:     st.ID,
			CustomHash: customHash,
			Font:       strings.TrimSpace(cfg.FontFamily),
			Prefs:      prefs,
		},
		Dark:    dark,
		ThemeID: st.ID,

		Background:    tone.Background,
		Foreground:    tone.Foreground,
		CardBg:        tone.Card,
		CardFg:        tone.CardForeground,
		PopoverBg:     tone.Popover,
		PopoverFg:     tone.PopoverForeground,
		Primary:       tone.Primary,
		PrimaryFg:     tone.PrimaryForeground,
		Secondary:     tone.Secondary,
		SecondaryFg:   tone.SecondaryForeground,
		Muted:         tone.Muted,
		MutedFg:       tone.MutedForeground,
		Accent:        tone.Accent,
		AccentFg:      tone.AccentForeground,
		Destructive:   tone.Destructive,
		DestructiveFg: tone.DestructiveForeground,
		Border:        tone.Border,
		Input:         tone.Input,
		Ring:          tone.Ring,

		SidebarBg:        tone.Sidebar,
		SidebarFg:        tone.SidebarForeground,
		SidebarPrimary:   tone.SidebarPrimary,
		SidebarPrimaryFg: tone.SidebarPrimaryForeground,
		SidebarAccent:    tone.SidebarAccent,
		SidebarAccentFg:  tone.SidebarAccentForeground,
		SidebarBorder:    tone.SidebarBorder,
		SidebarRing:      tone.SidebarRing,

		InspectorBg:  inspectorBg,
		SegmentTrack: tone.Muted,
		SegmentThumb: segThumb,
		TextDim:      tone.MutedForeground.Alpha(0.68),

		Success: tone.Success,
		Warning: tone.Warning,
		Info:    tone.Info,
		Danger:  tone.Destructive,

		Chart:     tone.Chart,
		Down:      tone.Chart[0],
		Up:        tone.Chart[1],
		Others:    tone.MutedForeground.Alpha(0.38),
		ChartGrid: chartGrid,

		RadiusSM: radSM,
		Radius:   radBase,
		RadiusLG: radLG,
		ControlH: controlH,
	}
}
