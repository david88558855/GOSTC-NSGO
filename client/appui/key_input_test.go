package appui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// 编辑服务时 key 必须只读：key 是服务的唯一标识，存储与运行状态都按它索引，
// 改了会让 Update 按新 key 找不到旧记录而保存失败，甚至错位到别的服务。
func TestKeyInputReadonlyWhenEditing(t *testing.T) {
	makeApp := func(readonly bool) *nsgotest.App {
		return nsgotest.Start(t, func(cx *core.Scope) core.Node {
			key := core.NewSignal(cx, "abc")
			return core.View{
				Style:    core.Style{FlexGrow: 1, Padding: core.All(16)},
				Children: []core.Node{keyInput(cx, key, readonly)},
			}
		}, nsgotest.Size(400, 800))
	}

	editing := makeApp(true)
	if v := editing.Find("id:input-key"); v == nil || !v.Input.Readonly {
		t.Fatal("编辑态的 key 输入框必须只读")
	}

	adding := makeApp(false)
	if v := adding.Find("id:input-key"); v == nil || v.Input.Readonly {
		t.Fatal("添加态的 key 输入框必须可编辑")
	}
}
