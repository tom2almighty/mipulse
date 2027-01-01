package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseChecksumForFile(t *testing.T) {
	validHash := strings.Repeat("a", 64)
	otherHash := strings.Repeat("b", 64)
	shortHash := strings.Repeat("c", 32)
	text := strings.Join([]string{
		"# comment line",
		"",
		otherHash + "  other.zip",
		validHash + " *./mipulse-windows-x86_64.zip",
		shortHash + "  bad.zip",
	}, "\n")

	got, err := parseChecksumForFile(text, "mipulse-windows-x86_64.zip")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != validHash {
		t.Fatalf("got %q, want %q", got, validHash)
	}
	if _, err := parseChecksumForFile(text, "missing.zip"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if _, err := parseChecksumForFile(text, "bad.zip"); err == nil {
		t.Fatal("expected error for invalid hash length")
	}
}

func TestNormalizeSemver(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1.2.3", "v1.2.3"},
		{" v1.2.3 ", "v1.2.3"},
		{"v0.0.1-rc.1", "v0.0.1-rc.1"},
	}
	for _, tc := range cases {
		if got := normalizeSemver(tc.in); got != tc.want {
			t.Fatalf("normalizeSemver(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractBinaryToFileZipAndTarGz(t *testing.T) {
	dir := t.TempDir()
	wantPayload := "fake-mipulse-binary-content"

	// 1. Zip archive.
	zipPath := filepath.Join(dir, "mipulse-windows-x86_64.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, err := zw.Create("nested/mipulse.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(wantPayload)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	zipDst := filepath.Join(dir, "out.exe")
	if err := extractBinaryToFile(zipPath, "mipulse-windows-x86_64.zip", "mipulse.exe", zipDst); err != nil {
		t.Fatalf("zip extract failed: %v", err)
	}
	got, err := os.ReadFile(zipDst)
	if err != nil || string(got) != wantPayload {
		t.Fatalf("zip content = %q, err=%v; want %q", string(got), err, wantPayload)
	}
	if err := extractBinaryToFile(zipPath, "mipulse-windows-x86_64.zip", "missing.exe", zipDst); err == nil {
		t.Fatal("expected error for missing binary in zip")
	}

	// 2. tar.gz archive.
	tgzPath := filepath.Join(dir, "mipulse-linux-x86_64.tar.gz")
	tf, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gzw := gzip.NewWriter(tf)
	tw := tar.NewWriter(gzw)
	hdr := &tar.Header{
		Name:     "pkg/mipulse",
		Mode:     0o755,
		Size:     int64(len(wantPayload)),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(wantPayload)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tf.Close(); err != nil {
		t.Fatal(err)
	}

	tgzDst := filepath.Join(dir, "out-linux")
	if err := extractBinaryToFile(tgzPath, "mipulse-linux-x86_64.tar.gz", "mipulse", tgzDst); err != nil {
		t.Fatalf("tar.gz extract failed: %v", err)
	}
	got, err = os.ReadFile(tgzDst)
	if err != nil || string(got) != wantPayload {
		t.Fatalf("tar.gz content = %q, err=%v; want %q", string(got), err, wantPayload)
	}
	if err := extractBinaryToFile(tgzPath, "mipulse-linux-x86_64.tar.gz", "missing", tgzDst); err == nil {
		t.Fatal("expected error for missing binary in tar.gz")
	}
}

func TestExpectedAssetFor(t *testing.T) {
	cases := []struct {
		goos, goarch string
		wantArchive  string
		wantBin      string
	}{
		{"windows", "amd64", "mipulse-windows-x86_64.zip", "mipulse.exe"},
		{"darwin", "arm64", "mipulse-macos-arm64.tar.gz", "mipulse"},
		{"linux", "amd64", "mipulse-linux-x86_64.tar.gz", "mipulse"},
		{"darwin", "amd64", "", ""},
		{"linux", "arm64", "", ""},
		{"windows", "arm64", "", ""},
	}
	for _, tc := range cases {
		arc, bin := expectedAssetFor(tc.goos, tc.goarch)
		if arc != tc.wantArchive || bin != tc.wantBin {
			t.Errorf("expectedAssetFor(%q, %q) = (%q, %q), want (%q, %q)", tc.goos, tc.goarch, arc, bin, tc.wantArchive, tc.wantBin)
		}
	}
}
