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
	"net/url"
	"os"
	"sync"
	"time"
)

// configClient 拉取隧道/P2P 配置用的 HTTP 客户端。
//
// 必须带超时：管理端不回包时 run() 会永远卡住，界面上却显示「运行中」。
// 必须复用管理端统一的信任策略（自签证书跳过校验）：管理端「TLS 免配置」
// 就是自签证书，默认 Transport 会严格校验证书，开 TLS 时这里直接报
// x509: certificate signed by unknown authority —— 表现就是
// 「控制台连得上、P2P 连不上」。
var configClient = common.InsecureHTTPClient(15 * time.Second)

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
	opMu     sync.Mutex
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
	svc.opMu.Lock()
	if !service2.State.Begin(svc.stateKey()) {
		svc.opMu.Unlock()
		return errors.New("私有隧道已在运行中")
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
				common.Logger.AddLog("client", svc.key+"私有隧道异常停止，等待5秒重试，err:"+err.Error())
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

func (svc *Tunnel) Stop() {
	svc.opMu.Lock()
	defer svc.opMu.Unlock()
	service2.State.Set(svc.stateKey(), false)
	svc.life.Stop()
}

func (svc *Tunnel) IsRunning() bool {
	return service2.State.Get(svc.stateKey())
}

func (svc *Tunnel) run(gen int) error {
	if !svc.life.Current(gen) || !service2.State.Get(svc.stateKey()) {
		return nil
	}
	if svc.key == "" {
		return errors.New("please entry key")
	}
	config, err := svc.loadConfig(svc.generate.HttpUrl() + "/api/v1/public/frp/visitorTunnel?key=" + url.QueryEscape(svc.key))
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
// frpc.NewService 这条编程式入口不会替 visitor 调 Complete()，
// 必须在构造时手动补齐监听地址并在校验前补默认值。
func (svc *Tunnel) buildVisitorConfigs(config TunnelConfig) []v1.VisitorConfigurer {
	var visitorCfgs []v1.VisitorConfigurer
	if config.STCP.Name != "" {
		config.STCP.BindAddr = svc.bindAddr
		config.STCP.BindPort = svc.bindPort
		config.STCP.Plugin = v1.TypedVisitorPluginOptions{}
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
	return visitorCfgs
}

func (svc *Tunnel) loadConfig(url string) (result TunnelConfig, err error) {
	err = fetchConfig(url, &result)
	return result, err
}
