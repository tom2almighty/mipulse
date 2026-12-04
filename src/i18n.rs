use crate::config::LanguageSetting;
use crate::platform::{AutostartLevel, PlatformKind};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Locale {
    ZhCn,
    EnUs,
}

impl Locale {
    pub fn resolve(setting: LanguageSetting) -> Self {
        match setting {
            LanguageSetting::ZhCn => Locale::ZhCn,
            LanguageSetting::EnUs => Locale::EnUs,
            LanguageSetting::Auto => detect_system_locale(),
        }
    }

    pub fn is_zh(self) -> bool {
        matches!(self, Locale::ZhCn)
    }

    pub fn code(self) -> &'static str {
        match self {
            Locale::ZhCn => "zh-CN",
            Locale::EnUs => "en-US",
        }
    }
}

/// Synchronizes both `rust-i18n` (for mipulse YAML translations) and GPUI Kit's internal locale
/// (used by Calendar, DatePicker, etc.) with mipulse's active language setting.
pub fn sync_locale(locale: Locale) {
    rust_i18n::set_locale(locale.code());
    gpui_kit::component::set_locale(match locale {
        Locale::ZhCn => "zh-CN",
        Locale::EnUs => "en",
    });
}

fn detect_system_locale() -> Locale {
    for key in ["LC_ALL", "LC_MESSAGES", "LANG"] {
        if let Ok(val) = std::env::var(key)
            && val.to_ascii_lowercase().starts_with("zh")
        {
            return Locale::ZhCn;
        }
    }
    #[cfg(windows)]
    {
        Locale::ZhCn
    }
    #[cfg(not(windows))]
    {
        Locale::EnUs
    }
}

pub fn tun_privilege_hint(locale: Locale, platform: PlatformKind) -> String {
    match platform {
        PlatformKind::Windows => rust_i18n::t!("core.tun_hint_windows", locale = locale.code()),
        PlatformKind::MacOs => rust_i18n::t!("core.tun_hint_macos", locale = locale.code()),
        PlatformKind::Linux => rust_i18n::t!("core.tun_hint_linux", locale = locale.code()),
    }
    .into_owned()
}

pub fn system_proxy_note(
    locale: Locale,
    platform: PlatformKind,
    supported: bool,
) -> Option<String> {
    if !supported && platform == PlatformKind::Linux {
        Some(
            rust_i18n::t!(
                "core.system_proxy_unsupported_linux",
                locale = locale.code()
            )
            .into_owned(),
        )
    } else {
        None
    }
}

pub fn autostart_level_label(locale: Locale, level: AutostartLevel) -> String {
    let key = match level {
        AutostartLevel::Off => "settings.autostart_off",
        AutostartLevel::Normal => "settings.autostart_normal",
        AutostartLevel::Admin => "settings.autostart_admin",
    };
    rust_i18n::t!(key, locale = locale.code()).into_owned()
}

pub fn fmt_autostart_updated(locale: Locale, level: AutostartLevel, delay: u32) -> String {
    if level == AutostartLevel::Off {
        rust_i18n::t!("toast.autostart_off", locale = locale.code()).into_owned()
    } else {
        let lvl = autostart_level_label(locale, level);
        rust_i18n::t!(
            "toast.autostart_updated",
            locale = locale.code(),
            level = lvl,
            delay = delay
        )
        .into_owned()
    }
}

#[cfg(test)]
mod tests {
    use serde_yaml_ng::Value;
    use std::collections::BTreeSet;

    fn collect_leaf_keys(prefix: &str, val: &Value, out: &mut BTreeSet<(String, bool)>) {
        match val {
            Value::Mapping(map) => {
                for (k, v) in map {
                    let Some(k_str) = k.as_str() else {
                        continue;
                    };
                    if prefix.is_empty() && k_str == "_version" {
                        continue;
                    }
                    let next = if prefix.is_empty() {
                        k_str.to_string()
                    } else {
                        format!("{prefix}.{k_str}")
                    };
                    collect_leaf_keys(&next, v, out);
                }
            }
            Value::String(s) => {
                out.insert((prefix.to_string(), !s.trim().is_empty()));
            }
            _ => {
                out.insert((prefix.to_string(), false));
            }
        }
    }

    #[test]
    fn locales_have_identical_keys_and_non_empty_values() {
        let zh_raw: Value =
            serde_yaml_ng::from_str(include_str!("../locales/zh-CN.yml")).expect("valid zh-CN.yml");
        let en_raw: Value =
            serde_yaml_ng::from_str(include_str!("../locales/en-US.yml")).expect("valid en-US.yml");

        let mut zh_keys = BTreeSet::new();
        let mut en_keys = BTreeSet::new();
        collect_leaf_keys("", &zh_raw, &mut zh_keys);
        collect_leaf_keys("", &en_raw, &mut en_keys);

        for (k, ok) in &zh_keys {
            assert!(ok, "zh-CN.yml has empty or non-string value at {k}");
        }
        for (k, ok) in &en_keys {
            assert!(ok, "en-US.yml has empty or non-string value at {k}");
        }

        let zh_set: BTreeSet<String> = zh_keys.into_iter().map(|(k, _)| k).collect();
        let en_set: BTreeSet<String> = en_keys.into_iter().map(|(k, _)| k).collect();

        let missing_in_en: Vec<&String> = zh_set.difference(&en_set).collect();
        let missing_in_zh: Vec<&String> = en_set.difference(&zh_set).collect();
        assert!(
            missing_in_en.is_empty() && missing_in_zh.is_empty(),
            "Locale key mismatch: missing_in_en={missing_in_en:?}, missing_in_zh={missing_in_zh:?}"
        );
    }
}
