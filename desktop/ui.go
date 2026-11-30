package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Gap(10).Padding(20).Children(func() {
			ui.Text(c, "Picsky").FontSize(26).Bold()
			ui.Text(c, "剪贴板图片上传器").FontSize(13).TextColor(t.TextMuted)

			ui.Text(c, "上传配置").FontSize(16).Bold()
			names := make([]string, 0, len(a.settings.Profiles))
			for _, profile := range a.settings.Profiles {
				names = append(names, profile.Name)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Select(c, &a.profileChoice, names).Width(200)
				if ui.Button(c, "新建").Clicked() {
					index := len(a.settings.Profiles) + 1
					a.settings.Profiles = append(a.settings.Profiles, Profile{Name: fmt.Sprintf("配置 %d", index)})
					a.settings.ActiveProfile = len(a.settings.Profiles) - 1
					a.syncProfileFields()
					a.drivers = nil
					a.win.Invalidate()
				}
				if ui.Button(c, "删除").Disabled(len(a.settings.Profiles) <= 1).Clicked() {
					index := a.settings.ActiveProfile
					a.settings.Profiles = append(a.settings.Profiles[:index], a.settings.Profiles[index+1:]...)
					if a.settings.ActiveProfile >= len(a.settings.Profiles) {
						a.settings.ActiveProfile = len(a.settings.Profiles) - 1
					}
					a.syncProfileFields()
					a.win.Invalidate()
				}
			})
			if chosen := a.profileIndex(a.profileChoice); chosen >= 0 && chosen != a.settings.ActiveProfile {
				a.settings.ActiveProfile = chosen
				a.syncProfileFields()
				a.win.Invalidate()
			}

			profile := &a.settings.Profiles[a.settings.ActiveProfile]
			ui.Text(c, "配置名称").FontSize(12).TextColor(t.TextMuted)
			if ui.TextInput(c, &profile.Name).Placeholder("例如：主站").FillWidth().Changed() {
				a.profileChoice = profile.Name
			}
			ui.Text(c, "服务地址").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, &profile.BaseURL).Placeholder("https://picsky.example.com").FillWidth()
			ui.Text(c, "API Key").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, &profile.APIKey).Placeholder("pk_...").Password().FillWidth()
			ui.Text(c, "存储策略 ID（可选）").FontSize(12).TextColor(t.TextMuted)
			ui.TextInput(c, &a.policyText).Placeholder("留空使用默认策略").FillWidth()

			ui.Text(c, "行为").FontSize(16).Bold()
			ui.Checkbox(c, &a.settings.AutoUpload, "自动监听剪贴板并上传")
			ui.Text(c, "上传快捷键").FontSize(12).TextColor(t.TextMuted)
			label := a.settings.Shortcut
			if a.recording {
				label = "请按下快捷键… (Esc 取消)"
			}
			record := ui.Button(c, label).FillWidth()
			if a.recording {
				record = record.Focus()
			}
			record = record.HandleInput(func(ev ui.InputEvent) bool {
				if !a.recording || ev.Kind != ui.InputKeyDown {
					return false
				}
				if ev.Key == ui.KeyEscape && ev.Mods == 0 {
					a.cancelRecording()
					return true
				}
				if ev.Key == ui.KeyUnknown {
					return true
				}
				acc, ok := acceleratorFromEvent(ev)
				if !ok {
					a.message, a.messageOK = "快捷键需包含 Ctrl/Alt 或使用功能键", false
					a.win.Invalidate()
					return true
				}
				a.finishRecording(acc)
				return true
			})
			if record.Clicked() && !a.recording {
				a.beginRecording()
			}
			ui.Checkbox(c, &a.settings.Autostart, "登录 Windows 后自动启动")
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "保存配置").Clicked() {
					a.save()
				}
				if ui.Button(c, "立即上传剪贴板").Clicked() {
					a.uploadNow()
				}
			})

			ui.Text(c, "状态").FontSize(16).Bold()
			ui.Textf(c, "监听: %s    忙碌: %s",
				map[bool]string{true: "已开启", false: "未开启"}[a.settings.AutoUpload],
				map[bool]string{true: "是", false: "否"}[a.status.Busy],
			).FontSize(12).TextColor(t.TextMuted)
			ui.Textf(c, "最近上传: %s", formatTime(a.status.LastUploadAt)).FontSize(12).TextColor(t.TextMuted)
			if a.status.LastURL != "" {
				ui.Text(c, a.status.LastURL).FontSize(12).TextColor(t.TextMuted)
				if ui.Button(c, "复制直链").Clicked() {
					mygo.Clipboard.WriteText(a.status.LastURL)
					a.message, a.messageOK = "已复制直链", true
				}
			}
			if a.status.LastError != "" {
				ui.Text(c, "错误: "+a.status.LastError).FontSize(12).TextColor(t.Danger)
			}
			if a.status.ShortcutErr != "" {
				ui.Text(c, "快捷键: "+a.status.ShortcutErr).FontSize(12).TextColor(t.Danger)
			}

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "可用存储驱动").FontSize(16).Bold().Grow(1)
				label := "读取"
				if a.driversBusy {
					label = "读取中..."
				}
				if ui.Button(c, label).Disabled(a.driversBusy).Clicked() {
					a.fetchDrivers()
				}
			})
			if a.driversErr != "" {
				ui.Text(c, "读取失败: "+a.driversErr).FontSize(12).TextColor(t.Danger)
			} else if len(a.drivers) == 0 {
				ui.Text(c, "读取当前配置的驱动清单").FontSize(12).TextColor(t.TextMuted)
			} else {
				for _, driver := range a.drivers {
					ui.Textf(c, "%s (%s)", driver.Label, driver.Type).FontSize(12)
				}
			}

			if a.message != "" {
				color := t.Danger
				if a.messageOK {
					color = t.Success
				}
				ui.Text(c, a.message).FontSize(13).TextColor(color)
			}
		})
	})
}

func (a *app) profileIndex(name string) int {
	for i, profile := range a.settings.Profiles {
		if profile.Name == name {
			return i
		}
	}
	return -1
}

func (a *app) fetchDrivers() {
	if a.driversBusy {
		return
	}
	profile := a.settings.active()
	a.driversBusy = true
	a.driversErr = ""
	a.win.Invalidate()
	go func() {
		drivers, err := fetchDrivers(profile)
		a.win.Update(func() {
			a.driversBusy = false
			if err != nil {
				a.driversErr = err.Error()
				return
			}
			a.drivers = drivers
			a.driversErr = ""
		})
	}()
}

func formatTime(millis int64) string {
	if millis <= 0 {
		return "-"
	}
	return time.UnixMilli(millis).Format("2006-01-02 15:04:05")
}
