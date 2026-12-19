package common

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type GenerateUrl interface {
	WsUrl() string
	HttpUrl() string
}

type generate struct {
	tls     bool
	address string
	apiUrl  string
	wsUrl   string
	mu      *sync.Mutex
	expAt   int64
}

func (g *generate) WsUrl() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.expAt == 0 || time.Now().UnixNano() > g.expAt {
		g.refresh()
	}
	return g.wsUrl
}

func (g *generate) HttpUrl() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.expAt == 0 || time.Now().UnixNano() > g.expAt {
		g.refresh()
	}
	return g.apiUrl
}

func NewGenerateUrl(tls bool, address string) GenerateUrl {
	// 不在构造时解析地址：解析要发 HTTP 请求跟踪重定向，最坏 8 秒；
	// 启动恢复多条服务时串行等待会把「正在启动」拖很久。
	// 第一次取 URL 时再加锁解析（各服务在自己的 goroutine 里并发解析）。
	return &generate{
		tls:     tls,
		address: address,
		mu:      &sync.Mutex{},
	}
}

// splitScheme 去掉地址里自带的协议前缀，并返回最终是否走 TLS。
// 界面上提示「带 https:// 会自动识别协议」，这里就是兑现它的地方：
// 用户把 https://example.com 粘进来时，不能再拼成 https://https://example.com。
func splitScheme(address string, tls bool) (host string, useTLS bool) {
	address = strings.TrimSpace(address)
	lower := strings.ToLower(address)
	switch {
	case strings.HasPrefix(lower, "https://"):
		return strings.TrimSpace(address[len("https://"):]), true
	case strings.HasPrefix(lower, "http://"):
		return strings.TrimSpace(address[len("http://"):]), false
	}
	return address, tls
}

func (g *generate) refresh() {
	host, useTLS := splitScheme(g.address, g.tls)
	host = strings.TrimRight(host, "/")
	httpScheme, wsScheme := "http", "ws"
	if useTLS {
		httpScheme, wsScheme = "https", "wss"
	}

	result := parseUrl(httpScheme + "://" + host)
	parse, err := url.Parse(result)
	if err != nil || parse == nil || parse.Host == "" {
		// 地址不合法时 url.Parse 会返回 nil，绝不能直接解引用。
		// 保留一个必然连不上的值，让后续拨号把错误交给界面，而不是在这里崩掉。
		g.apiUrl = httpScheme + "://" + host
		g.wsUrl = wsScheme + "://" + host
		g.expAt = time.Now().Add(time.Second * 30).UnixNano()
		return
	}
	if parse.Scheme == "http" {
		g.apiUrl = "http://" + parse.Host
		g.wsUrl = "ws://" + parse.Host
	} else {
		g.apiUrl = "https://" + parse.Host
		g.wsUrl = "wss://" + parse.Host
	}
	g.expAt = time.Now().Add(time.Second * 30).UnixNano()
}

// 探测重定向用的 Transport 与 InsecureHTTPClient 共用同一个（见 http_client.go），
// 保证「探测地址」「RPC 拨号」「拉配置」三条链路对自签证书的信任策略完全一致。
var tr = insecureTransport

// urlTimeout 是解析重定向时的总超时。管理端挂了或故意不回包时，
// 不能让 WsUrl/HttpUrl 卡在 TCP 连接上（默认可达分钟级），
// 那样后台 run 会一直建不起连接，界面却显示「运行中」。
const urlTimeout = 8 * time.Second

func parseUrl(reqUrl string) string {
	// 最多跟随10次重定向
	maxRedirects := 10
	// 禁用自动跳转
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: tr,
		Timeout:   urlTimeout,
	}

	for i := 0; i < maxRedirects; i++ {
		resp, err := client.Get(reqUrl)
		if err != nil {
			return reqUrl
		}
		resp.Body.Close()

		//fmt.Printf("跳转 %d：%s (状态码: %d)\n", i+1, reqUrl, resp.StatusCode)

		// 检查是否为重定向
		if resp.StatusCode == http.StatusMovedPermanently || // 301
			resp.StatusCode == http.StatusFound || // 302
			resp.StatusCode == http.StatusSeeOther || // 303
			resp.StatusCode == http.StatusTemporaryRedirect || // 307
			resp.StatusCode == http.StatusPermanentRedirect { // 308

			location := resp.Header.Get("Location")
			if location == "" {
				return reqUrl
			}

			// 解析新的URL
			newURL, err := url.Parse(location)
			if err != nil {
				return reqUrl
			}
			// 处理相对URL
			baseURL, _ := url.Parse(reqUrl)
			reqUrl = baseURL.ResolveReference(newURL).String()
		} else {
			// 非重定向，结束跳转链
			return reqUrl
		}
	}
	return reqUrl
}
