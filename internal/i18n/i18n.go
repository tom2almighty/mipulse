package i18n

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/tom2almighty/mipulse/locales"
	"gopkg.in/yaml.v3"
)

const (
	LocaleZhCN = "zh-CN"
	LocaleEnUS = "en-US"
)

var translations = map[string]map[string]string{
	LocaleZhCN: loadLocaleMap(locales.ZhCN),
	LocaleEnUS: loadLocaleMap(locales.EnUS),
}

func loadLocaleMap(raw []byte) map[string]string {
	out := make(map[string]string)
	var tree map[string]any
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		return out
	}
	flattenYAML("", tree, out)
	return out
}

func flattenYAML(prefix string, m map[string]any, dst map[string]string) {
	for k, v := range m {
		if k == "_version" {
			continue
		}
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch typed := v.(type) {
		case map[string]any:
			flattenYAML(full, typed, dst)
		case string:
			dst[full] = typed
		case int, int64, float64, bool:
			dst[full] = fmt.Sprint(typed)
		}
	}
}

// ResolveLocale resolves a user LanguageSetting ("auto", "zh-cn", "en-us") into "zh-CN" or "en-US".
func ResolveLocale(setting string) string {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "zh-cn":
		return LocaleZhCN
	case "en-us":
		return LocaleEnUS
	default:
		for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
			if val := strings.TrimSpace(os.Getenv(env)); val != "" {
				if strings.HasPrefix(strings.ToLower(val), "zh") {
					return LocaleZhCN
				}
			}
		}
		if runtime.GOOS == "windows" {
			return LocaleZhCN
		}
		return LocaleEnUS
	}
}

// T translates key for locale, substituting pairs of (name, value) for %{name} templates.
func T(locale, key string, kv ...string) string {
	s, ok := translations[locale][key]
	if !ok {
		s, ok = translations[LocaleEnUS][key]
		if !ok {
			return key
		}
	}
	for i := 0; i+1 < len(kv); i += 2 {
		s = strings.ReplaceAll(s, "%{"+kv[i]+"}", kv[i+1])
	}
	return s
}

// TunPrivilegeHint returns the platform-specific TUN privilege explanation.
func TunPrivilegeHint(locale, goos string) string {
	switch goos {
	case "windows":
		return T(locale, "core.tun_hint_windows")
	case "darwin":
		return T(locale, "core.tun_hint_macos")
	default:
		return T(locale, "core.tun_hint_linux")
	}
}

// SystemProxyNote returns a non-empty note only on Linux when system proxy is unsupported.
func SystemProxyNote(locale, goos string, supported bool) string {
	if !supported && goos == "linux" {
		return T(locale, "core.system_proxy_unsupported_linux")
	}
	return ""
}

// AutostartLevelLabel returns the localized label for an autostart level ("off", "normal", "admin").
func AutostartLevelLabel(locale, level string) string {
	switch level {
	case "admin":
		return T(locale, "settings.autostart_admin")
	case "normal":
		return T(locale, "settings.autostart_normal")
	default:
		return T(locale, "settings.autostart_off")
	}
}

// FmtAutostartUpdated formats the toast message after updating autostart settings.
func FmtAutostartUpdated(locale, level string, delay uint32) string {
	if level == "off" {
		return T(locale, "toast.autostart_off")
	}
	return T(locale, "toast.autostart_updated",
		"level", AutostartLevelLabel(locale, level),
		"delay", strconv.FormatUint(uint64(delay), 10),
	)
}
