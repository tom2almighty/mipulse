package theme

import (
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

// AccentSpec describes a selectable macOS AppKit-style accent color swatch.
type AccentSpec struct {
	ID       config.AccentColor
	LabelKey string
	Light    s.Color
	Dark     s.Color
}

// AccentSpecs lists the available accent choices in display order.
var AccentSpecs = []AccentSpec{
	{ID: config.AccentSystem, LabelKey: "settings.accent_system", Light: s.Hex("#007AFF"), Dark: s.Hex("#0A84FF")},
	{ID: config.AccentBlue, LabelKey: "settings.accent_blue", Light: s.Hex("#007AFF"), Dark: s.Hex("#0A84FF")},
	{ID: config.AccentIndigo, LabelKey: "settings.accent_indigo", Light: s.Hex("#5856D6"), Dark: s.Hex("#5E5CE6")},
	{ID: config.AccentPurple, LabelKey: "settings.accent_purple", Light: s.Hex("#AF52DE"), Dark: s.Hex("#BF5AF2")},
	{ID: config.AccentPink, LabelKey: "settings.accent_pink", Light: s.Hex("#FF2D55"), Dark: s.Hex("#FF375F")},
	{ID: config.AccentOrange, LabelKey: "settings.accent_orange", Light: s.Hex("#FF9500"), Dark: s.Hex("#FF9F0A")},
	{ID: config.AccentGreen, LabelKey: "settings.accent_green", Light: s.Hex("#28CD41"), Dark: s.Hex("#32D74B")},
	{ID: config.AccentGraphite, LabelKey: "settings.accent_graphite", Light: s.Hex("#8E8E93"), Dark: s.Hex("#98989D")},
}

// FindAccent returns the AccentSpec for id, defaulting to AccentSystem.
func FindAccent(id config.AccentColor) AccentSpec {
	for _, spec := range AccentSpecs {
		if spec.ID == id {
			return spec
		}
	}
	return AccentSpecs[0]
}

// ParseCustomAccent parses a hex color string into an opaque RGB Color,
// returning fallback if hex is empty, invalid, or unset.
func ParseCustomAccent(hex string, fallback s.Color) s.Color {
	c, err := s.ParseHex(strings.TrimSpace(hex))
	if err != nil || !c.IsSet() {
		return fallback
	}
	return s.RGB(c.R, c.G, c.B)
}

// FormatHexRGB formats a Color as uppercase #RRGGBB without alpha.
func FormatHexRGB(c s.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// Key uniquely identifies the resolved appearance inputs so memos can skip
// redundant ui.SetTheme calls on unrelated state updates.
type Key struct {
	Dark         bool
	Accent       config.AccentColor
	CustomAccent string
	Font         string
	Prefs        ui.Preferences
}

// Palette exposes the resolved native MyGo theme plus AppKit structural
// backdrop surfaces and curated data visualization colors.
// UI controls read s.Palette.* directly from UI.
type Palette struct {
	UI   *ui.Theme
	Key  Key
	Dark bool

	// AppKit structural surfaces
	SidebarBg   s.Color
	CanvasBg    s.Color
	InspectorBg s.Color
	TextDim     s.Color

	// Semantic & data visualization colors (Apple Charts inspired)
	Info      s.Color
	Chart     [8]s.Color
	Down      s.Color
	Up        s.Color
	Others    s.Color
	ChartGrid s.Color
}

// ChartColor returns a stable, high-contrast series color for arbitrary indices.
func (p Palette) ChartColor(idx int) s.Color {
	if idx < 0 {
		idx = 0
	}
	return p.Chart[idx%len(p.Chart)]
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

// Resolve computes the active native MyGo theme and AppKit Palette from the current UI context and config.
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
	base := ui.LightTheme()
	defaultAccent := s.Hex("#007AFF")
	if dark {
		base = ui.DarkTheme()
		defaultAccent = s.Hex("#0A84FF")
	}

	t := base.WithAccent(defaultAccent)
	t.MenuHighlight = t.SurfaceHover
	t.MenuHighlightText = t.Text
	t.Scrollbar = t.TextMuted.Alpha(0.24)
	t.ScrollbarWidth = 4
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 8,
		ThumbWidth: 4,
		MinLength:  28,
		Thumb:      t.TextMuted.Alpha(0.24),
		Hover:      t.TextMuted.Alpha(0.46),
		Active:     t.TextMuted.Alpha(0.66),
	}
	t.FontSize = TextBase
	t.Font = ResolveFontStack(cfg.FontFamily)

	accentID := cfg.Accent
	if accentID == "" {
		accentID = config.AccentSystem
	}
	resolvedCustomHex := ""
	switch accentID {
	case config.AccentSystem:
		t = t.WithPreferences(prefs)
	case config.AccentCustom:
		chosen := ParseCustomAccent(cfg.CustomAccent, defaultAccent)
		resolvedCustomHex = FormatHexRGB(chosen)
		p := prefs
		p.Accent = s.Color{}
		t = t.WithAccent(chosen).WithPreferences(p)
	default:
		spec := FindAccent(accentID)
		chosen := spec.Light
		if dark {
			chosen = spec.Dark
		}
		p := prefs
		p.Accent = s.Color{}
		t = t.WithAccent(chosen).WithPreferences(p)
	}

	var (
		sidebarBg, canvasBg, inspectorBg, info s.Color
		chart                                  [8]s.Color
	)
	if dark {
		sidebarBg = s.Hex("#1C1C20")
		canvasBg = s.Hex("#141416")
		inspectorBg = s.Hex("#1C1C20")
		info = s.Hex("#0A84FF")
		chart = [8]s.Color{
			s.Hex("#0A84FF"), // blue
			s.Hex("#BF5AF2"), // purple
			s.Hex("#FF9F0A"), // orange
			s.Hex("#40CBE0"), // teal
			s.Hex("#FF375F"), // pink
			s.Hex("#5E5CE6"), // indigo
			s.Hex("#30D158"), // green
			s.Hex("#AC8E68"), // warm gray
		}
	} else {
		sidebarBg = s.Hex("#F5F5F7")
		canvasBg = s.Hex("#F5F5F7")
		inspectorBg = s.Hex("#F8F8FA")
		info = s.Hex("#007AFF")
		chart = [8]s.Color{
			s.Hex("#007AFF"), // blue
			s.Hex("#AF52DE"), // purple
			s.Hex("#FF9500"), // orange
			s.Hex("#00C7BE"), // teal
			s.Hex("#FF2D55"), // pink
			s.Hex("#5856D6"), // indigo
			s.Hex("#34C759"), // green
			s.Hex("#A2845E"), // warm gray
		}
	}

	return Palette{
		UI:   t,
		Key:  Key{Dark: dark, Accent: accentID, CustomAccent: resolvedCustomHex, Font: strings.TrimSpace(cfg.FontFamily), Prefs: prefs},
		Dark: dark,

		SidebarBg:   sidebarBg,
		CanvasBg:    canvasBg,
		InspectorBg: inspectorBg,
		TextDim:     t.TextMuted.Alpha(0.68),

		Info:      info,
		Chart:     chart,
		Down:      chart[0],
		Up:        chart[1],
		Others:    t.TextMuted.Alpha(0.38),
		ChartGrid: t.Border.Alpha(0.55),
	}
}
