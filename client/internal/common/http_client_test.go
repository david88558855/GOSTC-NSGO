package common

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 全局 TLS 策略：跳过证书校验 + 最低 TLS 1.2。
func TestInsecureTLSConfig(t *testing.T) {
	c := InsecureTLSConfig()
	if !c.InsecureSkipVerify {
		t.Fatal("InsecureTLSConfig 必须跳过证书校验")
	}
	if c.MinVersion != tls.VersionTLS12 {
		t.Fatalf("最低 TLS 版本 = %x，期望 TLS1.2", c.MinVersion)
	}
	if c.RootCAs != nil || len(c.Certificates) != 0 {
		t.Fatal("InsecureTLSConfig 不应带入根证书或客户端证书")
	}
	// 每次返回新副本：调用方改字段不能影响其它链路。
	c.InsecureSkipVerify = false
	if !InsecureTLSConfig().InsecureSkipVerify {
		t.Fatal("InsecureTLSConfig 返回的是共享对象")
	}
}

// 自签证书的 https 服务用 InsecureHTTPClient 必须能直接请求成功。
func TestInsecureHTTPClientAcceptsSelfSigned(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer ts.Close()

	client := InsecureHTTPClient(5 * time.Second)
	resp, err := client.Get(ts.URL)
	if err != nil {
		t.Fatalf("自签 https 请求应成功，实际: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("响应异常: %d %q", resp.StatusCode, body)
	}
}
