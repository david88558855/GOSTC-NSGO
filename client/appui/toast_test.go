package appui

import (
	"testing"
	"time"
)

// 用户反馈提示停留太久，要求 3 秒。守住这个时长，防止改回默认的 5 秒。
func TestToastDurationIsThreeSeconds(t *testing.T) {
	if toastDuration != 3*time.Second {
		t.Fatalf("toast 时长应为 3 秒，实际 %v", toastDuration)
	}
}
