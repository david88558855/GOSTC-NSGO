package appui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 「启动后自启服务」是常开行为，不再作为设置项暴露；老配置里的
// autoStart:false 必须被忽略，不能影响后台保活与日志级别。
func TestOldAutoStartSettingIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"keepAlive":true,"autoStart":false,"logLevel":"debug"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LoadSettingsFrom(dir)
	if !got.KeepAlive || got.LogLevel != "debug" {
		t.Fatalf("老设置应正常读取：%+v", got)
	}
}

// 损坏或旧版本写入的未知日志级别回落到 info，界面不会出现三个选项都没选中。
func TestLoadSettingsNormalizesLogLevel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"keepAlive":true,"logLevel":"warn"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettingsFrom(dir).LogLevel; got != "info" {
		t.Fatalf("未知日志级别应回落 info，实际 %q", got)
	}
}

// 设置页不再显示「启动后自启服务」开关，添加页不再显示配套提示。
func TestAutoStartSettingRemovedFromUI(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, Hooks{Touch: true, DataDir: func(*core.Scope) string { return dir }})
	}, nsgotest.Size(412, 915))
	app.Advance(500 * time.Millisecond)

	app.Press("添加服务")
	app.Advance(500 * time.Millisecond)
	addTexts := strings.Join(app.Texts(), "\n")
	if !strings.Contains(addTexts, "App 启动后自动运行") {
		t.Fatalf("添加页缺少「App 启动后自动运行」开关: %v", app.Texts())
	}
	if strings.Contains(addTexts, "需要同时打开") || strings.Contains(addTexts, "启动后自启服务") {
		t.Fatalf("添加页仍显示自启配套提示: %v", app.Texts())
	}

	app.HeaderBack("id:page-add")
	app.Advance(300 * time.Millisecond)
	app.Press("设置")
	app.Advance(500 * time.Millisecond)
	for _, s := range app.Texts() {
		if strings.Contains(s, "启动后自启服务") {
			t.Fatalf("设置页仍显示「启动后自启服务」: %v", app.Texts())
		}
	}
}
