package service

import (
	"errors"
	"github.com/david88558855/frp-package/package"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/common"
	"gostc-sub/internal/service/event"
	"gostc-sub/pkg/rpc_protocol/websocket"
	"net"
	"net/http"
	"sync"
	"time"
)

// startGrace 是 Start 等首次连接结果的时间：连上了就返回 nil，
// 短时间内连不上也先返回 nil（后台继续连），首次就报错则立刻把错误交给界面。
// UI 开关已改成乐观更新，不必在这里久等；缩短到 600ms 只为尽快把结果交给界面。
const startGrace = 600 * time.Millisecond

type Client struct {
	key          string
	generate     common.GenerateUrl
	svcMap       *sync.Map
	svcUpdateMap *sync.Map
	life         Lifecycle
}

func NewClient(url common.GenerateUrl, key string) *Client {
	return &Client{
		key:          key,
		generate:     url,
		svcMap:       &sync.Map{},
		svcUpdateMap: &sync.Map{},
	}
}

// stateKey 是这条服务在运行状态表里的键，带类型前缀，避免与隧道互相覆盖。
func (svc *Client) stateKey() string { return ClientStateKey(svc.key) }

func (svc *Client) Start() error {
	if !State.Begin(svc.stateKey()) {
		return errors.New("客户端已在运行中")
	}
	gen := svc.life.Begin()

	first := make(chan error, 1)
	go func() {
		err := svc.run(gen)
		select {
		case first <- err:
		default:
		}
		// 连上之后又断开：只要这一代还在，就每 5 秒重连一次。
		for svc.life.Current(gen) && State.Get(svc.stateKey()) {
			if err := svc.run(gen); err != nil {
				common.Logger.AddLog("client", svc.key+"客户端连接异常断开，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			}
		}
	}()

	select {
	case err := <-first:
		if err != nil {
			// 首次连接就失败：停掉这一代，把错误交给界面，界面上的开关保持关闭。
			svc.life.Stop()
			State.Set(svc.stateKey(), false)
			return err
		}
		return nil
	case <-time.After(startGrace):
		return nil
	}
}

func (svc *Client) Stop() {
	State.Set(svc.stateKey(), false)
	svc.life.Stop()
	svc.svcMap.Range(func(key, value any) bool {
		service.Del(key.(string))
		return true
	})
}

func (svc *Client) IsRunning() bool {
	return State.Get(svc.stateKey())
}

func (svc *Client) run(gen int) error {
	if svc.key == "" {
		return errors.New("please entry key")
	}
	client, err := arpc.NewClient(func() (net.Conn, error) {
		return websocket.Dial(svc.generate.WsUrl()+"/rpc/ws", http.Header{
			"key": []string{svc.key},
		})
	})
	if err != nil {
		return err
	}
	// run 返回时一定要把连接收掉，否则 arpc 会在后台继续重连，
	// 下一轮 run 又建一条连接，服务器上就挂着两条。
	defer client.Stop()

	client.Handler.SetReadTimeout(time.Second * 50)
	// 带缓冲且不阻塞：断开事件可能早于读它的人，也可能来两次。
	stopChan := make(chan struct{}, 1)
	client.Handler.HandleDisconnected(func(client *arpc.Client) {
		select {
		case stopChan <- struct{}{}:
		default:
		}
	})
	// 连接成功，发送注册请求
	client.Handler.HandleConnected(func(client *arpc.Client) {
		var data = map[string]string{
			"key":     svc.key,
			"version": common.VERSION,
		}
		var reply string
		if err := client.Call("rpc/client/reg", data, &reply, time.Second*5); err != nil {
			common.Logger.AddLog("client", svc.key+"注册失败："+err.Error())
			client.Stop()
			return
		}
		if reply != "success" {
			common.Logger.AddLog("client", svc.key+"注册失败："+reply)
			client.Stop()
			return
		}
	})

	// 注册事件
	var callback = func(key, updateTag string) {
		svc.svcMap.Store(key, true)
		svc.svcUpdateMap.Store(key, updateTag)
	}
	// true:allowUpdate false:denyUpdate
	var checkUpdate = func(key, updateTag string) bool {
		if updateTag == "" {
			return true
		}
		value, ok := svc.svcUpdateMap.Load(key)
		if !ok {
			return true
		}
		u, ok := value.(string)
		if !ok {
			return true
		}
		return u != updateTag
	}
	event.PortCheckHandle(client)
	event.HostHandle(client, callback, checkUpdate)
	event.ForwardHandle(client, callback, checkUpdate)
	event.TunnelHandle(client, callback, checkUpdate)
	event.ProxyHandle(client, callback, checkUpdate)
	event.P2PHandle(client, callback, checkUpdate)
	event.CustomCfgHandle(client, callback, checkUpdate)
	event.StopHandle(client, func() {
		svc.Stop()
	})
	event.RemoveHandle(client, func(key string) {
		svc.svcMap.Delete(key)
		svc.svcUpdateMap.Delete(key)
	})
	go svc.ping(client)
	// 开启证书目录变动监听
	certWatcherDone := certWatcher(client)
	var once sync.Once
	svc.life.SetStop(gen, func() {
		once.Do(func() {
			if certWatcherDone != nil {
				certWatcherDone()
			}
			client.Stop()
		})
	})
	<-stopChan
	return nil
}

func (svc *Client) ping(client *arpc.Client) {
	for {
		time.Sleep(time.Second * 15)
		if err := client.CheckState(); err != nil {
			if !errors.Is(err, arpc.ErrClientReconnecting) {
				return
			}
		} else {
			_ = client.CallAsync("rpc/client/ping", nil, func(c *arpc.Context, err error) {}, time.Second*5)
		}
	}
}
