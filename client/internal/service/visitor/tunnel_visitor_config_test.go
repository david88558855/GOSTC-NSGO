package service

import (
	"testing"

	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"github.com/david88558855/frp-package/pkg/config/v1/validation"
)

// 私有隧道的 STCP/SUDP visitor 要带上界面配置的监听地址与端口，
// 并补齐 Complete() 的默认值，才能通过 frp 校验。
func TestTunnelVisitorConfigsPassValidation(t *testing.T) {
	svc := &Tunnel{bindAddr: "127.0.0.1", bindPort: 5869}
	config := TunnelConfig{
		STCP: v1.STCPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name:       "code_visitorstcp",
				Type:       "stcp",
				SecretKey:  "secret",
				ServerName: "code_stcp",
			},
		},
		SUDP: v1.SUDPVisitorConfig{
			VisitorBaseConfig: v1.VisitorBaseConfig{
				Name:       "code_visitorsudp",
				Type:       "sudp",
				SecretKey:  "secret",
				ServerName: "code_sudp",
			},
		},
	}

	cfgs := svc.buildVisitorConfigs(config)
	if len(cfgs) != 2 {
		t.Fatalf("应生成 2 个 visitor，实际 %d", len(cfgs))
	}
	for _, c := range cfgs {
		base := c.GetBaseConfig()
		if base.BindPort != 5869 || base.BindAddr != "127.0.0.1" {
			t.Fatalf("%s 监听地址应为 127.0.0.1:5869，实际 %s:%d", base.Name, base.BindAddr, base.BindPort)
		}
	}
	if _, err := validation.ValidateAllClientConfig(nil, nil, cfgs, nil); err != nil {
		t.Fatalf("隧道 visitor 配置校验失败: %v", err)
	}
}
