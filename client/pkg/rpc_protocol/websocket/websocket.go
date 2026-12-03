// Copyright 2020 lesismal. All rights reserved.
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package websocket

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"gostc-sub/pkg/env"
)

var (
	// ErrClosed .
	ErrClosed = errors.New("websocket listener closed")
	// ErrInvalidMessage .
	ErrInvalidMessage = errors.New("invalid message")
	// ErrInvalidMessageType .
	ErrInvalidMessageType = errors.New("invalid message type")
)

// InsecureSkipVerify A5：控制 wss 控制面是否跳过 TLS 证书校验，默认 false（校验开启）。
// 控制面是配置推送通道，被中间人劫持等于全部隧道被劫持，故默认校验。
// 存量自签证书部署可设环境变量 GOSTC_RPC_INSECURE_SKIP_VERIFY=true 恢复旧行为（发布说明需标注此默认值变化）。
var InsecureSkipVerify = env.GetEnv("GOSTC_RPC_INSECURE_SKIP_VERIFY", false)

// HandshakeTimeout A5：WebSocket 握手超时，避免默认无超时导致长时间挂起。
var HandshakeTimeout = time.Duration(env.GetEnv("GOSTC_RPC_HANDSHAKE_TIMEOUT_SEC", 10)) * time.Second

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
	// writeMu 串行化对底层 websocket 的写。gorilla/websocket 要求同一时刻最多一个
	// goroutine 调用写方法；arpc 的 Keepalive 心跳 ping 会直接写连接，与 sendLoop
	// 的消息发送并发，缺锁会触发 "concurrent write to websocket connection" panic。
	writeMu sync.Mutex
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
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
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
	// A5：每次 Dial 使用独立 Dialer，不再修改全局 websocket.DefaultDialer，消除并发 Dial 互相覆盖的竞态。
	dialer := &websocket.Dialer{
		Proxy:             http.ProxyFromEnvironment,
		HandshakeTimeout:  HandshakeTimeout,
		EnableCompression: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: InsecureSkipVerify},
	}
	if len(args) > 0 {
		if d, ok := args[0].(*websocket.Dialer); ok {
			dialer = d
		}
	}
	c, _, err := dialer.Dial(url, header)
	if err != nil {
		return nil, err
	}
	return &Conn{Conn: c}, nil
}
