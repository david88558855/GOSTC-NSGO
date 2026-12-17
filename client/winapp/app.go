// Command gostc-gui 是 GOSTC 的 Windows 桌面客户端。
//
// 界面与后端桥接都在 gostc-sub/appui 里，和安卓端共用同一套：
// 服务列表、添加/编辑服务、日志、设置。这里只补桌面特有的部分——
// 托盘常驻、开机自启，以及窗口关闭时收进托盘而不是退出。
package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"gostc-sub/appui"
)

//go:embed assets/tray.png
var trayIcon []byte

// App 是应用的入口函数：它自己开窗口和托盘图标。
func App(app *core.Scope) {
	// 托盘应用：窗口关了进程也不退，只有显式退出才结束。
	desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)
	desktop.SetTitle(app, "GOSTC "+appui.Version())

	// 开机自启的状态由系统管：读一次，改完再读回来。
	// SetLaunchAtLogin 不回传结果，所以开关的真实状态要向系统查询，
	// 否则界面上会停在一个假的值上。
	launchAtLogin := core.NewSignal(app, false)
	refreshLaunchAtLogin := func() {
		desktop.LaunchAtLogin(app, func(on bool) { launchAtLogin.Set(on) })
	}
	refreshLaunchAtLogin()
	// Windows 的「启动」应用页或组策略可能拦下注册，所以改完要回读。
	setLaunchAtLogin := func(on bool) {
		desktop.SetLaunchAtLogin(app, on)
		refreshLaunchAtLogin()
	}

	nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
		return appui.Root(cx, appui.Hooks{
			// 桌面按鼠标尺寸，不按触屏。
			Touch: false,
			// 数据放在程序目录的 data 下，和原来的 Windows 客户端一致。
			DataDir: func(*core.Scope) string { return dataDir() },
			// 「设置 → 运行方式」里 Windows 专属的一行：开机自启。
			RunRow: func(_ *appui.State, _ func(func(appui.Settings) appui.Settings)) (string, string, func() bool, func(bool)) {
				return "开机自启",
					"登录 Windows 后自动启动，并留在托盘里",
					launchAtLogin.Get,
					setLaunchAtLogin
			},
			// 主页状态卡片里跟版本号后面的说明。
			StatusNote: func(st *appui.State) string {
				if appui.RunningCount(st.Services()) > 0 {
					return "托盘常驻"
				}
				return "托盘常驻 · 无服务运行"
			},
		})
	})

	// 点窗口的关闭按钮只是收进托盘，进程继续在托盘里运行。
	if win := desktop.MainWindow(app); win != nil {
		win.OnClosing(app, func(c *desktop.WindowClosing) {
			c.Cancel()
			win.Hide()
		})
	}

	desktop.NewTray(app, desktop.TrayOptions{
		Icon:    trayIcon,
		Tooltip: "GOSTC " + appui.Version(),
		// 左键：显示窗口。
		OnClick: func() { showWindow(app) },
		// 右键：菜单。
		Menu: func() []desktop.MenuItem {
			return []desktop.MenuItem{
				{
					Label:    "显示主窗口",
					OnSelect: func() { showWindow(app) },
				},
				{
					Label:     "开机自启",
					Checkable: true,
					Checked:   launchAtLogin.Get(),
					OnSelect:  func() { setLaunchAtLogin(!launchAtLogin.Get()) },
				},
				{Separator: true},
				{
					Label:    "退出",
					OnSelect: func() { app.Quit() },
				},
			}
		},
	})
}

// showWindow 把主窗口拿到前台。
func showWindow(app *core.Scope) {
	win := desktop.MainWindow(app)
	if win == nil {
		return
	}
	win.Show()
	win.Focus()
}

// dataDir 是数据目录：程序所在目录的 data，和原来的 Windows 客户端一致，
// 升级后旧的配置与日志仍在原处。
//
// 装在 Program Files 这类没有写权限的位置时退到用户配置目录：
// 否则后端初始化会失败，界面一直停在「后端初始化失败」。
func dataDir() string {
	dataDirOnce.Do(func() { dataDirPath = pickDataDir() })
	return dataDirPath
}

var (
	dataDirOnce sync.Once
	dataDirPath string
)

func pickDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "data"
	}
	beside := filepath.Join(filepath.Dir(exe), "data")
	if writable(beside) {
		return beside
	}
	if base, err := os.UserConfigDir(); err == nil {
		if fallback := filepath.Join(base, "GOSTC"); writable(fallback) {
			return fallback
		}
	}
	return beside
}

// writable 报告目录能不能写：建不出来或写不进去都算不能写。
func writable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// moveOldCfg 把旧版本放在程序目录的配置文件挪进数据目录。
// 老版本升级上来时，配置还在程序目录下。
func moveOldCfg() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	base := filepath.Dir(exe)
	target := dataDir()
	if !writable(target) {
		return
	}
	for _, name := range []string{"client.json", "tunnel.json", "p2p.json"} {
		data, err := os.ReadFile(filepath.Join(base, name))
		if err != nil {
			continue
		}
		// 目标已存在时不覆盖：data 里的才是当前配置。
		if _, err := os.Stat(filepath.Join(target, name)); err == nil {
			continue
		}
		if err = os.WriteFile(filepath.Join(target, name), data, 0o644); err == nil {
			_ = os.Remove(filepath.Join(base, name))
		}
	}
}

// clearDownloadMark 删掉可执行文件上的「来自互联网」标记（Zone.Identifier 备用数据流）。
//
// 浏览器下载的 exe 会带这个标记，Windows 每次运行它之前都会弹
// 「打开文件 - 安全警告」（勾了「总是询问」更是每次都拦）。便携版就是一个 exe，
// 用户下载即用，所以程序自己起来后把标记删掉：第一次点「运行」之后再打开就不弹了。
// 文件只读或没有标记时删除会失败，直接忽略即可。
func clearDownloadMark() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ":Zone.Identifier")
}

func main() {
	clearDownloadMark()
	moveOldCfg()
	// 启动时窗口不显示，只在托盘里；点托盘图标才打开窗口。
	nsgo.Run(App, nsgo.StartHidden(), nsgo.WindowSize(480, 760))
	// 退出前收尾：停掉全部服务并落盘。
	appui.Release()
}
