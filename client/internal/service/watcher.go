package service

import (
	"crypto/tls"
	"fmt"
	"github.com/fatedier/golib/log"
	"github.com/lesismal/arpc"
	"github.com/radovskyb/watcher"
	"gostc-sub/gui/global"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func certWatcher(client *arpc.Client) (done func()) {
	certpath, _ := filepath.Abs(global.BasePath + "/data/certs")
	_ = os.MkdirAll(certpath, 0755)
	w := watcher.New()
	w.SetMaxEvents(1)
	w.FilterOps(
		watcher.Create,
		watcher.Write,
		watcher.Rename,
		watcher.Chmod,
		watcher.Move,
	)
	if err := w.AddRecursive(certpath); err != nil {
		// 目录不可用（例如装在只读位置）：直接不启动 watcher，
		// 不要先开事件循环再返回，否则那个协程永远等不到关闭信号。
		log.Warn("watcher certificate directory failed", err)
		return nil
	}

	// Start 正常会一直阻塞到 Close；只有参数错或已在运行时才会立刻返回错误。
	// 用 channel 接这个早期错误，避免跨 goroutine 共享 err（data race）。
	startErr := make(chan error, 1)
	go func() {
		if err := w.Start(time.Second); err != nil {
			log.Warn("watcher certificate directory failed", err)
			startErr <- err
		}
	}()
	select {
	case <-startErr:
		// 启动阶段就失败了。
		return nil
	case <-time.After(time.Second):
		// 跑过一秒没报错，视为启动成功（Start 此后一直阻塞，不会再返回）。
	}

	go func() {
		for {
			select {
			case e := <-w.Event:
				if e.Path == certpath {
					continue
				}
				// 跳过不符合的目录
				if len(strings.Split(e.Name(), "/")) > 1 {
					continue
				}
				fmt.Println("域名：", e.Name())
				certFile := e.Path + "/cert.pem"
				keyFile := e.Path + "/cert.key"

				certStat, err := os.Stat(certFile)
				if err != nil {
					continue
				}
				if certStat.IsDir() {
					continue
				}
				keyStat, err := os.Stat(keyFile)
				if err != nil {
					continue
				}
				if keyStat.IsDir() {
					continue
				}
				if certStat.Size() > 1024*128 || keyStat.Size() > 1024*128 {
					log.Warn("the file size exceeds 128KB")
					continue
				}
				certFileBytes, err := os.ReadFile(certFile)
				if err != nil {
					continue
				}
				keyFileBytes, err := os.ReadFile(keyFile)
				if err != nil {
					continue
				}
				if _, err := tls.X509KeyPair(certFileBytes, keyFileBytes); err != nil {
					log.Warn("certificate verification failed.", err)
					continue
				}
				var reply string
				if err := client.Call("rpc/client/host_set_domain_certs", map[string]string{
					"domain": e.Name(),
					"cert":   string(certFileBytes),
					"key":    string(keyFileBytes),
				}, &reply, time.Second*10); err != nil {
					log.Warn("failed to upload certificate.", e.Name(), certFile, keyFile)
					continue
				}
				if reply != "success" {
					log.Warn("failed to upload certificate.", e.Name(), reply)
					continue
				}
			case _ = <-w.Error:
				time.Sleep(time.Second)
				_ = os.MkdirAll(certpath, 0755)
				time.Sleep(time.Second)
				if err := w.AddRecursive(certpath); err != nil {
					log.Warn("watcher certificate directory failed", err)
					return
				}
			case <-w.Closed:
				return
			}
		}
	}()
	log.Info("watcher certificate directory success")
	done = func() {
		w.Close()
	}
	return done
}
