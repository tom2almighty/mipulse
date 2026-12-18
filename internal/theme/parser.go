package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/tom2almighty/mipulse/internal/config"
)

// Fixed high-contrast semantic status colors (not part of core Shadcn/tweakcn presets).
// A custom theme may still override them by declaring --success, --warning, or --info.
var (
	DefaultSuccessLight = s.Hex("#16A34A")
	DefaultSuccessDark  = s.Hex("#22C55E")
	DefaultWarningLight = s.Hex("#D97706")
	DefaultWarningDark  = s.Hex("#F59E0B")
	DefaultInfoLight    = s.Hex("#0284C7")
	DefaultInfoDark     = s.Hex("#38BDF8")
)

// ShadcnTone holds the complete Shadcn UI + fixed semantic token set for one mode (light or dark).
type ShadcnTone struct {
	Background               s.Color
	Foreground               s.Color
	Card                     s.Color
	CardForeground           s.Color
	Popover                  s.Color
	PopoverForeground        s.Color
	Primary                  s.Color
	PrimaryForeground        s.Color
	Secondary                s.Color
	SecondaryForeground      s.Color
	Muted                    s.Color
	MutedForeground          s.Color
	Accent                   s.Color
	AccentForeground         s.Color
	Destructive              s.Color
	DestructiveForeground    s.Color
	Border                   s.Color
	Input                    s.Color
	Ring                     s.Color
	Sidebar                  s.Color
	SidebarForeground        s.Color
	SidebarPrimary           s.Color
	SidebarPrimaryForeground s.Color
	SidebarAccent            s.Color
	SidebarAccentForeground  s.Color
	SidebarBorder            s.Color
	SidebarRing              s.Color
	Chart                    [5]s.Color
	RadiusPx                 float32
	SpacingPx                float32

	// Fixed semantic status tokens (overridable via --success / --warning / --info).
	Success s.Color
	Warning s.Color
	Info    s.Color
}

// ShadcnTheme represents a full dual-mode (Light + Dark) Shadcn / tweakcn theme.
type ShadcnTheme struct {
	ID        config.ThemePreset
	Name      string
	Subtitle  string
	BuiltIn   bool
	SourceURL string
	Light     ShadcnTone
	Dark      ShadcnTone
}

type registryThemeJSON struct {
	Name    string `json:"name"`
	CSSVars struct {
		Theme map[string]string `json:"theme"`
		Light map[string]string `json:"light"`
		Dark  map[string]string `json:"dark"`
	} `json:"cssVars"`
	CSSVarsV4 struct {
		Theme map[string]string `json:"theme"`
		Light map[string]string `json:"light"`
		Dark  map[string]string `json:"dark"`
	} `json:"cssVarsV4"`
}

// ParseTheme parses either a Shadcn / tweakcn Registry JSON or a CSS stylesheet
// containing `:root { ... }` and `.dark { ... }` variable blocks.
// Font variables (`--font-sans`, `--font-serif`, `--font-mono`) are intentionally ignored.
func ParseTheme(raw string, fallbackName string) (ShadcnTheme, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ShadcnTheme{}, errors.New("theme content is empty")
	}

	var (
		name      string
		themeVars map[string]string
		lightVars map[string]string
		darkVars  map[string]string
	)

	if strings.HasPrefix(trimmed, "{") {
		var doc registryThemeJSON
		if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
			return ShadcnTheme{}, fmt.Errorf("invalid theme JSON: %w", err)
		}
		name = strings.TrimSpace(doc.Name)
		themeVars = doc.CSSVars.Theme
		lightVars = doc.CSSVars.Light
		darkVars = doc.CSSVars.Dark
		if len(lightVars) == 0 && len(doc.CSSVarsV4.Light) > 0 {
			themeVars = doc.CSSVarsV4.Theme
			lightVars = doc.CSSVarsV4.Light
			darkVars = doc.CSSVarsV4.Dark
		}
	} else {
		themeVars, lightVars, darkVars = parseCSSBlocks(trimmed)
	}

	if len(lightVars) == 0 && len(darkVars) == 0 {
		return ShadcnTheme{}, errors.New("no Shadcn CSS variables found (expected :root/.dark CSS or tweakcn registry JSON)")
	}
	if len(lightVars) == 0 {
		lightVars = darkVars
	}
	if len(darkVars) == 0 {
		darkVars = lightVars
	}

	if !hasCoreTokens(lightVars) && !hasCoreTokens(darkVars) {
		return ShadcnTheme{}, errors.New("missing core Shadcn tokens (--background / --primary / --foreground)")
	}

	if name == "" {
		name = strings.TrimSpace(fallbackName)
	}
	if name == "" {
		name = "Custom Theme"
	}

	lightTone := buildShadcnTone(themeVars, lightVars, false)
	darkTone := buildShadcnTone(themeVars, darkVars, true)

	return ShadcnTheme{
		Name:     formatThemeName(name),
		Subtitle: "tweakcn",
		Light:    lightTone,
		Dark:     darkTone,
	}, nil
}

func hasCoreTokens(vars map[string]string) bool {
	found := 0
	for _, k := range []string{"background", "foreground", "primary", "card", "border"} {
		if v, ok := vars[k]; ok {
			if _, ok2 := ParseColor(v); ok2 {
				found++
			}
		}
	}
	return found >= 2
}

func formatThemeName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "Custom Theme"
	}
	// Only title-case kebab/snake slug names like "modern-minimal" or "claude".
	if strings.ContainsAny(raw, "-_") && raw == strings.ToLower(raw) {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '-' || r == '_' })
		for i, p := range parts {
			if len(p) > 0 {
				parts[i] = strings.ToUpper(p[:1]) + p[1:]
			}
		}
		return strings.Join(parts, " ")
	}
	if raw == strings.ToLower(raw) && len(raw) > 1 {
		return strings.ToUpper(raw[:1]) + raw[1:]
	}
	return raw
}

func parseCSSBlocks(src string) (themeVars, lightVars, darkVars map[string]string) {
	themeVars = make(map[string]string)
	lightVars = make(map[string]string)
	darkVars = make(map[string]string)

	clean := stripCSSComments(src)
	hasBlocks := false

	i := 0
	n := len(clean)
	for i < n {
		openIdx := strings.IndexByte(clean[i:], '{')
		if openIdx < 0 {
			break
		}
		selector := strings.TrimSpace(clean[i : i+openIdx])
		bodyStart := i + openIdx + 1

		// Find matching closing brace (handles nested @layer/@media blocks).
		depth := 1
		j := bodyStart
		for j < n && depth > 0 {
			switch clean[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		if depth != 0 {
			break
		}
		body := clean[bodyStart : j-1]
		i = j

		// If the body contains nested blocks (e.g. @layer base { :root { ... } }), recurse into it.
		if strings.ContainsRune(body, '{') {
			nt, nl, nd := parseCSSBlocks(body)
			mergeStringMap(themeVars, nt)
			mergeStringMap(lightVars, nl)
			mergeStringMap(darkVars, nd)
			if len(nt) > 0 || len(nl) > 0 || len(nd) > 0 {
				hasBlocks = true
			}
			continue
		}

		selLow := strings.ToLower(selector)
		decls := parseCSSDecls(body)
		if len(decls) == 0 {
			continue
		}
		hasBlocks = true

		switch {
		case strings.Contains(selLow, ".dark") || strings.Contains(selLow, `data-theme="dark"`) || strings.Contains(selLow, `data-theme='dark'`):
			mergeStringMap(darkVars, decls)
		case strings.Contains(selLow, "@theme"):
			mergeStringMap(themeVars, decls)
		case strings.Contains(selLow, ":root") || strings.Contains(selLow, "html") || strings.Contains(selLow, ":host") || strings.Contains(selLow, `data-theme="light"`) || strings.Contains(selLow, `data-theme='light'`):
			mergeStringMap(lightVars, decls)
		}
	}

	// Fallback: user pasted bare `--background: ...; --primary: ...;` lines without `:root { ... }`.
	if !hasBlocks {
		decls := parseCSSDecls(clean)
		mergeStringMap(lightVars, decls)
	}
	return themeVars, lightVars, darkVars
}

func stripCSSComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	i := 0
	for i < len(src) {
		if i+1 < len(src) && src[i] == '/' && src[i+1] == '*' {
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				break
			}
			i += 2 + end + 2
			continue
		}
		b.WriteByte(src[i])
		i++
	}
	return b.String()
}

func parseCSSDecls(body string) map[string]string {
	out := make(map[string]string)
	for stmt := range strings.SplitSeq(body, ";") {
		stmt = strings.TrimSpace(stmt)
		if !strings.HasPrefix(stmt, "--") {
			continue
		}
		colon := strings.IndexByte(stmt, ':')
		if colon < 0 {
			continue
		}
		key := strings.TrimSpace(strings.TrimPrefix(stmt[:colon], "--"))
		val := strings.TrimSpace(stmt[colon+1:])
		if key == "" || val == "" {
			continue
		}
		// Strip trailing !important
		if idx := strings.Index(strings.ToLower(val), "!important"); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		// Skip indirect var(...) references (e.g. inside @theme inline blocks)
		if strings.HasPrefix(strings.ToLower(val), "var(") {
			continue
		}
		// Ignore font tokens per app design (user controls font separately)
		if strings.HasPrefix(key, "font-") {
			continue
		}
		out[key] = val
	}
	return out
}

func mergeStringMap(dst, src map[string]string) {
	maps.Copy(dst, src)
}

func buildShadcnTone(themeVars, modeVars map[string]string, dark bool) ShadcnTone {
	getColor := func(key string, fallback s.Color) s.Color {
		if v, ok := modeVars[key]; ok {
			if c, ok2 := ParseColor(v); ok2 {
				return c
			}
		}
		if v, ok := themeVars[key]; ok {
			if c, ok2 := ParseColor(v); ok2 {
				return c
			}
		}
		return fallback
	}

	// Sensible Shadcn Neutral base fallbacks in case a custom theme omits optional keys.
	var baseBg, baseFg, baseCard, baseMuted, baseMutedFg, baseBorder, basePrimary, basePrimaryFg, baseDestructive s.Color
	if dark {
		baseBg = s.Hex("#09090B")
		baseFg = s.Hex("#FAFAFA")
		baseCard = s.Hex("#121215")
		baseMuted = s.Hex("#27272A")
		baseMutedFg = s.Hex("#A1A1AA")
		baseBorder = s.RGBA(255, 255, 255, 0.10)
		basePrimary = s.Hex("#FAFAFA")
		basePrimaryFg = s.Hex("#18181B")
		baseDestructive = s.Hex("#EF4444")
	} else {
		baseBg = s.Hex("#FFFFFF")
		baseFg = s.Hex("#09090B")
		baseCard = s.Hex("#FFFFFF")
		baseMuted = s.Hex("#F4F4F5")
		baseMutedFg = s.Hex("#71717A")
		baseBorder = s.Hex("#E4E4E7")
		basePrimary = s.Hex("#18181B")
		basePrimaryFg = s.Hex("#FAFAFA")
		baseDestructive = s.Hex("#DC2626")
	}

	t := ShadcnTone{}
	t.Background = getColor("background", baseBg)
	t.Foreground = getColor("foreground", baseFg)
	t.Card = getColor("card", t.Background)
	t.CardForeground = getColor("card-foreground", t.Foreground)
	t.Popover = getColor("popover", t.Card)
	t.PopoverForeground = getColor("popover-foreground", t.CardForeground)
	t.Primary = getColor("primary", basePrimary)
	t.PrimaryForeground = getColor("primary-foreground", contrastingText(t.Primary, basePrimaryFg))
	t.Secondary = getColor("secondary", baseMuted)
	t.SecondaryForeground = getColor("secondary-foreground", t.Foreground)
	t.Muted = getColor("muted", baseMuted)
	t.MutedForeground = getColor("muted-foreground", baseMutedFg)
	t.Accent = getColor("accent", t.Muted)
	t.AccentForeground = getColor("accent-foreground", t.Foreground)
	t.Destructive = getColor("destructive", baseDestructive)
	t.DestructiveForeground = getColor("destructive-foreground", contrastingText(t.Destructive, s.Hex("#FFFFFF")))
	t.Border = getColor("border", baseBorder)
	t.Input = getColor("input", t.Border)
	t.Ring = getColor("ring", t.Primary)

	// Sidebar tokens (fall back gracefully to card/muted/accent if custom CSS omits them)
	sidebarFallback := t.Card
	if sameRGB(sidebarFallback, t.Background) {
		sidebarFallback = blendColors(t.Background, t.Muted, 0.55)
	}
	t.Sidebar = getColor("sidebar", getColor("sidebar-background", sidebarFallback))
	t.SidebarForeground = getColor("sidebar-foreground", t.Foreground)
	t.SidebarPrimary = getColor("sidebar-primary", t.Primary)
	t.SidebarPrimaryForeground = getColor("sidebar-primary-foreground", t.PrimaryForeground)
	t.SidebarAccent = getColor("sidebar-accent", t.Accent)
	t.SidebarAccentForeground = getColor("sidebar-accent-foreground", t.AccentForeground)
	t.SidebarBorder = getColor("sidebar-border", t.Border)
	t.SidebarRing = getColor("sidebar-ring", t.Ring)

	// Fixed semantic status tokens (with optional override if explicitly provided in CSS/JSON)
	if dark {
		t.Success = getColor("success", DefaultSuccessDark)
		t.Warning = getColor("warning", DefaultWarningDark)
		t.Info = getColor("info", DefaultInfoDark)
	} else {
		t.Success = getColor("success", DefaultSuccessLight)
		t.Warning = getColor("warning", DefaultWarningLight)
		t.Info = getColor("info", DefaultInfoLight)
	}

	// Chart tokens (--chart-1 .. --chart-5)
	chartFallbacks := [5]s.Color{t.Primary, t.Info, t.Success, t.Warning, t.Destructive}
	for i := range 5 {
		t.Chart[i] = getColor(fmt.Sprintf("chart-%d", i+1), chartFallbacks[i])
	}

	// Radius (--radius)
	t.RadiusPx = 8
	if v, ok := modeVars["radius"]; ok {
		if px, ok2 := ParseRadiusPx(v); ok2 {
			t.RadiusPx = px
		}
	} else if v, ok := themeVars["radius"]; ok {
		if px, ok2 := ParseRadiusPx(v); ok2 {
			t.RadiusPx = px
		}
	}

	// Spacing (--spacing, default 0.25rem = 4px)
	t.SpacingPx = 4
	if v, ok := modeVars["spacing"]; ok {
		if px, ok2 := ParseRadiusPx(v); ok2 && px > 0 {
			t.SpacingPx = px
		}
	} else if v, ok := themeVars["spacing"]; ok {
		if px, ok2 := ParseRadiusPx(v); ok2 && px > 0 {
			t.SpacingPx = px
		}
	}

	// Suppress unused-variable edge if baseCard was overridden.
	_ = baseCard
	return t
}

// ParseRadiusPx parses CSS radius lengths like "0.625rem", "0.5rem", "1.3rem", "8px", or "0".
func ParseRadiusPx(raw string) (float32, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return 0, false
	}
	if v == "0" {
		return 0, true
	}
	if before, ok := strings.CutSuffix(v, "rem"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(before), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		if f < 0 {
			f = 0
		}
		return float32(f * 16.0), true
	}
	if before, ok := strings.CutSuffix(v, "px"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(before), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		if f < 0 {
			f = 0
		}
		return float32(f), true
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		if f < 0 {
			f = 0
		}
		return float32(f), true
	}
	return 0, false
}

// ParseColor parses CSS Color 4 strings used by Shadcn UI and tweakcn:
// oklch(L C H [/ A]), hsl(...), bare Tailwind v3 HSL triplets ("222.2 84% 4.9%"),
// rgb(...)/rgba(...), and #hex (#RGB, #RGBA, #RRGGBB, #RRGGBBAA).
func ParseColor(raw string) (s.Color, bool) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return s.Color{}, false
	}
	low := strings.ToLower(v)

	switch {
	case strings.HasPrefix(low, "#"):
		return parseHexColor(low)
	case strings.HasPrefix(low, "oklch(") && strings.HasSuffix(low, ")"):
		return parseOKLCH(low[len("oklch(") : len(low)-1])
	case strings.HasPrefix(low, "hsl(") && strings.HasSuffix(low, ")"):
		return parseHSL(low[len("hsl(") : len(low)-1])
	case strings.HasPrefix(low, "hsla(") && strings.HasSuffix(low, ")"):
		return parseHSL(low[len("hsla(") : len(low)-1])
	case strings.HasPrefix(low, "rgb(") && strings.HasSuffix(low, ")"):
		return parseRGB(low[len("rgb(") : len(low)-1])
	case strings.HasPrefix(low, "rgba(") && strings.HasSuffix(low, ")"):
		return parseRGB(low[len("rgba(") : len(low)-1])
	default:
		// Bare Tailwind v3 HSL triplet: e.g. "222.2 84% 4.9%" or "0 0% 100% / 0.5"
		if strings.Contains(low, "%") {
			return parseHSL(low)
		}
		return s.Color{}, false
	}
}

func parseHexColor(v string) (s.Color, bool) {
	h := strings.TrimPrefix(v, "#")
	switch len(h) {
	case 3:
		r, ok1 := parseHexByte(h[0:1] + h[0:1])
		g, ok2 := parseHexByte(h[1:2] + h[1:2])
		b, ok3 := parseHexByte(h[2:3] + h[2:3])
		if ok1 && ok2 && ok3 {
			return s.RGB(r, g, b), true
		}
	case 4:
		r, ok1 := parseHexByte(h[0:1] + h[0:1])
		g, ok2 := parseHexByte(h[1:2] + h[1:2])
		b, ok3 := parseHexByte(h[2:3] + h[2:3])
		a, ok4 := parseHexByte(h[3:4] + h[3:4])
		if ok1 && ok2 && ok3 && ok4 {
			return s.RGBA(r, g, b, float32(a)/255.0), true
		}
	case 6:
		r, ok1 := parseHexByte(h[0:2])
		g, ok2 := parseHexByte(h[2:4])
		b, ok3 := parseHexByte(h[4:6])
		if ok1 && ok2 && ok3 {
			return s.RGB(r, g, b), true
		}
	case 8:
		r, ok1 := parseHexByte(h[0:2])
		g, ok2 := parseHexByte(h[2:4])
		b, ok3 := parseHexByte(h[4:6])
		a, ok4 := parseHexByte(h[6:8])
		if ok1 && ok2 && ok3 && ok4 {
			return s.RGBA(r, g, b, float32(a)/255.0), true
		}
	}
	return s.Color{}, false
}

func parseHexByte(hh string) (uint8, bool) {
	u, err := strconv.ParseUint(hh, 16, 8)
	if err != nil {
		return 0, false
	}
	return uint8(u), true
}

func splitColorAndAlpha(inner string) ([]string, float64, bool) {
	alpha := 1.0
	mainPart := inner
	if before, after, ok := strings.Cut(inner, "/"); ok {
		mainPart = before
		aStr := strings.TrimSpace(after)
		aVal, ok := parseUnitOrPercent(aStr)
		if !ok {
			return nil, 0, false
		}
		alpha = clamp01(aVal)
	}
	parts := strings.FieldsFunc(mainPart, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ','
	})
	if len(parts) == 4 {
		aVal, ok := parseUnitOrPercent(parts[3])
		if !ok {
			return nil, 0, false
		}
		alpha = clamp01(aVal)
		parts = parts[:3]
	}
	if len(parts) != 3 {
		return nil, 0, false
	}
	return parts, alpha, true
}

func parseUnitOrPercent(tok string) (float64, bool) {
	tok = strings.TrimSpace(tok)
	if before, ok := strings.CutSuffix(tok, "%"); ok {
		f, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, false
		}
		return f / 100.0, true
	}
	f, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func parseAngleDeg(tok string) (float64, bool) {
	tok = strings.TrimSpace(tok)
	switch {
	case tok == "none":
		return 0, true
	case strings.HasSuffix(tok, "deg"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "deg"), 64)
		return f, err == nil
	case strings.HasSuffix(tok, "rad"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "rad"), 64)
		return f * 180.0 / math.Pi, err == nil
	case strings.HasSuffix(tok, "turn"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "turn"), 64)
		return f * 360.0, err == nil
	case strings.HasSuffix(tok, "grad"):
		f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "grad"), 64)
		return f * 0.9, err == nil
	default:
		f, err := strconv.ParseFloat(tok, 64)
		return f, err == nil
	}
}

// parseOKLCH converts CSS Color 4 oklch(L C H [/ A]) to sRGB using Ottosson's Oklab matrices.
func parseOKLCH(inner string) (s.Color, bool) {
	parts, alpha, ok := splitColorAndAlpha(inner)
	if !ok {
		return s.Color{}, false
	}
	L, ok1 := parseUnitOrPercent(parts[0])
	C, ok2 := parseUnitOrPercent(parts[1])
	H, ok3 := parseAngleDeg(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return s.Color{}, false
	}
	// If chroma was given as percentage (100% = 0.4 per CSS Color 4).
	if strings.HasSuffix(parts[1], "%") {
		C = C * 0.4
	}
	L = clamp01(L)
	if C < 0 {
		C = 0
	}

	hRad := H * math.Pi / 180.0
	a := C * math.Cos(hRad)
	b := C * math.Sin(hRad)

	l_ := L + 0.3963377774*a + 0.2158037573*b
	m_ := L - 0.1055613458*a - 0.0638541728*b
	s_ := L - 0.0894841775*a - 1.2914855480*b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	sv := s_ * s_ * s_

	rLin := +4.0767416621*l - 3.3077115913*m + 0.2309699292*sv
	gLin := -1.2684380046*l + 2.6097574011*m - 0.3413193965*sv
	bLin := -0.0041960863*l - 0.7034186147*m + 1.7076147010*sv

	r := linearToSRGBByte(rLin)
	g := linearToSRGBByte(gLin)
	bl := linearToSRGBByte(bLin)
	if alpha >= 0.999 {
		return s.RGB(r, g, bl), true
	}
	return s.RGBA(r, g, bl, float32(alpha)), true
}

func linearToSRGBByte(c float64) uint8 {
	c = clamp01(c)
	var v float64
	if c <= 0.0031308 {
		v = 12.92 * c
	} else {
		v = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clamp01(v) * 255.0))
}

func parseHSL(inner string) (s.Color, bool) {
	parts, alpha, ok := splitColorAndAlpha(inner)
	if !ok {
		return s.Color{}, false
	}
	h, ok1 := parseAngleDeg(parts[0])
	sat, ok2 := parseUnitOrPercent(parts[1])
	lig, ok3 := parseUnitOrPercent(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return s.Color{}, false
	}
	sat = clamp01(sat)
	lig = clamp01(lig)
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}

	c := (1 - math.Abs(2*lig-1)) * sat
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := lig - c/2

	var rf, gf, bf float64
	switch {
	case h < 60:
		rf, gf, bf = c, x, 0
	case h < 120:
		rf, gf, bf = x, c, 0
	case h < 180:
		rf, gf, bf = 0, c, x
	case h < 240:
		rf, gf, bf = 0, x, c
	case h < 300:
		rf, gf, bf = x, 0, c
	default:
		rf, gf, bf = c, 0, x
	}

	r := uint8(math.Round(clamp01(rf+m) * 255.0))
	g := uint8(math.Round(clamp01(gf+m) * 255.0))
	b := uint8(math.Round(clamp01(bf+m) * 255.0))
	if alpha >= 0.999 {
		return s.RGB(r, g, b), true
	}
	return s.RGBA(r, g, b, float32(alpha)), true
}

func parseRGB(inner string) (s.Color, bool) {
	parts, alpha, ok := splitColorAndAlpha(inner)
	if !ok {
		return s.Color{}, false
	}
	parseCh := func(tok string) (uint8, bool) {
		if before, ok := strings.CutSuffix(tok, "%"); ok {
			f, err := strconv.ParseFloat(before, 64)
			if err != nil {
				return 0, false
			}
			return uint8(math.Round(clamp01(f/100.0) * 255.0)), true
		}
		f, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return 0, false
		}
		return uint8(math.Round(clamp01(f/255.0) * 255.0)), true
	}
	r, ok1 := parseCh(parts[0])
	g, ok2 := parseCh(parts[1])
	b, ok3 := parseCh(parts[2])
	if !ok1 || !ok2 || !ok3 {
		return s.Color{}, false
	}
	if alpha >= 0.999 {
		return s.RGB(r, g, b), true
	}
	return s.RGBA(r, g, b, float32(alpha)), true
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sameRGB(a, b s.Color) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B
}

func blendColors(base, overlay s.Color, t float64) s.Color {
	t = clamp01(t)
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*(1-t) + float64(b)*t))
	}
	return s.RGB(mix(base.R, overlay.R), mix(base.G, overlay.G), mix(base.B, overlay.B))
}

func contrastingText(bg, fallback s.Color) s.Color {
	if bg.A == 0 {
		return fallback
	}
	lum := 0.2126*float64(bg.R)/255.0 + 0.7152*float64(bg.G)/255.0 + 0.0722*float64(bg.B)/255.0
	if lum > 0.56 {
		return s.Hex("#09090B")
	}
	return s.Hex("#FAFAFA")
}

// NormalizeThemeURL converts tweakcn theme page or registry URLs into direct JSON fetch URLs.
func NormalizeThemeURL(rawURL string) (string, error) {
	uStr := strings.TrimSpace(rawURL)
	if uStr == "" {
		return "", errors.New("theme URL is empty")
	}
	u, err := url.Parse(uStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("invalid URL (expected http:// or https://)")
	}
	host := strings.ToLower(u.Hostname())
	if host == "tweakcn.com" || host == "www.tweakcn.com" {
		p := strings.TrimRight(u.Path, "/")
		if strings.HasPrefix(p, "/r/themes/") && !strings.HasSuffix(p, ".json") {
			u.Path = p + ".json"
		} else if slug, ok := strings.CutPrefix(p, "/themes/"); ok {
			if slug != "" && !strings.Contains(slug, "/") {
				u.Path = "/r/themes/" + strings.TrimSuffix(slug, ".json") + ".json"
			}
		}
	}
	return u.String(), nil
}

// FetchThemeFromURL downloads and validates a tweakcn Registry JSON or Shadcn CSS URL.
func FetchThemeFromURL(ctx context.Context, rawURL string) (resolvedURL string, raw string, parsed ShadcnTheme, err error) {
	resolvedURL, err = NormalizeThemeURL(rawURL)
	if err != nil {
		return "", "", ShadcnTheme{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolvedURL, nil)
	if err != nil {
		return "", "", ShadcnTheme{}, err
	}
	req.Header.Set("Accept", "application/json, text/css, text/plain;q=0.9, */*;q=0.5")
	req.Header.Set("User-Agent", "mipulse/"+config.AppVersion)

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", ShadcnTheme{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", ShadcnTheme{}, fmt.Errorf("HTTP %d from %s", resp.StatusCode, resolvedURL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", "", ShadcnTheme{}, err
	}

	u, _ := url.Parse(resolvedURL)
	base := path.Base(u.Path)
	fallbackName := strings.TrimSuffix(strings.TrimSuffix(base, ".json"), ".css")
	raw = strings.TrimSpace(string(body))
	parsed, err = ParseTheme(raw, fallbackName)
	if err != nil {
		return "", "", ShadcnTheme{}, err
	}
	parsed.SourceURL = resolvedURL
	return resolvedURL, raw, parsed, nil
}
