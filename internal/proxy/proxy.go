// Package proxy dials through SOCKS5 or HTTP CONNECT proxies and provides a
// local TCP forwarder used as a fallback for clients without native proxy
// support.
package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// Dial opens a connection to targetHost:targetPort through p.
func Dial(ctx context.Context, p model.Proxy, password, targetHost string, targetPort int, timeout time.Duration) (net.Conn, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	target := net.JoinHostPort(targetHost, strconv.Itoa(targetPort))

	switch p.Type {
	case "", "socks5":
		auth := &xproxy.Auth{User: p.Username, Password: password}
		if p.Username == "" {
			auth = nil
		}
		d, err := xproxy.SOCKS5("tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port)), auth, dialer)
		if err != nil {
			return nil, fmt.Errorf("创建 SOCKS5 连接失败: %w", err)
		}
		if cd, ok := d.(xproxy.ContextDialer); ok {
			conn, err := cd.DialContext(ctx, "tcp", target)
			if err != nil {
				return nil, fmt.Errorf("通过 SOCKS5 连接 %s 失败: %w", target, err)
			}
			return conn, nil
		}
		conn, err := d.Dial("tcp", target)
		if err != nil {
			return nil, fmt.Errorf("通过 SOCKS5 连接 %s 失败: %w", target, err)
		}
		return conn, nil
	case "http":
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port)))
		if err != nil {
			return nil, fmt.Errorf("连接 HTTP 代理失败: %w", err)
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		} else {
			_ = conn.SetDeadline(time.Now().Add(timeout))
		}
		tunnel, err := httpConnect(conn, p, password, target)
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		return tunnel, nil
	default:
		return nil, fmt.Errorf("不支持的代理类型: %s", p.Type)
	}
}

func httpConnect(conn net.Conn, p model.Proxy, password, target string) (net.Conn, error) {
	var req string
	req = "CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n"
	if p.Username != "" {
		cred := base64.StdEncoding.EncodeToString([]byte(p.Username + ":" + password))
		req += "Proxy-Authorization: Basic " + cred + "\r\n"
	}
	req += "Proxy-Connection: Keep-Alive\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		return nil, fmt.Errorf("发送 CONNECT 请求失败: %w", err)
	}
	br := bufio.NewReader(conn)
	resp, err := br.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("读取代理响应失败: %w", err)
	}
	if len(resp) < 12 {
		return nil, fmt.Errorf("代理响应异常: %q", resp)
	}
	// HTTP/1.1 200 Connection established
	code := resp[9:12]
	if code != "200" {
		return nil, fmt.Errorf("代理拒绝连接: %s", trimLine(resp))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("读取代理响应头失败: %w", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	// Anything already buffered belongs to the tunneled stream.
	return &bufferedConn{Conn: conn, br: br}, nil
}

func trimLine(s string) string {
	for i, r := range s {
		if r == '\r' || r == '\n' {
			return s[:i]
		}
	}
	return s
}

type bufferedConn struct {
	net.Conn
	br *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.br.Read(p) }

// ParseURL is a helper used by tests and by the UI's "paste proxy URL" input.
func ParseURL(raw string) (model.Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return model.Proxy{}, err
	}
	port := 1080
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil {
			return model.Proxy{}, err
		}
	}
	p := model.Proxy{Host: u.Hostname(), Port: port, Type: u.Scheme}
	if p.Type == "" {
		p.Type = "socks5"
	}
	if u.User != nil {
		p.Username = u.User.Username()
	}
	return p, nil
}

// Forwarder accepts local TCP connections and tunnels each one through a
// proxy to a fixed target.
type Forwarder struct {
	ln     net.Listener
	proxy  model.Proxy
	passwd string
	target string
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// StartForwarder listens on 127.0.0.1 and forwards to targetHost:targetPort.
func StartForwarder(p model.Proxy, password, targetHost string, targetPort int) (*Forwarder, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动本地转发失败: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &Forwarder{
		ln:     ln,
		proxy:  p,
		passwd: password,
		target: net.JoinHostPort(targetHost, strconv.Itoa(targetPort)),
		cancel: cancel,
	}
	f.wg.Add(1)
	go f.serve(ctx)
	return f, nil
}

// Addr returns the local address to connect to.
func (f *Forwarder) Addr() string { return f.ln.Addr().String() }

// Close stops the forwarder.
func (f *Forwarder) Close() error {
	f.cancel()
	err := f.ln.Close()
	f.wg.Wait()
	return err
}

func (f *Forwarder) serve(ctx context.Context) {
	defer f.wg.Done()
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.wg.Add(1)
		go func() {
			defer f.wg.Done()
			defer func() { _ = conn.Close() }()
			upstream, err := Dial(ctx, f.proxy, f.passwd, hostOnly(f.target), portOnly(f.target), 15*time.Second)
			if err != nil {
				return
			}
			defer func() { _ = upstream.Close() }()
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(upstream, conn); done <- struct{}{} }()
			go func() { _, _ = io.Copy(conn, upstream); done <- struct{}{} }()
			<-done
		}()
	}
}

func hostOnly(addr string) string {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return h
}

func portOnly(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(p)
	return n
}
