package common

import (
	"net"
	"testing"
	"time"
)

func TestSplitSchemeDetectsProtocol(t *testing.T) {
	cases := []struct {
		in     string
		tls    bool
		host   string
		useTLS bool
	}{
		{"example.com", false, "example.com", false},
		{"example.com", true, "example.com", true},
		{"https://example.com", false, "example.com", true},
		{"https://example.com:8443", false, "example.com:8443", true},
		{"http://example.com:8080", true, "example.com:8080", false},
		{"HTTP://example.com", true, "example.com", false},
		{"  https://example.com  ", false, "example.com", true},
	}
	for _, c := range cases {
		host, useTLS := splitScheme(c.in, c.tls)
		if host != c.host || useTLS != c.useTLS {
			t.Fatalf("splitScheme(%q, %v) = (%q, %v)，期望 (%q, %v)",
				c.in, c.tls, host, useTLS, c.host, c.useTLS)
		}
	}
}

// 畸形地址以前会让 url.Parse 返回 nil，refresh 直接解引用 panic。
// 这里锁定它只返回一个连不上的值，不崩溃。
func TestGenerateUrlMalformedAddressDoesNotPanic(t *testing.T) {
	for _, addr := range []string{"%zz", "bad host", "[::1", ""} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("地址 %q 触发 panic: %v", addr, r)
				}
			}()
			g := NewGenerateUrl(false, addr)
			_ = g.HttpUrl()
			_ = g.WsUrl()
		}()
	}
}

// NewGenerateUrl 不能在构造时发网络请求解析地址：管理端不可达时最坏要等 8 秒，
// 启动恢复多条服务会串行卡住「正在启动」。
func TestNewGenerateUrlIsLazy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			// 接受连接但不回 HTTP 响应，构造时若发请求就会卡到超时。
			_ = c
		}
	}()
	start := time.Now()
	_ = NewGenerateUrl(false, ln.Addr().String())
	if d := time.Since(start); d > time.Second {
		t.Fatalf("构造 GenerateUrl 耗时 %v，不应在构造时发起网络请求", d)
	}
}
