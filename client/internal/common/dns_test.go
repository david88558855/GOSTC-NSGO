package common

import "testing"

// DNS 探测域名必须是国内网络也能解析的中立域名。
//
// 之前用 google.com 探测：国内本来就解析不了，会把可用的系统 DNS 误判成坏的，
// 然后换成连不上的 8.8.8.8，结果是所有域名都解析失败、服务连不上。
// 两层修复（本包与 internal/common/system 的 Android 版）都必须用中立域名。
func TestDNSProbeHostIsNeutral(t *testing.T) {
	if dnsProbeHost == "google.com" {
		t.Fatal("DNS 探测域名不能用 google.com，国内会误判成解析器不可用")
	}
	if dnsProbeHost == "" {
		t.Fatal("DNS 探测域名不能为空")
	}
}
