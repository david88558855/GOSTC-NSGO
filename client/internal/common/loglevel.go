package common

import (
	"io"
	"os"
	"sync"

	frpLog "github.com/david88558855/frp-package/pkg/util/log"
	log2 "github.com/fatedier/golib/log"
	arpcLog "github.com/lesismal/arpc/log"
)

// 日志级别的运行期调整。
//
// internal/service 的 init 只在启动时从环境变量读一次级别；界面上的
// 「设置 → 日志级别」要能随时改，所以这里保留 init 装好的写入器，
// 之后只换级别。xlog 每次写日志都读 frpLog.Logger 这个包变量，
// 所以重赋值对已经建立的连接同样生效。

var (
	logMu     sync.Mutex
	logWriter io.Writer
)

// SetLogWriter 记录 init 装配好的多路写入器，供 SetLogLevel 复用。
func SetLogWriter(w io.Writer) {
	logMu.Lock()
	defer logMu.Unlock()
	logWriter = w
}

// LogWriter 返回当前的多路写入器，未设置时退回控制台。
func LogWriter() io.Writer {
	logMu.Lock()
	defer logMu.Unlock()
	if logWriter == nil {
		return os.Stdout
	}
	return logWriter
}

// SetLogLevel 运行期调整日志级别：error、info 或 debug。
// 未知级别按 info 处理，与启动时的默认一致。
func SetLogLevel(level string) {
	var arpcLevel = arpcLog.LevelDebug
	var frpLevel = log2.InfoLevel
	switch level {
	case "error":
		arpcLevel = arpcLog.LevelError
		frpLevel = log2.ErrorLevel
	case "debug":
		arpcLevel = arpcLog.LevelDebug
		frpLevel = log2.DebugLevel
	default:
		arpcLevel = arpcLog.LevelDebug
		frpLevel = log2.InfoLevel
	}

	arpcLog.SetLevel(arpcLevel)
	// WithOptions 克隆一个 Logger，只换级别，保留原有的写入器与调用者信息。
	frpLog.Logger = frpLog.Logger.WithOptions(
		log2.WithOutput(LogWriter()),
		log2.WithLevel(frpLevel),
	)
}
