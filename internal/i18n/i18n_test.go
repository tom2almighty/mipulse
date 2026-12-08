package i18n

import "testing"

func TestLocaleKeyParity(t *testing.T) {
	zh := translations[LocaleZhCN]
	en := translations[LocaleEnUS]
	if len(zh) == 0 || len(en) == 0 {
		t.Fatalf("expected non-empty locale maps, got zh=%d en=%d", len(zh), len(en))
	}
	for k := range zh {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q present in zh-CN.yml but missing in en-US.yml", k)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("key %q present in en-US.yml but missing in zh-CN.yml", k)
		}
	}
}

func TestTemplateSubstitution(t *testing.T) {
	got := T(LocaleEnUS, "toast.vacuum_done", "before", "10 MB", "after", "4 MB")
	want := "VACUUM done: 10 MB → 4 MB"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
