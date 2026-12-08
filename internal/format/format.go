package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var byteUnits = []string{"B", "KB", "MB", "GB", "TB", "PB"}

// FormatBytes formats a byte count using base-1024 units matching the Rust implementation.
func FormatBytes(bytes int64) string {
	if bytes == 0 {
		return "0 B"
	}
	sign := ""
	v := float64(bytes)
	if v < 0 {
		sign = "-"
		v = -v
	}
	unit := 0
	for v >= 1024 && unit < len(byteUnits)-1 {
		v /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%s%.0f %s", sign, v, byteUnits[unit])
	}
	if v >= 100 {
		return fmt.Sprintf("%s%.0f %s", sign, v, byteUnits[unit])
	}
	if v >= 10 {
		return fmt.Sprintf("%s%.1f %s", sign, v, byteUnits[unit])
	}
	return fmt.Sprintf("%s%.2f %s", sign, v, byteUnits[unit])
}

// FormatSpeed formats a bytes-per-second value.
func FormatSpeed(bytesPerSec int64) string {
	return FormatBytes(bytesPerSec) + "/s"
}

// FormatPercent formats a [0, 1] ratio as a percentage with 1 decimal place.
func FormatPercent(ratio float64) string {
	pct := ratio * 100
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	return fmt.Sprintf("%.1f%%", pct)
}

// FormatShare formats a percentage share in [0, 100] concisely.
func FormatShare(pct float64) string {
	if pct <= 0 {
		return "0%"
	}
	if pct < 0.1 {
		return "<0.1%"
	}
	if pct >= 99.95 {
		return "100%"
	}
	return fmt.Sprintf("%.1f%%", pct)
}

// FormatCount formats a non-negative integer with comma thousands separators.
func FormatCount(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// FormatMBTick formats a chart axis tick given in megabytes.
func FormatMBTick(mb float64) string {
	if mb <= 0 {
		return "0"
	}
	bytes := int64(math.Round(mb * 1024 * 1024))
	return FormatBytes(bytes)
}

// FormatTimestampShort formats a UTC millisecond timestamp in local time (%m-%d or %H:%M).
func FormatTimestampShort(tsMs int64, daily bool) string {
	t := time.UnixMilli(tsMs).Local()
	if daily {
		return t.Format("01-02")
	}
	return t.Format("15:04")
}

// FormatTimestampTooltip formats a UTC millisecond timestamp in local time (%Y-%m-%d or %m-%d %H:%M).
func FormatTimestampTooltip(tsMs int64, daily bool) string {
	t := time.UnixMilli(tsMs).Local()
	if daily {
		return t.Format("2006-01-02")
	}
	return t.Format("01-02 15:04")
}
