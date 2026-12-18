package utils

import "testing"

func TestValidatePortRange(t *testing.T) {
	valid := []string{"1", "80", "443", "8080", "65535"}
	for _, p := range valid {
		if !ValidatePort(p) {
			t.Fatalf("端口 %q 应该合法", p)
		}
	}
	invalid := []string{"", "0", "0000", "080", "65536", "99999", "abc", "-1", " 80"}
	for _, p := range invalid {
		if ValidatePort(p) {
			t.Fatalf("端口 %q 应该被拒绝", p)
		}
	}
}
