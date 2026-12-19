package common

import (
	"crypto/tls"
	"net/http"
	"time"
)

// 客户端访问管理端有三条链路：重定向探测（url.go 的 parseUrl）、
// RPC 的 WebSocket 拨号（pkg/rpc_protocol/websocket）、以及拉取隧道/P2P 配置
// 的 HTTP 请求（impl.tunnel.go 的 fetchConfig）。
//
// 管理端「TLS 免配置」默认签的是自签证书，系统根证书池里没有它。
// 前两条链路一直是跳过校验的，第三条曾经用默认 Transport（严格校验），
// 结果开着 TLS 时 P2P/隧道拉配置直接报
// x509: certificate signed by unknown authority，服务起不来。
// 三条链路必须保持同一套信任策略，否则就是「连得上控制台、连不上 P2P」。
//
// 这里的 Transport 与普通 http.DefaultTransport 的差别只在 TLS：
// InsecureSkipVerify 打开、最低 TLS 1.2，其余（代理环境变量、连接池、超时）保持一致。
var insecureTransport = &http.Transport{
	TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // 自签证书：与 parseUrl / websocket.Dial 一致的策略
		MinVersion:         tls.VersionTLS12,
	},
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          100,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
}

// InsecureHTTPClient 返回访问管理端（可能为自签 https）用的 HTTP 客户端。
// timeout 是单次请求的总超时，调用方必须传正值，避免管理端不回包时调用方永久卡住。
func InsecureHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: insecureTransport,
	}
}
