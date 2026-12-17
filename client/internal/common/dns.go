package common

import (
	"context"
	"net"
	"time"
)

func init() {
	fixDNSResolver()
}

// dnsProbeHost 用来判断解析器能不能用。
//
// 刻意不用 google.com：国内网络下它本来就解析不了，会把「能用的系统 DNS」
// 误判成坏的，然后换成连不上的 8.8.8.8，结果是所有域名都解析失败。
const dnsProbeHost = "example.com"

// fixDNSResolver 只在系统解析器确实不可用、而且换上的解析器确实能用时才替换它，
// 绝不把一个能用的解析器换成更差的。两个探测并行跑，最坏也就多等一秒。
func fixDNSResolver() {
	if net.DefaultResolver == nil {
		return
	}
	fallback := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr == "127.0.0.1:53" || addr == "[::1]:53" {
				addr = "8.8.8.8:53"
			}
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
	probe := func(r *net.Resolver) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, err := r.LookupHost(ctx, dnsProbeHost)
		return err
	}

	var defaultErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		defaultErr = probe(net.DefaultResolver)
	}()
	fallbackErr := probe(fallback)
	<-done

	// 系统解析器能用，或者换上的解析器也一样不能用：都保持原样。
	if defaultErr == nil || fallbackErr != nil {
		return
	}
	net.DefaultResolver = fallback
}
