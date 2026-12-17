package service

import (
	"errors"
	"fmt"
	"github.com/david88558855/frp-package/package/frpc"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"gopkg.in/yaml.v3"
	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// configClient 拉取隧道配置用的 HTTP 客户端：必须带超时，
// 否则管理端不回包时 run() 会永远卡住，界面上却显示「运行中」。
var configClient = &http.Client{Timeout: 15 * time.Second}

// configLimit 是配置响应体的上限，防止异常服务端把内存撑爆。
const configLimit = 1 << 20

// fetchConfig 拉取并解析隧道配置。
func fetchConfig(url string, result any) error {
	response, err := configClient.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("管理端返回 %s", response.Status)
	}
	bytes, err := io.ReadAll(io.LimitReader(response.Body, configLimit))
	if err != nil {
		return err
	}
	return yaml.Unmarshal(bytes, result)
}

type Tunnel struct {
	key      string
	generate common.GenerateUrl
	bindPort int
	bindAddr string
	life     service2.Lifecycle
}

func NewTunnel(url common.GenerateUrl, key, bindAddr string, bindPort int) *Tunnel {
	return &Tunnel{
		key:      key,
		generate: url,
		bindPort: bindPort,
		bindAddr: bindAddr,
	}
}

// stateKey 是这条服务在运行状态表里的键，带类型前缀，避免与其它类型互相覆盖。
func (svc *Tunnel) stateKey() string { return service2.TunnelStateKey(svc.key) }

func (svc *Tunnel) Start() error {
	if !service2.State.Begin(svc.stateKey()) {
		return errors.New("私有隧道已在运行中")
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
				common.Logger.AddLog("client", svc.key+"私有隧道异常停止，等待5秒重试，err:"+err.Error())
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

func (svc *Tunnel) Stop() {
	service2.State.Set(svc.stateKey(), false)
	svc.life.Stop()
}

func (svc *Tunnel) IsRunning() bool {
	return service2.State.Get(svc.stateKey())
}

func (svc *Tunnel) run(gen int) error {
	if svc.key == "" {
		return errors.New("please entry key")
	}
	config, err := svc.loadConfig(svc.generate.HttpUrl() + "/api/v1/public/frp/visitorTunnel?key=" + svc.key)
	if err != nil {
		return err
	}
	var visitorCfgs []v1.VisitorConfigurer
	if config.STCP.Name != "" {
		config.STCP.BindAddr = svc.bindAddr
		config.STCP.BindPort = svc.bindPort
		config.STCP.Plugin = v1.TypedVisitorPluginOptions{}
		// frpc.NewService 不会替 visitor 调 Complete()，校验前必须手动补全默认值。
		config.STCP.Complete()
		visitorCfgs = append(visitorCfgs, &config.STCP)
	}
	if config.SUDP.Name != "" {
		config.SUDP.BindAddr = svc.bindAddr
		config.SUDP.BindPort = svc.bindPort
		config.SUDP.Plugin = v1.TypedVisitorPluginOptions{}
		config.SUDP.Complete()
		visitorCfgs = append(visitorCfgs, &config.SUDP)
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

func (svc *Tunnel) loadConfig(url string) (result TunnelConfig, err error) {
	err = fetchConfig(url, &result)
	return result, err
}
