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
	// opMu 让「Start 建立新一代」与「Stop 停当代」串行执行，
	// 避免 Stop 在 Start 的 Begin 之间穿插把刚启动的新一代误停。
	opMu sync.Mutex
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
	svc.opMu.Lock()
	if !State.Begin(svc.stateKey()) {
		svc.opMu.Unlock()
		return errors.New("客户端已在运行中")
	}
	gen := svc.life.Begin()

	first := make(chan error, 1)
	go func() {
		err := SafeRun(func() error { return svc.run(gen) })
		select {
		case first <- err:
		default:
		}
		// 连上之后又断开：只要这一代还在，就每 5 秒重连一次。
		for svc.life.Current(gen) && State.Get(svc.stateKey()) {
			err := SafeRun(func() error { return svc.run(gen) })
			if !svc.life.Current(gen) || !State.Get(svc.stateKey()) {
				break
			}
			if err != nil {
				common.Logger.AddLog("client", svc.key+"客户端连接异常断开，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			} else {
				// 连接被对端正常关闭：留一点间隔再重连，避免极端情况下空转重连。
				time.Sleep(time.Second)
			}
		}
	}()
	svc.opMu.Unlock()

	select {
	case err := <-first:
		if err != nil {
			// 首次连接就失败：只停自己这一代。若用户已经快速关掉又重开，
			// 新一代已经启动，旧代的错误不能把新一代也停掉。
			if svc.life.StopGen(gen) {
				State.Set(svc.stateKey(), false)
			}
			return err
		}
		return nil
	case <-time.After(startGrace):
		return nil
	}
}

func (svc *Client) Stop() {
	svc.opMu.Lock()
	defer svc.opMu.Unlock()
	State.Set(svc.stateKey(), false)
	svc.life.Stop()
	// 不仅要移除已运行的代理，还要清掉用来去重的 updateTag：
	// 否则再次启动时服务端用相同 updateTag 重发配置，会被 checkUpdate
	// 当成「已应用」跳过，代理就再也起不来了。
	svc.svcMap.Range(func(key, _ any) bool {
		service.Del(key.(string))
		return true
	})
	svc.svcMap.Clear()
	svc.svcUpdateMap.Clear()
}

func (svc *Client) IsRunning() bool {
	return State.Get(svc.stateKey())
}

func (svc *Client) run(gen int) error {
	if !svc.life.Current(gen) || !State.Get(svc.stateKey()) {
		return nil
	}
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
		// 服务端要求停止：异步再确认本代次仍有效后停服务。
		// 不能在回调里直接 svc.Stop()：用户同时点停止时 Stop 持有 opMu 并可能
		// 正卡在 client.Stop 等回调返回，同步回调会互相等待形成死锁。
		go func() {
			if svc.life.Current(gen) {
				svc.Stop()
			}
		}()
	})
	event.RemoveHandle(client, func(key string) {
		svc.svcMap.Delete(key)
		svc.svcUpdateMap.Delete(key)
	})
	go svc.ping(client)
	// 开启证书目录变动监听
	certWatcherDone := certWatcher(client)
	// 断线退出（或这一代被取代）时也要关掉 watcher，否则每次重连都会漏一个。
	// watcher.Close 可重复调用，不会和 Stop 里的关闭冲突。
	defer func() {
		if certWatcherDone != nil {
			certWatcherDone()
		}
	}()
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
