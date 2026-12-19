package event

import (
	"testing"

	"github.com/david88558855/frp-package/package/frpc"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
)

// frp 只有在 trustedCaFile 为空且 useSystemCa=false 时才跳过校验。
func TestForceInsecureClientTLS(t *testing.T) {
	cfg := v1.ClientCommonConfig{}
	cfg.Transport.TLS.TrustedCaFile = "/etc/ssl/private/ca.crt"
	cfg.Transport.TLS.UseSystemCa = true
	cfg.Transport.TLS.CertFile = "client.crt"
	cfg.Transport.TLS.KeyFile = "client.key"
	cfg.Transport.TLS.ServerName = "example.com"
	cfg.Transport.Protocol = "wss" // 其它字段不应被动到

	forceInsecureClientTLS(&cfg)

	if cfg.Transport.TLS.TrustedCaFile != "" || cfg.Transport.TLS.UseSystemCa ||
		cfg.Transport.TLS.CertFile != "" || cfg.Transport.TLS.KeyFile != "" ||
		cfg.Transport.TLS.ServerName != "" {
		t.Fatalf("TLS 校验字段未清空: %+v", cfg.Transport.TLS)
	}
	if cfg.Transport.Protocol != "wss" {
		t.Fatalf("Protocol 被改动: %q", cfg.Transport.Protocol)
	}
}

// 自定义 frpc 配置里的 trustedCaFile / useSystemCa 必须被覆盖，
// 否则 frp 会按配置重新开启严格校验，自签证书控制台连不上。
func TestCustomFrpcConfigOverridesTLS(t *testing.T) {
	content := []byte(`
serverAddr = "127.0.0.1"
serverPort = 7000
loginFailExit = true

[transport.tls]
enable = true
trustedCaFile = "/nonexistent/ca.crt"
useSystemCa = true
`)
	cfg, _, _, _, err := frpc.LoadClientConfig(content, false)
	if err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	forceInsecureClientTLS(cfg)
	if cfg.Transport.TLS.TrustedCaFile != "" || cfg.Transport.TLS.UseSystemCa {
		t.Fatalf("自定义配置的 TLS 字段未被覆盖: %+v", cfg.Transport.TLS)
	}
}
