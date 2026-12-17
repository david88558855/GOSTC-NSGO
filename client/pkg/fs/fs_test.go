package fs

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 正常读写：插入后立刻落盘，重新打开能读回来。
func TestPersistRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	s, err := NewFileStorage(path)
	if err != nil {
		t.Fatalf("NewFileStorage: %v", err)
	}
	s.SetAutoPersistInterval(0)
	if err := s.Insert("k1", map[string]string{"name": "测试"}); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("插入后没有落盘: %v", err)
	}

	again, err := NewFileStorage(path)
	if err != nil {
		t.Fatalf("重新打开: %v", err)
	}
	if _, ok := again.Get("k1"); !ok {
		t.Fatal("重新打开后读不到刚插入的记录")
	}
}

// 写坏的文件不能让应用起不来：挪到一边留作排查，存储从空开始。
func TestCorruptFileDoesNotBrickStartup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "client.json")
	if err := os.WriteFile(path, []byte(`[{"Key":"k1","Val`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := NewFileStorage(path)
	if err != nil {
		t.Fatalf("坏文件不该让存储打不开: %v", err)
	}
	if keys := s.ListKeys(); len(keys) != 0 {
		t.Fatalf("坏文件应该从空存储开始，却读到了 %v", keys)
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Fatalf("坏文件没有留作排查: %v", err)
	}
}

// 0 字节的文件（崩溃时可能留下）同样按空存储处理。
func TestEmptyFileStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := NewFileStorage(path)
	if err != nil {
		t.Fatalf("空文件不该报错: %v", err)
	}
	if len(s.ListKeys()) != 0 {
		t.Fatal("空文件应该读出空存储")
	}
}

// 落盘必须是原子的：写到一半的文件不能出现在正式路径上。
func TestPersistIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "client.json")
	s, err := NewFileStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	s.SetAutoPersistInterval(0)
	for i := 0; i < 20; i++ {
		if err := s.Insert(string(rune('a'+i)), map[string]int{"i": i}); err != nil {
			t.Fatalf("Insert: %v", err)
		}
	}
	// 正式文件始终是完整的 JSON，目录里也不留临时文件。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != '[' {
		t.Fatalf("正式文件不是完整 JSON: %q", string(raw[:min(len(raw), 20)]))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "client.json" {
			t.Fatalf("目录里留下了多余的文件 %s", e.Name())
		}
	}
}

// Close 可以重复调用，不会因为重复关闭通道而 panic。
func TestCloseIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client.json")
	s, err := NewFileStorage(path)
	if err != nil {
		t.Fatal(err)
	}
	s.SetAutoPersistInterval(10 * time.Millisecond)
	s.Close()
	s.Close()
}
