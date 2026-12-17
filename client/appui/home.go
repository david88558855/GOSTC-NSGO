package appui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// homePage 是主页：标题栏、状态卡片、服务列表，右下角「添加服务」。
func homePage(cx *core.Scope, nav *base.Nav[Route], st *State) base.NavPage {
	return ui.NavPage(cx, base.NavPage{
		Title:  "GOSTC",
		TestID: "page-home",
		Style:  core.Style{FlexGrow: 1, Background: cx.Palette().Background},
		// 安卓的系统标题栏默认是透明的，内容会滚到它下面和标题叠在一起。
		// 给标题栏一个和页面一样的实色底，内容滚上来就被盖住，不再重叠。
		HeaderStyle: core.Style{Background: cx.Palette().Background},
		Children: []core.Node{
			// 列表在下，悬浮的添加按钮在上：绝对定位需要相对的父容器。
			core.View{
				Style: core.Style{Position: core.Relative, FlexGrow: 1},
				Children: []core.Node{
					ui.ScrollView{
						Style:        core.Style{FlexGrow: 1},
						ContentStyle: core.Style{Padding: core.Edges{Top: 16, Right: 16, Bottom: 96, Left: 16}, Gap: 12},
						Children: []core.Node{
							statusCard(cx, st),
							// 后端还在初始化时显示加载态，别急着报「还没有服务」。
							core.Show{
								When: func() bool { return st.booting.Get() },
								Then: func(cx *core.Scope) core.Node { return bootingState(cx) },
								Else: func(cx *core.Scope) core.Node {
									return core.Show{
										When: func() bool { return len(st.services.Get()) == 0 },
										Then: func(cx *core.Scope) core.Node { return emptyState(cx) },
										Else: func(cx *core.Scope) core.Node { return serviceList(cx, nav, st) },
									}
								},
							},
						},
					},
					addFab(cx, nav),
				},
			},
		},
	}, ui.NavHeader{
		Title: "GOSTC",
		// 右上角：日志与设置。
		Trailing: []core.Node{
			headerButton(cx, lucide.ScrollText(), "日志", func() { nav.Push(Route{Page: pageLogs}) }),
			headerButton(cx, lucide.Settings(), "设置", func() { nav.Push(Route{Page: pageSetting}) }),
		},
	})
}

// headerButton 是标题栏右侧的一个图标按钮。
//
// 不用 ui.IconButton：它的图标靠 pressable 的布局回填尺寸，放进 NavHeader
// 那一行里拿不到确定高度，图标就不画。这里给图标显式的宽高，再自己包一层
// ui.Press 接管按压。
func headerButton(cx *core.Scope, svg *core.SVG, label string, onPress func()) core.Node {
	return ui.Press{
		Label:   label,
		OnPress: onPress,
		Scale:   0.94,
		Style: core.Style{
			Width:          core.Pt(40),
			Height:         core.Pt(40),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			CornerRadius:   8,
		},
		Children: []core.Node{
			core.Icon{
				SVG:   svg,
				Label: label,
				Style: core.Style{
					Width:  core.Pt(22),
					Height: core.Pt(22),
					Color:  cx.Palette().Text,
				},
			},
		},
	}
}

// statusCard 是顶部的状态卡片：「N / M 个服务运行中」与 SDK 版本、后台保活。
func statusCard(cx *core.Scope, st *State) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Background:   pal(cx, "statusBg"),
				CornerRadius: 16,
				Padding:      core.Symmetric(18, 20),
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
			}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, Gap: 6},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							// 后端还在初始化时不给数字，免得显示成「0 / 0」。
							if st.booting.Get() {
								return "正在启动…"
							}
							list := st.services.Get()
							return fmt.Sprintf("%d / %d 个服务运行中", RunningCount(list), len(list))
						},
						Style: core.Style{FontSize: 17, FontWeight: core.FontWeightBold, Color: cx.Palette().Text},
					},
					core.Text{
						ContentFunc: func() string {
							// 平台可以补一句自己的说明（安卓的后台保活）。
							if st.hooks.StatusNote != nil {
								return fmt.Sprintf("SDK %s · %s", Version(), st.hooks.StatusNote(st))
							}
							return "SDK " + Version()
						},
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 14, Color: pal(cx, "statusText")}
						},
					},
				},
			},
			// 全部服务都没在跑时显示「云已断开」；加载期间不显示。
			core.Show{
				When: func() bool { return !st.booting.Get() && RunningCount(st.services.Get()) == 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.Icon{
						SVG:   lucide.CloudOff(),
						Label: "没有服务在运行",
						StyleFunc: func() core.Style {
							return core.Style{FontSize: 26, Color: pal(cx, "statusText")}
						},
					}
				},
			},
		},
	}
}

// bootingState 是后端初始化期间的加载态。
func bootingState(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{
			FlexGrow:       1,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            14,
			Padding:        core.Symmetric(60, 24),
		},
		Children: []core.Node{
			ui.Spinner{Size: 36},
			core.Text{
				Content: "正在启动…",
				Style:   core.Style{FontSize: 14, Color: cx.Palette().TextMuted},
			},
		},
	}
}

// emptyState 是没有服务时的居中提示。
func emptyState(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{
			FlexGrow:       1,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            14,
			Padding:        core.Symmetric(60, 24),
		},
		Children: []core.Node{
			core.Icon{
				SVG:   lucide.Network(),
				Label: "",
				StyleFunc: func() core.Style {
					return core.Style{FontSize: 64, Color: pal(cx, "disabled")}
				},
			},
			core.Text{
				Content: "还没有服务",
				Style:   core.Style{FontSize: 18, FontWeight: core.FontWeightBold, Color: cx.Palette().Text},
			},
			core.Text{
				Content: "点击右下角「添加服务」，选择服务类型并填入管理端地址与密钥。",
				Style: core.Style{
					FontSize:  14,
					Color:     cx.Palette().TextMuted,
					TextAlign: core.TextAlignCenter,
					MaxWidth:  core.Pt(280),
				},
			},
		},
	}
}

// serviceList 是服务列表，每条一张卡片。
func serviceList(cx *core.Scope, nav *base.Nav[Route], st *State) core.Node {
	return core.Each(
		func() []Service { return st.services.Get() },
		func(s Service) string { return string(s.Kind) + "/" + s.Key },
		func(rc *core.Scope, item func() Service, _ func() int) core.Node {
			return serviceCard(rc, nav, st, item)
		},
	)
}

// serviceCard 是一条服务的卡片：名称、类型、地址，运行开关与编辑、删除。
func serviceCard(cx *core.Scope, nav *base.Nav[Route], st *State, item func() Service) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Background:   cx.Palette().Surface,
				CornerRadius: 16,
				Padding:      core.All(16),
				Gap:          10,
			}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, Gap: 4},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return item().Title() },
								MaxLines:    1,
								Style: core.Style{
									FontSize:   16,
									FontWeight: core.FontWeightSemibold,
									Color:      cx.Palette().Text,
								},
							},
							core.Text{
								ContentFunc: func() string {
									s := item()
									if s.Kind.NeedsListen() {
										return fmt.Sprintf("%s · %s · %s:%s", s.Kind.Label(), s.Address, s.Bind, s.Port)
									}
									return fmt.Sprintf("%s · %s", s.Kind.Label(), s.Address)
								},
								MaxLines: 1,
								Style: core.Style{
									FontSize: 13,
									Color:    cx.Palette().TextMuted,
								},
							},
						},
					},
					ui.Switch{
						Label:    "运行",
						Checked:  func() bool { return item().Running },
						OnChange: func(on bool) { toggleService(cx, st, item(), on) },
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					ui.Button{
						Text:    "编辑",
						Variant: ui.ButtonOutline,
						Size:    ui.SizeSmall,
						OnPress: func() {
							s := item()
							nav.Push(Route{Page: pageAdd, Edit: &s})
						},
					},
					ui.Button{
						Text:    "删除",
						Variant: ui.ButtonDanger,
						Size:    ui.SizeSmall,
						OnPress: func() { confirmDelete(cx, st, item()) },
					},
				},
			},
		},
	}
}

// toggleService 启动或停止一条服务。
// 启动要连服务器、解析配置，可能要一到两秒；开关先乐观地立刻翻转，别让用户干等，
// 真正的启停放后台。失败时下面 reload 会读回真实状态，把开关自动回滚。
func toggleService(cx *core.Scope, st *State, s Service, on bool) {
	snapshot := append([]Service(nil), st.services.Get()...)
	for i := range snapshot {
		if snapshot[i].Kind == s.Kind && snapshot[i].Key == s.Key {
			snapshot[i].Running = on
			break
		}
	}
	st.services.Set(snapshot)

	st.post(cx,
		func() error { return SetRunning(s.Kind, s.Key, on) },
		func(err error) {
			st.reload(cx)
			if err != nil {
				st.notifyError(cx, err.Error())
				return
			}
			if on {
				st.notify(cx, s.Title()+" 已启动")
			} else {
				st.notify(cx, s.Title()+" 已停止")
			}
		},
	)
}

// confirmDelete 删除前先问一句：删除会连配置一起清掉。
func confirmDelete(cx *core.Scope, st *State, s Service) {
	cx.ShowAlert(core.AlertConfig{
		Title:   "删除服务",
		Message: "将删除「" + s.Title() + "」并停止它，配置无法恢复。",
		Actions: []core.AlertAction{
			{Label: "取消", Role: core.AlertCancel},
			{Label: "删除", Role: core.AlertDestructive},
		},
	}, func(index int) {
		if index != 1 {
			return
		}
		st.post(cx,
			func() error { return Delete(s.Kind, s.Key) },
			func(err error) {
				st.reload(cx)
				if err != nil {
					st.notifyError(cx, err.Error())
					return
				}
				st.notify(cx, "已删除 "+s.Title())
			},
		)
	})
}

// addFab 是右下角的「添加服务」按钮，浮在列表之上。
//
// 不用 ui.Button：它设了 Color 后图标色会被强制成纯白，浅蓝底上看不见，文字也会
// 被图标位挤得偏左。这里用 ui.Press 只放文字，尺寸显式给出，居中与配色都可控。
func addFab(cx *core.Scope, nav *base.Nav[Route]) core.Node {
	return ui.Press{
		Label:   "添加服务",
		Scale:   0.96,
		OnPress: func() { nav.Push(Route{Page: pageAdd}) },
		Style: core.Style{
			Position:       core.Absolute,
			Right:          core.Pt(16),
			Bottom:         core.Pt(24),
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            8,
			Padding:        core.Symmetric(14, 22),
			CornerRadius:   18,
			Background:     pal(cx, "fab"),
			ShadowColor:    core.RGBA(0x000000, 0.18),
			ShadowRadius:   12,
			ShadowOffset:   core.Point{X: 0, Y: 4},
		},
		Children: []core.Node{
			// 只有文字，不要前面的「+」。
			core.Text{
				Content: "添加服务",
				Style: core.Style{
					FontSize:   16,
					FontWeight: core.FontWeightSemibold,
					Color:      cx.Palette().Accent,
				},
			},
		},
	}
}
