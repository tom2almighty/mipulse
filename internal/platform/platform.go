package platform

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

const AutostartArg = "--autostart"

type AutostartLevel string

const (
	AutostartOff    AutostartLevel = "off"
	AutostartNormal AutostartLevel = "normal"
	AutostartAdmin  AutostartLevel = "admin"
)

type AutostartStatus struct {
	Level        AutostartLevel
	DelaySeconds uint32
	HasLaunchArg bool
}

type SystemProxySpec struct {
	Host   string
	Port   uint16
	Bypass []string
}

type SystemProxyState struct {
	Enabled bool
	Server  string
}

type Capabilities struct {
	PlatformName            string
	SupportsSystemProxy     bool
	SupportsAdminAutostart  bool
	SupportsAutostartDelay  bool
	SupportsElevateRelaunch bool
}

type Adapter interface {
	Capabilities() Capabilities
	FindProcessByPath(exePath string) (uint32, error)
	StartCoreHidden(exePath, workDir, configPath string) (uint32, error)
	IsProcessAlive(pid uint32, expectedExePath string) bool
	StopProcess(pid uint32, expectedExePath string) error
	GetSystemProxy() (SystemProxyState, error)
	SetSystemProxy(enabled bool, spec SystemProxySpec) error
	GetAutostart(exePath string) (AutostartStatus, error)
	SetAutostart(exePath string, level AutostartLevel, delaySeconds uint32) error
	IsElevated() bool
	RelaunchElevated(exePath string) error
	TrimWorkingSet()
}

func ParseProxyBypass(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == ',' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func ProxyEnvSnippet(shell, host string, port uint16) string {
	h := strings.TrimSpace(host)
	if h == "" {
		h = "127.0.0.1"
	}
	if strings.Contains(h, ":") && !strings.HasPrefix(h, "[") {
		h = "[" + h + "]"
	}
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "powershell":
		return fmt.Sprintf(`$env:HTTP_PROXY="http://%s:%d"; $env:HTTPS_PROXY="http://%s:%d"; $env:ALL_PROXY="socks5://%s:%d"`, h, port, h, port, h, port)
	case "cmd":
		return fmt.Sprintf(`set HTTP_PROXY=http://%s:%d && set HTTPS_PROXY=http://%s:%d && set ALL_PROXY=socks5://%s:%d`, h, port, h, port, h, port)
	default:
		return fmt.Sprintf(`export http_proxy=http://%s:%d https_proxy=http://%s:%d all_proxy=socks5://%s:%d`, h, port, h, port, h, port)
	}
}

func ProxyServerTargets(server, expectedHost string, port uint16) bool {
	if port == 0 || strings.TrimSpace(server) == "" {
		return false
	}
	exp := strings.ToLower(strings.Trim(strings.TrimSpace(expectedHost), "[]"))
	for _, entry := range strings.Split(server, ";") {
		part := strings.TrimSpace(entry)
		if part == "" {
			continue
		}
		if eq := strings.IndexByte(part, '='); eq >= 0 {
			part = strings.TrimSpace(part[eq+1:])
		}
		if u, err := url.Parse(part); err == nil && u.Scheme != "" && u.Host != "" {
			part = u.Host
		}
		colon := strings.LastIndexByte(part, ':')
		if colon <= 0 {
			continue
		}
		h := strings.ToLower(strings.Trim(strings.TrimSpace(part[:colon]), "[]"))
		p, err := strconv.Atoi(strings.TrimSpace(part[colon+1:]))
		if err != nil || p != int(port) {
			continue
		}
		if h == "127.0.0.1" || h == "localhost" || h == "::1" || (exp != "" && h == exp) {
			return true
		}
	}
	return false
}

func OpenInFileManager(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
