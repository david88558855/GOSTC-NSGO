package appui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 安卓上的系统标题栏必须带不透明底色。
//
// 透明头下页面内容会滚到标题栏底下，和标题文字叠在一起（用户反馈的「上滑后字会重叠」）。
// 这里守住修法：每个页面的标题栏背景都要是不透明色。
func TestAndroidHeaderIsOpaque(t *testing.T) {
	dir := t.TempDir()
	env := core.Environment{
		OS: core.OSAndroid, Idiom: core.IdiomPhone,
		SafeArea:     core.Edges{Top: 47, Bottom: 34},
		HeaderHeight: 64, LargeHeaderHeight: 152,
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, Hooks{Touch: true, DataDir: func(*core.Scope) string { return dir }})
	}, nsgotest.Size(412, 915), nsgotest.Environment(env))
	app.Advance(500 * time.Millisecond)

	opaque := func(t *testing.T, id string) {
		t.Helper()
		screen := app.Find(id).Screen
		if uint32(screen.Background)&0xff != 0xff {
			t.Fatalf("%s: 标题栏背景 %#x 不是不透明色，上滑的内容会和标题重叠", id, uint32(screen.Background))
		}
	}

	opaque(t, "id:page-home")

	app.Press("添加服务")
	app.Advance(500 * time.Millisecond)
	opaque(t, "id:page-add")

	app.HeaderBack("id:page-add")
	app.Advance(300 * time.Millisecond)
	app.Press("设置")
	app.Advance(500 * time.Millisecond)
	opaque(t, "id:page-setting")
}
