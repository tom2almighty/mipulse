package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	AppName              = "mipulse"
	LegacyConfigFilename = "mipulse.toml"
	DBFilename           = "mipulse.db"
	LogFilename          = "mipulse.log"
	DefaultProxyHost     = "127.0.0.1"
	DefaultProxyBypass   = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>"
)

// AppVersion can be overridden at build time via -ldflags "-X github.com/tom2almighty/mipulse/internal/config.AppVersion=..."
var AppVersion = "2.1.1"

type UiDensity string

const (
	DensityCompact     UiDensity = "compact"
	DensityStandard    UiDensity = "standard"
	DensityComfortable UiDensity = "comfortable"
)

func (d UiDensity) MaxControlRadius() float32 {
	switch d {
	case DensityCompact:
		return 8
	case DensityComfortable:
		return 12
	default:
		return 10
	}
}

type LanguageSetting string

const (
	LangAuto LanguageSetting = "auto"
	LangZhCN LanguageSetting = "zh-cn"
	LangEnUS LanguageSetting = "en-us"
)

type ThemeSetting string

const (
	ThemeSystem ThemeSetting = "system"
	ThemeLight  ThemeSetting = "light"
	ThemeDark   ThemeSetting = "dark"
)

type ThemePreset string

const (
	PresetPulseCobalt   ThemePreset = "pulse-cobalt"
	PresetShadcnZinc    ThemePreset = "shadcn-zinc"
	PresetOceanSlate    ThemePreset = "ocean-slate"
	PresetEmeraldForest ThemePreset = "emerald-forest"
	PresetVioletDusk    ThemePreset = "violet-dusk"
	PresetWarmAmber     ThemePreset = "warm-amber"
	PresetCustom        ThemePreset = "custom"
)

type RadiusPreset string

const (
	RadiusNone    RadiusPreset = "none"
	RadiusSharp   RadiusPreset = "sharp"
	RadiusDefault RadiusPreset = "default"
	RadiusRounded RadiusPreset = "rounded"
	RadiusCustom  RadiusPreset = "custom"
)

func (r RadiusPreset) ResolvePx(customPx uint8, maxControl float32) (base float32, lg float32) {
	switch r {
	case RadiusNone:
		return 0, 0
	case RadiusSharp:
		return minFloat32(4, maxControl), 6
	case RadiusRounded:
		return minFloat32(10, maxControl), 14
	case RadiusCustom:
		raw := float32(customPx)
		if raw > 14 {
			raw = 14
		}
		if raw == 0 {
			return 0, 0
		}
		return minFloat32(raw, maxControl), minFloat32(raw+4, 18)
	default:
		return minFloat32(6, maxControl), 10
	}
}

func minFloat32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

type ProfileKind string

const (
	ProfileLocal ProfileKind = "local"
	ProfileURL   ProfileKind = "url"
)

type CoreConfig struct {
	Path          string `json:"path" toml:"path"`
	ActiveProfile string `json:"active_profile" toml:"active_profile"`
	AutoStartCore bool   `json:"auto_start_core" toml:"auto_start_core"`
}

type SystemProxyConfig struct {
	UseCustom bool   `json:"use_custom" toml:"use_custom"`
	Host      string `json:"host" toml:"host"`
	Port      uint16 `json:"port" toml:"port"`
	Bypass    string `json:"bypass" toml:"bypass"`
}

type UiConfig struct {
	Language         LanguageSetting `json:"language" toml:"language"`
	Theme            ThemeSetting    `json:"theme" toml:"theme"`
	ThemePreset      ThemePreset     `json:"theme_preset" toml:"theme_preset"`
	CustomPrimaryHex string          `json:"custom_primary_hex" toml:"custom_primary_hex"`
	RadiusPreset     RadiusPreset    `json:"radius_preset" toml:"radius_preset"`
	CustomRadiusPx   uint8           `json:"custom_radius_px" toml:"custom_radius_px"`
	UiDensity        UiDensity       `json:"ui_density" toml:"ui_density"`
	ShadowEnabled    bool            `json:"shadow_enabled" toml:"shadow_enabled"`
	FontFamily       string          `json:"font_family,omitempty" toml:"font_family"`
	AutostartToTray  bool            `json:"autostart_to_tray" toml:"autostart_to_tray"`
	CloseToTray      bool            `json:"close_to_tray" toml:"close_to_tray"`
	AutoCheckUpdates bool            `json:"auto_check_updates" toml:"auto_check_updates"`
	SidebarCollapsed bool            `json:"sidebar_collapsed" toml:"sidebar_collapsed"`
}

type MonitorConfig struct {
	RetentionDays         uint32 `json:"retention_days" toml:"retention_days"`
	FilterDirectTraffic   bool   `json:"filter_direct_traffic" toml:"filter_direct_traffic"`
	DomainGroupingEnabled bool   `json:"domain_grouping_enabled" toml:"domain_grouping_enabled"`
	PollIntervalMs        uint64 `json:"poll_interval_ms" toml:"poll_interval_ms"`
	FlushIntervalMs       uint64 `json:"flush_interval_ms" toml:"flush_interval_ms"`
}

type ProfileConfig struct {
	Type ProfileKind `json:"type" toml:"type"`
	Path string      `json:"path,omitempty" toml:"path"`
	URL  string      `json:"url,omitempty" toml:"url"`
}

type AppConfig struct {
	Core        CoreConfig               `json:"core" toml:"core"`
	SystemProxy SystemProxyConfig        `json:"system_proxy" toml:"system_proxy"`
	Ui          UiConfig                 `json:"ui" toml:"ui"`
	Monitor     MonitorConfig            `json:"monitor" toml:"monitor"`
	Profiles    map[string]ProfileConfig `json:"profiles" toml:"profiles"`
}

func DefaultAppConfig() AppConfig {
	return AppConfig{
		Core: CoreConfig{
			AutoStartCore: true,
		},
		SystemProxy: SystemProxyConfig{
			Host:   DefaultProxyHost,
			Port:   0,
			Bypass: DefaultProxyBypass,
		},
		Ui: UiConfig{
			Language:         LangAuto,
			Theme:            ThemeSystem,
			ThemePreset:      PresetPulseCobalt,
			CustomPrimaryHex: "#34619B",
			RadiusPreset:     RadiusDefault,
			CustomRadiusPx:   6,
			UiDensity:        DensityStandard,
			ShadowEnabled:    true,
			AutostartToTray:  true,
			CloseToTray:      true,
			AutoCheckUpdates: true,
		},
		Monitor: MonitorConfig{
			RetentionDays:         30,
			FilterDirectTraffic:   false,
			DomainGroupingEnabled: true,
			PollIntervalMs:        5000,
			FlushIntervalMs:       600000,
		},
		Profiles: make(map[string]ProfileConfig),
	}
}

func (c *AppConfig) Normalize() {
	if c.Profiles == nil {
		c.Profiles = make(map[string]ProfileConfig)
	}
	c.SystemProxy.Host = strings.TrimSpace(c.SystemProxy.Host)
	if c.SystemProxy.Host == "" {
		c.SystemProxy.Host = DefaultProxyHost
	}
	c.SystemProxy.Bypass = strings.TrimSpace(c.SystemProxy.Bypass)

	if c.Ui.CustomRadiusPx > 14 {
		c.Ui.CustomRadiusPx = 14
	}
	if strings.TrimSpace(c.Ui.CustomPrimaryHex) == "" {
		c.Ui.CustomPrimaryHex = "#34619B"
	}
	if c.Ui.Language == "" {
		c.Ui.Language = LangAuto
	}
	if c.Ui.Theme == "" {
		c.Ui.Theme = ThemeSystem
	}
	if c.Ui.ThemePreset == "" {
		c.Ui.ThemePreset = PresetPulseCobalt
	}
	if c.Ui.RadiusPreset == "" {
		c.Ui.RadiusPreset = RadiusDefault
	}
	if c.Ui.UiDensity == "" {
		c.Ui.UiDensity = DensityStandard
	}

	if c.Monitor.RetentionDays < 1 {
		c.Monitor.RetentionDays = 1
	} else if c.Monitor.RetentionDays > 365 {
		c.Monitor.RetentionDays = 365
	}
	if c.Monitor.PollIntervalMs < 500 {
		c.Monitor.PollIntervalMs = 500
	}
	if c.Monitor.FlushIntervalMs < 10000 {
		c.Monitor.FlushIntervalMs = 10000
	}

	if len(c.Profiles) == 1 {
		if p, ok := c.Profiles["default"]; ok && strings.TrimSpace(p.Path) == "" && strings.TrimSpace(p.URL) == "" {
			delete(c.Profiles, "default")
		}
	}
	if len(c.Profiles) == 0 {
		c.Core.ActiveProfile = ""
	} else if _, ok := c.Profiles[c.Core.ActiveProfile]; !ok {
		keys := c.SortedProfileNames()
		c.Core.ActiveProfile = keys[0]
	}
}

func (c *AppConfig) SortedProfileNames() []string {
	keys := make([]string, 0, len(c.Profiles))
	for k := range c.Profiles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (c *AppConfig) HasManagedCoreConfigured() bool {
	if strings.TrimSpace(c.Core.Path) == "" {
		return false
	}
	p, ok := c.Profiles[c.Core.ActiveProfile]
	if !ok {
		return false
	}
	if p.Type == ProfileURL {
		return strings.TrimSpace(p.URL) != ""
	}
	return strings.TrimSpace(p.Path) != ""
}

func ValidateProfileName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("profile name cannot be empty")
	}
	if strings.TrimSpace(name) != name {
		return errors.New("profile name cannot have leading or trailing whitespace")
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return errors.New("profile name contains invalid characters")
	}
	return nil
}

func (p ProfileConfig) Validate(baseDir string) error {
	if p.Type == ProfileURL {
		raw := strings.TrimSpace(p.URL)
		if raw == "" {
			return errors.New("profile URL cannot be empty")
		}
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("invalid profile URL: %w", err)
		}
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("profile URL must use http or https with a valid host")
		}
		return nil
	}
	raw := strings.TrimSpace(p.Path)
	if raw == "" {
		return errors.New("profile YAML path cannot be empty")
	}
	resolved := ResolvePath(baseDir, raw)
	info, err := os.Stat(resolved)
	if err != nil {
		return fmt.Errorf("profile YAML not found: %s", resolved)
	}
	if info.IsDir() {
		return fmt.Errorf("profile YAML path is a directory: %s", resolved)
	}
	return nil
}

func (c *AppConfig) ValidateCore(baseDir string) error {
	rawCore := strings.TrimSpace(c.Core.Path)
	if rawCore == "" {
		return errors.New("mihomo executable path is empty")
	}
	corePath := ResolvePath(baseDir, rawCore)
	info, err := os.Stat(corePath)
	if err != nil {
		return fmt.Errorf("mihomo executable not found: %s", corePath)
	}
	if info.IsDir() {
		return fmt.Errorf("mihomo executable path is a directory: %s", corePath)
	}
	if err := ValidateProfileName(c.Core.ActiveProfile); err != nil {
		return err
	}
	p, ok := c.Profiles[c.Core.ActiveProfile]
	if !ok {
		return fmt.Errorf("active profile %q not found", c.Core.ActiveProfile)
	}
	return p.Validate(baseDir)
}

type AppPaths struct {
	ExePath          string
	BaseDir          string
	DataDir          string
	LegacyConfigPath string
	DBPath           string
	LogPath          string
	ProfileCacheDir  string
}

func ResolveAppPaths() (AppPaths, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = "."
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	baseDir := filepath.Dir(exe)
	dataDir := resolveWritableDataDir(baseDir)
	p := AppPaths{
		ExePath:          exe,
		BaseDir:          baseDir,
		DataDir:          dataDir,
		LegacyConfigPath: filepath.Join(dataDir, LegacyConfigFilename),
		DBPath:           filepath.Join(dataDir, DBFilename),
		LogPath:          filepath.Join(dataDir, LogFilename),
		ProfileCacheDir:  filepath.Join(dataDir, "cache", "profiles"),
	}
	if err := p.EnsureDirs(); err != nil {
		return p, err
	}
	return p, nil
}

func (p AppPaths) EnsureDirs() error {
	if err := os.MkdirAll(p.DataDir, 0o755); err != nil {
		return err
	}
	return os.MkdirAll(p.ProfileCacheDir, 0o755)
}

func resolveWritableDataDir(baseDir string) string {
	if env := strings.TrimSpace(os.Getenv("MIPULSE_DATA_DIR")); env != "" {
		return env
	}
	portable := filepath.Join(baseDir, "data")
	if runtime.GOOS == "windows" {
		return portable
	}
	if info, err := os.Stat(portable); err == nil && info.IsDir() {
		return portable
	}
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, "Library", "Application Support", AppName)
		}
	}
	if runtime.GOOS == "linux" {
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Join(xdg, AppName)
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, ".local", "share", AppName)
		}
	}
	return portable
}

func ResolvePath(baseDir, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return trimmed
	}
	return filepath.Join(baseDir, trimmed)
}

func AtomicWrite(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ext := filepath.Ext(targetPath)
	if ext == "" {
		ext = ".dat"
	}
	tmpPath := targetPath + ext + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(targetPath)
		if err2 := os.Rename(tmpPath, targetPath); err2 != nil {
			_ = os.Remove(tmpPath)
			return err2
		}
	}
	return nil
}

// ParseLegacyTOML parses an old mipulse.toml file into a normalized AppConfig.
func ParseLegacyTOML(data []byte) (AppConfig, error) {
	cfg := DefaultAppConfig()
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return cfg, err
	}
	cfg.Normalize()
	return cfg, nil
}
