package appui

import (
	"path/filepath"
	"strings"
	"testing"

	"gostc-sub/internal/service"
	"gostc-sub/pkg/fs"
	"gostc-sub/webui/backend/global"
)

// resetTestBackend 把全局存储/Map/运行状态清干净，并指向一份临时目录，
// 让每条测试从空白开始（InitBackend 只能跑一次，测试里直接用临时 FileStorage）。
func resetTestBackend(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	var err error
	if global.ClientFS, err = fs.NewFileStorage(filepath.Join(dir, "client.json")); err != nil {
		t.Fatal(err)
	}
	if global.TunnelFS, err = fs.NewFileStorage(filepath.Join(dir, "tunnel.json")); err != nil {
		t.Fatal(err)
	}
	if global.P2PFS, err = fs.NewFileStorage(filepath.Join(dir, "p2p.json")); err != nil {
		t.Fatal(err)
	}
	resetMaps()
	backend.mu.Lock()
	backend.ready = true
	backend.mu.Unlock()
	t.Cleanup(func() {
		global.ClientFS.Close()
		global.TunnelFS.Close()
		global.P2PFS.Close()
		resetMaps()
	})
}

func resetMaps() {
	global.ClientMap.Range(func(k, _ any) bool { global.ClientMap.Delete(k); return true })
	global.TunnelMap.Range(func(k, _ any) bool { global.TunnelMap.Delete(k); return true })
	global.P2PMap.Range(func(k, _ any) bool { global.P2PMap.Delete(k); return true })
}

func TestFormUpdateRenamesKeySameKind(t *testing.T) {
	resetTestBackend(t)

	// 先创建一条客户端
	if err := (Form{Kind: KindClient, Name: "A", Address: "example.com", Key: "c1", Tls: true}).Create(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// 改 key：c1 -> c2
	err := Form{
		Kind: KindClient, OldKind: KindClient, OldKey: "c1",
		Name: "A2", Address: "example2.com", Key: "c2", Tls: false,
	}.Update()
	if err != nil {
		t.Fatalf("Update rename: %v", err)
	}
	// 旧 key 应该消失，新 key 应该存在，且列表里只有一条新记录
	if _, ok := global.ClientFS.Get("c1"); ok {
		t.Fatal("旧 key c1 仍然存在")
	}
	if _, ok := global.ClientFS.Get("c2"); !ok {
		t.Fatal("新 key c2 不存在")
	}
	list := List()
	if len(list) != 1 || list[0].Key != "c2" || list[0].Name != "A2" {
		t.Fatalf("列表不对: %+v", list)
	}
	// Map 里也迁到了新 key
	if _, ok := global.ClientMap.Load("c2"); !ok {
		t.Fatal("Map 里没有新 key 的实例")
	}
	if _, ok := global.ClientMap.Load("c1"); ok {
		t.Fatal("Map 里还留着旧 key 的实例")
	}
}

func TestFormUpdateChangesKind(t *testing.T) {
	resetTestBackend(t)

	if err := (Form{Kind: KindClient, Name: "A", Address: "example.com", Key: "c1", Tls: true}).Create(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// 客户端 -> 私有隧道，同时改 key
	err := Form{
		Kind: KindTunnel, OldKind: KindClient, OldKey: "c1",
		Name: "B", Address: "example.com", Key: "t1",
		Bind: "127.0.0.1", Port: "18080", Tls: true,
	}.Update()
	if err != nil {
		t.Fatalf("Update kind: %v", err)
	}
	if _, ok := global.ClientFS.Get("c1"); ok {
		t.Fatal("旧类型里的记录没删掉")
	}
	if _, ok := global.TunnelFS.Get("t1"); !ok {
		t.Fatal("新类型里没有记录")
	}
	list := List()
	if len(list) != 1 || list[0].Kind != KindTunnel || list[0].Key != "t1" {
		t.Fatalf("列表不对: %+v", list)
	}
}

func TestFormUpdateRejectsDuplicateKeyAndRunning(t *testing.T) {
	resetTestBackend(t)

	if err := (Form{Kind: KindClient, Name: "A", Address: "example.com", Key: "c1", Tls: true}).Create(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := (Form{Kind: KindP2P, Name: "B", Address: "example.com", Key: "p1", Bind: "127.0.0.1", Port: "18081", Tls: true}).Create(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// 改到已被占用的 key 必须拒绝，且原记录不能被动
	err := Form{
		Kind: KindClient, OldKind: KindClient, OldKey: "c1",
		Name: "A", Address: "example.com", Key: "p1", Tls: true,
	}.Update()
	if err == nil || !strings.Contains(err.Error(), "已被其它服务使用") {
		t.Fatalf("重复 key 应该报错，得到 %v", err)
	}
	if _, ok := global.ClientFS.Get("c1"); !ok {
		t.Fatal("失败的更新把原记录弄丢了")
	}
	// 运行中的服务不能改：用已经建好的 P2P 记录 p1
	service.State.Set(service.P2PStateKey("p1"), true)
	t.Cleanup(func() { service.State.Set(service.P2PStateKey("p1"), false) })
	err = Form{
		Kind: KindP2P, OldKind: KindP2P, OldKey: "p1",
		Name: "B", Address: "example.com", Key: "p1", Bind: "127.0.0.1", Port: "18081", Tls: true,
	}.Update()
	if err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("运行中的服务应该拒绝修改，得到 %v", err)
	}
}
