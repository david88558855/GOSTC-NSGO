package service

import (
	"errors"
	"github.com/david88558855/frp-package/package/frpc"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
	"net/url"
	"os"
	"sync"
	"time"
)

type P2P struct {
	key      string
	generate common.GenerateUrl
	bindPort int
	bindAddr string
	life     service2.Lifecycle
	opMu     sync.Mutex
}

func NewP2P(url common.GenerateUrl, key, bindAddr string, bindPort int) *P2P {
	return &P2P{
		key:      key,
		generate: url,
		bindPort: bindPort,
		bindAddr: bindAddr,
	}
}

// stateKey 是这条服务在运行状态表里的键，带类型前缀，避免与其它类型互相覆盖。
func (svc *P2P) stateKey() string { return service2.P2PStateKey(svc.key) }

func (svc *P2P) Start() error {
	svc.opMu.Lock()
	if !service2.State.Begin(svc.stateKey()) {
		svc.opMu.Unlock()
		return errors.New("P2P隧道已在运行中")
	}
	gen := svc.life.Begin()

	first := make(chan error, 1)
	go func() {
		err := service2.SafeRun(func() error { return svc.run(gen) })
		select {
		case first <- err:
		default:
		}
		// 连上之后又断开：只要这一代还在，就每 5 秒重连一次。
		for svc.life.Current(gen) && service2.State.Get(svc.stateKey()) {
			err := service2.SafeRun(func() error { return svc.run(gen) })
			if !svc.life.Current(gen) || !service2.State.Get(svc.stateKey()) {
				break
			}
			if err != nil {
				common.Logger.AddLog("client", svc.key+"P2P隧道异常停止，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			} else {
				// 正常断开时留一点间隔，避免极端情况下空转重连。
				time.Sleep(time.Second)
			}
		}
	}()
	svc.opMu.Unlock()

	select {
	case err := <-first:
		if err != nil {
			// 首次连接就失败：只停自己这一代，避免旧代次的错误误停新一代。
			if svc.life.StopGen(gen) {
				service2.State.Set(svc.stateKey(), false)
			}
			return err
		}
		return nil
	case <-time.After(startGrace):
		return nil
	}
}

func (svc *P2P) Stop() {
	svc.opMu.Lock()
	defer svc.opMu.Unlock()
	service2.State.Set(svc.stateKey(), false)
	svc.life.Stop()
}

func (svc *P2P) IsRunning() bool {
	return service2.State.Get(svc.stateKey())
}

func (svc *P2P) run(gen int) error {
	if !svc.life.Current(gen) || !service2.State.Get(svc.stateKey()) {
		return nil
	}
	if svc.key == "" {
		return errors.New("please entry key")
	}
	config, err := svc.loadConfig(svc.generate.HttpUrl() + "/api/v1/public/frp/visitorP2P?key=" + url.QueryEscape(svc.key))
	if err != nil {
		return err
	}
	visitorCfgs := svc.buildVisitorConfigs(config)
	if len(visitorCfgs) == 0 {
		// 管理端没有为这个密钥下发任何转发规则：连上去也没有意义，
		// 直接报错，界面上能看出是密钥或服务端的问题。
		return errors.New("管理端没有为这个密钥下发转发规则")
	}
	config.Common.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	// core 只在这一轮 run 里用，停止回调直接闭包捕获它：
	// 不再经由结构体字段，Stop 与 run 之间也就没有共享状态可抢。
	core, err := frpc.NewService(config.Common, nil, visitorCfgs)
	if err != nil {
		return err
	}
	if err := core.Start(); err != nil {
		return err
	}
	var once sync.Once
	svc.life.SetStop(gen, func() {
		once.Do(func() { core.Stop() })
	})
	core.Wait()
	return nil
}

// buildVisitorConfigs 把管理端下发的配置转成 frp 的 visitor 列表。
//
// STCP 是 XTCP 打洞失败时的回落通道：只接收 XTCP 转来的连接，不单独监听端口。
// bindPort=-1 是 frp 约定的「只接收转来连接、不监听」，0 会被校验拒绝
// （bind port is required）。
func (svc *P2P) buildVisitorConfigs(config P2PConfig) []v1.VisitorConfigurer {
	var visitorCfgs []v1.VisitorConfigurer
	if config.STCP.Name != "" {
		config.STCP.Plugin = v1.TypedVisitorPluginOptions{}
		config.STCP.BindPort = -1
		// frpc.NewService 这条编程式入口不会替 visitor 调 Complete()，
		// 必须在校验前手动补默认值。
		config.STCP.Complete()
		visitorCfgs = append(visitorCfgs, &config.STCP)
	}
	if config.XTCP.Name != "" {
		config.XTCP.BindAddr = svc.bindAddr
		config.XTCP.BindPort = svc.bindPort
		config.XTCP.Plugin = v1.TypedVisitorPluginOptions{}
		// Complete() 会把空的 protocol 补成 quic，否则校验报
		// "protocol should be kcp or quic"，P2P 隧道起不来。
		config.XTCP.Complete()
		visitorCfgs = append(visitorCfgs, &config.XTCP)
	}
	return visitorCfgs
}

func (svc *P2P) loadConfig(url string) (result P2PConfig, err error) {
	err = fetchConfig(url, &result)
	return result, err
}
