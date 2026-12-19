package websocket

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// Dial 不能改写全局 websocket.DefaultDialer：那是共享对象，
// 改它会污染同进程其他调用方，并发拨号还会产生数据竞态。
func TestDialDoesNotMutateDefaultDialer(t *testing.T) {
	orig := websocket.DefaultDialer.TLSClientConfig
	if orig != nil && orig.InsecureSkipVerify {
		// 启动前提：默认 dialer 本来就不跳过校验，测试才有意义。
		t.Fatal("前置条件不成立：DefaultDialer 已跳过校验")
	}

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer ts.Close()

	url := "wss" + strings.TrimPrefix(ts.URL, "https")
	conn, err := Dial(url, http.Header{})
	if err != nil {
		t.Fatalf("自签 wss 拨号应成功，实际: %v", err)
	}
	_ = conn.Close()

	if websocket.DefaultDialer.TLSClientConfig != orig {
		t.Fatal("Dial 污染了全局 websocket.DefaultDialer.TLSClientConfig")
	}
	if orig != nil && orig.InsecureSkipVerify {
		t.Fatal("Dial 把全局 DefaultDialer 改成了跳过校验")
	}
}
