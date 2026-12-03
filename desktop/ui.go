package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	t := activeTheme(c)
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
					a.win.Invalidate()
				}
				if ui.Button(c, "删除").Disabled(len(a.settings.Profiles) <= 1).Clicked() {
					index := a.settings.ActiveProfile
					a.settings.Profiles = append(a.settings.Profiles[:index], a.settings.Profiles[index+1:]...)
					if a.settings.ActiveProfile >= len(a.settings.Profiles) {
						a.settings.ActiveProfile = len(a.settings.Profiles) - 1
					}
					a.policies = map[int][]PolicyInfo{}
					a.policiesBusy = map[int]bool{}
					a.policiesErr = map[int]string{}
					a.syncProfileFields()
					a.loadAllPolicies()
					a.win.Invalidate()
				}
			})
			if chosen := a.profileIndex(a.profileChoice); chosen >= 0 && chosen != a.settings.ActiveProfile {
				a.settings.ActiveProfile = chosen
				a.syncProfileFields()
				a.persist()
				a.win.Invalidate()
				if len(a.policies[chosen]) == 0 {
					a.loadPolicies(chosen)
				}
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
			index := a.settings.ActiveProfile
			ui.Text(c, "存储策略").FontSize(12).TextColor(t.TextMuted)
			options := a.policyOptions(index)
			if len(a.policies[index]) == 0 && !a.policiesBusy[index] && a.policiesErr[index] == "" {
				a.refreshPolicies(index)
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				choice := a.policyChoice
				if choice == "" {
					choice = defaultPolicyLabel
				}
				selected := ui.Select(c, &choice, options).Grow(1)
				if selected.Changed() {
					a.setPolicyByLabel(choice)
				}
				label := "刷新"
				if a.policiesBusy[index] {
					label = "刷新中..."
				}
				if ui.Button(c, label).Disabled(a.policiesBusy[index]).Clicked() {
					a.refreshPolicies(index)
				}
			})
			if err := a.policiesErr[index]; err != "" {
				ui.Text(c, "读取失败: "+err).FontSize(12).TextColor(t.Danger)
			} else if len(a.policies[index]) == 0 {
				ui.Text(c, "正在读取可用存储策略…").FontSize(12).TextColor(t.TextMuted)
			}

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
			if a.status.ShortcutErr != "" {
				ui.Text(c, "快捷键: "+a.status.ShortcutErr).FontSize(12).TextColor(t.Danger)
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "保存配置").Clicked() {
					a.save()
				}
				if ui.Button(c, "立即上传剪贴板").Clicked() {
					a.uploadNow()
				}
			})

			if a.message != "" && a.message != a.toastShown {
				kind := "error"
				if a.messageOK {
					kind = "success"
				}
				c.AddToast(ui.Toast{Title: a.message, Type: kind})
				a.toastShown = a.message
			}
			if a.message == "" {
				a.toastShown = ""
			}
		})
	})
}

// activeTheme 让控件在窗口失去焦点时仍使用强调色.
// ui 内置控件会像 AppKit 一样把强调色淡化为灰色, 这里保留原色.
func activeTheme(c *ui.Context) *ui.Theme {
	t := *c.Theme()
	t.InactiveAccent = t.Accent
	c.SetTheme(&t)
	return c.Theme()
}

func (a *app) profileIndex(name string) int {
	for i, profile := range a.settings.Profiles {
		if profile.Name == name {
			return i
		}
	}
	return -1
}

// refreshPolicies 读取指定配置可用的存储策略.
func (a *app) refreshPolicies(index int) {
	if a.policiesBusy[index] || index >= len(a.settings.Profiles) {
		return
	}
	if a.policies == nil {
		a.policies = map[int][]PolicyInfo{}
		a.policiesBusy = map[int]bool{}
		a.policiesErr = map[int]string{}
	}
	profile := a.settings.Profiles[index]
	a.policiesBusy[index] = true
	a.policiesErr[index] = ""
	a.win.Invalidate()
	go func() {
		policies, err := fetchPolicies(profile)
		a.win.Update(func() {
			a.policiesBusy[index] = false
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
