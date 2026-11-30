package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/png"
	"log"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	githubui "github.com/egoist/mygo/ui"
)

//go:embed resources/tray.png
var trayPNG []byte

type Status struct {
	Busy         bool
	LastURL      string
	LastError    string
	ShortcutErr  string
	LastUploadAt int64
}

type app struct {
	settings      Settings
	configPath    string
	firstRun      bool
	win           *mygo.Window
	tray          *mygo.Tray
	status        Status
	message       string
	messageOK     bool
	policyText    string
	profileChoice string
	drivers       []DriverInfo
	driversBusy   bool
	driversErr    string
	worker        atomic.Pointer[Settings]
	busy          atomic.Bool
	registered    string
	recording     bool
	recordPrev    string
	quitting      bool
}

func newApp() *app {
	path := configPath()
	_, statErr := os.Stat(path)
	a := &app{
		settings:   loadSettings(path),
		configPath: path,
		firstRun:   os.IsNotExist(statErr),
	}
	a.syncProfileFields()
	settings := a.settings.clone()
	a.worker.Store(&settings)
	return a
}

func (a *app) syncProfileFields() {
	profile := a.settings.active()
	a.profileChoice = profile.Name
	if profile.PolicyID == nil {
		a.policyText = ""
	} else {
		a.policyText = fmt.Sprintf("%d", *profile.PolicyID)
	}
}

func (a *app) persist() {
	if err := saveSettings(a.configPath, a.settings); err != nil {
		a.setStatusError(err.Error())
		return
	}
	settings := a.settings.clone()
	a.worker.Store(&settings)
	a.syncProfileFields()
}

func (a *app) save() {
	profile := &a.settings.Profiles[a.settings.ActiveProfile]
	raw := strings.TrimSpace(a.policyText)
	if raw == "" {
		profile.PolicyID = nil
	} else {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			a.message, a.messageOK = "存储策略 ID 必须为正整数", false
			return
		}
		profile.PolicyID = &id
	}
	a.settings.normalize()
	if err := a.settings.validate(); err != nil {
		a.message, a.messageOK = err.Error(), false
		return
	}
	if err := saveSettings(a.configPath, a.settings); err != nil {
		a.message, a.messageOK = err.Error(), false
		return
	}
	settings := a.settings.clone()
	a.worker.Store(&settings)
	a.syncProfileFields()

	if err := mygo.App.SetOpenAtLogin(a.settings.Autostart); err != nil {
		a.setStatusError(err.Error())
	}
	shortcutErr := a.applyShortcut()
	a.status.ShortcutErr = shortcutError(shortcutErr)
	if shortcutErr != nil {
		a.message, a.messageOK = "配置已保存, 但快捷键不可用", false
	} else {
		a.message, a.messageOK = "配置已保存", true
	}
}

func (a *app) applyShortcut() error {
	if !mygo.App.IsReady() {
		return fmt.Errorf("全局快捷键尚未初始化")
	}
	want := strings.TrimSpace(a.settings.Shortcut)
	if want == "" {
		want = "F8"
	}
	if a.registered == want && mygo.GlobalShortcut.IsRegistered(want) {
		return nil
	}
	old := a.registered
	if old != "" {
		mygo.GlobalShortcut.Unregister(old)
	}
	err := mygo.GlobalShortcut.Register(want, a.triggerUpload)
	if err != nil {
		if old != "" {
			_ = mygo.GlobalShortcut.Register(old, a.triggerUpload)
			a.registered = old
		} else {
			a.registered = ""
		}
		return err
	}
	a.registered = want
	return nil
}

// beginRecording 临时释放当前全局快捷键, 让按键事件回到窗口.
func (a *app) beginRecording() {
	if a.recording {
		return
	}
	a.recording = true
	a.recordPrev = a.registered
	if a.registered != "" {
		mygo.GlobalShortcut.Unregister(a.registered)
		a.registered = ""
	}
	a.status.ShortcutErr = ""
	a.win.Invalidate()
}

// cancelRecording 放弃录制并恢复原快捷键.
func (a *app) cancelRecording() {
	a.recording = false
	prev := a.recordPrev
	a.recordPrev = ""
	if prev != "" {
		if err := mygo.GlobalShortcut.Register(prev, a.triggerUpload); err == nil {
			a.registered = prev
		} else {
			a.status.ShortcutErr = shortcutError(err)
		}
	}
	a.win.Invalidate()
}

// finishRecording 应用录制到的快捷键并立即保存.
func (a *app) finishRecording(acc string) {
	a.recording = false
	prev := a.recordPrev
	a.recordPrev = ""
	a.settings.Shortcut = acc
	if err := saveSettings(a.configPath, a.settings); err != nil {
		a.message, a.messageOK = err.Error(), false
		a.win.Invalidate()
		return
	}
	settings := a.settings.clone()
	a.worker.Store(&settings)
	err := mygo.GlobalShortcut.Register(acc, a.triggerUpload)
	if err != nil {
		if prev != "" {
			if retry := mygo.GlobalShortcut.Register(prev, a.triggerUpload); retry == nil {
				a.registered = prev
			}
		}
		a.status.ShortcutErr = shortcutError(err)
		a.message, a.messageOK = "快捷键不可用, 请换一个组合", false
		a.win.Invalidate()
		return
	}
	a.registered = acc
	a.status.ShortcutErr = ""
	a.message, a.messageOK = "快捷键已更新: "+acc, true
	a.win.Invalidate()
}

func (a *app) triggerUpload() {
	a.uploadNow()
}

func (a *app) uploadNow() {
	pngData := mygo.Clipboard.ReadImage()
	if len(pngData) == 0 {
		a.setStatusError("剪贴板中没有图片")
		return
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		a.setStatusError("剪贴板图片格式无效")
		return
	}
	if !a.startUpload(pngData) {
		a.message, a.messageOK = "已有上传任务进行中", false
	}
}

func (a *app) startUpload(pngData []byte) bool {
	if !a.busy.CompareAndSwap(false, true) {
		return false
	}
	settings := a.worker.Load()
	if settings == nil {
		a.busy.Store(false)
		return false
	}
	profile := settings.active()
	a.win.Update(func() {
		a.status.Busy = true
		a.status.LastError = ""
	})
	started := time.Now().UnixMilli()
	go func() {
		url, err := uploadPNG(profile, pngData, fmt.Sprintf("clipboard-%d.png", started))
		if err == nil {
			mygo.Clipboard.WriteText(url)
			a.win.Update(func() {
				a.status.Busy = false
				a.status.LastURL = url
				a.status.LastError = ""
				a.status.LastUploadAt = time.Now().UnixMilli()
			})
			a.busy.Store(false)
			return
		}
		a.win.Update(func() {
			a.status.Busy = false
			a.status.LastError = err.Error()
			a.status.LastUploadAt = time.Now().UnixMilli()
		})
		a.busy.Store(false)
	}()
	return true
}

func (a *app) watchClipboard() {
	var lastHash [32]byte
	autoWas := false
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		settings := a.worker.Load()
		if settings == nil {
			continue
		}
		if !settings.AutoUpload {
			autoWas = false
			continue
		}
		if !autoWas {
			lastHash = [32]byte{}
			autoWas = true
		}
		pngData := mygo.Clipboard.ReadImage()
		if len(pngData) == 0 {
			lastHash = [32]byte{}
			continue
		}
		hash := sha256Sum(pngData)
		if hash == lastHash || a.busy.Load() {
			continue
		}
		if a.startUpload(pngData) {
			lastHash = hash
		}
	}
}

func (a *app) showWindow() {
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

func (a *app) trayMenu() *mygo.Menu {
	profileItems := make([]*mygo.MenuItem, 0, len(a.settings.Profiles))
	for i := range a.settings.Profiles {
		index := i
		profileItems = append(profileItems, &mygo.MenuItem{
			Label:   a.settings.Profiles[i].Name,
			Type:    mygo.MenuItemRadio,
			Checked: i == a.settings.ActiveProfile,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.settings.ActiveProfile = index
				a.persist()
				a.win.Invalidate()
			},
		})
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开 Picsky", Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		mygo.Separator(),
		{
			Label:   "自动监听剪贴板",
			Type:    mygo.MenuItemCheckbox,
			Checked: a.settings.AutoUpload,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.settings.AutoUpload = !a.settings.AutoUpload
				a.persist()
				a.win.Invalidate()
			},
		},
		{Label: "上传配置", Submenu: profileItems},
		{Label: "立即上传剪贴板", Click: func(*mygo.MenuItem, *mygo.Window) { a.uploadNow() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.quitting = true
			mygo.App.Quit()
		}},
	})
}

func (a *app) setupTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "picsky",
		Icon:    trayPNG,
		ToolTip: "Picsky",
	})
	if err != nil {
		a.setStatusError("创建托盘图标失败: " + err.Error())
		return
	}
	a.tray = tray
	tray.OnClick(a.showWindow)
	tray.OnRightClick(func() {
		tray.SetMenu(a.trayMenu())
		tray.PopUpMenu()
		tray.SetMenu(nil)
	})
}

func (a *app) setStatusError(message string) {
	a.message, a.messageOK = message, false
	a.win.Update(func() {
		a.status.LastError = message
	})
}

func (a *app) start() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     "Picsky",
		Width:     560,
		Height:    760,
		MinWidth:  480,
		MinHeight: 600,
		StateKey:  "main",
		Hidden:    !a.firstRun,
		Content:   githubui.View(a.view),
	})
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		a.win.Hide()
	})
	a.setupTray()
	if err := a.applyShortcut(); err != nil {
		a.status.ShortcutErr = shortcutError(err)
		a.win.Invalidate()
	}
	go a.watchClipboard()
}

func main() {
	a := newApp()
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func([]string, string) { a.showWindow() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() {
		a.quitting = false
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(a.start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
