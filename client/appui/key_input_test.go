package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 编辑服务时 key 同样可编辑：保存时后端按旧 key 找到记录，
// 把存储、运行状态与实例一并迁移到新 key。
func TestKeyInputEditableInBothModes(t *testing.T) {
	makeApp := func() *nsgotest.App {
		return nsgotest.Start(t, func(cx *core.Scope) core.Node {
			key := core.NewSignal(cx, "abc")
			return core.View{
				Style:    core.Style{FlexGrow: 1, Padding: core.All(16)},
				Children: []core.Node{keyInput(cx, key)},
			}
		}, nsgotest.Size(400, 800))
	}

	app := makeApp()
	v := app.Find("id:input-key")
	if v == nil {
		t.Fatal("找不到密钥输入框")
	}
	if v.Input.Readonly {
		t.Fatal("密钥输入框不应只读，编辑态也要能改 key")
	}
}

// 添加页不再显示「从剪贴板粘贴密钥」按钮（用户要求删除）；
// 编辑态下服务类型选项可以切换，密钥输入框可以编辑。
func TestAddPageHasNoPasteButtonAndEditAllowsAll(t *testing.T) {
	dir := t.TempDir()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, Hooks{Touch: true, DataDir: func(*core.Scope) string { return dir }})
	}, nsgotest.Size(412, 915))
	app.Advance(500 * time.Millisecond)

	app.Press("添加服务")
	app.Advance(500 * time.Millisecond)
	texts := app.Texts()
	for _, s := range texts {
		if strings.Contains(s, "从剪贴板粘贴") {
			t.Fatalf("添加页仍有粘贴密钥按钮: %v", app.Texts())
		}
	}
	if strings.Contains(strings.Join(texts, "\n"), "服务类型创建后不可修改") {
		t.Fatalf("不应再出现类型锁定的提示: %v", app.Texts())
	}
	app.HeaderBack("id:page-add")
	app.Advance(300 * time.Millisecond)
}

// 编辑态：密钥输入框可编辑；服务类型可以点击切换。
func TestEditPageAllowsKeyAndKindChanges(t *testing.T) {
	edit := &Service{
		Kind: KindClient, Key: "k1", Name: "A", Address: "example.com", Tls: true,
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return addPage(cx, base.NewNav(cx, Route{Page: pageAdd, Edit: edit}), &State{}, edit, func() {}, func() int { return 1 })
	}, nsgotest.Size(412, 915))
	app.Advance(300 * time.Millisecond)

	if v := app.Find("id:input-key"); v == nil || v.Input.Readonly {
		t.Fatal("编辑态的密钥输入框必须可编辑")
	}
	// 点击「私有隧道」应切换类型（不再被锁定）
	app.Press("私有隧道")
	app.Advance(300 * time.Millisecond)
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "连接管理端，转发规则由服务端下发") {
		t.Fatalf("编辑态切换服务类型无效: %v", app.Texts())
	}
	if strings.Contains(strings.Join(app.Texts(), "\n"), "服务类型创建后不可修改") {
		t.Fatalf("编辑态仍有类型锁定提示: %v", app.Texts())
	}
}
