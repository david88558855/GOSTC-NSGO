package service

import (
	"sync"
	"testing"
)

// 停止后必须清掉 svcMap 和 svcUpdateMap：否则重新启动时服务端用相同
// updateTag 重发配置会被 checkUpdate 判为「已应用」跳过，代理再也起不来。
func TestClientStopClearsConfigTracking(t *testing.T) {
	svc := &Client{
		key:          "test-key",
		svcMap:       &sync.Map{},
		svcUpdateMap: &sync.Map{},
	}
	svc.svcMap.Store("cfg-1", true)
	svc.svcUpdateMap.Store("cfg-1", "2026-01-01 00:00:00#2026-01-01 00:00:00")

	svc.Stop()

	if _, ok := svc.svcMap.Load("cfg-1"); ok {
		t.Fatal("Stop 后 svcMap 仍残留配置项")
	}
	if _, ok := svc.svcUpdateMap.Load("cfg-1"); ok {
		t.Fatal("Stop 后 svcUpdateMap 仍残留 updateTag，重新启动会跳过配置下发")
	}
}
