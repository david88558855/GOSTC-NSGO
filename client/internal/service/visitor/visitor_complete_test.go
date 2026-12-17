package service

import (
	"strings"
	"testing"

	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"github.com/david88558855/frp-package/pkg/config/v1/validation"
)

// 管理端下发的 XTCP 配置通常不带 protocol。frpc.NewService 这条编程式入口
// 不会替 visitor 调 Complete()，必须在构造时手动补默认值，否则校验会报
// "protocol should be kcp or quic"，P2P 隧道起不来。
// 这里锁定「Complete() 后空 protocol 能过校验」这个行为，防止回归。
func TestXTCPVisitorCompletePassesValidation(t *testing.T) {
	x := &v1.XTCPVisitorConfig{}
	x.Name = "visitor2pxtp"
	x.ServerName = "laojia"
	x.BindPort = 5869

	// 未 Complete 时应复现该错误，证明测试确实覆盖了问题路径。
	if _, err := validation.ValidateAllClientConfig(nil, nil, []v1.VisitorConfigurer{x}, nil); err == nil {
		t.Fatal("空 protocol 未 Complete 时应当校验失败")
	} else if !strings.Contains(err.Error(), "protocol should be kcp or quic") {
		t.Fatalf("期望 protocol 校验错误，实际: %v", err)
	}

	// 与 impl.p2p.go 里的处理一致：Complete() 后必须能通过校验。
	x.Complete()
	if _, err := validation.ValidateAllClientConfig(nil, nil, []v1.VisitorConfigurer{x}, nil); err != nil {
		t.Fatalf("Complete() 后仍校验失败: %v", err)
	}
	if x.Protocol != "quic" && x.Protocol != "kcp" {
		t.Fatalf("Complete() 后 protocol 应为 quic/kcp，实际 %q", x.Protocol)
	}
}
