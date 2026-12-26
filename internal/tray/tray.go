package tray

import (
	"bytes"
	"image/color"
	"image/png"
	"reflect"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/assets"
	"github.com/tom2almighty/mipulse/internal/config"
	"github.com/tom2almighty/mipulse/internal/format"
	"github.com/tom2almighty/mipulse/internal/i18n"
)

type IconState uint8

const (
	IconStopped IconState = iota
	IconRunning
	IconActive
)

type RenderState struct {
	Locale              string
	UiConfig            config.UiConfig
	CoreRunning         bool
	ProxyEnabled        bool
	TunEnabled          bool
	SupportsSystemProxy bool
	ActiveProfile       string
	Profiles            []string
	HasWebUI            bool
	DownloadSpeed       int64
	UploadSpeed         int64
}

func (s RenderState) IconState() IconState {
	if !s.CoreRunning {
		return IconStopped
	}
	if s.TunEnabled || s.ProxyEnabled {
		return IconActive
	}
	return IconRunning
}

func (s RenderState) Tooltip() string {
	statusKey := "common.stopped"
	if s.CoreRunning {
		statusKey = "common.running"
	}
	return "mipulse · " + i18n.T(s.Locale, statusKey) + " · ↓ " + format.FormatSpeed(s.DownloadSpeed) + " ↑ " + format.FormatSpeed(s.UploadSpeed)
}

type menuKey struct {
	locale              string
	coreRunning         bool
	proxyEnabled        bool
	tunEnabled          bool
	supportsSystemProxy bool
	activeProfile       string
	profiles            []string
	hasWebUI            bool
}

type Handlers struct {
	OnOpenWindow        func()
	OnStartCore         func()
	OnRestartCore       func()
	OnStopCore          func()
	OnToggleSystemProxy func()
	OnToggleTun         func()
	OnSwitchProfile     func(name string)
	OnCopyProxyEnv      func(shell string)
	OnOpenYAML          func()
	OnOpenWebUI         func()
	OnQuit              func()
}

type Controller struct {
	tray     *mygo.Tray
	handlers Handlers
	icons    map[IconState][]byte

	mu         sync.Mutex
	curState   RenderState
	curIcon    IconState
	hasIcon    bool
	curTooltip string
	curMenuKey *menuKey
	curMenu    *mygo.Menu
	menuDirty  bool
	flyout     *mygo.Window
	subFlyout  *mygo.Window
	subKind    string

	stateSig   *ui.Signal[RenderState]
	subKindSig *ui.Signal[string]
	proxySig   *ui.Signal[bool]
	tunSig     *ui.Signal[bool]
}

func rasterizeSVGToPNG(svgBytes []byte, size int) []byte {
	svg, err := ui.ParseSVG(svgBytes)
	if err != nil {
		return nil
	}
	img := svg.Image(size, size, color.Black)
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func LogoPNG(size int) []byte {
	return rasterizeSVGToPNG(assets.LogoSVG, size)
}

func New(initial RenderState, h Handlers) (*Controller, error) {
	icons := map[IconState][]byte{
		IconStopped: rasterizeSVGToPNG(assets.TrayStoppedSVG, 64),
		IconRunning: rasterizeSVGToPNG(assets.TrayRunningSVG, 64),
		IconActive:  rasterizeSVGToPNG(assets.TrayActiveSVG, 64),
	}

	c := &Controller{
		handlers:   h,
		icons:      icons,
		curState:   initial,
		stateSig:   ui.NewSignalFunc(initial, nil),
		subKindSig: ui.NewSignal(""),
		proxySig:   ui.NewSignal(initial.ProxyEnabled),
		tunSig:     ui.NewSignal(initial.TunEnabled),
	}
	initMenu := c.buildMenu(initial)
	c.curMenu = initMenu
	k := menuKeyFrom(initial)
	c.curMenuKey = &k
	c.curIcon = initial.IconState()
	c.hasIcon = true
	c.curTooltip = initial.Tooltip()

	opts := mygo.TrayOptions{
		ID:      "mipulse-tray",
		Icon:    icons[c.curIcon],
		ToolTip: c.curTooltip,
	}
	if runtime.GOOS == "linux" {
		opts.Menu = initMenu
	}
	t, err := mygo.NewTray(opts)
	if err != nil {
		return nil, err
	}
	t.SetAccessibilityLabel(c.curTooltip)
	c.tray = t

	if runtime.GOOS == "linux" {
		t.OnMenuWillOpen(func() {
			c.mu.Lock()
			if !c.menuDirty {
				c.mu.Unlock()
				return
			}
			state := c.curState
			rebuilt := c.buildMenu(state)
			c.curMenu = rebuilt
			c.menuDirty = false
			c.mu.Unlock()
			t.SetMenu(rebuilt)
		})
	} else {
		t.OnClick(func() {
			c.closeFlyout()
			if c.handlers.OnOpenWindow != nil {
				c.handlers.OnOpenWindow()
			}
		})
		t.OnRightClick(func() {
			c.toggleFlyout()
		})
	}
	return c, nil
}

func (c *Controller) Destroy() {
	c.closeFlyout()
	if c.tray != nil {
		c.tray.Destroy()
	}
}

func menuKeyFrom(s RenderState) menuKey {
	cp := make([]string, len(s.Profiles))
	copy(cp, s.Profiles)
	return menuKey{
		locale:              s.Locale,
		coreRunning:         s.CoreRunning,
		proxyEnabled:        s.ProxyEnabled,
		tunEnabled:          s.TunEnabled,
		supportsSystemProxy: s.SupportsSystemProxy,
		activeProfile:       s.ActiveProfile,
		profiles:            cp,
		hasWebUI:            s.HasWebUI,
	}
}

func (c *Controller) Update(s RenderState) {
	if c == nil || c.tray == nil {
		return
	}
	nextIcon := s.IconState()
	nextTip := s.Tooltip()
	nextKey := menuKeyFrom(s)

	var updateIcon, updateTip bool
	var flyout, subFlyout *mygo.Window

	c.mu.Lock()
	c.curState = s
	flyout = c.flyout
	subFlyout = c.subFlyout
	if !c.hasIcon || c.curIcon != nextIcon {
		c.curIcon = nextIcon
		c.hasIcon = true
		updateIcon = true
	}
	if c.curTooltip != nextTip {
		c.curTooltip = nextTip
		updateTip = true
	}
	if c.curMenuKey == nil || !reflect.DeepEqual(*c.curMenuKey, nextKey) {
		c.curMenuKey = &nextKey
		if runtime.GOOS == "linux" {
			c.menuDirty = true
		}
	}
	c.mu.Unlock()

	if updateIcon {
		if pngData := c.icons[nextIcon]; len(pngData) > 0 {
			_ = c.tray.SetIcon(pngData, false)
		}
	}
	if updateTip {
		c.tray.SetToolTip(nextTip)
		c.tray.SetAccessibilityLabel(nextTip)
	}
	if flyout != nil && !flyout.IsDestroyed() {
		st := s
		flyout.Update(func() {
			c.syncFlyoutSignals(st)
		})
	} else if subFlyout != nil && !subFlyout.IsDestroyed() {
		st := s
		subFlyout.Update(func() {
			c.syncFlyoutSignals(st)
		})
	}
}

func (c *Controller) syncFlyoutSignals(s RenderState) {
	c.stateSig.Set(s)
	c.proxySig.Set(s.ProxyEnabled)
	c.tunSig.Set(s.TunEnabled)
}

func (c *Controller) buildMenu(s RenderState) *mygo.Menu {
	loc := s.Locale
	var items []*mygo.MenuItem

	items = append(items, &mygo.MenuItem{
		Label: i18n.T(loc, "tray.open_window"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if c.handlers.OnOpenWindow != nil {
				c.handlers.OnOpenWindow()
			}
		},
	})
	items = append(items, mygo.Separator())

	if s.CoreRunning {
		items = append(items, &mygo.MenuItem{
			Label: i18n.T(loc, "tray.restart_core"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if c.handlers.OnRestartCore != nil {
					c.handlers.OnRestartCore()
				}
			},
		})
		items = append(items, &mygo.MenuItem{
			Label: i18n.T(loc, "tray.stop_core"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if c.handlers.OnStopCore != nil {
					c.handlers.OnStopCore()
				}
			},
		})
	} else {
		items = append(items, &mygo.MenuItem{
			Label: i18n.T(loc, "tray.start_core"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if c.handlers.OnStartCore != nil {
					c.handlers.OnStartCore()
				}
			},
		})
	}

	items = append(items, mygo.Separator())

	if s.SupportsSystemProxy {
		items = append(items, &mygo.MenuItem{
			Label:   i18n.T(loc, "tray.system_proxy"),
			Type:    mygo.MenuItemCheckbox,
			Checked: s.ProxyEnabled,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if c.handlers.OnToggleSystemProxy != nil {
					c.handlers.OnToggleSystemProxy()
				}
			},
		})
	}

	items = append(items, &mygo.MenuItem{
		Label:    i18n.T(loc, "tray.tun_mode"),
		Type:     mygo.MenuItemCheckbox,
		Checked:  s.TunEnabled,
		Disabled: !s.CoreRunning,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if c.handlers.OnToggleTun != nil {
				c.handlers.OnToggleTun()
			}
		},
	})

	if len(s.Profiles) > 0 {
		sub := make([]*mygo.MenuItem, 0, len(s.Profiles))
		for _, p := range s.Profiles {
			name := p
			sub = append(sub, &mygo.MenuItem{
				Label:   name,
				Type:    mygo.MenuItemCheckbox,
				Checked: strings.EqualFold(name, s.ActiveProfile) && name == s.ActiveProfile,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if c.handlers.OnSwitchProfile != nil {
						c.handlers.OnSwitchProfile(name)
					}
				},
			})
		}
		items = append(items, &mygo.MenuItem{
			Label:   i18n.T(loc, "tray.profiles"),
			Submenu: sub,
		})
	}

	items = append(items, mygo.Separator())

	items = append(items, &mygo.MenuItem{
		Label: i18n.T(loc, "tray.copy_env"),
		Submenu: []*mygo.MenuItem{
			{
				Label: i18n.T(loc, "core.copy_proxy_ps"),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if c.handlers.OnCopyProxyEnv != nil {
						c.handlers.OnCopyProxyEnv("powershell")
					}
				},
			},
			{
				Label: i18n.T(loc, "core.copy_proxy_cmd"),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if c.handlers.OnCopyProxyEnv != nil {
						c.handlers.OnCopyProxyEnv("cmd")
					}
				},
			},
			{
				Label: i18n.T(loc, "core.copy_proxy_bash"),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if c.handlers.OnCopyProxyEnv != nil {
						c.handlers.OnCopyProxyEnv("bash")
					}
				},
			},
		},
	})

	items = append(items, &mygo.MenuItem{
		Label: i18n.T(loc, "tray.open_yaml"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if c.handlers.OnOpenYAML != nil {
				c.handlers.OnOpenYAML()
			}
		},
	})

	items = append(items, &mygo.MenuItem{
		Label:    i18n.T(loc, "tray.open_webui"),
		Disabled: !s.HasWebUI,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if c.handlers.OnOpenWebUI != nil {
				c.handlers.OnOpenWebUI()
			}
		},
	})

	items = append(items, mygo.Separator())

	quitKey := "tray.quit"
	if s.CoreRunning {
		quitKey = "tray.quit_stop_core"
	}
	items = append(items, &mygo.MenuItem{
		Label: i18n.T(loc, quitKey),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if c.handlers.OnQuit != nil {
				c.handlers.OnQuit()
			}
		},
	})

	return mygo.NewMenu(items)
}
