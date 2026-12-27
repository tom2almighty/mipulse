package theme

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/internal/config"
)

func TestAccentSpecsValid(t *testing.T) {
	if len(AccentSpecs) != 8 {
		t.Fatalf("len(AccentSpecs) = %d, want 8", len(AccentSpecs))
	}
	for _, spec := range AccentSpecs {
		if spec.LabelKey == "" || !spec.Light.IsSet() || !spec.Dark.IsSet() {
			t.Fatalf("invalid AccentSpec: %+v", spec)
		}
	}
}

func TestResolveForModeLightAndDark(t *testing.T) {
	cfg := config.DefaultAppConfig().Ui

	light := ResolveForMode(cfg, false, ui.Preferences{})
	if light.Dark || light.UI.Dark {
		t.Fatalf("expected light mode")
	}
	if light.UI.MenuHighlight != light.UI.SurfaceHover || light.UI.MenuHighlightText != light.UI.Text {
		t.Fatalf("light MenuHighlight mismatch: got (%+v, %+v)", light.UI.MenuHighlight, light.UI.MenuHighlightText)
	}
	if light.UI.Accent != s.Hex("#007AFF") {
		t.Fatalf("light default accent = %+v, want #007AFF", light.UI.Accent)
	}

	dark := ResolveForMode(cfg, true, ui.Preferences{})
	if !dark.Dark || !dark.UI.Dark {
		t.Fatalf("expected dark mode")
	}
	if dark.UI.MenuHighlight != dark.UI.SurfaceHover || dark.UI.MenuHighlightText != dark.UI.Text {
		t.Fatalf("dark MenuHighlight mismatch: got (%+v, %+v)", dark.UI.MenuHighlight, dark.UI.MenuHighlightText)
	}
	if dark.UI.Accent != s.Hex("#0A84FF") {
		t.Fatalf("dark default accent = %+v, want #0A84FF", dark.UI.Accent)
	}
}

func TestResolveForModeAccentAndPreferences(t *testing.T) {
	osAccent := s.Hex("#FF6B00")
	cfg := config.DefaultAppConfig().Ui

	// System accent adopts OS preference and TextScale.
	palSys := ResolveForMode(cfg, false, ui.Preferences{Accent: osAccent, TextScale: 1.25})
	if palSys.UI.Accent != osAccent {
		t.Fatalf("AccentSystem should follow OS accent: got %+v, want %+v", palSys.UI.Accent, osAccent)
	}
	if palSys.UI.FontSize != TextBase*1.25 {
		t.Fatalf("FontSize = %v, want %v", palSys.UI.FontSize, TextBase*1.25)
	}

	// Explicit swatch overrides OS accent while preserving TextScale.
	cfg.Accent = config.AccentPurple
	palPurp := ResolveForMode(cfg, false, ui.Preferences{Accent: osAccent, TextScale: 1.25})
	wantPurp := FindAccent(config.AccentPurple).Light
	if palPurp.UI.Accent != wantPurp {
		t.Fatalf("AccentPurple = %+v, want %+v", palPurp.UI.Accent, wantPurp)
	}
	if palPurp.UI.FontSize != TextBase*1.25 {
		t.Fatalf("FontSize scaling lost with explicit accent: got %v, want %v", palPurp.UI.FontSize, TextBase*1.25)
	}
}

func TestResolveForModeCustomAccent(t *testing.T) {
	osAccent := s.Hex("#FF6B00")
	prefs := ui.Preferences{Accent: osAccent, TextScale: 1.25}

	cfg := config.DefaultAppConfig().Ui
	cfg.Accent = config.AccentCustom

	// Valid hex & hex with alpha both resolve to opaque RGB, override OS accent, preserve TextScale.
	for _, raw := range []string{"#e11d48", " #e11d4880 "} {
		cfg.CustomAccent = raw
		pal := ResolveForMode(cfg, false, prefs)
		want := s.RGB(0xE1, 0x1D, 0x48)
		if pal.UI.Accent != want {
			t.Fatalf("CustomAccent %q: got %+v, want %+v", raw, pal.UI.Accent, want)
		}
		if pal.Key.CustomAccent != "#E11D48" {
			t.Fatalf("CustomAccent %q: Key.CustomAccent = %q, want #E11D48", raw, pal.Key.CustomAccent)
		}
		if pal.UI.FontSize != TextBase*1.25 {
			t.Fatalf("CustomAccent %q: FontSize = %v, want %v", raw, pal.UI.FontSize, TextBase*1.25)
		}
	}

	// Different custom hex values yield distinct Keys.
	cfg.CustomAccent = "#112233"
	palA := ResolveForMode(cfg, false, prefs)
	cfg.CustomAccent = "#445566"
	palB := ResolveForMode(cfg, false, prefs)
	if palA.Key == palB.Key {
		t.Fatalf("expected distinct Keys for different custom accents: %+v", palA.Key)
	}

	// Invalid or empty hex falls back to default accent per mode.
	for _, raw := range []string{"", "not-a-color"} {
		cfg.CustomAccent = raw
		light := ResolveForMode(cfg, false, prefs)
		if light.UI.Accent != s.Hex("#007AFF") {
			t.Fatalf("fallback light accent for %q = %+v, want #007AFF", raw, light.UI.Accent)
		}
		dark := ResolveForMode(cfg, true, prefs)
		if dark.UI.Accent != s.Hex("#0A84FF") {
			t.Fatalf("fallback dark accent for %q = %+v, want #0A84FF", raw, dark.UI.Accent)
		}
	}
}
