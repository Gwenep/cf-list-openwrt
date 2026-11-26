package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// 采集公网 IP 用的 HTTP 客户端；UA 用 curl，部分站点会拦陌生 UA
var ipClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

func httpGetText(ctx context.Context, url string, ua string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/plain, */*")
	resp, err := ipClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

type raceResult struct {
	value string
	src   string
}

// race 并发请求所有来源，取最先返回的合法结果；其余请求随 ctx 超时自行结束
func race(ctx context.Context, sources []string, timeout time.Duration, parse func(string) (string, bool), log *logger, label string) (string, string, bool) {
	if len(sources) == 0 {
		return "", "", false
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ch := make(chan raceResult, len(sources))
	for _, src := range sources {
		go func(src string) {
			body, err := httpGetText(rctx, src, "curl/8.5.0")
			if err != nil {
				log.debugf("%s 来源 %s 请求失败: %v", label, src, err)
				ch <- raceResult{}
				return
			}
			if v, ok := parse(body); ok {
				ch <- raceResult{value: v, src: src}
				return
			}
			log.debugf("%s 来源 %s 返回无效内容: %q", label, src, truncate(body, 64))
			ch <- raceResult{}
		}(src)
	}

	for i := 0; i < len(sources); i++ {
		select {
		case r := <-ch:
			if r.value != "" {
				return r.value, r.src, true
			}
		case <-rctx.Done():
			return "", "", false
		}
	}
	return "", "", false
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func parseIPv4(s string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || !addr.Is4() {
		return "", false
	}
	return addr.String(), true
}

func makeIPv6Parser(prefixLen int) func(string) (string, bool) {
	return func(s string) (string, bool) {
		addr, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil || !addr.Is6() || addr.Is4In6() {
			return "", false
		}
		p, err := addr.Prefix(prefixLen)
		if err != nil {
			return "", false
		}
		return p.Masked().String(), true
	}
}

// hasIPv6Route 只查路由表（UDP connect 不发包），没有 IPv6 出口就不必等了
func hasIPv6Route() bool {
	c, err := net.Dial("udp6", "[2001:4860:4860::8888]:53")
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func detectIPv4(ctx context.Context, cfg *Config, log *logger) (string, bool) {
	if !cfg.IPv4 {
		return "", false
	}
	v, src, ok := race(ctx, cfg.V4Sources, cfg.Timeout, parseIPv4, log, "IPv4")
	if !ok {
		log.warnf("所有来源都拿不到公网 IPv4")
		return "", false
	}
	log.infof("公网 IPv4: %s（来源 %s）", v, src)
	return v, true
}

func detectIPv6(ctx context.Context, cfg *Config, log *logger) (string, bool) {
	if !cfg.IPv6 {
		log.debugf("配置已关闭 IPv6 检测")
		return "", false
	}
	if !hasIPv6Route() {
		log.infof("本机没有 IPv6 出口，跳过 IPv6 检测")
		return "", false
	}
	v, src, ok := race(ctx, cfg.V6Sources, cfg.Timeout, makeIPv6Parser(cfg.IPv6Prefix), log, "IPv6")
	if !ok {
		log.infof("未获取到 IPv6 前缀（可能没有 IPv6 连接）")
		return "", false
	}
	log.infof("公网 IPv6 前缀: %s（来源 %s）", v, src)
	return v, true
}
