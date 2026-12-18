package appui

import (
	"os"
	"path/filepath"
	"testing"
)

// 用户要求「启动后自启服务」默认打开。新装或配置缺失时必须是开。
func TestAutoStartDefaultsOn(t *testing.T) {
	if !defaultSettings().AutoStart {
		t.Fatal("defaultSettings 的 AutoStart 应为 true")
	}
	// 数据目录里还没有 settings.json：直接用默认值。
	dir := t.TempDir()
	if !LoadSettingsFrom(dir).AutoStart {
		t.Fatal("没有设置文件时 AutoStart 应默认打开")
	}
}

// 配置里没有 autoStart 字段（老版本留下的文件）时，补上默认值 true。
func TestAutoStartDefaultAppliedWhenFieldMissing(t *testing.T) {
	dir := t.TempDir()
	// 只有别的字段，没有 autoStart。
	if err := os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"keepAlive":true,"logLevel":"debug"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !LoadSettingsFrom(dir).AutoStart {
		t.Fatal("配置缺少 autoStart 字段时应补默认值 true")
	}
}

// 用户显式关掉后要尊重其选择，不能被默认值强行改回开。
func TestAutoStartRespectsExplicitOff(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"keepAlive":true,"autoStart":false,"logLevel":"info"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if LoadSettingsFrom(dir).AutoStart {
		t.Fatal("用户显式关闭 autoStart 后应保持关闭")
	}
}
