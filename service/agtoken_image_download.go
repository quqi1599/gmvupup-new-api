package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

const (
	AGTokenImageDownloadRoute = "/v1/images/download/:ticket"
	agTokenImageDownloadPath  = "/v1/images/download/"
	agTokenImageCDNHost       = "img.agtoken.online"
	agTokenImageTicketPurpose = "gmvupup:agtoken-image-download:v1"
	agTokenImageSourceMax     = 2048
	agTokenImageTicketMax     = 2800
	agTokenImageDownloadTTL   = 72 * time.Hour
	agTokenImageFetchTimeout  = 25 * time.Second
	agTokenImageMaxBytes      = 32 << 20
)

var (
	agTokenImageFetchSlots = make(chan struct{}, 4)
	agTokenImageClient     = &http.Client{
		Transport: &http.Transport{
			DialContext: (&protectedFetchDialer{
				resolver:    net.DefaultResolver,
				dialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
				getProtection: func() (*common.SSRFProtection, bool, error) {
					protection, err := common.NewSSRFProtectionFromFetchSetting(
						false, true, false, []string{agTokenImageCDNHost}, nil, []string{"443"}, true,
					)
					return protection, true, err
				},
			}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			IdleConnTimeout:     30 * time.Second,
			MaxIdleConnsPerHost: 4,
			DisableCompression:  true,
		},
	}
)

func agTokenImageSource(rawURL string) *url.URL {
	if len(rawURL) == 0 || len(rawURL) > agTokenImageSourceMax || strings.Contains(rawURL, "#") {
		return nil
	}
	source, err := url.Parse(rawURL)
	if err != nil || source.Scheme != "https" || !strings.EqualFold(source.Host, agTokenImageCDNHost) ||
		source.User != nil || source.Opaque != "" || len(source.Path) < 2 {
		return nil
	}
	return source
}

func agTokenImageTicketCipher() (cipher.AEAD, error) {
	secret := common.CryptoSecret
	if secret == "" {
		return nil, ErrTaskArtifactAccessInvalid
	}
	key := sha256.Sum256([]byte(agTokenImageTicketPurpose + "\x00" + secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// AGTokenImageDownloadURL issues an opaque, expiring capability for a CDN URL
// already returned by AGToken. The client never needs a gateway or CDN key to download it.
func AGTokenImageDownloadURL(rawURL string) string {
	return issueAGTokenImageDownloadURL(rawURL, time.Now())
}

func issueAGTokenImageDownloadURL(rawURL string, now time.Time) string {
	if agTokenImageSource(rawURL) == nil {
		return ""
	}
	base := strings.TrimSpace(system_setting.ServerAddress)
	if base == "" {
		base = strings.TrimSpace(system_setting.TaskPublicAddress)
	}
	if ValidateTaskArtifactBaseURL(base) != nil {
		return ""
	}
	origin, err := url.Parse(base)
	if err != nil || origin.Scheme != "https" {
		return ""
	}

	seal, err := agTokenImageTicketCipher()
	if err != nil {
		return ""
	}
	payload := binary.BigEndian.AppendUint64(nil, uint64(now.Add(agTokenImageDownloadTTL).Unix()))
	payload = append(payload, rawURL...)
	ticket := base64.RawURLEncoding.EncodeToString(seal.Seal(nil, nil, payload, []byte(agTokenImageTicketPurpose)))
	return strings.TrimRight(origin.String(), "/") + agTokenImageDownloadPath + ticket
}

func openAGTokenImageDownloadTicket(ticket string, now time.Time) *url.URL {
	if len(ticket) == 0 || len(ticket) > agTokenImageTicketMax {
		return nil
	}
	sealed, err := base64.RawURLEncoding.Strict().DecodeString(ticket)
	if err != nil {
		return nil
	}
	unseal, err := agTokenImageTicketCipher()
	if err != nil {
		return nil
	}
	payload, err := unseal.Open(nil, nil, sealed, []byte(agTokenImageTicketPurpose))
	if err != nil || len(payload) < 9 || uint64(now.Unix()) >= binary.BigEndian.Uint64(payload[:8]) {
		return nil
	}
	return agTokenImageSource(string(payload[8:]))
}

// ServeAGTokenImageDownload serves image bytes for one authenticated capability.
func ServeAGTokenImageDownload(c *gin.Context) {
	serveAGTokenImageDownload(c, agTokenImageClient, time.Now())
}

func serveAGTokenImageDownload(c *gin.Context, client *http.Client, now time.Time) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
	source := openAGTokenImageDownloadTicket(c.Param("ticket"), now)
	if source == nil {
		c.Status(http.StatusNotFound)
		return
	}
	method := c.Request.Method
	if method != http.MethodGet && method != http.MethodHead {
		c.Header("Allow", "GET, HEAD")
		c.Status(http.StatusMethodNotAllowed)
		return
	}
	select {
	case agTokenImageFetchSlots <- struct{}{}:
		defer func() { <-agTokenImageFetchSlots }()
	default:
		c.Status(http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), agTokenImageFetchTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, source.String(), nil)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", "GMVUPUP live customer API smoke check")
	// No client headers or credentials are passed to the CDN, including on redirects.
	fetch := *client
	fetch.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := fetch.Do(request)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone {
		c.Status(http.StatusNotFound)
		return
	}
	if response.StatusCode != http.StatusOK || response.ContentLength > agTokenImageMaxBytes {
		c.Status(http.StatusBadGateway)
		return
	}
	if method == http.MethodHead {
		mimeType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
		if !agTokenDownloadImageMIME(mimeType) {
			c.Status(http.StatusBadGateway)
			return
		}
		c.Header("Content-Type", mimeType)
		if response.ContentLength >= 0 {
			c.Header("Content-Length", strconv.FormatInt(response.ContentLength, 10))
		}
		c.Status(http.StatusOK)
		return
	}
	// Read one bounded image before responding, so an oversized or interrupted
	// upstream body cannot become a truncated image with HTTP 200.
	data, err := io.ReadAll(io.LimitReader(response.Body, agTokenImageMaxBytes+1))
	if err != nil || len(data) > agTokenImageMaxBytes {
		c.Status(http.StatusBadGateway)
		return
	}
	mimeType := http.DetectContentType(data)
	if !agTokenDownloadImageMIME(mimeType) {
		c.Status(http.StatusBadGateway)
		return
	}
	c.Data(http.StatusOK, mimeType, data)
}

func agTokenDownloadImageMIME(mimeType string) bool {
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return true
	default:
		return false
	}
}
