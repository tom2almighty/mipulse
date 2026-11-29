pub fn format_bytes(bytes: i64) -> String {
    let abs = bytes.unsigned_abs() as f64;
    let sign = if bytes < 0 { "-" } else { "" };
    const UNITS: [&str; 6] = ["B", "KB", "MB", "GB", "TB", "PB"];
    if abs < 1024.0 {
        return format!("{sign}{abs:.0} B");
    }
    let mut val = abs;
    let mut idx = 0usize;
    while val >= 1024.0 && idx < UNITS.len() - 1 {
        val /= 1024.0;
        idx += 1;
    }
    if val >= 100.0 {
        format!("{sign}{val:.0} {}", UNITS[idx])
    } else if val >= 10.0 {
        format!("{sign}{val:.1} {}", UNITS[idx])
    } else {
        format!("{sign}{val:.2} {}", UNITS[idx])
    }
}

pub fn format_speed(bytes_per_sec: i64) -> String {
    format!("{}/s", format_bytes(bytes_per_sec))
}

pub fn format_percent(ratio: f64) -> String {
    format!("{:.1}%", (ratio * 100.0).clamp(0.0, 100.0))
}

pub fn format_timestamp_short(ts_ms: i64, daily: bool) -> String {
    let Some(dt) = chrono::DateTime::from_timestamp_millis(ts_ms) else {
        return String::new();
    };
    let local = dt.with_timezone(&chrono::Local);
    if daily {
        local.format("%m-%d").to_string()
    } else {
        local.format("%H:%M").to_string()
    }
}

pub fn format_timestamp_tooltip(ts_ms: i64, daily: bool) -> String {
    let Some(dt) = chrono::DateTime::from_timestamp_millis(ts_ms) else {
        return String::new();
    };
    let local = dt.with_timezone(&chrono::Local);
    if daily {
        local.format("%Y-%m-%d").to_string()
    } else {
        local.format("%m-%d %H:%M").to_string()
    }
}
