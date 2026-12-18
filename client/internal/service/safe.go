package service

import "fmt"

// SafeRun 执行一次连接流程并兜住 panic。
//
// 后台协程里的 panic 会直接结束整个进程（安卓上就是闪退），
// 不能让一次意外的空指针把整个 App 带走：这里把 panic 转成普通错误，
// 交给上层的重连循环记录日志并重试。
func SafeRun(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("连接协程崩溃：%v", r)
		}
	}()
	return fn()
}
