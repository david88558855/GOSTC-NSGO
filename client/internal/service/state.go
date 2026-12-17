package service

import (
	"sync"
)

var State = RunningState{
	mu:   &sync.RWMutex{},
	data: make(map[string]bool),
}

type RunningState struct {
	mu   *sync.RWMutex
	data map[string]bool
}

func (state *RunningState) Set(key string, running bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	state.data[key] = running
}

func (state *RunningState) Get(key string) bool {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.data[key]
}

// Begin 抢占启动：已经在运行就返回 false，否则原子地标记为运行中。
// Start 用它代替「先查再设」，两个并发启动只有一个能成功。
func (state *RunningState) Begin(key string) bool {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.data[key] {
		return false
	}
	state.data[key] = true
	return true
}

// 三种服务共用同一张运行状态表，所以键要带类型前缀：
// 不同类型的服务用同一个 key 时（界面上并不禁止），运行状态会互相覆盖，
// 表现为「A 启动了，B 也显示运行中」「停 A 把 B 也停了」。
const (
	statePrefixClient = "client:"
	statePrefixTunnel = "tunnel:"
	statePrefixP2P    = "p2p:"
)

// ClientStateKey 是客户端类型在运行状态表里的键。
func ClientStateKey(key string) string { return statePrefixClient + key }

// TunnelStateKey 是私有隧道类型在运行状态表里的键。
func TunnelStateKey(key string) string { return statePrefixTunnel + key }

// P2PStateKey 是 P2P 隧道类型在运行状态表里的键。
func P2PStateKey(key string) string { return statePrefixP2P + key }
