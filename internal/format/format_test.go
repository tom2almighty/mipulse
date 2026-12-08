package format

import "testing"

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.00 KB"},
		{15 * 1024, "15.0 KB"},
		{200 * 1024, "200 KB"},
		{1024 * 1024, "1.00 MB"},
		{-2048, "-2.00 KB"},
	}
	for _, tc := range cases {
		if got := FormatBytes(tc.in); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatSpeedAndPercentAndShare(t *testing.T) {
	if got := FormatSpeed(1024); got != "1.00 KB/s" {
		t.Fatalf("FormatSpeed = %q", got)
	}
	if got := FormatPercent(0.5432); got != "54.3%" {
		t.Fatalf("FormatPercent = %q", got)
	}
	if got := FormatPercent(2.0); got != "100.0%" {
		t.Fatalf("FormatPercent clamp = %q", got)
	}
	if got := FormatShare(0); got != "0%" {
		t.Fatalf("FormatShare(0) = %q", got)
	}
	if got := FormatShare(0.04); got != "<0.1%" {
		t.Fatalf("FormatShare(0.04) = %q", got)
	}
	if got := FormatShare(99.96); got != "100%" {
		t.Fatalf("FormatShare(99.96) = %q", got)
	}
	if got := FormatCount(1234567); got != "1,234,567" {
		t.Fatalf("FormatCount = %q", got)
	}
}
