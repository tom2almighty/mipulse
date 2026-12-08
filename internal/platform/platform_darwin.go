//go:build darwin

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

type darwinAdapter struct{}

func NewAdapter() Adapter {
	return darwinAdapter{}
}

func (darwinAdapter) Capabilities() Capabilities {
	return Capabilities{
		PlatformName:            "macOS",
		SupportsSystemProxy:     true,
		SupportsAdminAutostart:  false,
		SupportsAutostartDelay:  false,
		SupportsElevateRelaunch: false,
	}
}

func (darwinAdapter) FindProcessByPath(exePath string) (uint32, error) {
	resolved, err := filepath.EvalSymlinks(exePath)
	if err != nil {
		resolved = exePath
	}
	out, err := exec.Command("pgrep", "-f", resolved).Output()
	if err != nil {
		return 0, nil
	}
	for _, line := range strings.Fields(string(out)) {
		if pid, err := strconv.ParseUint(strings.TrimSpace(line), 10, 32); err == nil && pid > 0 {
			return uint32(pid), nil
		}
	}
	return 0, nil
}

func (darwinAdapter) StartCoreHidden(exePath, workDir, configPath string) (uint32, error) {
	cmd := exec.Command(exePath, "-d", workDir, "-f", configPath)
	cmd.Dir = workDir
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	_ = cmd.Process.Release()
	return pid, nil
}

func (darwinAdapter) IsProcessAlive(pid uint32, _ string) bool {
	if pid == 0 {
		return false
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

func (darwinAdapter) StopProcess(pid uint32, _ string) error {
	if pid == 0 {
		return nil
	}
	p, err := os.FindProcess(int(pid))
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGTERM)
}

func activeNetworkService() string {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return "Wi-Fi"
	}
	var fallback string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "An asterisk") || strings.HasPrefix(line, "*") {
			continue
		}
		if line == "Wi-Fi" {
			return line
		}
		if strings.Contains(line, "Ethernet") && fallback == "" {
			fallback = line
		}
		if fallback == "" {
			fallback = line
		}
	}
	if fallback != "" {
		return fallback
	}
	return "Wi-Fi"
}

func (darwinAdapter) GetSystemProxy() (SystemProxyState, error) {
	svc := activeNetworkService()
	out, err := exec.Command("networksetup", "-getwebproxy", svc).Output()
	if err != nil {
		return SystemProxyState{}, nil
	}
	var enabled bool
	var server, port string
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			key := strings.TrimSpace(k)
			val := strings.TrimSpace(v)
			switch key {
			case "Enabled":
				enabled = strings.EqualFold(val, "Yes")
			case "Server":
				server = val
			case "Port":
				port = val
			}
		}
	}
	srv := ""
	if server != "" && port != "" && port != "0" {
		srv = server + ":" + port
	}
	return SystemProxyState{Enabled: enabled, Server: srv}, nil
}

func (darwinAdapter) SetSystemProxy(enabled bool, spec SystemProxySpec) error {
	svc := activeNetworkService()
	if enabled {
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			host = "127.0.0.1"
		}
		portStr := strconv.Itoa(int(spec.Port))
		_ = exec.Command("networksetup", "-setwebproxy", svc, host, portStr).Run()
		_ = exec.Command("networksetup", "-setsecurewebproxy", svc, host, portStr).Run()
		_ = exec.Command("networksetup", "-setsocksfirewallproxy", svc, host, portStr).Run()
		var bypass []string
		for _, b := range spec.Bypass {
			if !strings.EqualFold(b, "<local>") {
				bypass = append(bypass, b)
			}
		}
		if len(bypass) == 0 {
			bypass = []string{"Empty"}
		}
		args := append([]string{"-setproxybypassdomains", svc}, bypass...)
		_ = exec.Command("networksetup", args...).Run()
		_ = exec.Command("networksetup", "-setwebproxystate", svc, "on").Run()
		_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "on").Run()
		_ = exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "on").Run()
		return nil
	}
	_ = exec.Command("networksetup", "-setwebproxystate", svc, "off").Run()
	_ = exec.Command("networksetup", "-setsecurewebproxystate", svc, "off").Run()
	_ = exec.Command("networksetup", "-setsocksfirewallproxystate", svc, "off").Run()
	return nil
}

func launchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", "io.mipulse.desktop.plist")
}

func (darwinAdapter) GetAutostart(_ string) (AutostartStatus, error) {
	p := launchAgentPath()
	b, err := os.ReadFile(p)
	if err != nil {
		return AutostartStatus{Level: AutostartOff, DelaySeconds: 15}, nil
	}
	hasArg := strings.Contains(string(b), "<string>"+AutostartArg+"</string>")
	return AutostartStatus{Level: AutostartNormal, DelaySeconds: 15, HasLaunchArg: hasArg}, nil
}

func (darwinAdapter) SetAutostart(exePath string, level AutostartLevel, _ uint32) error {
	p := launchAgentPath()
	if level == AutostartOff {
		_ = os.Remove(p)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>io.mipulse.desktop</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
`, exePath, AutostartArg)
	return os.WriteFile(p, []byte(plist), 0o644)
}

func (darwinAdapter) IsElevated() bool { return false }
func (darwinAdapter) RelaunchElevated(_ string) error {
	return errors.New("elevation relaunch unsupported on macOS")
}
func (darwinAdapter) TrimWorkingSet() {}
