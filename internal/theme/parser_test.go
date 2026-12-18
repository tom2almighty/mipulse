package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
)

func TestBuiltInPresetsLoaded(t *testing.T) {
	if len(BuiltInThemes) != 5 {
		t.Fatalf("len(BuiltInThemes) = %d, want 5", len(BuiltInThemes))
	}
	wantIDs := []config.ThemePreset{
		config.PresetDefault,
		config.PresetClaude,
		config.PresetModernMinimal,
		config.PresetVercel,
		config.PresetTwitter,
	}
	for i, id := range wantIDs {
		st := BuiltInThemes[i]
		if st.ID != id {
			t.Fatalf("BuiltInThemes[%d].ID = %q, want %q", i, st.ID, id)
		}
		if st.Light.RadiusPx <= 0 || st.Dark.RadiusPx <= 0 {
			t.Fatalf("preset %q radius missing: light=%v dark=%v", id, st.Light.RadiusPx, st.Dark.RadiusPx)
		}
		if st.Light.Success != DefaultSuccessLight || st.Dark.Success != DefaultSuccessDark {
			t.Fatalf("preset %q fixed success semantic mismatch", id)
		}
		if st.Light.Info != DefaultInfoLight || st.Dark.Info != DefaultInfoDark {
			t.Fatalf("preset %q fixed info semantic mismatch", id)
		}
		if st.Light.Warning != DefaultWarningLight || st.Dark.Warning != DefaultWarningDark {
			t.Fatalf("preset %q fixed warning semantic mismatch", id)
		}
	}

	// Verify Twitter's large 1.3rem radius resolves cleanly without breaking controls.
	cfg := config.DefaultAppConfig().Ui
	cfg.ThemePreset = config.PresetTwitter
	pal := ResolveForMode(cfg, false, ui.Preferences{})
	if pal.Radius != 12 || pal.RadiusLG != 18 {
		t.Fatalf("twitter radii = (base=%v, lg=%v), want (12, 18)", pal.Radius, pal.RadiusLG)
	}

	// Verify Modern Minimal's 0.375rem (6px) radius.
	cfg.ThemePreset = config.PresetModernMinimal
	palMM := ResolveForMode(cfg, false, ui.Preferences{})
	if palMM.Radius != 4 || palMM.RadiusLG != 6 {
		t.Fatalf("modern-minimal radii = (base=%v, lg=%v), want (4, 6)", palMM.Radius, palMM.RadiusLG)
	}

	// Verify Default theme uses tweakcn blue-scale chart tokens and slim scrollbar style.
	cfg.ThemePreset = config.PresetDefault
	palDef := ResolveForMode(cfg, false, ui.Preferences{})
	for i, c := range palDef.Chart {
		if c.B <= c.R {
			t.Fatalf("default chart[%d] = %+v, expected blue-hue chart token (B > R)", i, c)
		}
	}
	if palDef.UI.ScrollbarStyle.ThumbWidth != 4 || palDef.UI.ScrollbarStyle.TrackWidth != 8 {
		t.Fatalf("unexpected scrollbar style: %+v", palDef.UI.ScrollbarStyle)
	}
}

func TestParseColorFormats(t *testing.T) {
	cWhite, ok := ParseColor("oklch(1 0 0)")
	if !ok || cWhite.R != 255 || cWhite.G != 255 || cWhite.B != 255 || cWhite.A != 255 {
		t.Fatalf("oklch white = %+v (ok=%v)", cWhite, ok)
	}
	cBorder, ok := ParseColor("oklch(1 0 0 / 10%)")
	if !ok || cBorder.R != 255 || cBorder.A < 20 || cBorder.A > 30 {
		t.Fatalf("oklch alpha%% = %+v (ok=%v)", cBorder, ok)
	}
	cHSL, ok := ParseColor("222.2 84% 4.9%")
	if !ok || cHSL.R > 10 || cHSL.B < 15 {
		t.Fatalf("bare hsl = %+v (ok=%v)", cHSL, ok)
	}
	cHex, ok := ParseColor("#2563EB")
	if !ok || cHex.R != 0x25 || cHex.G != 0x63 || cHex.B != 0xEB {
		t.Fatalf("hex = %+v (ok=%v)", cHex, ok)
	}
	cRGB, ok := ParseColor("rgba(29, 161, 242, 0.5)")
	if !ok || cRGB.R != 29 || cRGB.G != 161 || cRGB.B != 242 || cRGB.A < 120 || cRGB.A > 135 {
		t.Fatalf("rgba = %+v (ok=%v)", cRGB, ok)
	}
}

func TestParseShadcnCSS(t *testing.T) {
	css := `
:root {
  --background: oklch(1 0 0);
  --foreground: oklch(0.145 0 0);
  --card: oklch(0.98 0 0);
  --primary: #2563eb;
  --primary-foreground: #ffffff;
  --sidebar: oklch(0.96 0 0);
  --chart-1: oklch(0.62 0.19 260);
  --chart-2: oklch(0.69 0.16 160);
  --radius: 0.75rem;
  --font-sans: "Comic Sans MS";
}
.dark {
  --background: oklch(0.14 0 0);
  --foreground: oklch(0.98 0 0);
  --primary: #60a5fa;
  --sidebar: oklch(0.18 0 0);
  --info: #0ea5e9;
}
@theme inline {
  --color-background: var(--background);
  --radius-lg: var(--radius);
}
`
	th, err := ParseTheme(css, "My Tweak")
	if err != nil {
		t.Fatalf("ParseTheme error: %v", err)
	}
	if th.Name != "My Tweak" {
		t.Fatalf("name = %q", th.Name)
	}
	if th.Light.RadiusPx != 12 {
		t.Fatalf("radius = %v, want 12", th.Light.RadiusPx)
	}
	if th.Light.Primary.R != 0x25 || th.Light.Primary.G != 0x63 || th.Light.Primary.B != 0xEB {
		t.Fatalf("light primary = %+v", th.Light.Primary)
	}
	if th.Dark.Info.R != 0x0e || th.Dark.Info.G != 0xa5 || th.Dark.Info.B != 0xe9 {
		t.Fatalf("dark info override = %+v", th.Dark.Info)
	}
}

func TestNormalizeThemeURL(t *testing.T) {
	cases := map[string]string{
		"https://tweakcn.com/r/themes/claude.json": "https://tweakcn.com/r/themes/claude.json",
		"https://tweakcn.com/r/themes/claude":      "https://tweakcn.com/r/themes/claude.json",
		"https://tweakcn.com/themes/vercel":        "https://tweakcn.com/r/themes/vercel.json",
	}
	for in, want := range cases {
		got, err := NormalizeThemeURL(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeThemeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
