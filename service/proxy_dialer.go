package service

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/QuantumNous/new-api/common"
	"golang.org/x/net/proxy"
)

// ProxyDialContext returns a dialer that tunnels TCP connections through a
// channel proxy, for clients that cannot use http.Transport's proxy support,
// such as gRPC. SOCKS5 proxies receive host names unresolved; HTTP and HTTPS
// proxies are asked for a CONNECT tunnel.
func ProxyDialContext(rawProxyURL string) (func(ctx context.Context, network, address string) (net.Conn, error), error) {
	proxyURL, _, err := common.ParseProxyURLRuntime(rawProxyURL)
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return nil, errors.New("proxy URL is empty")
	}
	switch proxyURL.Scheme {
	case "socks5", "socks5h":
		return socksDialContext(proxyURL)
	case "http", "https":
		return func(ctx context.Context, _, address string) (net.Conn, error) {
			return dialConnectTunnel(ctx, proxyURL, address)
		}, nil
	default:
		return nil, fmt.Errorf("unsupported proxy scheme")
	}
}

func socksDialContext(proxyURL *url.URL) (func(ctx context.Context, network, address string) (net.Conn, error), error) {
	forwardDialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	dialer, err := proxy.FromURL(proxyURL, forwardDialer)
	if err != nil {
		return nil, err
	}
	contextDialer, ok := dialer.(proxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("SOCKS proxy dialer does not support context cancellation")
	}
	return contextDialer.DialContext, nil
}

// dialConnectTunnel opens a CONNECT tunnel to address. ctx bounds only the
// handshake; the returned connection outlives it.
func dialConnectTunnel(ctx context.Context, proxyURL *url.URL, address string) (net.Conn, error) {
	proxyAddress := proxyURL.Host
	if proxyURL.Port() == "" {
		port := "80"
		if proxyURL.Scheme == "https" {
			port = "443"
		}
		proxyAddress = net.JoinHostPort(proxyURL.Hostname(), port)
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddress)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	if proxyURL.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: proxyURL.Hostname(), MinVersion: tls.VersionTLS12})
		if err = tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tlsConn
	}
	request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: make(http.Header)}
	if user := proxyURL.User; user != nil {
		password, _ := user.Password()
		request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user.Username()+":"+password)))
	}
	if err = request.Write(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, request)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_ = conn.Close()
		return nil, fmt.Errorf("proxy CONNECT failed: %s", response.Status)
	}
	// A deadline set by a cancellation that raced the handshake would break
	// the tunnel later, so treat it as a failed dial.
	if !stop() {
		_ = conn.Close()
		return nil, context.Cause(ctx)
	}
	if reader.Buffered() > 0 {
		return &bufferedConn{Conn: conn, reader: reader}, nil
	}
	return conn, nil
}

// bufferedConn returns tunnel bytes the proxy sent along with its CONNECT
// reply before reading from the connection again.
type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
