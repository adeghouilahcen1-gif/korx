package email

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	stdurl "net/url"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// dialThroughProxy establishes a TCP/SOCKS connection to target host:port through the given proxy URL.
// Supported schemes: http / https / socks5 / socks5h. Direct connection when proxyURL is empty.
func dialThroughProxy(proxyURL, network, addr string, timeout time.Duration) (net.Conn, error) {
	if proxyURL == "" {
		return (&net.Dialer{Timeout: timeout}).Dial(network, addr)
	}
	u, err := stdurl.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse proxy address: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		var auth *xproxy.Auth
		if u.User != nil {
			pwd, _ := u.User.Password()
			auth = &xproxy.Auth{User: u.User.Username(), Password: pwd}
		}
		d, err := xproxy.SOCKS5("tcp", u.Host, auth, &net.Dialer{Timeout: timeout})
		if err != nil {
			return nil, err
		}
		return d.Dial(network, addr)
	case "http", "https":
		return dialHTTPConnect(u, addr, timeout)
	default:
		return nil, fmt.Errorf("unsupported proxy protocol: %s", u.Scheme)
	}
}

// dialHTTPConnect establishes a TCP tunnel to the target via HTTP(S) proxy using the CONNECT method.
func dialHTTPConnect(u *stdurl.URL, target string, timeout time.Duration) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: timeout}).Dial("tcp", u.Host)
	if err != nil {
		return nil, err
	}
	conn.SetDeadline(time.Now().Add(timeout))

	req := "CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n"
	if u.User != nil {
		pwd, _ := u.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pwd))
		req += "Proxy-Authorization: Basic " + token + "\r\n"
	}
	req += "\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		conn.Close()
		return nil, err
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to parse CONNECT response: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		conn.Close()
		return nil, fmt.Errorf("CONNECT failed: %s", resp.Status)
	}
	conn.SetDeadline(time.Time{}) // clear handshake deadline
	return conn, nil
}

// httpClientWithProxy returns an http.Client with proxy support (for OAuth refresh, etc.).
func httpClientWithProxy(proxyURL string, timeout time.Duration) *http.Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
	}
	if proxyURL != "" {
		if u, err := stdurl.Parse(proxyURL); err == nil {
			switch strings.ToLower(u.Scheme) {
			case "http", "https":
				transport.Proxy = http.ProxyURL(u)
			case "socks5", "socks5h":
				transport.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
					return dialThroughProxy(proxyURL, network, addr, 15*time.Second)
				}
			}
		}
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}
