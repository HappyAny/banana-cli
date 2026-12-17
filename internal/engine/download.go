// SPDX-License-Identifier: GPL-3.0-only
package engine

import (
	"banana-cli/internal/picture"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
}
var publicV6 = netip.MustParsePrefix("2000::/3")

// Control sees the numeric IP for the actual connection, after DNS resolution.
// No preliminary address check that can go stale before the socket opens.
func checkDownloadAddress(_, addr string, _ syscall.RawConn) error {
	denied := errors.New("不允许访问该图片下载地址")
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || ap.Port() != 443 {
		return denied
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !publicV6.Contains(ip) {
		return denied
	}
	for _, p := range blockedNetworks {
		if p.Contains(ip) {
			return denied
		}
	}
	return nil
}

// An Images URL is untrusted input. Only fetch from the configured exact
// HTTPS host. Use a fresh client with no proxy, auth headers or cookies.
func (a API) download(ctx context.Context, link string) ([]byte, error) {
	host := a.Provider.ImageHost
	if host == "" {
		return nil, errors.New("服务只返回图片链接。默认不下载，请配置 b64_json 或用 --image-host 授权下载域名。请求可能已计费")
	}
	u, err := url.Parse(link)
	if err != nil || len(link) > 16384 || u.Scheme != "https" || !strings.EqualFold(u.Host, host) || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("图片链接不符合已配置的 HTTPS 域名，未下载")
	}
	unescaped, e := url.QueryUnescape(link)
	if e != nil || strings.Contains(link, a.Key) || strings.Contains(unescaped, a.Key) {
		return nil, errors.New("图片链接无效或包含 API Key，未下载")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if e != nil {
		return nil, errors.New("图片链接无效，未下载")
	}
	req.Header.Set("Accept", "image/png, image/jpeg, image/webp")
	tr := a.Transport // Only supplied by tests.
	if tr == nil {
		dialer := &net.Dialer{Timeout: 15 * time.Second, Control: checkDownloadAddress}
		tr = &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 15 * time.Second, DisableKeepAlives: true}
	}
	client := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("图片下载失败，请核对下载域名及网络。未重新提交生成任务")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > picture.MaxBytes {
		return nil, errors.New("图片下载失败，可能发生重定向或图片过大。未重新提交生成任务")
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, picture.MaxBytes+1))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e != nil || len(data) > picture.MaxBytes {
		return nil, errors.New("图片过大或下载中断，未重试")
	}
	return data, nil
}
