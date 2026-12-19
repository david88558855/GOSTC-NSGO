package service

import (
	"errors"
	service "github.com/david88558855/frp-package/package"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/common"
	"gostc-sub/internal/service/event"
	"gostc-sub/pkg/rpc_protocol/websocket"
	"net"
	"net/http"
	"sync"
	"time"
)

type Node struct {
	key          string
	proxyBaseUrl string
	generate     common.GenerateUrl
	svcMap       *sync.Map
	svcUpdateMap *sync.Map
	life         Lifecycle
	opMu         sync.Mutex
}

func NewNode(url common.GenerateUrl, key, proxyBaseUrl string) *Node {
	return &Node{
		key:          key,
		proxyBaseUrl: proxyBaseUrl,
		svcMap:       &sync.Map{},
		svcUpdateMap: &sync.Map{},
		generate:     url,
	}
}

// stateKey 是这条服务在运行状态表里的键，带类型前缀，避免与其它类型互相覆盖。
func (svc *Node) stateKey() string { return ClientStateKey(svc.key) }

func (svc *Node) Start() error {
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
		for svc.life.Current(gen) && State.Get(svc.stateKey()) {
			err := SafeRun(func() error { return svc.run(gen) })
			if !svc.life.Current(gen) || !State.Get(svc.stateKey()) {
				break
			}
			if err != nil {
				common.Logger.AddLog("client", svc.key+"节点连接异常断开，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			} else {
				time.Sleep(time.Second)
			}
		}
	}()
	svc.opMu.Unlock()

	select {
	case err := <-first:
		if err != nil {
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

func (svc *Node) Stop() {
	svc.opMu.Lock()
	defer svc.opMu.Unlock()
	State.Set(svc.stateKey(), false)
	svc.life.Stop()
	svc.svcMap.Range(func(key, _ any) bool {
		service.Del(key.(string))
		return true
	})
	svc.svcMap.Clear()
	svc.svcUpdateMap.Clear()
}

func (svc *Node) IsRunning() bool {
	return State.Get(svc.stateKey())
}

func (svc *Node) run(gen int) (err error) {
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
	defer client.Stop()
	//client.Keepalive(time.Second * 15)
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
		if svc.proxyBaseUrl != "" {
			data["domain"] = "1"
		}
		var reply string
		if err := client.Call("rpc/node/reg", data, &reply, time.Second*5); err != nil {
			client.Stop()
			return
		}
		if reply != "success" {
			common.Logger.AddLog("Node", svc.key+"注册失败："+reply)
			client.Stop()
		}
	})

	// 注册事件
	if err := InitMetrics(client); err != nil {
		return err
	}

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

	event.ServerHandle(client, svc.generate.HttpUrl(), callback, checkUpdate)
	event.PortCheckHandle(client)
	event.ServerDomainHandle(client, svc.proxyBaseUrl)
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
	go svc.ping(client)
	var once sync.Once
	svc.life.SetStop(gen, func() {
		once.Do(func() { client.Stop() })
	})
	<-stopChan
	return nil
}

func (svc *Node) ping(client *arpc.Client) {
	for {
		time.Sleep(time.Second * 15)
		if err := client.CheckState(); err != nil {
			if !errors.Is(err, arpc.ErrClientReconnecting) {
				return
			}
		} else {
			_ = client.CallAsync("rpc/node/ping", nil, func(c *arpc.Context, err error) {}, time.Second*5)
		}
	}
}
