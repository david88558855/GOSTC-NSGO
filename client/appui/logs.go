package appui

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// logsPage 是日志页：按关键字过滤、只看异常、下载、复制、清空。
func logsPage(cx *core.Scope, nav *base.Nav[Route], st *State, back func(), depth func() int) core.Screen {
	// 日志是切片，不满足 comparable，用 NewSignalFunc 给出相等判断。
	items := core.NewSignalFunc(cx, Logs(), func(a, b []LogItem) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	})
	keyword := core.NewSignal(cx, "")
	onlyError := core.NewSignal(cx, false)

	// 过滤后的日志：时间、类型、消息任一命中关键字即可。
	filtered := func() []LogItem {
		kw := strings.ToLower(strings.TrimSpace(keyword.Get()))
		only := onlyError.Get()
		var result []LogItem
		for _, it := range items.Get() {
			if only && !isErrorLog(it) {
				continue
			}
			if kw != "" {
				hit := strings.Contains(strings.ToLower(it.Message), kw) ||
					strings.Contains(strings.ToLower(it.Type), kw) ||
					strings.Contains(strings.ToLower(it.Time), kw)
				if !hit {
					continue
				}
			}
			result = append(result, it)
		}
		return result
	}

	// plain 把当前过滤结果拼成纯文本，供复制与下载。
	plain := func() string {
		var b strings.Builder
		for _, it := range filtered() {
			fmt.Fprintf(&b, "%s [%s] %s\n", it.Time, it.Type, it.Message)
		}
		return b.String()
	}

	refresh := func() { items.Set(Logs()) }

	// 打开日志页时每秒刷新一次：否则日志页只是进入那一刻的快照，
	// 后台新增的日志看不到。定时器挂在页面作用域上，离开页面随之停止。
	var stopTick func() bool
	var tick func()
	tick = func() {
		items.Set(Logs())
		stopTick = cx.AfterFunc(time.Second, tick)
	}
	stopTick = cx.AfterFunc(time.Second, tick)
	cx.Cleanup(func() {
		if stopTick != nil {
			stopTick()
		}
	})

	return ui.NavPage(cx, base.NavPage{
		Title:  "日志",
		TestID: "page-logs",
		Style:  core.Style{FlexGrow: 1, Background: cx.Palette().Background},
		// 实色标题栏：透明头会让上滑的内容和标题文字叠在一起。
		HeaderStyle: core.Style{Background: cx.Palette().Background},
		Children: []core.Node{
			core.View{
				// 这一层不是 ScrollView，不会被导航栏自动内缩：安卓上是透明的系统
				// 标题栏盖在内容上，过滤栏要自己让开 ui.NavInset（状态栏 + 标题栏），
				// 否则会顶进状态栏里。桌面端 NavInset 为 0。
				StyleFunc: func() core.Style {
					return core.Style{
						FlexGrow: 1,
						Padding: core.Edges{
							Top:    ui.NavInset(cx) + 16,
							Right:  16,
							Bottom: 16,
							Left:   16,
						},
						Gap: 12,
					}
				},
				Children: []core.Node{
					// 过滤栏：搜索框 + 只看异常。
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
						Children: []core.Node{
							core.View{
								Style:    core.Style{FlexGrow: 1},
								Children: []core.Node{searchBox(cx, keyword)},
							},
							ui.Button{
								Text:      "只看异常",
								Variant:   ui.ButtonOutline,
								Size:      ui.SizeLarge,
								OnPress:   func() { onlyError.Set(!onlyError.Get()) },
								Style:     core.Style{Height: core.Pt(48), CornerRadius: 10},
								TextStyle: core.Style{Color: cx.Palette().Text},
							},
						},
					},
					core.Text{
						ContentFunc: func() string { return fmt.Sprintf("显示 %d 条", len(filtered())) },
						Style:       core.Style{FontSize: 13, Color: cx.Palette().TextMuted},
					},
					logArea(cx, filtered),
				},
			},
		},
	}, pageHeader("日志", back, depth, []core.Node{
		// 右上角：下载、复制、清空。
		headerButton(cx, lucide.Download(), "下载日志", func() { downloadLogs(cx, plain()) }),
		headerButton(cx, lucide.Copy(), "复制日志", func() {
			cx.SetClipboard(plain())
			st.notify(cx, "日志已复制")
		}),
		headerButton(cx, lucide.Trash(), "清空日志", func() {
			ClearLogs()
			refresh()
			st.notify(cx, "日志已清空")
		}),
	}))
}

// isErrorLog 判断一行日志是否算异常。
func isErrorLog(it LogItem) bool {
	t := strings.ToLower(it.Type + " " + it.Message)
	for _, kw := range []string{"error", "err", "fail", "异常", "错误", "失败", "断开"} {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

// searchBox 是日志页的搜索框。
func searchBox(cx *core.Scope, keyword *core.Signal[string]) core.Node {
	return ui.Input(core.Input{
		Value:       keyword.Get,
		OnChange:    keyword.Set,
		Placeholder: "按关键字过滤（域名、类型、时间）",
		Label:       "按关键字过滤日志",
		Style: core.Style{
			Height:       core.Pt(48),
			CornerRadius: 10,
			BorderWidth:  1,
			Padding:      core.Symmetric(0, 14),
		},
		StyleFunc: func() core.Style {
			return core.Style{
				Background:  pal(cx, "field"),
				BorderColor: pal(cx, "fieldBorder"),
				FontSize:    16,
				Color:       cx.Palette().Text,
			}
		},
	})
}

// logArea 是深色的日志区。
func logArea(cx *core.Scope, rows func() []LogItem) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				FlexGrow:     1,
				Background:   pal(cx, "logBg"),
				CornerRadius: 12,
				Overflow:     core.Hidden,
			}
		},
		Children: []core.Node{
			ui.ScrollView{
				Style:        core.Style{FlexGrow: 1},
				ContentStyle: core.Style{Padding: core.All(12), Gap: 4},
				Children: []core.Node{
					core.Each(
						rows,
						func(it LogItem) string { return it.Time + "|" + it.Type + "|" + it.Message },
						func(rc *core.Scope, item func() LogItem, _ func() int) core.Node {
							return logRow(rc, item)
						},
					),
				},
			},
		},
	}
}

// logRow 是一行日志：时间、类型标签、消息。
func logRow(cx *core.Scope, item func() LogItem) core.Node {
	return core.Text{
		SpansFunc: func() []core.Span {
			it := item()
			return []core.Span{
				{Content: it.Time + " ", Style: core.Style{Color: pal(cx, "logTime")}},
				{Content: "[" + it.Type + "] ", Style: core.Style{Color: pal(cx, "logTag")}},
				{Content: it.Message, Style: core.Style{Color: pal(cx, "logText")}},
			}
		},
		Style: core.Style{FontSize: 13, FontFamily: "monospace"},
	}
}

// downloadLogs 把日志存成文件。桌面端弹保存对话框，安卓端写到下载目录。
func downloadLogs(cx *core.Scope, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	cx.SaveFile(core.SaveOptions{
		Name: "gostc-logs.txt",
		MIME: "text/plain",
		Data: []byte(text),
	}, func(saved bool, _ string, err error) {
		if err != nil || !saved {
			return
		}
	})
}
