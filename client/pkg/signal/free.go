package signal

import (
	"os"
	"os/signal"
	"syscall"
)

func Free() <-chan os.Signal {
	// 带缓冲：signal.Notify 不会阻塞，通道满了才会丢信号，
	// 没人接的时候至少留得住最后一个。
	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	return signalChan
}
