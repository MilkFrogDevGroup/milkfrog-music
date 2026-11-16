package unlock

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// Only installer requests use this transport. Explicit proxy environment settings
// win; otherwise Windows' static current-user proxy is reused without changing it.
// PAC/WPAD scripts are not evaluated by this small downloader.
func toolHTTPClient() *http.Client {
	config := httpproxy.FromEnvironment()
	if config.HTTPProxy == "" && config.HTTPSProxy == "" {
		server, bypass := toolSystemProxy()
		config.HTTPProxy, config.HTTPSProxy = toolProxyServers(server)
		config.NoProxy += "," + strings.ReplaceAll(bypass, ";", ",")
	}
	proxy := config.ProxyFunc()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = func(req *http.Request) (*url.URL, error) { return proxy(req.URL) }
	return &http.Client{Transport: transport, Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 || !trustedToolURL(req.URL) {
				return errors.New("下载服务器重定向不受信任")
			}
			return nil
		},
	}
}

func toolProxyServers(server string) (httpProxy, httpsProxy string) {
	for _, part := range strings.Split(server, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, specific := strings.Cut(part, "=")
		if !specific {
			httpProxy, httpsProxy = part, part
			continue
		}
		switch strings.TrimSpace(strings.ToLower(key)) {
		case "http":
			httpProxy = strings.TrimSpace(value)
		case "https":
			httpsProxy = strings.TrimSpace(value)
		}
	}
	return
}
