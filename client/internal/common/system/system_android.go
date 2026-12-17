// Copyright 2024 The frp Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package system

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"time"
)

func EnableCompatibilityMode() {
	fixTimezone()
	fixDNSResolver()
}

// fixTimezone is used to try our best to fix timezone issue on some Android devices.
func fixTimezone() {
	out, err := exec.Command("/system/bin/getprop", "persist.sys.timezone").Output()
	if err != nil {
		return
	}
	loc, err := time.LoadLocation(strings.TrimSpace(string(out)))
	if err != nil {
		return
	}
	time.Local = loc
}

// dnsProbeHost 是判断解析器能否用的探测域名。
// 不用 google.com：国内网络下它本来就解析不了，会把可用的系统 DNS 误判成坏的，
// 然后换成连不上的 8.8.8.8，结果是所有域名都解析失败、服务连不上。
const dnsProbeHost = "example.com"

// fixDNSResolver 只在系统解析器确实不可用、且换上的备用解析器确实能用时才替换。
// 这是 golang 在 Android 上拿不到默认 DNS 服务器时的兜底；绝不能把一个能用的
// 解析器换成更差的。两层修复（internal/common 与本函数）都按这个策略，互不误伤。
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

	defaultErr := probe(net.DefaultResolver)
	// 系统解析器能用就不动；只有它坏了才考虑备用。
	if defaultErr == nil {
		return
	}
	// 备用也一样连不上就保持原样，别把系统解析器换成另一个坏的。
	if probe(fallback) != nil {
		return
	}
	net.DefaultResolver = fallback
}
