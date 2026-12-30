package middleware

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

const maxLogHeaderBytes = 4 << 10

func logHeader(value string) string {
	if len(value) > maxLogHeaderBytes {
		return omitted
	}
	return value
}

// 来源页只记录站点，避免把凭据、路径、查询参数和片段写入日志。
func refererOrigin(value string) string {
	if value == "" || len(value) > maxLogHeaderBytes {
		return logHeader(value)
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return omitted
	}
	return u.Scheme + "://" + u.Host
}

func requestSource(r *http.Request, trustedProxyHops int) (clientIP, peerIP, scheme string) {
	if addr, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		peerIP = addr.Addr().WithZone("").Unmap().String()
	} else if ip, err := netip.ParseAddr(r.RemoteAddr); err == nil {
		peerIP = ip.WithZone("").Unmap().String()
	}
	scheme = "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if trustedProxyHops <= 0 || peerIP == "" {
		return peerIP, peerIP, scheme
	}
	clientIP = forwardedIP(r.Header.Values("X-Forwarded-For"), trustedProxyHops)
	if clientIP == "" {
		return peerIP, peerIP, scheme
	}
	if proto := r.Header.Values("X-Forwarded-Proto"); len(proto) == 1 && (proto[0] == "http" || proto[0] == "https") {
		scheme = proto[0]
	}
	return clientIP, peerIP, scheme
}

// 代理按顺序追加地址。从右侧数够指定跳数即停止，忽略更左侧的客户端输入。
func forwardedIP(values []string, hops int) string {
	for i := len(values) - 1; i >= 0; i-- {
		value := values[i]
		for {
			comma := strings.LastIndexByte(value, ',')
			ip, err := netip.ParseAddr(strings.TrimSpace(value[comma+1:]))
			if err != nil || ip.Zone() != "" {
				return ""
			}
			hops--
			if hops == 0 {
				return ip.Unmap().String()
			}
			if comma < 0 {
				break
			}
			value = value[:comma]
		}
	}
	return ""
}
