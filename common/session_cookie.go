package common

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

var sessionCookieAuto = true
var authProxyCIDRs = []string{"127.0.0.1/32", "::1/128"}

func remotePeer(request *http.Request) net.IP {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

// AuthClientIP walks the forwarding chain from the connection peer back to
// the first untrusted hop. Other gateway IP-based policies retain their
// existing proxy settings.
func AuthClientIP(request *http.Request) string {
	peer := remotePeer(request)
	if peer == nil {
		return "unknown"
	}
	forwarded := strings.Join(request.Header.Values("X-Forwarded-For"), ",")
	if forwarded == "" {
		forwarded = request.Header.Get("X-Real-IP")
	}
	hops := strings.Split(forwarded, ",")
	for i := len(hops) - 1; i >= 0 && IsIpInCIDRList(peer, authProxyCIDRs); i-- {
		next := net.ParseIP(strings.TrimSpace(hops[i]))
		if next == nil {
			break
		}
		peer = next
	}
	return peer.String()
}

func SecureCookieForRequest(request *http.Request) bool {
	if !sessionCookieAuto {
		return SessionCookieSecure
	}
	if request.TLS != nil {
		return true
	}
	proto := request.Header.Values("X-Forwarded-Proto")
	return len(proto) == 1 && strings.EqualFold(proto[0], "https") &&
		IsIpInCIDRList(remotePeer(request), authProxyCIDRs)
}

func InitSessionCookieSettings() error {
	secureRaw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_SECURE"))
	trustedURLsRaw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_TRUSTED_URL"))

	proxies := strings.Split(GetEnvOrDefaultString("AUTH_TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128"), ",")
	for i := range proxies {
		proxies[i] = strings.TrimSpace(proxies[i])
		if _, _, err := net.ParseCIDR(proxies[i]); err != nil && net.ParseIP(proxies[i]) == nil {
			return fmt.Errorf("invalid AUTH_TRUSTED_PROXY_CIDRS entry %q", proxies[i])
		}
	}
	authProxyCIDRs = proxies
	sessionCookieAuto = secureRaw == ""
	SessionCookieSecure = false
	SessionCookieTrustedURLs = nil

	if secureRaw == "" || strings.EqualFold(secureRaw, "false") {
		if trustedURLsRaw != "" {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL requires SESSION_COOKIE_SECURE=true")
		}
		return nil
	}

	if !strings.EqualFold(secureRaw, "true") {
		return fmt.Errorf("SESSION_COOKIE_SECURE must be true or false")
	}

	if trustedURLsRaw == "" {
		return fmt.Errorf("SESSION_COOKIE_SECURE=true requires SESSION_COOKIE_TRUSTED_URL")
	}

	trustedURLs := strings.Split(trustedURLsRaw, ",")
	for _, trustedURL := range trustedURLs {
		trustedURL = strings.TrimSpace(trustedURL)
		if trustedURL == "" {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL contains an empty URL")
		}
		parsedURL, err := url.Parse(trustedURL)
		if err != nil {
			return fmt.Errorf("invalid SESSION_COOKIE_TRUSTED_URL: %w", err)
		}
		if parsedURL.Scheme != "https" || parsedURL.Host == "" {
			return fmt.Errorf("SESSION_COOKIE_TRUSTED_URL must contain only https URLs with hosts")
		}
		SessionCookieTrustedURLs = append(SessionCookieTrustedURLs, trustedURL)
	}

	SessionCookieSecure = true
	return nil
}
