package appui

import (
	"github.com/nsgo-dev/nsgo/core"
)

// 截图里的配色：Material 3 的蓝灰主色，浅灰底、白卡片。
const (
	colPrimary      = 0x4A5C92 // 主色：按钮、开关、分段选中
	colOnPrimary    = 0xFFFFFF
	colPageBg       = 0xF6F7FB // 页面底色
	colCardBg       = 0xFFFFFF // 卡片底色
	colFieldBg      = 0xFFFFFF // 输入框底色
	colFieldBorder  = 0xC3C6D2 // 输入框描边
	colText         = 0x1B1B1F // 主文字
	colTextMuted    = 0x5F6368 // 次要文字、说明
	colDivider      = 0xE3E5EC // 卡片内分隔线
	colChipBg       = 0xF2F3F8 // 未选中的类型按钮底色
	colChipBorder   = 0xC3C6D2
	colChipSelected = 0xDCE2F7 // 选中的类型按钮底色
	colStatusBg     = 0xDCE2F7 // 主页状态卡片底色
	colStatusText   = 0x3A4A7A // 状态卡片里的次要文字
	colFabBg        = 0xD3DAF5 // 右下角「添加服务」按钮底色
	colDanger       = 0xB3261E
	colLogBg        = 0x1E1F24 // 日志区深色底
	colLogTime      = 0x8B93A1
	colLogTag       = 0x6FA8DC
	colLogText      = 0xD7DAE0
	colDisabled     = 0x9AA0A6
)

// theme 返回界面的主题：浅色为主，深色给一套对应的值。
func theme() *core.Theme {
	t := core.DefaultTheme()
	t.Radius = 14

	t.Light.Background = core.RGB(colPageBg)
	t.Light.Surface = core.RGB(colCardBg)
	t.Light.SurfaceHover = core.RGB(0xF0F2F8)
	t.Light.SurfacePressed = core.RGB(0xE6E9F2)
	t.Light.Border = core.RGB(colDivider)
	t.Light.Text = core.RGB(colText)
	t.Light.TextMuted = core.RGB(colTextMuted)
	t.Light.Accent = core.RGB(colPrimary)
	t.Light.AccentHover = core.RGB(0x415282)
	t.Light.AccentPressed = core.RGB(0x384873)
	t.Light.AccentText = core.RGB(colOnPrimary)
	t.Light.Danger = core.RGB(colDanger)
	t.Light.Focus = core.RGB(colPrimary)
	t.Light.Selection = core.RGB(colChipSelected)
	t.Light.Scrollbar = core.RGB(0xC4C8D4)
	t.Light.SetColor("field", core.RGB(colFieldBg))
	t.Light.SetColor("fieldBorder", core.RGB(colFieldBorder))
	t.Light.SetColor("chip", core.RGB(colChipBg))
	t.Light.SetColor("chipBorder", core.RGB(colChipBorder))
	t.Light.SetColor("chipSelected", core.RGB(colChipSelected))
	t.Light.SetColor("statusBg", core.RGB(colStatusBg))
	t.Light.SetColor("statusText", core.RGB(colStatusText))
	t.Light.SetColor("fab", core.RGB(colFabBg))
	t.Light.SetColor("logBg", core.RGB(colLogBg))
	t.Light.SetColor("logTime", core.RGB(colLogTime))
	t.Light.SetColor("logTag", core.RGB(colLogTag))
	t.Light.SetColor("logText", core.RGB(colLogText))
	t.Light.SetColor("disabled", core.RGB(colDisabled))

	t.Dark.Background = core.RGB(0x121317)
	t.Dark.Surface = core.RGB(0x1D1E24)
	t.Dark.SurfaceHover = core.RGB(0x262830)
	t.Dark.SurfacePressed = core.RGB(0x2E3039)
	t.Dark.Border = core.RGB(0x33363F)
	t.Dark.Text = core.RGB(0xE4E6EB)
	t.Dark.TextMuted = core.RGB(0x9BA1AC)
	t.Dark.Accent = core.RGB(0xA9BCF5)
	t.Dark.AccentHover = core.RGB(0xBBCBF8)
	t.Dark.AccentPressed = core.RGB(0x97ACEB)
	t.Dark.AccentText = core.RGB(0x1A2440)
	t.Dark.Danger = core.RGB(0xF2B8B5)
	t.Dark.Focus = core.RGB(0xA9BCF5)
	t.Dark.Selection = core.RGB(0x2B3550)
	t.Dark.Scrollbar = core.RGB(0x444854)
	t.Dark.SetColor("field", core.RGB(0x1D1E24))
	t.Dark.SetColor("fieldBorder", core.RGB(0x444854))
	t.Dark.SetColor("chip", core.RGB(0x262830))
	t.Dark.SetColor("chipBorder", core.RGB(0x444854))
	t.Dark.SetColor("chipSelected", core.RGB(0x2B3550))
	t.Dark.SetColor("statusBg", core.RGB(0x232B40))
	t.Dark.SetColor("statusText", core.RGB(0xA9BCF5))
	t.Dark.SetColor("fab", core.RGB(0x2B3550))
	t.Dark.SetColor("logBg", core.RGB(0x0E0F12))
	t.Dark.SetColor("logTime", core.RGB(0x7C8494))
	t.Dark.SetColor("logTag", core.RGB(0x6FA8DC))
	t.Dark.SetColor("logText", core.RGB(0xD7DAE0))
	t.Dark.SetColor("disabled", core.RGB(0x6C727D))

	return t
}

// pal 读出当前外观下的一个自定义颜色角色，缺失时退回次要文字色。
// 在 StyleFunc 里调用会跟随主题与外观变化。
func pal(cx *core.Scope, name string) core.Color {
	p := cx.Palette()
	if v, ok := p.Color(name); ok {
		return v
	}
	return p.TextMuted
}
