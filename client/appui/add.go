package appui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// addPage 是「添加服务」页，edit 非空时改为编辑那条服务。
func addPage(cx *core.Scope, nav *base.Nav[Route], st *State, edit *Service, back func(), depth func() int) core.Screen {
	kind := core.NewSignal(cx, KindClient)
	name := core.NewSignal(cx, "")
	address := core.NewSignal(cx, "")
	key := core.NewSignal(cx, "")
	bind := core.NewSignal(cx, "127.0.0.1")
	port := core.NewSignal(cx, "")
	tls := core.NewSignal(cx, true)
	autoStart := core.NewSignal(cx, false)
	busy := core.NewSignal(cx, false)
	errMsg := core.NewSignal(cx, "")

	editing := edit != nil
	if editing {
		kind.Set(edit.Kind)
		name.Set(edit.Name)
		address.Set(edit.Address)
		key.Set(edit.Key)
		if edit.Bind != "" {
			bind.Set(edit.Bind)
		}
		port.Set(edit.Port)
		tls.Set(edit.Tls)
		autoStart.Set(edit.AutoStart)
	}

	title := "添加服务"
	if editing {
		title = "编辑服务"
	}

	submit := func() {
		if busy.Get() {
			return
		}
		f := Form{
			Kind:      kind.Get(),
			Name:      strings.TrimSpace(name.Get()),
			Address:   strings.TrimSpace(address.Get()),
			Key:       strings.TrimSpace(key.Get()),
			Bind:      strings.TrimSpace(bind.Get()),
			Port:      strings.TrimSpace(port.Get()),
			Tls:       tls.Get(),
			AutoStart: autoStart.Get(),
		}
		if err := f.Validate(); err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		busy.Set(true)
		st.post(cx,
			func() error {
				if editing {
					return f.Update()
				}
				return f.Create()
			},
			func(err error) {
				busy.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				st.reload(cx)
				nav.Pop(1)
				if editing {
					st.notify(cx, "已保存修改")
				} else {
					st.notify(cx, "已添加服务")
				}
			},
		)
	}

	return ui.NavPage(cx, base.NavPage{
		Title:  title,
		TestID: "page-add",
		Style:  core.Style{FlexGrow: 1, Background: cx.Palette().Background},
		// 实色标题栏：透明头会让上滑的内容和标题文字叠在一起。
		HeaderStyle: core.Style{Background: cx.Palette().Background},
		Children: []core.Node{
			ui.ScrollView{
				Style:        core.Style{FlexGrow: 1},
				ContentStyle: core.Style{Padding: core.Edges{Top: 16, Right: 16, Bottom: 24, Left: 16}, Gap: 16},
				Children: []core.Node{
					kindSection(cx, kind, editing),
					basicSection(cx, name, address, key, tls, kind, editing),
					core.Show{
						When: func() bool { return kind.Get().NeedsListen() },
						Then: func(cx *core.Scope) core.Node { return listenSection(cx, bind, port) },
					},
					runSection(cx, autoStart),
					core.Show{
						When: func() bool { return errMsg.Get() != "" },
						Then: func(cx *core.Scope) core.Node {
							return core.Text{
								ContentFunc: func() string { return errMsg.Get() },
								Style:       core.Style{FontSize: 14, Color: cx.Palette().Danger},
							}
						},
					},
					submitButton(cx, submit, busy, editing),
				},
			},
		},
	}, pageHeader(title, back, depth, nil))
}

// sectionTitle 是卡片上方的小标题。
func sectionTitle(cx *core.Scope, text string) core.Node {
	return core.Text{
		Content: text,
		Style:   core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold, Color: cx.Palette().Text},
	}
}

// card 是包住一组内容的白色圆角卡片。
func card(cx *core.Scope, children ...core.Node) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Background:   cx.Palette().Surface,
				CornerRadius: 18,
				Padding:      core.All(16),
				Gap:          14,
			}
		},
		Children: children,
	}
}

// fieldLabel 是输入框上方的标签，带星号表示必填。
func fieldLabel(cx *core.Scope, text string, required bool) core.Node {
	if required {
		text += " *"
	}
	return core.Text{
		Content: text,
		Style:   core.Style{FontSize: 14, Color: cx.Palette().TextMuted},
	}
}

// kindSection 是「服务类型」卡片：三选一，下面一行随选中项变化的说明。
// locked 为 true 时（编辑已有服务）不可切换类型：Update 按 key 索引且没有 type 字段，
// 切换后保存只会报「key not found」。
func kindSection(cx *core.Scope, kind *core.Signal[Kind], locked bool) core.Node {
	return card(cx,
		core.View{
			Style: core.Style{Gap: 4},
			Children: []core.Node{
				sectionTitle(cx, "服务类型"),
				core.Text{
					ContentFunc: func() string {
						if locked {
							return "服务类型创建后不可修改，需更换请删除后重新添加"
						}
						return kind.Get().Hint()
					},
					Style: core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
				},
			},
		},
		core.View{
			Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 10},
			Children: []core.Node{
				kindChip(cx, kind, KindClient, lucide.Network(), locked),
				kindChip(cx, kind, KindTunnel, lucide.Globe(), locked),
				kindChip(cx, kind, KindP2P, lucide.ArrowLeftRight(), locked),
			},
		},
	)
}

// kindChip 是一个类型选项，选中时浅蓝底。locked 时只展示、不响应点击。
func kindChip(cx *core.Scope, kind *core.Signal[Kind], k Kind, icon *core.SVG, locked bool) core.Node {
	chip := core.View{
		StyleFunc: func() core.Style {
			selected := kind.Get() == k
			bg := pal(cx, "chip")
			border := pal(cx, "chipBorder")
			if selected {
				bg = pal(cx, "chipSelected")
				border = cx.Palette().Accent
			}
			return core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          8,
				Padding:      core.Symmetric(10, 16),
				CornerRadius: 12,
				Background:   bg,
				BorderWidth:  1,
				BorderColor:  border,
			}
		},
		Children: []core.Node{
			core.Icon{
				SVG:   icon,
				Label: "",
				StyleFunc: func() core.Style {
					return core.Style{FontSize: 18, Color: cx.Palette().Text}
				},
			},
			core.Text{
				Content: k.Label(),
				Style:   core.Style{FontSize: 15, Color: cx.Palette().Text},
			},
		},
	}
	if !locked {
		chip.OnPress = func(core.PressEvent) { kind.Set(k) }
	}
	return chip
}

// inputBox 是带描边的输入框。
func inputBox(cx *core.Scope, in core.Input) core.Node {
	in.Style = core.Style{
		Height:       core.Pt(48),
		CornerRadius: 10,
		BorderWidth:  1,
		Padding:      core.Symmetric(0, 14),
	}
	in.StyleFunc = func() core.Style {
		return core.Style{
			Background:  pal(cx, "field"),
			BorderColor: pal(cx, "fieldBorder"),
			FontSize:    16,
			Color:       cx.Palette().Text,
		}
	}
	return ui.Input(in)
}

// basicSection 是「基本信息」卡片：备注名称、管理端地址、密钥、使用 TLS。
func basicSection(cx *core.Scope, name, address, key *core.Signal[string], tls *core.Signal[bool], kind *core.Signal[Kind], editing bool) core.Node {
	return card(cx,
		sectionTitle(cx, "基本信息"),
		core.View{
			Style: core.Style{Gap: 8},
			Children: []core.Node{
				fieldLabel(cx, "备注名称", false),
				inputBox(cx, core.Input{
					Value:       name.Get,
					OnChange:    name.Set,
					Placeholder: "备注名称",
					Label:       "备注名称",
				}),
			},
		},
		core.View{
			Style: core.Style{Gap: 8},
			Children: []core.Node{
				fieldLabel(cx, "管理端地址", true),
				inputBox(cx, core.Input{
					Value:          address.Get,
					OnChange:       address.Set,
					Placeholder:    "管理端地址",
					Label:          "管理端地址",
					AutoCapitalize: core.AutoCapitalizeNone,
					NoAutoCorrect:  true,
				}),
				core.Text{
					Content: "填域名或 IP，不要带路径；带 https:// 会自动识别协议",
					Style:   core.Style{FontSize: 12, Color: cx.Palette().TextMuted},
				},
			},
		},
		core.View{
			Style: core.Style{Gap: 8},
			Children: []core.Node{
				fieldLabel(cx, "密钥", true),
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
					Children: []core.Node{
						core.View{
							Style:    core.Style{FlexGrow: 1},
							Children: []core.Node{keyInput(cx, key, editing)},
						},
						// 从剪贴板粘贴。编辑时隐藏：key 是服务的唯一标识，
						// 改了它 Update 会按新 key 找不到旧记录而保存失败。
						// 不用 ui.IconButton：它在 Row 里不绘制（拿不到确定高度），
						// 和标题栏的图标按钮一样用 ui.Press 自己包一层。
						core.Show{
							When: func() bool { return !editing },
							Then: func(cx *core.Scope) core.Node {
								return iconButton(cx, lucide.ClipboardPaste(), "从剪贴板粘贴密钥", func() {
									cx.ReadClipboard(func(text string) {
										if t := strings.TrimSpace(text); t != "" {
											key.Set(t)
										}
									})
								})
							},
						},
					},
				},
				core.Text{
					ContentFunc: func() string {
						if kind.Get() == KindClient {
							return "访问者需要持有同一个 key 才能连上这个隧道"
						}
						return "不同类型的服务不能共用同一个 key"
					},
					Style: core.Style{FontSize: 12, Color: cx.Palette().TextMuted},
				},
			},
		},
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
			Children: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, Gap: 4},
					Children: []core.Node{
						core.Text{
							Content: "使用 TLS",
							Style:   core.Style{FontSize: 16, Color: cx.Palette().Text},
						},
						core.Text{
							Content: "开启走 https / wss，关闭走 http / ws",
							Style:   core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
						},
					},
				},
				ui.Switch{
					Label:    "使用 TLS",
					Checked:  tls.Get,
					OnChange: tls.Set,
				},
			},
		},
	)
}

// keyInput 是密钥输入框。编辑时只读：key 是服务的唯一标识，
// 存储与运行状态都按它索引，改了会导致保存失败或服务错位。
func keyInput(cx *core.Scope, key *core.Signal[string], readonly bool) core.Node {
	return inputBox(cx, core.Input{
		Value:          key.Get,
		OnChange:       key.Set,
		Placeholder:    "密钥",
		Label:          "密钥",
		Readonly:       readonly,
		TestID:         "input-key",
		AutoCapitalize: core.AutoCapitalizeNone,
		NoAutoCorrect:  true,
	})
}

// listenSection 是「本地监听」卡片：监听地址与监听端口。
func listenSection(cx *core.Scope, bind, port *core.Signal[string]) core.Node {
	return card(cx,
		core.View{
			Style: core.Style{Gap: 4},
			Children: []core.Node{
				sectionTitle(cx, "本地监听"),
				core.Text{
					Content: "访问者连接成功后，流量会转发到这里的端口",
					Style:   core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
				},
			},
		},
		core.View{
			Style: core.Style{Gap: 8},
			Children: []core.Node{
				fieldLabel(cx, "监听地址", false),
				inputBox(cx, core.Input{
					Value:          bind.Get,
					OnChange:       bind.Set,
					Placeholder:    "127.0.0.1",
					Label:          "监听地址",
					AutoCapitalize: core.AutoCapitalizeNone,
					NoAutoCorrect:  true,
				}),
				core.Text{
					Content: "只对访问者暴露本机服务时用 127.0.0.1；需要暴露给局域网时填 0.0.0.0",
					Style:   core.Style{FontSize: 12, Color: cx.Palette().TextMuted},
				},
			},
		},
		core.View{
			Style: core.Style{Gap: 8},
			Children: []core.Node{
				fieldLabel(cx, "监听端口", true),
				inputBox(cx, core.Input{
					Value:        port.Get,
					OnChange:     port.Set,
					Placeholder:  "监听端口",
					Label:        "监听端口",
					KeyboardType: core.KeyboardNumber,
				}),
			},
		},
	)
}

// runSection 是「运行方式」卡片：App 启动后自动运行。
func runSection(cx *core.Scope, autoStart *core.Signal[bool]) core.Node {
	return card(cx,
		sectionTitle(cx, "运行方式"),
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12},
			Children: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, Gap: 4},
					Children: []core.Node{
						core.Text{
							Content: "App 启动后自动运行",
							Style:   core.Style{FontSize: 16, Color: cx.Palette().Text},
						},
						core.Text{
							Content: "需要同时打开「设置 → 启动后自启服务」",
							Style:   core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
						},
					},
				},
				ui.Switch{
					Label:    "App 启动后自动运行",
					Checked:  autoStart.Get,
					OnChange: autoStart.Set,
				},
			},
		},
	)
}

// submitButton 是底部的「添加」或「保存」按钮。
func submitButton(cx *core.Scope, submit func(), busy *core.Signal[bool], editing bool) core.Node {
	text := "添加"
	if editing {
		text = "保存"
	}
	return ui.Button{
		Text:      text,
		Icon:      lucide.Check,
		Label:     text,
		Size:      ui.SizeLarge,
		Busy:      busy.Get,
		OnPress:   submit,
		Style:     core.Style{Width: core.Pct(100), Height: core.Pt(52), CornerRadius: 26},
		TextStyle: core.Style{FontSize: 17, FontWeight: core.FontWeightSemibold},
	}
}

// iconButton 是一个 40×40 的图标按钮：显式宽高的 core.Icon 才有确定尺寸可画。
func iconButton(cx *core.Scope, svg *core.SVG, label string, onPress func()) core.Node {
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
			Background:     pal(cx, "chip"),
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
