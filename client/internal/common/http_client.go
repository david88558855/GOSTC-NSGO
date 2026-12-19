package common

import (
	"crypto/tls"
	"net/http"
	"time"
)

// TLS 信任策略（全局统一）：
//
// 管理端「TLS 免配置」默认签的是自签证书，系统根证书池里没有它。
// 客户端访问管理端/中转节点的所有链路都必须跳过证书校验，否则
// 会出现「控制台连得上、服务起不来」（x509: certificate signed by unknown authority）：
//   1. 地址重定向探测      url.go 的 parseUrl
//   2. RPC 的 WebSocket 拨号  pkg/rpc_protocol/websocket 的 Dial
//   3. 拉取隧道/P2P 配置   internal/service/visitor 的 fetchConfig
//   4. 节点域名下发请求    internal/service/event 的 domainRequestDo
//   5. frp 内部连接       frp-package 的 transport.newClientTLSConfig
//      （trustedCaFile 为空且 useSystemCa 未开启时默认 InsecureSkipVerify=true）
//
// 前 4 条统一走这里的 tls.Config，第 5 条由 frp-package 自己构造；
// 因此不能让下发或本地配置里出现 trustedCaFile / useSystemCa / certFile，
// 否则 frp 会重新打开严格校验。修改任何一条链路时都必须回头看这里。

// InsecureMinTLSVersion 是全局统一的最低 TLS 版本。
const InsecureMinTLSVersion = tls.VersionTLS12

// InsecureTLSConfig 返回客户端全局统一的 TLS 配置：
// 跳过证书校验（配合自签证书控制台），最低 TLS 1.2。
// 返回新副本，调用方可以继续改字段，不影响其它链路。
func InsecureTLSConfig() *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true, // 自签证书：全局统一跳过校验
		MinVersion:         InsecureMinTLSVersion,
	}
}

// insecureTransport 与 http.DefaultTransport 的差别只在 TLS：
// 使用 InsecureTLSConfig，其余（代理环境变量、连接池、超时）保持一致。
var insecureTransport = &http.Transport{
	TLSClientConfig:       InsecureTLSConfig(),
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
