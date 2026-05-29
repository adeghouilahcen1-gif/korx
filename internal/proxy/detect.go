package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	fhttp "github.com/bogdanfinn/fhttp"
	httputil "reg_go/internal/http"
)

// Info proxy detection result
type Info struct {
	OK      bool   `json:"ok"`
	Scheme  string `json:"scheme"`
	IP      string `json:"ip"`
	Country string `json:"country"`
	Region  string `json:"region"`
	City    string `json:"city"`
	ISP     string `json:"isp"`
	Error   string `json:"error,omitempty"`
}

// Detect accesses ip-api.com through the given proxy, returns exit IP and attribution info.
func Detect(proxyURL string) Info {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return Info{Error: "proxy is empty"}
	}

	scheme := "http"
	if i := strings.Index(proxyURL, "://"); i > 0 {
		scheme = strings.ToLower(proxyURL[:i])
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	result := make(chan Info, 1)
	go func() {
		client := httputil.NewTLSClient(proxyURL, true)
		req, _ := fhttp.NewRequest("GET", "http://ip-api.com/json/?lang=zh-CN&fields=status,message,country,regionName,city,isp,query", nil)
		req.Header.Set("User-Agent", "kirox/proxy-check")
		resp, err := client.Do(req)
		if err != nil {
			result <- Info{Scheme: scheme, Error: simplifyProxyErr(err.Error())}
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			result <- Info{Scheme: scheme, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
			return
		}
		var data struct {
			Status, Message, Country, RegionName, City, ISP, Query string
		}
		if err := json.Unmarshal(body, &data); err != nil {
			result <- Info{Scheme: scheme, Error: "failed to parse response"}
			return
		}
		if data.Status != "success" {
			msg := data.Message
			if msg == "" {
				msg = "query failed"
			}
			result <- Info{Scheme: scheme, Error: msg}
			return
		}
		result <- Info{
			OK:      true,
			Scheme:  scheme,
			IP:      data.Query,
			Country: data.Country,
			Region:  data.RegionName,
			City:    data.City,
			ISP:     data.ISP,
		}
	}()

	select {
	case info := <-result:
		return info
	case <-ctx.Done():
		return Info{Scheme: scheme, Error: "detection timed out"}
	}
}

func simplifyProxyErr(s string) string {
	switch {
	case strings.Contains(s, "connection refused"):
		return "connection refused"
	case strings.Contains(s, "timeout"), strings.Contains(s, "deadline"):
		return "connection timed out"
	case strings.Contains(s, "no such host"):
		return "DNS resolution failed"
	case strings.Contains(s, "socks"):
		return "SOCKS negotiation failed"
	case strings.Contains(s, "proxy"):
		return "proxy handshake failed"
	}
	if len(s) > 80 {
		s = s[:80] + "..."
	}
	return s
}
