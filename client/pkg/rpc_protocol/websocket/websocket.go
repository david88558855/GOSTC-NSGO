// Copyright 2020 lesismal. All rights reserved.
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package websocket

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"gostc-sub/internal/common"
)

var (
	// ErrClosed .
	ErrClosed = errors.New("websocket listener closed")
	// ErrInvalidMessage .
	ErrInvalidMessage = errors.New("invalid message")
	// ErrInvalidMessageType .
	ErrInvalidMessageType = errors.New("invalid message type")
)

// Listener .
type Listener struct {
	addr     net.Addr
	upgrader *websocket.Upgrader
	chAccept chan net.Conn
	chClose  chan struct{}
	closed   uint32
}

// Handler .
func (ln *Listener) Handler(w http.ResponseWriter, r *http.Request) {
	c, err := ln.upgrader.Upgrade(w, r, nil)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	wsc := &Conn{Conn: c, chHandler: make(chan func(), 1)}
	select {
	case ln.chAccept <- wsc:
	case <-ln.chClose:
		c.Close()
	}
}

// Close .
func (ln *Listener) Close() error {
	if atomic.CompareAndSwapUint32(&ln.closed, 0, 1) {
		close(ln.chClose)
	}
	return nil
}

// Addr .
func (ln *Listener) Addr() net.Addr {
	return ln.addr
}

// Accept .
func (ln *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-ln.chAccept:
		return c, nil
	case <-ln.chClose:
	}
	return nil, ErrClosed
}

// Conn wraps websocket.Conn to net.Conn
type Conn struct {
	*websocket.Conn
	chHandler chan func()
	buffer    []byte
}

// HandleWebsocket .
func (c *Conn) HandleWebsocket(handler func()) {
	select {
	case c.chHandler <- handler:
	default:
	}
}

// Read .
func (c *Conn) Read(b []byte) (int, error) {
	var (
		err error
	)
	if len(c.buffer) == 0 {
		_, c.buffer, err = c.ReadMessage()
		if err != nil {
			return 0, err
		}
	}

	cbl := len(c.buffer)
	if cbl <= len(b) {
		copy(b[:cbl], c.buffer)
		c.buffer = nil
		return cbl, nil
	}
	copy(b, c.buffer[:len(b)])
	c.buffer = c.buffer[len(b):]
	return len(b), nil
}

// Write .
func (c *Conn) Write(b []byte) (int, error) {
	err := c.WriteMessage(websocket.BinaryMessage, b)
	if err == nil {
		return len(b), nil
	}
	return 0, err
}

// SetDeadline .
func (c *Conn) SetDeadline(t time.Time) error {
	err := c.SetReadDeadline(t)
	if err != nil {
		return err
	}
	return c.SetWriteDeadline(t)
}

// Listen wraps websocket listen
func Listen(addr string, upgrader *websocket.Upgrader) (net.Listener, error) {
	tcpAddr, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		return nil, err
	}
	if upgrader == nil {
		upgrader = &websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		}
	}
	ln := &Listener{
		addr:     tcpAddr,
		upgrader: upgrader,
		chAccept: make(chan net.Conn, 4096),
		chClose:  make(chan struct{}),
	}
	return ln, nil
}

// Dial wraps websocket dial
func Dial(url string, header http.Header, args ...interface{}) (net.Conn, error) {
	// 不能直接改 websocket.DefaultDialer：那是全局共享对象，改了会污染同进程里
	// 其他 websocket 调用方，并发拨号时还会产生数据竞态。
	// 每次拨号复制一份 dialer，只在本连接上使用全局统一的跳过证书校验策略
	// （与 internal/common.InsecureTLSConfig 一致；管理端免配置自签）。
	// 无论调用方传不传自定义 Dialer，都下挂统一的跳过证书校验策略：
	// 只覆盖信任相关字段，保留调用方自定义的其它选项（如代理、超时）。
	dialer := *websocket.DefaultDialer
	if len(args) > 0 {
		if d, ok := args[0].(*websocket.Dialer); ok && d != nil {
			dialer = *d
		}
	}
	if dialer.TLSClientConfig != nil {
		dialer.TLSClientConfig = dialer.TLSClientConfig.Clone()
	} else {
		dialer.TLSClientConfig = &tls.Config{}
	}
	dialer.TLSClientConfig.InsecureSkipVerify = true
	if dialer.TLSClientConfig.MinVersion < common.InsecureMinTLSVersion {
		dialer.TLSClientConfig.MinVersion = common.InsecureMinTLSVersion
	}
	c, _, err := dialer.Dial(url, header)
	if err != nil {
		return nil, err
	}
	return &Conn{Conn: c}, nil
}
