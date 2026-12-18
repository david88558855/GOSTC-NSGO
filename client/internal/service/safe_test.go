package service

import (
	"strings"
	"testing"
)

func TestSafeRunRecoversPanic(t *testing.T) {
	err := SafeRun(func() error { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("panic 应转成包含原因的错误，实际: %v", err)
	}
	if err := SafeRun(func() error { return nil }); err != nil {
		t.Fatalf("正常返回不应出错: %v", err)
	}
}
