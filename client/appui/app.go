// Package appui 是 GOSTC 客户端的界面与后端桥接，安卓与 Windows 两端共用。
//
// 后端复用 client 模块已有的服务层（webui/backend/service）与 internal/service，
// 界面用 NSGo 绘制。这里不启动 gin HTTP 服务，也不引入 bootstrap：
// 界面直接调用服务层，省掉 HTTP 往返和 web 静态资源（dist.zip），产物更小。
package appui

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Route 是导航栈里的页面。
type Route struct {
	// Page 是页面种类。
	Page string
	// Edit 非空时，「添加服务」页改为编辑这条服务。
	Edit *Service
}

// 页面种类。
const (
	pageHome    = "home"
	pageAdd     = "add"
	pageLogs    = "logs"
	pageSetting = "setting"
)

// Hooks 是两端各自不同的部分：数据目录、控件适配、运行方式里的平台开关。
// 其余界面与后端两端完全一致。
type Hooks struct {
	// DataDir 返回数据目录，配置与日志都落在那里；nil 时用平台给的目录。
	DataDir func(cx *core.Scope) string
	// Touch 让控件按触屏尺寸适配，桌面端关掉。
	Touch bool
	// RunRow 是「设置 → 运行方式」里平台专属的一行开关，nil 表示没有。
	// 安卓是后台保活，Windows 是开机自启。update 用来改共享设置并落盘。
	RunRow func(st *State, update func(func(Settings) Settings)) (title, detail string, checked func() bool, onChange func(bool))
	// StatusNote 是主页状态卡片第二行末尾的说明，nil 表示只显示版本。
	StatusNote func(st *State) string
	// OnChange 在服务或设置变化后调用，平台可据此挂上或摘掉后台保活。
	OnChange func(cx *core.Scope, st *State)
	// Screenshot 是平台自己的截图回调，nil 表示不支持。
	// 安卓上没有控制台看日志，它用来把出错时的界面存到相册，方便用户直接把图发过来。
	Screenshot func(cx *core.Scope, onDone func(ok bool, err error))
}

// State 是跨页面共享的状态，挂在根作用域上。
type State struct {
	// services 是当前的全部服务，列表与状态卡片都读它。
	services *core.Signal[[]Service]
	// settings 是设置页的开关。
	settings *core.Signal[Settings]
	// toaster 弹出操作结果与错误。
	toaster *ui.Toaster
	// booting 在后端初始化期间为 true，界面此时显示加载态。
	booting *core.Signal[bool]
	// frames 是页面已经提交的帧数，用来看引擎是不是真的画出了东西。
	frames *core.Signal[int]
	// confirm 是当前确认框的内容，nil 表示没有。用声明式 Dialog 显示，
	// 不走系统原生框，避免 Android 主题给取消按钮画黑边。
	confirm *core.Signal[*confirmRequest]
	// hooks 是平台差异。
	hooks Hooks
}

// Services 返回当前的全部服务。
func (st *State) Services() []Service { return st.services.Get() }

// Settings 返回当前的设置。
func (st *State) Settings() Settings { return st.settings.Get() }

// Root 是应用的根视图。
//
// 外层包一层 recover：界面代码一旦 panic，框架会把应用留在白屏状态，
// 什么线索都不留。这里把原因直接画到屏幕上，方便定位。
func Root(cx *core.Scope, hooks Hooks) (node core.Node) {
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("%v", r)
			Log("panic in Root: " + msg)
			node = fatalScreen(cx, msg)
		}
	}()
	return root(cx, hooks)
}

// ReportFatal 记录一段启动期的崩溃信息并记日志，供平台入口在 recover 里调用。
// 安卓没有控制台可看，所以日志会进到「日志」页，同时也会打到标准错误。
func ReportFatal(msg string) {
	Log(msg)
	println(msg)
}

// FatalNode 导出一个把崩溃原因画在屏幕上的兜底节点，供平台入口的 recover 使用。
func FatalNode(cx *core.Scope, msg string) core.Node {
	return fatalScreen(cx, msg)
}

// fatalScreen 把启动阶段的崩溃原因画出来，代替一片白。
func fatalScreen(cx *core.Scope, msg string) core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, Padding: core.All(24), Gap: 12, Background: cx.Palette().Background},
		Children: []core.Node{
			core.Text{
				Content: "启动失败",
				Style:   core.Style{FontSize: 20, FontWeight: core.FontWeightBold, Color: cx.Palette().Danger},
			},
			core.Text{
				Content: msg,
				Style:   core.Style{FontSize: 13, Color: cx.Palette().Text},
			},
			core.Text{
				Content: "请把这段文字连同日志一起反馈。",
				Style:   core.Style{FontSize: 12, Color: cx.Palette().TextMuted},
			},
		},
	}
}

func root(cx *core.Scope, hooks Hooks) core.Node {
	// 控件按平台适配：手机用触屏尺寸与系统外观，桌面用鼠标尺寸。
	adapt := ui.Adapt{System: ui.SystemOn}
	if hooks.Touch {
		adapt.Touch = ui.TouchOn
		adapt.Compact = ui.CompactOn
	}
	ui.SetAdapt(cx, adapt)
	cx.SetTheme(theme())

	// 数据目录：默认由平台给出，平台也可以自己指定。
	basePath := cx.DataDir()
	if hooks.DataDir != nil {
		basePath = hooks.DataDir(cx)
	}
	settings := LoadSettingsFrom(basePath)
	// 先记下数据目录：后端初始化完成之前，设置页也要能保存。
	SetDataDir(basePath)

	st := &State{
		// 服务列表是切片，不满足 comparable，用 NewSignalFunc 给出相等判断：
		// 长度相同且逐项相等才算没变，避免每次读取都重建界面。
		services: core.NewSignalFunc(cx, nil, func(a, b []Service) bool {
			if len(a) != len(b) {
				return false
			}
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		}),
		settings: core.NewSignal(cx, settings),
		toaster:  ui.NewToaster(cx),
		hooks:    hooks,
		// booting 期间界面显示加载态：后端初始化会阻塞，不能挡住首帧。
		booting: core.NewSignal(cx, true),
		// frames 是页面已经提交的帧数，用来看引擎是不是真的画出了东西。
		frames: core.NewSignal(cx, 0),
		// confirm 用声明式 Dialog 显示确认框，nil 表示没有。
		confirm: core.NewSignal[*confirmRequest](cx, nil),
	}

	nav := base.NewNav(cx, Route{Page: pageHome})

	// 首帧渲染出来之后，再隔几秒检查一次「界面到底画了没有」。
	// 如果引擎还活着但一直没画出任何东西，很可能是安卓上的表面/尺寸出了问题，
	// 这时自动截一张图存进相册并不显示提示，方便用户直接反馈。
	if hooks.Screenshot != nil {
		cx.AfterFunc(6*time.Second, func() {
			if st.frames.Get() > 0 {
				return
			}
			hooks.Screenshot(cx, func(ok bool, err error) {
				Log("启动 6 秒仍无画面，已尝试截图存相册")
			})
		})
	}

	// 后端初始化放后台跑：restore 会逐个启动自启的服务，每个阻塞约两秒，
	// 同步做的话首帧渲染不出来，界面就是一片白。
	go func() {
		// 后端里任何 panic 都不能静默吞掉：goroutine 里 panic 会直接杀掉进程。
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("后端初始化崩溃：%v", r)
				}
			}()
			err = InitBackend(basePath, LoadSettingsFrom(basePath).AutoStart)
		}()
		cx.Post(func() {
			if err != nil {
				Log("init backend fail: " + err.Error())
				st.notifyError(cx, "后端初始化失败："+err.Error())
			}
			// 启动时按当前保存的级别恢复日志过滤：用户可能在初始化期间改过，
			// 不能用启动时的旧快照覆盖掉。
			SetLogLevelQuiet(st.settings.Get().LogLevel)
			st.booting.Set(false)
			st.reload(cx)
		})
	}()

	return core.View{
		Style: core.Style{FlexGrow: 1, Background: cx.Palette().Background},
		// 每完成一次布局就记一帧，供启动期的看门狗判断界面有没有真的画出来。
		OnLayout: func(core.Bounds) { st.frames.Set(st.frames.GetUntracked() + 1) },
		Children: []core.Node{
			nav.Stack(
				core.Style{FlexGrow: 1},
				func(pc *core.Scope, r Route, depth func() int) base.NavPage {
					return pageFor(pc, nav, st, r, depth)
				},
			),
			// 提示条盖在内容之上。
			ui.Toasts{Toaster: st.toaster},
			// 确认框盖在最上层。声明式自绘，避免系统框的取消按钮黑边。
			confirmDialog(cx, st),
		},
	}
}

// pageFor 按路由挑页面。depth 大于 0 的页面要自己给出返回按钮：
// 手机上系统头自带返回，桌面端没有。
func pageFor(cx *core.Scope, nav *base.Nav[Route], st *State, r Route, depth func() int) (page base.NavPage) {
	// 页面是在引擎的挂载回调里构造的，不在 Root 的调用栈上：这里 panic 会被
	// 引擎捕获并把整个表面销毁，设备上就是白屏。兜一层，把原因画成页面。
	defer func() {
		if p := recover(); p != nil {
			msg := fmt.Sprintf("页面渲染失败（%s）：%v", r.Page, p)
			Log(msg)
			println(msg)
			page = base.NavPage{
				Title: "页面出错",
				Style: core.Style{FlexGrow: 1, Background: cx.Palette().Background},
				Children: []core.Node{
					core.View{
						Style:    core.Style{FlexGrow: 1, Padding: core.All(24), Gap: 12},
						Children: []core.Node{fatalScreen(cx, msg)},
					},
				},
			}
		}
	}()
	back := func() { nav.Pop(1) }
	switch r.Page {
	case pageAdd:
		return addPage(cx, nav, st, r.Edit, back, depth)
	case pageLogs:
		return logsPage(cx, nav, st, back, depth)
	case pageSetting:
		return settingPage(cx, nav, st, back, depth)
	default:
		return homePage(cx, nav, st)
	}
}

// reload 重新读取服务列表，并通知平台（保活跟着运行中的服务数变）。
func (st *State) reload(cx *core.Scope) {
	st.services.Set(List())
	st.changed(cx)
}

// changed 把当前状态告诉平台。
func (st *State) changed(cx *core.Scope) {
	if st.hooks.OnChange != nil {
		st.hooks.OnChange(cx, st)
	}
}

// post 在后台跑一段会阻塞的活儿，结束后回到引擎协程更新界面。
// 后端的启动会阻塞约两秒并发起网络连接，绝不能挡住事件循环。
//
// work 里 panic 不能让进程直接死掉（安卓上就是闪退），这里兜住并把错误交给界面。
func (st *State) post(cx *core.Scope, work func() error, done func(error)) {
	go func() {
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("操作崩溃：%v", r)
					Log(fmt.Sprintf("panic in post: %v", r))
				}
			}()
			err = work()
		}()
		cx.Post(func() { done(err) })
	}()
}

// toastDuration 是提示停留时长。默认 5 秒偏长，3 秒足够看清又不会挡着界面。
const toastDuration = 3 * time.Second

// notify 弹一条提示。
func (st *State) notify(cx *core.Scope, msg string) {
	st.toaster.Show(ui.ToastContent{Title: msg, Duration: toastDuration})
}

// notifyError 弹一条错误提示。
func (st *State) notifyError(cx *core.Scope, msg string) {
	st.toaster.Show(ui.ToastContent{Title: msg, Type: ui.ToastError, Duration: toastDuration})
}
