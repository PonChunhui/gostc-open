// Package ndjson 镜像事件 TCP 服务端（PRD §11.1：proxy → review，长连接 NDJSON，每行一个 JSON，无应答）。
// 解码失败跳过该行不断连；不落盘任何事件内容。
package ndjson

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"sync"

	"review/configs"

	"go.uber.org/zap"
)

// Event 镜像事件（§11.1 冻结契约）。
type Event struct {
	Domain     string `json:"domain"`
	Direction  string `json:"direction"` // req / resp
	Method     string `json:"method"`
	Path       string `json:"path"`
	StatusCode int    `json:"statusCode"` // 仅 resp 有值，req 为 0
	Snippet    string `json:"snippet"`    // ≤ sample-bytes 的前缀文本
	RemoteAddr string `json:"remoteAddr"`
	GatewayId  string `json:"gatewayId"`
	Ts         int64  `json:"ts"` // Unix 秒
}

// Server NDJSON TCP 服务端。handler 在每连接 goroutine 内串行调用，须快速返回。
type Server struct {
	addr    string
	log     *zap.Logger
	handler func(Event)

	mu     sync.Mutex
	ln     net.Listener
	conns  map[net.Conn]struct{}
	closed bool
	wg     sync.WaitGroup
}

// New 创建服务端。
func New(addr string, log *zap.Logger, handler func(Event)) *Server {
	return &Server{addr: addr, log: log, handler: handler, conns: make(map[net.Conn]struct{})}
}

// ListenAndServe 监听并服务，直到 Close。
func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// Serve 在既有监听器上服务（测试可注入）。Close 后返回 nil。
func (s *Server) Serve(ln net.Listener) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = ln.Close()
		return nil
	}
	s.ln = ln
	s.mu.Unlock()

	for {
		conn, err := ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			return err
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.handleConn(conn)
	}
}

// Addr 返回实际监听地址（Serve 启动后有效）。
func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return nil
	}
	return s.ln.Addr()
}

func (s *Server) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer func() {
		// 兜底：任何 panic 不得击垮进程（fail-open）
		if r := recover(); r != nil {
			s.log.Error("镜像连接处理异常", zap.Any("panic", r))
		}
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), configs.MaxLineBytes)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			// 解码失败：跳过该行不断连；日志不含行内容（隐私）
			s.log.Warn("镜像事件解码失败，跳过该行", zap.Error(err))
			continue
		}
		s.handler(ev)
	}
	// 读错误/EOF：关闭连接，由网关侧退避重连
}

// Close 停止监听并关闭全部连接，等待处理 goroutine 退出。
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	var err error
	if s.ln != nil {
		err = s.ln.Close()
	}
	for c := range s.conns {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return err
}
