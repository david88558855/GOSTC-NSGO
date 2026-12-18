package appui

import (
	"strings"
	"testing"
	"time"

	"gostc-sub/internal/common"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 日志页打开期间每秒刷新一次：新增日志应该自动显示，不需要退出重进。
func TestLogsPageRefreshesWhileOpen(t *testing.T) {
	dir := t.TempDir()
	common.Logger.ClearLogs()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, Hooks{Touch: true, DataDir: func(*core.Scope) string { return dir }})
	}, nsgotest.Size(412, 915))
	app.Advance(time.Second)
	app.Press("日志")
	app.Advance(500 * time.Millisecond)

	common.Logger.AddLog("test", "刷新测试日志")
	app.Advance(2 * time.Second)

	for _, s := range app.Texts() {
		if strings.Contains(s, "刷新测试日志") {
			return
		}
	}
	t.Fatalf("打开日志页期间新增的日志没有自动显示出来: %v", app.Texts())
}
