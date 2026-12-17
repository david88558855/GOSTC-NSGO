package service

import (
	"errors"
	"github.com/david88558855/frp-package/package/frpc"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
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
	if !service2.State.Begin(svc.stateKey()) {
		return errors.New("P2P隧道已在运行中")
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
		for svc.life.Current(gen) && service2.State.Get(svc.stateKey()) {
			if err := svc.run(gen); err != nil {
				common.Logger.AddLog("client", svc.key+"P2P隧道异常停止，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			}
		}
	}()

	select {
	case err := <-first:
		if err != nil {
			// 首次连接就失败：停掉这一代，把错误交给界面，界面上的开关保持关闭。
			svc.life.Stop()
			service2.State.Set(svc.stateKey(), false)
			return err
		}
		return nil
	case <-time.After(2 * time.Second):
		return nil
	}
}

func (svc *P2P) Stop() {
	service2.State.Set(svc.stateKey(), false)
	svc.life.Stop()
}

func (svc *P2P) IsRunning() bool {
	return service2.State.Get(svc.stateKey())
}

func (svc *P2P) run(gen int) error {
	if svc.key == "" {
		return errors.New("please entry key")
	}
	config, err := svc.loadConfig(svc.generate.HttpUrl() + "/api/v1/public/frp/visitorP2P?key=" + svc.key)
	if err != nil {
		return err
	}
	var visitorCfgs []v1.VisitorConfigurer
	if config.STCP.Name != "" {
		config.STCP.Plugin = v1.TypedVisitorPluginOptions{}
		// frpc.NewService 这条编程式入口不会替 visitor 调 Complete()，
		// 必须在校验前手动补默认值：XTCP 的 protocol 为空会被校验成
		// "protocol should be kcp or quic"，Complete() 会补成 quic。
		config.STCP.Complete()
		visitorCfgs = append(visitorCfgs, &config.STCP)
	}
	if config.XTCP.Name != "" {
		config.XTCP.BindAddr = svc.bindAddr
		config.XTCP.BindPort = svc.bindPort
		config.XTCP.Plugin = v1.TypedVisitorPluginOptions{}
		config.XTCP.Complete()
		visitorCfgs = append(visitorCfgs, &config.XTCP)
	}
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

func (svc *P2P) loadConfig(url string) (result P2PConfig, err error) {
	err = fetchConfig(url, &result)
	return result, err
}
