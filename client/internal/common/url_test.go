package common

import "testing"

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
