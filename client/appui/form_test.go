package appui

import "testing"

func TestValidateAddressAcceptsAndRejects(t *testing.T) {
	valid := []string{
		"example.com",
		"example.com:8080",
		"1.2.3.4",
		"1.2.3.4:7000",
		"https://example.com",
		"http://example.com:8080",
		"https://example.com/",
		"[::1]:8080",
	}
	for _, a := range valid {
		if err := validateAddress(a); err != nil {
			t.Fatalf("%q 应该合法，实际: %v", a, err)
		}
	}
	invalid := []string{"", " ", "bad host", "%zz", "[::1", "https://", "http://"}
	for _, a := range invalid {
		if err := validateAddress(a); err == nil {
			t.Fatalf("%q 应该被拒绝", a)
		}
	}
}

func TestFormValidateRejectsMalformedAddressAndZeroPort(t *testing.T) {
	badAddr := Form{Kind: KindClient, Key: "k", Address: "bad host"}
	if err := badAddr.Validate(); err == nil {
		t.Fatal("畸形管理端地址应从表单校验阶段被拒绝")
	}

	zeroPort := Form{Kind: KindTunnel, Key: "k", Address: "example.com", Bind: "127.0.0.1", Port: "0"}
	if err := zeroPort.Validate(); err == nil {
		t.Fatal("端口 0 应从表单校验阶段被拒绝")
	}

	ok := Form{Kind: KindTunnel, Key: "k", Address: "https://example.com", Bind: "127.0.0.1", Port: "8080"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("合法表单不应报错: %v", err)
	}
}
