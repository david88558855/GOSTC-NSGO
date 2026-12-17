package appui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// settingPage 是设置页：SDK 信息、运行方式、日志级别、危险操作。
func settingPage(cx *core.Scope, nav *base.Nav[Route], st *State, back func(), depth func() int) core.Screen {
	// 改一项设置：更新信号、落盘，并通知平台（保活跟着变）。
	update := func(fn func(s Settings) Settings) {
		next := fn(st.settings.Get())
		st.settings.Set(next)
		if err := SaveSettings(next); err != nil {
			st.notifyError(cx, "保存设置失败："+err.Error())
		}
		st.changed(cx)
	}

	return ui.NavPage(cx, base.NavPage{
		Title:  "设置",
		TestID: "page-setting",
		Style:  core.Style{FlexGrow: 1, Background: cx.Palette().Background},
		// 实色标题栏：透明头会让上滑的内容和标题文字叠在一起。
		HeaderStyle: core.Style{Background: cx.Palette().Background},
		Children: []core.Node{
			ui.ScrollView{
				Style:        core.Style{FlexGrow: 1},
				ContentStyle: core.Style{Padding: core.Edges{Top: 16, Right: 16, Bottom: 24, Left: 16}, Gap: 16},
				Children: []core.Node{
					sdkSection(cx),
					runModeSection(cx, st, update),
					logLevelSection(cx, st, update),
					dangerSection(cx, st),
				},
			},
		},
	}, pageHeader("设置", back, depth, nil))
}

// pageHeader 是页面的标题栏。桌面端没有系统返回按钮，
// 所以非首页的页面自己给一个；手机上系统头自带返回，这里的 OnBack 不生效。
// trailing 是标题栏右侧的图标按钮，没有就传 nil。
func pageHeader(title string, back func(), depth func() int, trailing []core.Node) ui.NavHeader {
	h := ui.NavHeader{Title: title, Trailing: trailing}
	if depth() > 0 {
		h.OnBack = back
		h.BackLabel = "返回"
	}
	return h
}

// sdkSection 是「SDK」卡片：版本与状态。
func sdkSection(cx *core.Scope) core.Node {
	return card(cx,
		sectionTitle(cx, "SDK"),
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.Text{
					Content: "版本",
					Style:   core.Style{FontSize: 15, Color: cx.Palette().TextMuted, Width: core.Pt(72)},
				},
				core.Text{
					Content: Version(),
					Style:   core.Style{FontSize: 15, Color: cx.Palette().Text},
				},
			},
		},
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter},
			Children: []core.Node{
				core.Text{
					Content: "状态",
					Style:   core.Style{FontSize: 15, Color: cx.Palette().TextMuted, Width: core.Pt(72)},
				},
				core.Text{
					ContentFunc: func() string {
						if Ready() {
							return "已就绪"
						}
						return "初始化失败"
					},
					Style: core.Style{FontSize: 15, Color: cx.Palette().Text},
				},
			},
		},
	)
}

// runModeSection 是「运行方式」卡片：平台专属的一行（安卓的后台保活、
// Windows 的开机自启）加共用的「启动后自启服务」。
func runModeSection(cx *core.Scope, st *State, update func(func(Settings) Settings)) core.Node {
	children := []core.Node{sectionTitle(cx, "运行方式")}
	if st.hooks.RunRow != nil {
		title, detail, checked, onChange := st.hooks.RunRow(st, update)
		children = append(children,
			switchRow(cx, title, detail, checked, onChange),
			core.View{Style: core.Style{Height: core.Pt(1), Background: cx.Palette().Border}},
		)
	}
	children = append(children, switchRow(cx,
		"启动后自启服务",
		"配合每个服务里的「App 启动后自动运行」开关使用",
		func() bool { return st.settings.Get().AutoStart },
		func(on bool) { update(func(s Settings) Settings { s.AutoStart = on; return s }) },
	))
	return card(cx, children...)
}

// switchRow 是标题、说明加一个开关的一行。
func switchRow(cx *core.Scope, title, detail string, checked func() bool, onChange func(bool)) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, Gap: 4},
				Children: []core.Node{
					core.Text{
						Content: title,
						Style:   core.Style{FontSize: 16, Color: cx.Palette().Text},
					},
					core.Text{
						Content: detail,
						Style:   core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
					},
				},
			},
			ui.Switch{
				Label:    title,
				Checked:  checked,
				OnChange: onChange,
			},
		},
	}
}

// logLevelSection 是「日志级别」卡片：error / info / debug 三选一。
func logLevelSection(cx *core.Scope, st *State, update func(func(Settings) Settings)) core.Node {
	level := func() string { return st.settings.Get().LogLevel }
	set := func(lv string) {
		if level() == lv {
			return
		}
		update(func(s Settings) Settings { s.LogLevel = lv; return s })
		SetLogLevel(lv)
		st.notify(cx, "日志级别已调整为 "+lv)
	}
	return card(cx,
		sectionTitle(cx, "日志级别"),
		ui.ToggleGroup{
			Label: "日志级别",
			Style: core.Style{Direction: core.Row, Gap: 0},
			Children: []core.Node{
				levelButton(cx, "error", level, set),
				levelButton(cx, "info", level, set),
				levelButton(cx, "debug", level, set),
			},
		},
	)
}

// levelButton 是日志级别的一个选项，选中时带勾。
func levelButton(cx *core.Scope, lv string, level func() string, set func(string)) core.Node {
	return ui.ToggleButton{
		Text: lv,
		Icon: func() *core.SVG {
			if level() == lv {
				return lucide.Check()
			}
			return nil
		},
		On:       func() bool { return level() == lv },
		OnChange: func(bool) { set(lv) },
	}
}

// dangerSection 是「危险操作」卡片：停止全部服务，配置保留。
func dangerSection(cx *core.Scope, st *State) core.Node {
	return card(cx,
		core.View{
			Style: core.Style{Gap: 4},
			Children: []core.Node{
				sectionTitle(cx, "危险操作"),
				core.Text{
					Content: "会停止本 App 启动的全部服务，配置不会被删除",
					Style:   core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
				},
			},
		},
		ui.Button{
			Text:    "停止全部服务",
			Icon:    lucide.Power,
			Label:   "停止全部服务",
			Variant: ui.ButtonOutline,
			Size:    ui.SizeLarge,
			Style:   core.Style{AlignSelf: core.AlignStart, CornerRadius: 24},
			TextStyle: core.Style{
				FontSize: 15,
				Color:    cx.Palette().TextMuted,
			},
			OnPress: func() {
				cx.ShowAlert(core.AlertConfig{
					Title:   "停止全部服务",
					Message: "将停止本 App 启动的全部服务，配置不会被删除。",
					Actions: []core.AlertAction{
						{Label: "取消", Role: core.AlertCancel},
						{Label: "停止", Role: core.AlertDestructive},
					},
				}, func(index int) {
					if index != 1 {
						return
					}
					st.post(cx,
						func() error { StopAll(); return nil },
						func(error) {
							st.reload(cx)
							st.notify(cx, "已停止全部服务")
						},
					)
				})
			},
		},
	)
}
