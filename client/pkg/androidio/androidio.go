// Package androidio 让 Go 层的标准输出指向标准错误。
//
// NSGo 的安卓后端把进程的 fd 1 当作和 Java 运行时通信的协议管道
// （internal/platform/android/streams_android.go 会 Dup(1) 留着用，再把
// fd 0/1/2 都改指 stderr）。但在 nsgo.Run 执行之前，包的 init（例如
// internal/service 里的 fmt.Println("VERSION：…")）以及任何再早一点的
// 打印，写的就是 fd 1 —— 那些字节直接进了协议管道，Java 端按帧解析时
// 读到垃圾，表面就永远画不出来，用户看到的就是白屏。
//
// 这里在 init 阶段把 os.Stdout 这个 Go 变量改指 os.Stderr，不碰 fd 1 本身，
// nsgo 的 runtimeStreams 仍然能用 Dup(1) 拿到原始管道。安卓入口只要保证
// 本包在导入列表里排第一，init 就会先于其它包执行。
package androidio

import "os"

func init() {
	os.Stdout = os.Stderr
}
