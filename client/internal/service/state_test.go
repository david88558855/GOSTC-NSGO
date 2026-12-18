package service

import "testing"

// 不同类型的服务用同一个 key 时，运行状态不能互相覆盖。
func TestStateKeysAreNamespaced(t *testing.T) {
	const key = "same-key"
	State.Set(ClientStateKey(key), true)
	State.Set(TunnelStateKey(key), false)
	State.Set(P2PStateKey(key), false)

	if !State.Get(ClientStateKey(key)) {
		t.Fatal("客户端的运行状态被别的类型覆盖了")
	}
	if State.Get(TunnelStateKey(key)) || State.Get(P2PStateKey(key)) {
		t.Fatal("隧道不应该显示成运行中")
	}

	// 停掉客户端不影响另外两个。
	State.Set(ClientStateKey(key), false)
	if State.Get(TunnelStateKey(key)) || State.Get(P2PStateKey(key)) {
		t.Fatal("停客户端把隧道也停了")
	}
}

// Begin 是原子的：同一条服务并发启动只有一个能成功。
func TestBeginIsAtomic(t *testing.T) {
	k := ClientStateKey("begin-key")
	State.Set(k, false)
	if !State.Begin(k) {
		t.Fatal("第一次启动应该成功")
	}
	if State.Begin(k) {
		t.Fatal("已经在运行时不该再次启动成功")
	}
	State.Set(k, false)
}

// 停止回调只属于当前这一代：过期的回调立刻执行，不会把新一代的回调顶掉。
func TestLifecycleGenerations(t *testing.T) {
	var life Lifecycle
	gen1 := life.Begin()
	stopped := 0
	life.SetStop(gen1, func() { stopped++ })
	life.Stop()
	if stopped != 1 {
		t.Fatalf("停止回调执行了 %d 次", stopped)
	}
	// 停止之后再登记的回调立刻执行（这一代已经停了）。
	life.SetStop(gen1, func() { stopped++ })
	if stopped != 2 {
		t.Fatalf("过期的回调没有立刻执行：%d", stopped)
	}

	gen2 := life.Begin()
	if gen2 == gen1 {
		t.Fatal("新一代的代号应该不同")
	}
	if !life.Current(gen2) || life.Current(gen1) {
		t.Fatal("代号有效性判断错了")
	}
	// 新一代登记的回调不会被上一代顶掉。
	life.SetStop(gen2, func() { stopped++ })
	life.Stop()
	if stopped != 3 {
		t.Fatalf("新一代的停止回调没有执行：%d", stopped)
	}
}

// 过期代次的 StopGen 不能停掉后来启动的新一代。
func TestStopGenIgnoresStaleGeneration(t *testing.T) {
	var life Lifecycle
	gen1 := life.Begin()
	gen2 := life.Begin()

	if life.StopGen(gen1) {
		t.Fatal("旧代次的 StopGen 不应返回 true")
	}
	if !life.Current(gen2) {
		t.Fatal("旧代次的 StopGen 把新代次停掉了")
	}

	stopped := 0
	life.SetStop(gen2, func() { stopped++ })
	if !life.StopGen(gen2) {
		t.Fatal("当前代次的 StopGen 应返回 true")
	}
	if stopped != 1 {
		t.Fatalf("当前代次的停止回调执行了 %d 次", stopped)
	}
	if life.StopGen(gen2) {
		t.Fatal("已经停掉的代次不应再次 StopGen 成功")
	}
}
