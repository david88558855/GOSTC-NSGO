package event

import (
	"time"

	service "github.com/david88558855/frp-package/package"
	"github.com/david88558855/frp-package/package/frpc"
	"github.com/david88558855/frp-package/package/frps"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"github.com/lesismal/arpc"
)

// startFrpc 启动 frpc 实例：Start 在 startupGrace 内没退出就返回 nil，
// 但后台登录仍可能失败（例如配置要求 TLS 而服务端没开）。
// 这里再等一个窗口确认没有立即退出，失败就把错误返回给上层。
func startFrpc(svc *frpc.Service) error {
	if err := svc.Start(); err != nil {
		return err
	}
	time.Sleep(time.Second)
	if err, exited := svc.Err(); exited && err != nil {
		svc.Stop()
		return err
	}
	return nil
}

func CustomCfgHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("custom_cfg_config", func(c *arpc.Context) {
		var req CustomCfgConfig
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}

		if !checkUpdate(req.Key, req.UpdateTag) {
			_ = c.Write("success")
			return
		}

		service.Del(req.Key)
		time.Sleep(time.Second)
		var svc service.Service
		var err error
		switch req.Type {
		case "frps":
			svc, err = frps.NewService(v1.ServerConfig{}, frps.FromBytes([]byte(req.Content)))
			if err != nil {
				_ = c.Write(err.Error())
				return
			}
			if err := svc.Start(); err != nil {
				_ = c.Write(err.Error())
				return
			}
		case "frpc":
			content := []byte(req.Content)
			// 先解析，再在解析结果上强制跳过证书校验（与全局策略一致），
			// 最后交给 frpc.NewService。
			cfg, proxies, visitors, _, err := frpc.LoadClientConfig(content, false)
			if err != nil {
				_ = c.Write(err.Error())
				return
			}
			forceInsecureClientTLS(cfg)
			cs, err := frpc.NewService(*cfg, proxies, visitors)
			if err != nil {
				_ = c.Write(err.Error())
				return
			}
			if err := startFrpc(cs); err != nil {
				_ = c.Write(err.Error())
				return
			}
			svc = cs
		default:
			_ = c.Write("unknown type")
			return
		}

		if err := service.Set(req.Key, svc); err != nil {
			svc.Stop()
			_ = c.Write(err.Error())
			return
		}
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}
