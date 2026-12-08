//go:build linux

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type linuxAdapter struct{}

func NewAdapter() Adapter {
	return linuxAdapter{}
}

func supportsGNOMEProxy() bool {
	de := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	return strings.Contains(de, "gnome") || strings.Contains(de, "ubuntu") || strings.Contains(de, "cinnamon")
}

func (linuxAdapter) Capabilities() Capabilities {
	return Capabilities{
		PlatformName:            "Linux",
		SupportsSystemProxy:     supportsGNOMEProxy(),
		SupportsAdminAutostart:  false,
		SupportsAutostartDelay:  false,
		SupportsElevateRelaunch: false,
	}
}

func canonicalPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return p
}

func (linuxAdapter) FindProcessByPath(exePath string) (uint32, error) {
	target := canonicalPath(exePath)
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, nil
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.ParseUint(ent.Name(), 10, 32)
		if err != nil || pid == 0 {
			continue
		}
		exeLink, err := os.Readlink(filepath.Join("/proc", ent.Name(), "exe"))
		if err != nil {
			continue
		}
		if canonicalPath(strings.TrimSuffix(exeLink, " (deleted)")) == target {
			return uint32(pid), nil
		}
	}
	return 0, nil
}

func (linuxAdapter) StartCoreHidden(exePath, workDir, configPath string) (uint32, error) {
	cmd := exec.Command(exePath, "-d", workDir, "-f", configPath)
	cmd.Dir = workDir
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	_ = cmd.Process.Release()
	return pid, nil
}

func (linuxAdapter) IsProcessAlive(pid uint32, expectedExePath string) bool {
	if pid == 0 {
		return false
	}
	if expectedExePath != "" {
		exeLink, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
		if err != nil {
			return false
		}
		return canonicalPath(strings.TrimSuffix(exeLink, " (deleted)")) == canonicalPath(expectedExePath)
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

func (linuxAdapter) StopProcess(pid uint32, _ string) error {
	if pid == 0 {
		return nil
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}

func gsettingsGet(schema, key string) string {
	out, err := exec.Command("gsettings", "get", schema, key).Output()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), "'")
}

func (linuxAdapter) GetSystemProxy() (SystemProxyState, error) {
	if !supportsGNOMEProxy() {
		return SystemProxyState{}, nil
	}
	mode := gsettingsGet("org.gnome.system.proxy", "mode")
	host := gsettingsGet("org.gnome.system.proxy.http", "host")
	port := gsettingsGet("org.gnome.system.proxy.http", "port")
	srv := ""
	if host != "" && port != "" && port != "0" {
		srv = host + ":" + port
	}
	return SystemProxyState{
		Enabled: mode == "manual",
		Server:  srv,
	}, nil
}

func (linuxAdapter) SetSystemProxy(enabled bool, spec SystemProxySpec) error {
	if !supportsGNOMEProxy() {
		return errors.New("system proxy is not supported on this Linux desktop environment")
	}
	if !enabled {
		return exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "none").Run()
	}
	host := strings.TrimSpace(spec.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	portStr := strconv.Itoa(int(spec.Port))
	for _, sub := range []string{"http", "https", "socks"} {
		_ = exec.Command("gsettings", "set", "org.gnome.system.proxy."+sub, "host", host).Run()
		_ = exec.Command("gsettings", "set", "org.gnome.system.proxy."+sub, "port", portStr).Run()
	}
	var quoted []string
	for _, b := range spec.Bypass {
		if !strings.EqualFold(b, "<local>") {
			quoted = append(quoted, "'"+strings.ReplaceAll(b, "'", "")+"'")
		}
	}
	ignoreVal := "[" + strings.Join(quoted, ", ") + "]"
	_ = exec.Command("gsettings", "set", "org.gnome.system.proxy", "ignore-hosts", ignoreVal).Run()
	return exec.Command("gsettings", "set", "org.gnome.system.proxy", "mode", "manual").Run()
}

func xdgAutostartPath() string {
	dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "autostart", "mipulse.desktop")
}

func (linuxAdapter) GetAutostart(_ string) (AutostartStatus, error) {
	b, err := os.ReadFile(xdgAutostartPath())
	if err != nil {
		return AutostartStatus{Level: AutostartOff, DelaySeconds: 15}, nil
	}
	hasArg := strings.Contains(string(b), AutostartArg)
	return AutostartStatus{Level: AutostartNormal, DelaySeconds: 15, HasLaunchArg: hasArg}, nil
}

func (linuxAdapter) SetAutostart(exePath string, level AutostartLevel, _ uint32) error {
	p := xdgAutostartPath()
	if level == AutostartOff {
		_ = os.Remove(p)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	desktop := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=mipulse
Exec="%s" %s
Terminal=false
X-GNOME-Autostart-enabled=true
`, exePath, AutostartArg)
	return os.WriteFile(p, []byte(desktop), 0o644)
}

func (linuxAdapter) IsElevated() bool { return false }
func (linuxAdapter) RelaunchElevated(_ string) error {
	return errors.New("use setcap on mihomo binary on Linux")
}
func (linuxAdapter) TrimWorkingSet() {}
