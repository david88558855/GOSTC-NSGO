package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 管理端「TLS 免配置」是自签证书。fetchConfig 必须和管理端其他链路一样
// 跳过证书校验，否则开着 TLS 时 P2P/隧道拉配置会直接报
// x509: certificate signed by unknown authority，表现为「控制台连得上、P2P 连不上」。
func TestFetchConfigWorksWithSelfSignedConsole(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/public/frp/visitorP2P" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("common:\n  serveraddr: 127.0.0.1\n  serverport: 7000\nxtcp:\n  visitorbaseconfig:\n    name: c_p2pxtcp\nstcp:\n  visitorbaseconfig:\n    name: c_p2pstcp\n"))
	}))
	defer ts.Close()

	var cfg P2PConfig
	if err := fetchConfig(ts.URL+"/api/v1/public/frp/visitorP2P?key=test", &cfg); err != nil {
		t.Fatalf("自签 https 管理端下 fetchConfig 失败: %v", err)
	}
	if cfg.XTCP.Name != "c_p2pxtcp" {
		t.Fatalf("XTCP.Name 应为 c_p2pxtcp，实际 %q", cfg.XTCP.Name)
	}
	if cfg.STCP.Name != "c_p2pstcp" {
		t.Fatalf("STCP.Name 应为 c_p2pstcp，实际 %q", cfg.STCP.Name)
	}
	if cfg.Common.ServerAddr != "127.0.0.1" || cfg.Common.ServerPort != 7000 {
		t.Fatalf("Common 地址解析异常: %s:%d", cfg.Common.ServerAddr, cfg.Common.ServerPort)
	}
}

// 非 200 状态码必须报错，不能把错误页当配置解析。
func TestFetchConfigRejectsNon200(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer ts.Close()

	var cfg P2PConfig
	err := fetchConfig(ts.URL+"/api/v1/public/frp/visitorP2P?key=test", &cfg)
	if err == nil {
		t.Fatal("非 200 响应应当报错")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("错误里应包含状态码，实际: %v", err)
	}
}
