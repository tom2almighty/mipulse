//go:build windows

package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	createNoWindow            = 0x08000000
	internetOptionSettingsChg = 39
	internetOptionRefresh     = 37
	winInetRegPath            = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
)

var (
	modWininet  = windows.NewLazySystemDLL("wininet.dll")
	procNetOpt  = modWininet.NewProc("InternetSetOptionW")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	procShellEx = modShell32.NewProc("ShellExecuteW")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	procSetWS   = modKernel32.NewProc("SetProcessWorkingSetSizeEx")
)

type windowsAdapter struct{}

func NewAdapter() Adapter {
	return windowsAdapter{}
}

func (windowsAdapter) Capabilities() Capabilities {
	return Capabilities{
		PlatformName:            "Windows",
		SupportsSystemProxy:     true,
		SupportsAdminAutostart:  true,
		SupportsAutostartDelay:  true,
		SupportsElevateRelaunch: true,
	}
}

func normalizeWinPath(p string) string {
	clean := strings.TrimSpace(p)
	clean = strings.TrimPrefix(clean, `\\?\`)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	if eval, err := filepath.EvalSymlinks(clean); err == nil {
		clean = eval
	}
	return strings.ToLower(strings.TrimPrefix(clean, `\\?\`))
}

func queryProcessImagePath(pid uint32) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", false
	}
	return normalizeWinPath(windows.UTF16ToString(buf[:size])), true
}

func (windowsAdapter) FindProcessByPath(exePath string) (uint32, error) {
	target := normalizeWinPath(exePath)
	targetBase := strings.ToLower(filepath.Base(target))

	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return 0, nil
	}

	var matches []uint32
	for {
		name := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if name == targetBase {
			if img, ok := queryProcessImagePath(pe.ProcessID); ok && img == target {
				matches = append(matches, pe.ProcessID)
			}
		}
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	if len(matches) > 1 {
		return 0, fmt.Errorf("multiple running mihomo instances found for %s", exePath)
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return 0, nil
}

func (windowsAdapter) StartCoreHidden(exePath, workDir, configPath string) (uint32, error) {
	cmd := exec.Command(exePath, "-d", workDir, "-f", configPath)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := uint32(cmd.Process.Pid)
	_ = cmd.Process.Release()
	return pid, nil
}

func (windowsAdapter) IsProcessAlive(pid uint32, expectedExePath string) bool {
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	if err != nil || ev != uint32(windows.WAIT_TIMEOUT) {
		return false
	}
	if expectedExePath != "" {
		img, ok := queryProcessImagePath(pid)
		if !ok || img != normalizeWinPath(expectedExePath) {
			return false
		}
	}
	return true
}

func (windowsAdapter) StopProcess(pid uint32, expectedExePath string) error {
	if pid == 0 {
		return nil
	}
	if expectedExePath != "" {
		if img, ok := queryProcessImagePath(pid); ok && img != normalizeWinPath(expectedExePath) {
			return fmt.Errorf("pid %d image mismatch", pid)
		}
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 0); err != nil {
		return err
	}
	_, _ = windows.WaitForSingleObject(h, 5000)
	return nil
}

func (windowsAdapter) GetSystemProxy() (SystemProxyState, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, winInetRegPath, registry.QUERY_VALUE)
	if err != nil {
		return SystemProxyState{}, nil
	}
	defer k.Close()

	en, _, _ := k.GetIntegerValue("ProxyEnable")
	srv, _, _ := k.GetStringValue("ProxyServer")
	return SystemProxyState{
		Enabled: en != 0,
		Server:  srv,
	}, nil
}

func (windowsAdapter) SetSystemProxy(enabled bool, spec SystemProxySpec) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, winInetRegPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if enabled {
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			host = "127.0.0.1"
		}
		if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyServer", fmt.Sprintf("%s:%d", host, spec.Port)); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyOverride", strings.Join(spec.Bypass, ";")); err != nil {
			return err
		}
	} else {
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
	}

	_, _, _ = procNetOpt.Call(0, internetOptionSettingsChg, 0, 0)
	_, _, _ = procNetOpt.Call(0, internetOptionRefresh, 0, 0)
	return nil
}

func autostartTaskName(exePath string) string {
	sum := sha256.Sum256([]byte(normalizeWinPath(exePath)))
	return "mipulse-" + hex.EncodeToString(sum[:])[:8]
}

func decodeSchtasksXML(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		u16 := make([]uint16, (len(raw)-2)/2)
		for i := range u16 {
			u16[i] = uint16(raw[2+2*i]) | (uint16(raw[3+2*i]) << 8)
		}
		return string(utf16.Decode(u16))
	}
	return string(raw)
}

func encodeUTF16LEBOM(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(u16)*2)
	out[0] = 0xFF
	out[1] = 0xFE
	for i, v := range u16 {
		out[2+2*i] = byte(v)
		out[3+2*i] = byte(v >> 8)
	}
	return out
}

func xmlEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(s)
}

var (
	reDelay = regexp.MustCompile(`<Delay>\s*PT(\d+)S\s*</Delay>`)
	reArgs  = regexp.MustCompile(`<Arguments>(.*?)</Arguments>`)
)

func (windowsAdapter) GetAutostart(exePath string) (AutostartStatus, error) {
	status := AutostartStatus{Level: AutostartOff, DelaySeconds: 15}
	cmd := exec.Command("schtasks.exe", "/Query", "/TN", autostartTaskName(exePath), "/XML")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return status, nil
	}
	xmlText := decodeSchtasksXML(out)
	if strings.Contains(xmlText, "<Enabled>false</Enabled>") {
		return status, nil
	}
	if strings.Contains(xmlText, "<RunLevel>HighestAvailable</RunLevel>") {
		status.Level = AutostartAdmin
	} else {
		status.Level = AutostartNormal
	}
	if m := reDelay.FindStringSubmatch(xmlText); len(m) == 2 {
		if d, err := strconv.Atoi(m[1]); err == nil && d >= 0 {
			if d > 600 {
				d = 600
			}
			status.DelaySeconds = uint32(d)
		}
	}
	if m := reArgs.FindStringSubmatch(xmlText); len(m) == 2 {
		if strings.Contains(m[1], AutostartArg) {
			status.HasLaunchArg = true
		}
	}
	return status, nil
}

func (windowsAdapter) SetAutostart(exePath string, level AutostartLevel, delaySeconds uint32) error {
	taskName := autostartTaskName(exePath)
	if level == AutostartOff {
		cmd := exec.Command("schtasks.exe", "/Delete", "/TN", taskName, "/F")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		_ = cmd.Run()
		return nil
	}
	if delaySeconds > 600 {
		delaySeconds = 600
	}

	tok := windows.GetCurrentProcessToken()
	usr, err := tok.GetTokenUser()
	if err != nil {
		return fmt.Errorf("resolve user SID: %w", err)
	}
	userSID := usr.User.Sid.String()

	runLevel := "LeastPrivilege"
	if level == AutostartAdmin {
		runLevel = "HighestAvailable"
	}
	delayNode := ""
	if delaySeconds > 0 {
		delayNode = fmt.Sprintf("\n      <Delay>PT%dS</Delay>", delaySeconds)
	}

	xmlDoc := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>%s</UserId>%s
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>%s</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
    </Exec>
  </Actions>
</Task>
`, xmlEscape(userSID), delayNode, xmlEscape(userSID), runLevel, xmlEscape(exePath), AutostartArg)

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("mipulse-task-%d.xml", time.Now().UnixNano()))
	if err := os.WriteFile(tmpFile, encodeUTF16LEBOM(xmlDoc), 0o600); err != nil {
		return err
	}
	defer os.Remove(tmpFile)

	cmd := exec.Command("schtasks.exe", "/Create", "/TN", taskName, "/XML", tmpFile, "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("schtasks create failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (windowsAdapter) IsElevated() bool {
	tok := windows.GetCurrentProcessToken()
	var elev uint32
	var outLen uint32
	err := windows.GetTokenInformation(tok, windows.TokenElevation, (*byte)(unsafe.Pointer(&elev)), uint32(unsafe.Sizeof(elev)), &outLen)
	return err == nil && elev != 0
}

func (windowsAdapter) RelaunchElevated(exePath string) error {
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exePath)
	workDir, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	ret, _, callErr := procShellEx.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		uintptr(unsafe.Pointer(workDir)),
		uintptr(windows.SW_SHOWNORMAL),
	)
	if ret <= 32 {
		if callErr != nil && !errors.Is(callErr, syscall.Errno(0)) {
			return callErr
		}
		return fmt.Errorf("ShellExecuteW failed with code %d", ret)
	}
	return nil
}

func (windowsAdapter) TrimWorkingSet() {
	h := windows.CurrentProcess()
	_, _, _ = procSetWS.Call(uintptr(h), ^uintptr(0), ^uintptr(0), 0)
}
