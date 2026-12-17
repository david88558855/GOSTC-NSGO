package service

import (
	"time"

	v1 "github.com/david88558855/frp-package/pkg/config/v1"
)

// startGrace 是 Start 等首次连接结果的上限：连不上就先返回 nil，
// 让后台继续连、UI 先把开关翻过去；首次就报错则立即交给界面。
const startGrace = 600 * time.Millisecond

type TunnelConfig struct {
	Common v1.ClientCommonConfig
	STCP   v1.STCPVisitorConfig
	SUDP   v1.SUDPVisitorConfig
}

type P2PConfig struct {
	Common v1.ClientCommonConfig
	XTCP   v1.XTCPVisitorConfig
	STCP   v1.STCPVisitorConfig
}
