package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tom2almighty/mipulse/internal/collector"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/coremanager"
	"github.com/tom2almighty/mipulse/internal/storage"
	"golang.org/x/mod/semver"
)

const (
	RepoSlug         = "tom2almighty/mipulse"
	LatestReleaseAPI = "https://api.github.com/repos/tom2almighty/mipulse/releases/latest"
	ReleasesPageURL  = "https://github.com/tom2almighty/mipulse/releases"
	ChecksumsAsset   = "SHA256SUMS.txt"
	MaxArchiveBytes  = 150 * 1024 * 1024
)

type Phase string

const (
	PhaseIdle        Phase = "idle"
	PhaseChecking    Phase = "checking"
	PhaseUpToDate    Phase = "up_to_date"
	PhaseAvailable   Phase = "available"
	PhaseDownloading Phase = "downloading"
	PhaseInstalling  Phase = "installing"
	PhaseError       Phase = "error"
)

type ReleaseInfo struct {
	Version       string
	Tag           string
	HTMLURL       string
	Body          string
	AssetName     string
	AssetURL      string
	ChecksumURL   string
	CanSelfUpdate bool
}

type State struct {
	Phase        Phase
	Release      *ReleaseInfo
	Downloaded   int64
	Total        int64
	ErrorMessage string
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Body       string `json:"body"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type Manager struct {
	paths           config.AppPaths
	core            *coremanager.CoreManager
	collector       *collector.CollectorService
	store           *storage.Storage
	directTransport *http.Transport
	exitFn          func(int)

	mu    sync.RWMutex
	state State
}

func New(paths config.AppPaths, core *coremanager.CoreManager, col *collector.CollectorService, store *storage.Storage) *Manager {
	return &Manager{
		paths:     paths,
		core:      core,
		collector: col,
		store:     store,
		directTransport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			MaxIdleConns:    4,
			IdleConnTimeout: 30 * time.Second,
		},
		exitFn: os.Exit,
		state:  State{Phase: PhaseIdle},
	}
}

func (m *Manager) State() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := m.state
	if m.state.Release != nil {
		rel := *m.state.Release
		cp.Release = &rel
	}
	return cp
}

func (m *Manager) CleanStaleOldBinary() {
	oldPath := m.paths.ExePath + ".old"
	_ = os.Remove(oldPath)
}

func expectedAssetForPlatform() (archiveName string, binaryName string) {
	return expectedAssetFor(runtime.GOOS, runtime.GOARCH)
}

func expectedAssetFor(goos, goarch string) (archiveName string, binaryName string) {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "mipulse-windows-x86_64.zip", "mipulse.exe"
	case "darwin/arm64":
		return "mipulse-macos-arm64.tar.gz", "mipulse"
	case "linux/amd64":
		return "mipulse-linux-x86_64.tar.gz", "mipulse"
	default:
		return "", ""
	}
}

func (m *Manager) isExeDirWritable() bool {
	dir := filepath.Dir(m.paths.ExePath)
	probe := filepath.Join(dir, fmt.Sprintf(".mipulse-update-probe-%d", os.Getpid()))
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

func (m *Manager) httpGetWithFallback(ctx context.Context, rawURL string, timeout time.Duration, accept string) (*http.Response, error) {
	doReq := func(proxyURL *url.URL) (*http.Response, error) {
		tr := m.directTransport
		if proxyURL != nil {
			tr = &http.Transport{
				Proxy:             http.ProxyURL(proxyURL),
				DisableKeepAlives: true,
			}
		} else if tr == nil {
			tr = &http.Transport{
				Proxy:             http.ProxyFromEnvironment,
				DisableKeepAlives: true,
			}
		}
		client := &http.Client{Timeout: timeout, Transport: tr}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "mipulse/"+config.AppVersion)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		return client.Do(req)
	}

	resp, err := doReq(nil)
	if err == nil {
		return resp, nil
	}

	snap := m.core.Snapshot()
	if snap.Running {
		_, port := m.core.EffectiveProxyHostPort()
		if port > 0 {
			if pu, parseErr := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port)); parseErr == nil {
				if resp2, err2 := doReq(pu); err2 == nil {
					return resp2, nil
				}
			}
		}
	}
	return nil, err
}

func normalizeSemver(v string) string {
	trimmed := strings.TrimSpace(v)
	if !strings.HasPrefix(trimmed, "v") {
		trimmed = "v" + trimmed
	}
	return trimmed
}

func (m *Manager) CheckForUpdates(silent bool) (*ReleaseInfo, bool, error) {
	prev := m.State()
	m.mu.Lock()
	if m.state.Phase == PhaseChecking || m.state.Phase == PhaseDownloading || m.state.Phase == PhaseInstalling {
		m.mu.Unlock()
		return nil, false, nil
	}
	m.state.Phase = PhaseChecking
	m.state.ErrorMessage = ""
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	resp, err := m.httpGetWithFallback(ctx, LatestReleaseAPI, 15*time.Second, "application/vnd.github+json")
	if err != nil {
		m.restoreOrError(prev, silent, err)
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err = fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
		m.restoreOrError(prev, silent, err)
		return nil, false, err
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		m.restoreOrError(prev, silent, err)
		return nil, false, err
	}

	latestSV := normalizeSemver(rel.TagName)
	curSV := normalizeSemver(config.AppVersion)
	if !semver.IsValid(latestSV) || !semver.IsValid(curSV) || semver.Compare(latestSV, curSV) <= 0 {
		m.mu.Lock()
		m.state.Phase = PhaseUpToDate
		m.state.Release = nil
		m.state.ErrorMessage = ""
		m.mu.Unlock()
		return nil, false, nil
	}

	assetName, _ := expectedAssetForPlatform()
	var assetURL, checksumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case assetName:
			assetURL = a.BrowserDownloadURL
		case ChecksumsAsset:
			checksumURL = a.BrowserDownloadURL
		}
	}

	info := &ReleaseInfo{
		Version:       strings.TrimPrefix(latestSV, "v"),
		Tag:           rel.TagName,
		HTMLURL:       rel.HTMLURL,
		Body:          rel.Body,
		AssetName:     assetName,
		AssetURL:      assetURL,
		ChecksumURL:   checksumURL,
		CanSelfUpdate: assetURL != "" && checksumURL != "" && m.isExeDirWritable(),
	}

	m.mu.Lock()
	m.state.Phase = PhaseAvailable
	m.state.Release = info
	m.state.ErrorMessage = ""
	m.mu.Unlock()
	return info, true, nil
}

func (m *Manager) restoreOrError(prev State, silent bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if silent {
		m.state = prev
		return
	}
	m.state.Phase = PhaseError
	m.state.ErrorMessage = err.Error()
}

func (m *Manager) DownloadAndInstall() error {
	st := m.State()
	if st.Release == nil || !st.Release.CanSelfUpdate {
		return errors.New("self-update is not available for this release")
	}
	rel := *st.Release

	m.mu.Lock()
	m.state.Phase = PhaseDownloading
	m.state.Downloaded = 0
	m.state.Total = 0
	m.state.ErrorMessage = ""
	m.mu.Unlock()

	if err := m.downloadAndStage(rel); err != nil {
		m.setErr(err)
		return err
	}

	m.collector.ShutdownAndFlush()
	if m.store != nil {
		_ = m.store.Close()
	}
	cmd := exec.Command(m.paths.ExePath)
	cmd.Dir = filepath.Dir(m.paths.ExePath)
	if err := cmd.Start(); err != nil {
		m.setErr(err)
		return err
	}
	if m.exitFn != nil {
		m.exitFn(0)
	} else {
		os.Exit(0)
	}
	return nil
}

func (m *Manager) downloadAndStage(rel ReleaseInfo) error {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	resp, err := m.httpGetWithFallback(ctx, rel.AssetURL, 180*time.Second, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	m.mu.Lock()
	m.state.Total = total
	m.mu.Unlock()

	archiveFile, err := os.CreateTemp("", "mipulse-update-*.tmp")
	if err != nil {
		return err
	}
	archivePath := archiveFile.Name()
	defer os.Remove(archivePath)

	hasher := sha256.New()
	chunk := make([]byte, 32*1024)
	var downloaded int64
	var lastReported int64
	for {
		n, rerr := resp.Body.Read(chunk)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > MaxArchiveBytes {
				_ = archiveFile.Close()
				return errors.New("update archive exceeds 150 MiB limit")
			}
			part := chunk[:n]
			if _, werr := archiveFile.Write(part); werr != nil {
				_ = archiveFile.Close()
				return werr
			}
			_, _ = hasher.Write(part)
			if downloaded-lastReported >= 128*1024 {
				lastReported = downloaded
				m.mu.Lock()
				m.state.Downloaded = downloaded
				m.mu.Unlock()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = archiveFile.Close()
			return rerr
		}
	}
	if err := archiveFile.Close(); err != nil {
		return err
	}

	m.mu.Lock()
	m.state.Downloaded = downloaded
	m.state.Phase = PhaseInstalling
	m.mu.Unlock()

	// Fetch and verify SHA256SUMS.txt.
	sumCtx, sumCancel := context.WithTimeout(context.Background(), 15*time.Second)
	sumResp, err := m.httpGetWithFallback(sumCtx, rel.ChecksumURL, 15*time.Second, "")
	if err != nil {
		sumCancel()
		return err
	}
	sumBytes, err := io.ReadAll(io.LimitReader(sumResp.Body, 1024*1024))
	_ = sumResp.Body.Close()
	sumCancel()
	if err != nil {
		return err
	}

	expectedHex, err := parseChecksumForFile(string(sumBytes), rel.AssetName)
	if err != nil {
		return err
	}
	actualHex := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(expectedHex, actualHex) {
		return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expectedHex, actualHex)
	}

	_, binaryName := expectedAssetForPlatform()
	exeDir := filepath.Dir(m.paths.ExePath)
	stagedPath := filepath.Join(exeDir, fmt.Sprintf(".mipulse-update-%d.tmp", os.Getpid()))
	if err := extractBinaryToFile(archivePath, rel.AssetName, binaryName, stagedPath); err != nil {
		_ = os.Remove(stagedPath)
		return err
	}
	return m.replaceSelfFromFile(stagedPath)
}

func (m *Manager) setErr(err error) {
	m.mu.Lock()
	m.state.Phase = PhaseError
	m.state.ErrorMessage = err.Error()
	m.mu.Unlock()
}

func parseChecksumForFile(text, filename string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := fields[0]
		name := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		if name == filename && len(sum) == 64 {
			return sum, nil
		}
	}
	return "", fmt.Errorf("checksum for %s not found in %s", filename, ChecksumsAsset)
}

func copyStreamToFile(src io.Reader, dstPath string) error {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, MaxArchiveBytes+1))
	cerr := out.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > MaxArchiveBytes {
		return errors.New("extracted binary exceeds 150 MiB limit")
	}
	return nil
}

func extractBinaryToFile(archivePath, archiveName, binaryName, dstPath string) error {
	if strings.HasSuffix(archiveName, ".zip") {
		zr, err := zip.OpenReader(archivePath)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if filepath.Base(f.Name) == binaryName && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				err = copyStreamToFile(rc, dstPath)
				_ = rc.Close()
				return err
			}
		}
		return fmt.Errorf("binary %s not found in zip archive", binaryName)
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == binaryName {
			return copyStreamToFile(tr, dstPath)
		}
	}
	return fmt.Errorf("binary %s not found in tar.gz archive", binaryName)
}

func (m *Manager) replaceSelfFromFile(tmpPath string) error {
	exe := m.paths.ExePath
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpPath, 0o755)
		if err := os.Rename(tmpPath, exe); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		return nil
	}
	oldPath := exe + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exe, oldPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, exe); err != nil {
		_ = os.Rename(oldPath, exe)
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
