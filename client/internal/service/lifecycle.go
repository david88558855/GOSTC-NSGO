package service

import "sync"

// Lifecycle 管一条服务的「运行代次」与停止回调。
//
// 一条服务会反复 Start/Stop，而 run() 是在后台协程里跑的：Stop 与 run() 之间
// 抢同一个 stopFunc 字段、Start 与上一代残留的协程同时重连，都会让界面以为停了
// 而连接还在（或者反过来）。这里把这两件事收进一把锁：
//   - Begin 开启新一代并作废上一代；
//   - SetStop 只接受当前这一代的登记，过期的回调立刻执行（自己把自己停掉）；
//   - Stop 作废当前这一代并执行登记的回调。
type Lifecycle struct {
	mu       sync.Mutex
	gen      int
	stopped  bool
	stopFunc func()
}

// Begin 开启新一代运行，返回它的代号。
func (l *Lifecycle) Begin() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gen++
	l.stopped = false
	l.stopFunc = nil
	return l.gen
}

// Current 报告代号为 gen 的运行是否仍然有效。
func (l *Lifecycle) Current(gen int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gen == gen && !l.stopped
}

// SetStop 登记这一代的停止回调；这一代已经停了（或已被新一代取代）就立刻执行它。
func (l *Lifecycle) SetStop(gen int, f func()) {
	l.mu.Lock()
	if l.gen != gen || l.stopped {
		l.mu.Unlock()
		f()
		return
	}
	l.stopFunc = f
	l.mu.Unlock()
}

// Stop 作废当前这一代并执行登记的停止回调。重复调用是安全的。
func (l *Lifecycle) Stop() {
	l.mu.Lock()
	l.stopped = true
	f := l.stopFunc
	l.stopFunc = nil
	l.mu.Unlock()
	if f != nil {
		f()
	}
}

// StopGen 只在 gen 仍是当前代次时作废并停止它，返回是否真的停了这一代。
//
// 一次失败的 Start 可能在新一代已经启动之后才收到旧连接的错误；
// 它只能停自己那一代，不能把后来启动的新一代也停掉。
func (l *Lifecycle) StopGen(gen int) bool {
	l.mu.Lock()
	if l.gen != gen || l.stopped {
		l.mu.Unlock()
		return false
	}
	l.stopped = true
	f := l.stopFunc
	l.stopFunc = nil
	l.mu.Unlock()
	if f != nil {
		f()
	}
	return true
}
