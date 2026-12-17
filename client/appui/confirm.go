package appui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// confirmRequest 描述一次确认操作。nil 表示当前没有确认框。
// 用一个共用信号驱动全局唯一的声明式 Dialog，避免每个确认点各弹一个系统框。
type confirmRequest struct {
	Title        string
	Message      string
	ConfirmLabel string
	OnConfirm    func()
}

// askConfirm 请求显示一个确认框。重复调用会替换当前内容。
func (st *State) askConfirm(req *confirmRequest) { st.confirm.Set(req) }

// confirmVariants 返回确认框两个按钮的样式。
// 取消必须是 ButtonGhost（静止时无边框无填充），确认是 ButtonDanger。
// 抽成函数是为了锁定这个选择：Android 系统原生框给取消按钮画的黑边，
// 正是靠这里不用系统框、而用无边框的幽灵按钮绕开的。
func confirmVariants() (cancel, action ui.ButtonVariant) {
	return ui.ButtonGhost, ui.ButtonDanger
}

// confirmDialog 是全局唯一的声明式确认框。
//
// 不用 cx.ShowAlert：那走 Android 系统原生 AlertDialog，系统主题会给
// negative（取消）按钮画一圈边框，应用层去不掉。这里用框架自绘的
// ui.AlertDialog，按钮是 ui.Button：取消用 ButtonGhost（无边框），确认用
// ButtonDanger。样式完全由我们控制，两端表现一致，也没有那圈黑边。
func confirmDialog(cx *core.Scope, st *State) core.Node {
	cancelVariant, actionVariant := confirmVariants()
	return ui.AlertDialog{
		Open: func() bool { return st.confirm.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				// 关闭后清空，下次打开不会残留上一次的内容；也让 Open 真正变 false。
				st.confirm.Set(nil)
			}
		},
		TitleFunc: func() string {
			if r := st.confirm.Get(); r != nil {
				return r.Title
			}
			return ""
		},
		DescriptionFunc: func() string {
			if r := st.confirm.Get(); r != nil {
				return r.Message
			}
			return ""
		},
		Actions: []ui.AlertAction{
			{
				Text:    "取消",
				Variant: cancelVariant,
				Role:    core.AlertCancel,
				OnPress: func() { st.confirm.Set(nil) },
			},
			{
				TextFunc: func() string {
					if r := st.confirm.Get(); r != nil && r.ConfirmLabel != "" {
						return r.ConfirmLabel
					}
					return "确定"
				},
				Variant: actionVariant,
				Role:    core.AlertDefault,
				OnPress: func() {
					r := st.confirm.Get()
					// 先关再执行：回调里可能会刷新列表或再弹确认框。
					st.confirm.Set(nil)
					if r != nil && r.OnConfirm != nil {
						r.OnConfirm()
					}
				},
			},
		},
	}
}
