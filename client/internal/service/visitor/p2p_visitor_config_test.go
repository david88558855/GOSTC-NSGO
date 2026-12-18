package service

import (
	"testing"

	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"github.com/david88558855/frp-package/pkg/config/v1/validation"
)

// P2P 隧道开启中继时服务端会同时下发 XTCP 和 STCP 两个 visitor。
// STCP 只是打洞失败的回落通道，必须设 bindPort=-1（不监听端口）；
// 留 0 会被 frp 校验报 "bind port is required"，整个 P2P 起不来。
func TestP2PVisitorConfigsPassValidation(t *testing.T) {
	svc := &P2P{bindAddr: "127.0.0.1", bindPort: 5869}
	config := P2PConfig{
		STCP: v1.STCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name:       "code_p2pstcp",
				Type:       "stcp",
				SecretKey:  "secret",
				ServerName: "code_p2pstcp",
			},
		},
		XTCP: v1.XTCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name:       "code_p2pxtcp",
				Type:       "xtcp",
				SecretKey:  "secret",
				ServerName: "code_p2pxtcp",
			},
			FallbackTo: "code_visitorp2pstcp",
		},
	}

	cfgs := svc.buildVisitorConfigs(config)
	if len(cfgs) != 2 {
		t.Fatalf("应生成 2 个 visitor，实际 %d", len(cfgs))
	}
	for _, c := range cfgs {
		base := c.GetBaseConfig()
		switch base.Name {
		case "code_p2pstcp":
			if base.BindPort != -1 {
				t.Fatalf("回落 STCP 的 bindPort 应为 -1，实际 %d", base.BindPort)
			}
		case "code_p2pxtcp":
			if base.BindPort != 5869 || base.BindAddr != "127.0.0.1" {
				t.Fatalf("XTCP 监听地址应为 127.0.0.1:5869，实际 %s:%d", base.BindAddr, base.BindPort)
			}
		default:
			t.Fatalf("出现未知 visitor: %s", base.Name)
		}
	}

	if _, err := validation.ValidateAllClientConfig(nil, nil, cfgs, nil); err != nil {
		t.Fatalf("P2P visitor 配置校验失败: %v", err)
	}
}
