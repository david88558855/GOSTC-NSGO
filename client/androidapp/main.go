// Command gostc 是 GOSTC 的安卓客户端。
//
// 界面与后端桥接都在 gostc-sub/appui 里，这里只补安卓特有的部分：
// 后台保活（前台服务 + WAKE_LOCK）与触屏适配。
package main

import (
	// androidio 必须排在所有包的 import 之前：它的 init 把 Go 层的 os.Stdout
	// 改指 stderr，防止包初始化期间的任何打印写进 Java 读取的协议管道（fd 1）。
	// Go 按 import 的声明顺序初始化包，所以这里挪到最前。
	_ "gostc-sub/pkg/androidio"

	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/mobile"

	"gostc-sub/appui"
)

// keepAlive 是后台保活的句柄：安卓的前台服务与 WAKE_LOCK。
// 有服务运行时挂上，全部停止时摘掉。
var keepAlive *mobile.DataSync

// Root 是应用的根视图。
//
// 外层兜一层 recover：安卓上没有控制台看堆栈，界面代码一旦在首帧 panic，
// 用户看到的只是一片白。这里把原因和调用栈直接画到屏幕上。
func Root(cx *core.Scope) (node core.Node) {
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("界面崩溃：%v\n%s", r, debug.Stack())
			appui.ReportFatal(msg)
			// 只记录不返回兜底节点，引擎会拿到一个 nil 节点，表面直接销毁，
			// 用户看到的是白屏；这里把原因画到屏幕上。
			node = appui.FatalNode(cx, msg)
		}
	}()
	return appui.Root(cx, appui.Hooks{
		// 手机上按触屏尺寸与系统外观适配控件。
		Touch: true,
		// 「设置 → 运行方式」里安卓专属的一行：后台保活。
		RunRow: func(st *appui.State, update func(func(appui.Settings) appui.Settings)) (string, string, func() bool, func(bool)) {
			return "后台保活",
				"有服务运行时挂上 Android 前台服务与 WAKE_LOCK，避免退到后台后连接被系统切断",
				func() bool { return st.Settings().KeepAlive },
				func(on bool) {
					update(func(s appui.Settings) appui.Settings { s.KeepAlive = on; return s })
				}
		},
		// 主页状态卡片里跟版本号后面的说明。
		StatusNote: func(st *appui.State) string {
			if st.Settings().KeepAlive {
				return "后台保活"
			}
			return "后台保活关"
		},
		// 服务或设置一变，就按运行中的服务数挂上或摘掉前台服务。
		OnChange: func(cx *core.Scope, st *appui.State) {
			syncKeepAlive(st)
		},
		// 启动 6 秒还没画出过一帧时，截一张图存进数据目录，方便把白屏现场带回来。
		Screenshot: func(cx *core.Scope, onDone func(ok bool, err error)) {
			cx.Capture(nil, func(png []byte, err error) {
				if err != nil {
					onDone(false, err)
					return
				}
				path := filepath.Join(cx.DataDir(), "startup-blank.png")
				if werr := os.WriteFile(path, png, 0o644); werr != nil {
					onDone(false, werr)
					return
				}
				onDone(true, nil)
			})
		},
	})
}

// syncKeepAlive 按当前设置与运行中的服务数挂上或摘掉前台服务。
func syncKeepAlive(st *appui.State) {
	should := st.Settings().KeepAlive && appui.RunningCount(st.Services()) > 0
	if should && keepAlive == nil {
		handle, err := mobile.StartDataSync(mobile.DataSyncOptions{
			Notification: mobile.DataSyncNotification{
				Title: "GOSTC",
				Body:  "内网穿透服务运行中",
			},
			WakeLock: true,
		})
		if err == nil {
			keepAlive = handle
		}
		return
	}
	if !should && keepAlive != nil {
		keepAlive.Stop()
		keepAlive = nil
	}
}

func main() {
	nsgo.Run(Root)
}
