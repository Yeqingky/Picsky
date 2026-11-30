package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// modifierPrefix 把修饰键转换为 MyGo accelerator 前缀.
func modifierPrefix(mods ui.Modifiers) string {
	var parts []string
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return strings.Join(parts, "+")
}

// keyAccelerator 把按键转换为 MyGo accelerator 的键名.
func keyAccelerator(key ui.Key) (string, bool) {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('A' + key - ui.KeyA)), true
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0)), true
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return fmt.Sprintf("F%d", int(key-ui.KeyF1)+1), true
	}
	names := map[ui.Key]string{
		ui.KeyEnter:        "Enter",
		ui.KeyEscape:       "Escape",
		ui.KeyBackspace:    "Backspace",
		ui.KeyTab:          "Tab",
		ui.KeySpace:        "Space",
		ui.KeyDelete:       "Delete",
		ui.KeyInsert:       "Insert",
		ui.KeyHome:         "Home",
		ui.KeyEnd:          "End",
		ui.KeyPageUp:       "PageUp",
		ui.KeyPageDown:     "PageDown",
		ui.KeyLeft:         "Left",
		ui.KeyRight:        "Right",
		ui.KeyUp:           "Up",
		ui.KeyDown:         "Down",
		ui.KeyMinus:        "-",
		ui.KeyEqual:        "=",
		ui.KeyComma:        ",",
		ui.KeyPeriod:       ".",
		ui.KeySlash:        "/",
		ui.KeySemicolon:    ";",
		ui.KeyQuote:        "'",
		ui.KeyBracketLeft:  "[",
		ui.KeyBracketRight: "]",
		ui.KeyBackslash:    "\\",
		ui.KeyBackquote:    "`",
	}
	name, ok := names[key]
	return name, ok
}

// acceleratorFromEvent 把键盘事件转换为全局快捷键字符串.
func acceleratorFromEvent(ev ui.InputEvent) (string, bool) {
	if ev.Key == ui.KeyUnknown {
		return "", false
	}
	name, ok := keyAccelerator(ev.Key)
	if !ok {
		return "", false
	}
	isFunctionKey := ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12
	if ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && !isFunctionKey {
		return "", false
	}
	prefix := modifierPrefix(ev.Mods)
	if prefix == "" {
		return name, true
	}
	return prefix + "+" + name, true
}

func shortcutError(err error) string {
	if err == nil {
		return ""
	}
	if strings.Contains(err.Error(), "already registered") {
		return "快捷键已被其他程序占用, 请换一个组合"
	}
	return err.Error()
}
