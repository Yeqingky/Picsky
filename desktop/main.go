package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/png"
	"log"
	"os"
	"runtime/debug"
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
	toastShown    string
	profileChoice string
	policyChoice  string
	policies      map[int][]PolicyInfo
	policiesBusy  map[int]bool
	policiesErr   map[int]string
	worker        atomic.Pointer[Settings]
	busy          atomic.Bool
	registered    string
	recording     bool
	recordPrev    string
	clipCheck     chan struct{}
	quitting      bool
}

func newApp() *app {
	path := configPath()
	_, statErr := os.Stat(path)
	a := &app{
		settings:     loadSettings(path),
		configPath:   path,
		firstRun:     os.IsNotExist(statErr),
		policies:     map[int][]PolicyInfo{},
		policiesBusy: map[int]bool{},
		policiesErr:  map[int]string{},
		clipCheck:    make(chan struct{}, 1),
	}
	a.syncProfileFields()
	settings := a.settings.clone()
	a.worker.Store(&settings)
	return a
}

func (a *app) syncProfileFields() {
	profile := a.settings.active()
	a.profileChoice = profile.Name
	a.policyChoice = policyLabel(profile, a.policies[a.settings.ActiveProfile])
}

// policyLabel 返回配置当前策略在下拉框中的文案.
func policyLabel(profile Profile, policies []PolicyInfo) string {
	if profile.PolicyID == nil {
		return defaultPolicyLabel
	}
	for _, policy := range policies {
		if policy.ID == *profile.PolicyID {
			return policyDisplayName(policy)
		}
	}
	return fmt.Sprintf("策略 #%d", *profile.PolicyID)
}

func policyDisplayName(policy PolicyInfo) string {
	if policy.DriverLabel != "" {
		return fmt.Sprintf("%s (%s)", policy.Name, policy.DriverLabel)
	}
	return policy.Name
}

// setPolicyByLabel 按显示文案切换当前配置的存储策略.
func (a *app) setPolicyByLabel(label string) {
	index := a.settings.ActiveProfile
	profile := &a.settings.Profiles[index]
	if label == defaultPolicyLabel {
		profile.PolicyID = nil
	} else {
		for _, policy := range a.policies[index] {
			if policyDisplayName(policy) == label {
				id := policy.ID
				profile.PolicyID = &id
				break
			}
		}
	}
	a.persist()
	a.win.Invalidate()
}

// policyOptions 返回当前配置的策略下拉选项.
func (a *app) policyOptions(index int) []string {
	options := []string{defaultPolicyLabel}
	for _, policy := range a.policies[index] {
		options = append(options, policyDisplayName(policy))
	}
	return options
}

func (a *app) persist() {
	if err := saveSettings(a.configPath, a.settings); err != nil {
		a.setStatusError(err.Error())
		return
	}
	settings := a.settings.clone()
	a.worker.Store(&settings)
	a.syncProfileFields()
	a.armAutoUpload()
}

func (a *app) save() {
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
	a.reloadPolicies(a.settings.ActiveProfile)
	a.armAutoUpload()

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
				a.message = "已上传, 直链已复制"
				a.messageOK = true
			})
			a.busy.Store(false)
			// 通知只需要缩略图; 传入原图会让进程长期占用数 MB 到数十 MB.
			a.notifySuccess(url, thumbnailPNG(pngData, 128))
			releaseMemorySoon(len(pngData) > largeImageBytes)
			return
		}
		a.win.Update(func() {
			a.status.Busy = false
			a.status.LastError = err.Error()
			a.status.LastUploadAt = time.Now().UnixMilli()
			a.message = err.Error()
			a.messageOK = false
		})
		a.busy.Store(false)
		releaseMemorySoon(len(pngData) > largeImageBytes)
	}()
	return true
}

// largeImageBytes 是触发内存回收的剪贴板图片大小阈值.
// 小图不会让堆明显增长, 频繁回收只会造成工作集抖动.
const largeImageBytes = 1 << 20

// releaseMemorySoon 在调用方不再持有图像缓冲后回收内存.
// 直接在持有大缓冲的 goroutine 里调用 GC 无法回收这些缓冲.
// 只有大图才会让堆明显增长, 小图不触发, 避免频繁回收与工作集抖动.
func releaseMemorySoon(large bool) {
	if !large {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		debug.FreeOSMemory()
		trimWorkingSet()
	}()
}

// requestAutoCheck 请求一次剪贴板检查; 连续变化会合并为一次.
func (a *app) requestAutoCheck() {
	if a.clipCheck == nil {
		return
	}
	select {
	case a.clipCheck <- struct{}{}:
	default:
	}
}

// armAutoUpload 在开启自动上传或启动时检查剪贴板当前内容.
func (a *app) armAutoUpload() {
	if a.settings.AutoUpload {
		a.requestAutoCheck()
	}
}

// watchClipboard 使用系统剪贴板变更通知, 只在内容变化时读取一次.
// 轮询会反复解码剪贴板位图, 大截图常驻时会造成持续的内存抖动.
func (a *app) watchClipboard() {
	mygo.Clipboard.OnChanged(a.requestAutoCheck)
	var lastHash [32]byte
	for range a.clipCheck {
		// 合并同一批复制产生的多次变更通知.
		time.Sleep(80 * time.Millisecond)
	drain:
		for {
			select {
			case <-a.clipCheck:
			default:
				break drain
			}
		}
		settings := a.worker.Load()
		if settings == nil || !settings.AutoUpload {
			lastHash = [32]byte{}
			continue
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

// policyMenu 为指定配置构建策略切换子菜单.
func (a *app) policyMenu(index int) []*mygo.MenuItem {
	label := policyLabel(a.settings.Profiles[index], a.policies[index])
	items := []*mygo.MenuItem{{
		Label:   defaultPolicyLabel,
		Type:    mygo.MenuItemRadio,
		Checked: label == defaultPolicyLabel,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			a.selectPolicy(index, nil)
		},
	}}
	for _, policy := range a.policies[index] {
		id := policy.ID
		items = append(items, &mygo.MenuItem{
			Label:   policyDisplayName(policy),
			Type:    mygo.MenuItemRadio,
			Checked: a.settings.Profiles[index].PolicyID != nil && *a.settings.Profiles[index].PolicyID == id,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.selectPolicy(index, &id)
			},
		})
	}
	return items
}

// selectPolicy 切换配置的存储策略并持久化.
func (a *app) selectPolicy(index int, policyID *int64) {
	if index < 0 || index >= len(a.settings.Profiles) {
		return
	}
	a.settings.Profiles[index].PolicyID = policyID
	a.settings.ActiveProfile = index
	a.persist()
	a.win.Invalidate()
}

// buildConfigItem 构建 "上传配置" 菜单项: 单配置直接列出策略, 多配置为两级.
func (a *app) buildConfigItem() *mygo.MenuItem {
	if len(a.settings.Profiles) == 1 {
		return &mygo.MenuItem{Label: "上传配置", Submenu: a.policyMenu(0)}
	}
	profileItems := make([]*mygo.MenuItem, 0, len(a.settings.Profiles))
	for i := range a.settings.Profiles {
		index := i
		profileItems = append(profileItems, &mygo.MenuItem{
			Label:   a.settings.Profiles[i].Name,
			Type:    mygo.MenuItemRadio,
			Checked: i == a.settings.ActiveProfile,
			Submenu: a.policyMenu(index),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.settings.ActiveProfile = index
				a.persist()
				a.win.Invalidate()
			},
		})
	}
	return &mygo.MenuItem{Label: "上传配置", Submenu: profileItems}
}

// trayMenu 构建托盘右键菜单.
func (a *app) trayMenu() *mygo.Menu {
	configItem := a.buildConfigItem()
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
		configItem,
		{Label: "立即上传剪贴板", Click: func(*mygo.MenuItem, *mygo.Window) { a.uploadNow() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.quitting = true
			mygo.App.Quit()
		}},
	})
}

// loadPolicies 读取指定配置的策略, 供托盘菜单与设置页使用.
func (a *app) loadPolicies(index int) {
	if index < 0 || index >= len(a.settings.Profiles) {
		return
	}
	profile := a.settings.Profiles[index]
	if profile.BaseURL == "" || profile.APIKey == "" {
		return
	}
	go func() {
		policies, err := fetchPolicies(profile)
		a.win.Update(func() {
			if err != nil {
				a.policiesErr[index] = err.Error()
				return
			}
			a.policies[index] = policies
			a.policiesErr[index] = ""
			if index == a.settings.ActiveProfile {
				a.syncProfileFields()
			}
		})
	}()
}

// loadAllPolicies 启动时读取所有配置的策略.
func (a *app) loadAllPolicies() {
	for i := range a.settings.Profiles {
		a.loadPolicies(i)
	}
}

// reloadPolicies 清除缓存后重新读取指定配置的策略, 用于服务地址或密钥变更后.
func (a *app) reloadPolicies(index int) {
	if index < 0 || index >= len(a.settings.Profiles) {
		return
	}
	a.policies[index] = nil
	a.policiesErr[index] = ""
	a.policiesBusy[index] = false
	a.loadPolicies(index)
	if index == a.settings.ActiveProfile {
		a.syncProfileFields()
	}
}

// notifySuccess 显示上传成功通知: 缩略图 + 直链, 点击打开链接.
func (a *app) notifySuccess(url string, image []byte) {
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    "upload-success",
		Title: "上传成功",
		Body:  url,
		Image: image,
	})
	n.OnClick(func() { _ = mygo.Shell.OpenExternal(url) })
	if err := n.Show(); err != nil {
		log.Printf("notification failed: %v", err)
	}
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
		active := a.settings.ActiveProfile
		if len(a.policies[active]) == 0 && !a.policiesBusy[active] {
			a.loadPolicies(active)
		}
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
		// 隐藏前保存编辑中的配置, 避免填写 API Key 后直接关窗导致丢失.
		a.persist()
		a.win.Hide()
	})
	a.setupTray()
	a.loadAllPolicies()
	if err := a.applyShortcut(); err != nil {
		a.status.ShortcutErr = shortcutError(err)
		a.win.Invalidate()
	}
	go a.watchClipboard()
	a.armAutoUpload()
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
