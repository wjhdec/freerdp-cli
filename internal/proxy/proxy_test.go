package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

func startEcho(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func startSocks5(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handleSocks(c)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func handleSocks(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 512)
	n, err := c.Read(buf)
	if err != nil || n < 3 {
		return
	}
	if _, err := c.Write([]byte{0x05, 0x00}); err != nil {
		return
	}
	n, err = c.Read(buf)
	if err != nil || n < 7 {
		return
	}
	var host string
	switch buf[3] {
	case 0x01:
		host = net.IP(buf[4:8]).String()
	case 0x03:
		l := int(buf[4])
		host = string(buf[5 : 5+l])
	default:
		return
	}
	portOff := 5 + len(host)
	if buf[3] == 0x01 {
		portOff = 8
	}
	port := int(buf[portOff])<<8 | int(buf[portOff+1])
	upstream, err := net.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()
	if _, err := c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	go func() { _, _ = io.Copy(upstream, c) }()
	_, _ = io.Copy(c, upstream)
}

func startHTTPProxy(t *testing.T, requireAuth string) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				line, _ := br.ReadString('\n')
				parts := strings.Fields(line)
				if len(parts) < 2 || parts[0] != "CONNECT" {
					fmt.Fprint(c, "HTTP/1.1 400 Bad Request\r\n\r\n")
					return
				}
				authOK := requireAuth == ""
				for {
					h, err := br.ReadString('\n')
					if err != nil || h == "\r\n" {
						break
					}
					if requireAuth != "" && strings.HasPrefix(strings.ToLower(h), "proxy-authorization:") {
						got := strings.TrimSpace(h[strings.Index(h, ":")+1:])
						want := base64.StdEncoding.EncodeToString([]byte("u:pw"))
						authOK = got == "Basic "+want
					}
				}
				if !authOK {
					fmt.Fprint(c, "HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")
					return
				}
				upstream, err := net.Dial("tcp", parts[1])
				if err != nil {
					fmt.Fprint(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
					return
				}
				defer upstream.Close()
				fmt.Fprint(c, "HTTP/1.1 200 Connection established\r\n\r\n")
				go func() { _, _ = io.Copy(upstream, br) }()
				_, _ = io.Copy(c, upstream)
			}()
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func roundTrip(t *testing.T, conn net.Conn) {
	t.Helper()
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}
}

func TestDialSOCKS5(t *testing.T) {
	host, port := startEcho(t)
	ph, pp := startSocks5(t)
	conn, err := Dial(context.Background(), model.Proxy{Type: "socks5", Host: ph, Port: pp}, "", host, port, 3*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	roundTrip(t, conn)
}

func TestDialHTTPConnect(t *testing.T) {
	host, port := startEcho(t)
	ph, pp := startHTTPProxy(t, "")
	conn, err := Dial(context.Background(), model.Proxy{Type: "http", Host: ph, Port: pp}, "", host, port, 3*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	roundTrip(t, conn)
}

func TestDialHTTPConnectAuth(t *testing.T) {
	host, port := startEcho(t)
	ph, pp := startHTTPProxy(t, "basic")
	p := model.Proxy{Type: "http", Host: ph, Port: pp, Username: "u"}
	if _, err := Dial(context.Background(), p, "wrong", host, port, 3*time.Second); err == nil {
		t.Fatal("expected auth failure without credentials")
	}
	conn, err := Dial(context.Background(), p, "pw", host, port, 3*time.Second)
	if err != nil {
		t.Fatalf("dial with auth: %v", err)
	}
	roundTrip(t, conn)
}

func TestForwarder(t *testing.T) {
	host, port := startEcho(t)
	ph, pp := startSocks5(t)
	f, err := StartForwarder(model.Proxy{Type: "socks5", Host: ph, Port: pp}, "", host, port)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	conn, err := net.Dial("tcp", f.Addr())
	if err != nil {
		t.Fatalf("dial forwarder: %v", err)
	}
	roundTrip(t, conn)
}

func TestParseURL(t *testing.T) {
	p, err := ParseURL("socks5://user:pass@10.0.0.1:1080")
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != "socks5" || p.Host != "10.0.0.1" || p.Port != 1080 || p.Username != "user" {
		t.Fatalf("proxy = %+v", p)
	}
}

func TestProxyURL(t *testing.T) {
	p := model.Proxy{Type: "socks5", Host: "1.2.3.4", Port: 1080, Username: "u"}
	if got := p.URL("pw"); got != "socks5://u:pw@1.2.3.4:1080" {
		t.Fatalf("url = %q", got)
	}
	if got := (model.Proxy{Type: "http", Host: "h", Port: 8080}).URL(""); got != "http://h:8080" {
		t.Fatalf("url = %q", got)
	}
}
