package middleware

import (
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// This opt-in only affects password login. Keep it separate from the critical
// bucket shared with billing, token lookups, and log exports.
func configuredLoginWindow() (gin.HandlerFunc, error) {
	count := strings.TrimSpace(os.Getenv("LOGIN_FAILURE_LIMIT"))
	minutes := strings.TrimSpace(os.Getenv("LOGIN_FAILURE_WINDOW_MINUTES"))
	if count == "" && minutes == "" {
		return nil, nil
	}
	limit, err := strconv.Atoi(count)
	if err != nil || limit < 1 {
		return nil, fmt.Errorf("LOGIN_FAILURE_LIMIT must be a positive integer")
	}
	window, err := strconv.ParseInt(minutes, 10, 64)
	if err != nil || window < 1 || window > (1<<63-1)/int64(time.Minute) {
		return nil, fmt.Errorf("LOGIN_FAILURE_WINDOW_MINUTES must be a positive minute count within time.Duration")
	}
	proxies, err := parseLoginProxies(os.Getenv("LOGIN_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return nil, err
	}
	return newLoginWindowLimit(limit, time.Duration(window)*time.Minute, proxies.source), nil
}

type loginProxies []netip.Prefix

func parseLoginProxies(raw string) (loginProxies, error) {
	var proxies loginProxies
	if strings.TrimSpace(raw) == "" {
		return proxies, nil
	}
	for _, entry := range strings.Split(raw, ",") {
		s := strings.TrimSpace(entry)
		if addr, err := netip.ParseAddr(s); err == nil && addr.Zone() == "" {
			addr = addr.Unmap()
			proxies = append(proxies, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(s)
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
			return nil, fmt.Errorf("LOGIN_TRUSTED_PROXY_CIDRS contains an invalid or unrestricted network")
		}
		proxies = append(proxies, prefix.Masked())
	}
	return proxies, nil
}

func (proxies loginProxies) trusts(ip netip.Addr) bool {
	if ip.IsLoopback() {
		return true
	}
	for _, prefix := range proxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// Only a trusted, directly connected internal service can be exempt. Never
// infer an exemption from the value of a forwarding header. A remote proxy
// is trusted for attribution, not for bypassing the login limit.
func (proxies loginProxies) source(r *http.Request) (string, bool) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown", false
	}
	ip := peer.Addr().WithZone("").Unmap()
	if !proxies.trusts(ip) {
		return ip.String(), false
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(xff) == 0 {
		xff = r.Header.Values("X-Real-IP")
	}
	if len(xff) == 0 {
		direct := r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-Proto") == "" &&
			r.Header.Get("X-Forwarded-Host") == ""
		return ip.String(), direct && (ip.IsLoopback() || ip.IsPrivate())
	}
	// Read the chain from the nearest authenticated transport peer backwards.
	// Stop on malformed input rather than using any unverified prefix.
	hops := strings.Split(strings.Join(xff, ","), ",")
	for i := len(hops) - 1; i >= 0 && proxies.trusts(ip); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil || next.Zone() != "" {
			break
		}
		ip = next.Unmap()
	}
	return ip.String(), false
}
