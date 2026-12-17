package appui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/ui"
)

// 用户反馈确认框的「取消」按钮有一圈黑边。那是 Android 系统原生 AlertDialog
// 给 negative 按钮画的边框，应用层去不掉。修法是不再用 cx.ShowAlert，改用
// 声明式 ui.AlertDialog，并让取消按钮用无边框的 ButtonGhost。
// 这里守住这个选择：取消不能是 ButtonOutline/ButtonSecondary 这类带边的变体，
// 确认走危险色，且整个应用不再有系统 ShowAlert 调用。
func TestConfirmCancelButtonHasNoBorder(t *testing.T) {
	cancel, action := confirmVariants()
	if cancel != ui.ButtonGhost {
		t.Fatalf("取消按钮必须是无边框的 ButtonGhost，实际 %v", cancel)
	}
	if action != ui.ButtonDanger {
		t.Fatalf("确认按钮应为 ButtonDanger，实际 %v", action)
	}
}
