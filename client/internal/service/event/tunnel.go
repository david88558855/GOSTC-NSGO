package event

import (
	service "github.com/david88558855/frp-package/package"
	"github.com/david88558855/frp-package/package/frpc"
	v1 "github.com/david88558855/frp-package/pkg/config/v1"
	"github.com/lesismal/arpc"
	"os"
	"time"
)

func TunnelHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("tunnel_config", func(c *arpc.Context) {
		var req TunnelConfig
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}

		if !checkUpdate(req.Key, req.UpdateTag) {
			_ = c.Write("success")
			return
		}

		var proxyCfgs []v1.ProxyConfigurer
		if req.STCP.Name != "" {
			proxyCfgs = append(proxyCfgs, req.STCP.To())
		}
		if req.SUDP.Name != "" {
			proxyCfgs = append(proxyCfgs, req.SUDP.To())
		}
		service.Del(req.Key)
		time.Sleep(time.Second)
		req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
		forceInsecureClientTLS(&req.BaseCfg)
		svc, err := frpc.NewService(req.BaseCfg, proxyCfgs, nil)
		if err != nil {
			_ = c.Write(err)
			return
		}
		if err := startFrpc(svc); err != nil {
			_ = c.Write(err.Error())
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
