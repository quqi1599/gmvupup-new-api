package service

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type agTokenImageTestTransport func(*http.Request) (*http.Response, error)

func (transport agTokenImageTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestAGTokenImageDownloadCapability(t *testing.T) {
	gateway, secret := system_setting.ServerAddress, common.CryptoSecret
	system_setting.ServerAddress, common.CryptoSecret = "https://gateway.example", "test-only-agtoken-download-key"
	t.Cleanup(func() {
		system_setting.ServerAddress, common.CryptoSecret = gateway, secret
	})

	const source = "https://img.agtoken.online/gallery/a%20file.png?signature=sample"
	issuedAt := time.Date(2026, time.December, 17, 9, 30, 0, 0, time.UTC)
	for _, invalid := range []string{
		"http://img.agtoken.online/object.png",
		"https://img.agtoken.online.evil.example/object.png",
		"https://img.agtoken.online@localhost/object.png",
		"https://img.agtoken.online:81/object.png",
		"https://img.agtoken.online/object.png#fragment",
	} {
		require.Empty(t, issueAGTokenImageDownloadURL(invalid, issuedAt))
	}

	link := issueAGTokenImageDownloadURL(source, issuedAt)
	parsed, err := url.Parse(link)
	require.NoError(t, err)
	require.Equal(t, "https", parsed.Scheme)
	require.Equal(t, "gateway.example", parsed.Host)
	require.True(t, strings.HasPrefix(parsed.Path, agTokenImageDownloadPath))
	require.NotContains(t, link, "sample")
	require.NotContains(t, link, agTokenImageCDNHost)

	var imageBody bytes.Buffer
	require.NoError(t, png.Encode(&imageBody, image.NewNRGBA(image.Rect(0, 0, 2, 2))))

	calls := 0
	client := &http.Client{Transport: agTokenImageTestTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, source, request.URL.String())
		require.Equal(t, "GET", request.Method)
		require.Equal(t, "*/*", request.Header.Get("Accept"))
		require.Equal(t, "GMVUPUP live customer API smoke check", request.UserAgent())
		require.Empty(t, request.Header.Get("Authorization"))
		require.Empty(t, request.Header.Get("Cookie"))
		if calls == 2 {
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{"http://127.0.0.1/hidden"}},
				Body:       http.NoBody,
			}, nil
		}
		return &http.Response{
			StatusCode:    http.StatusOK,
			ContentLength: int64(imageBody.Len()),
			Header:        http.Header{"Set-Cookie": []string{"upstream=hidden"}},
			Body:          io.NopCloser(bytes.NewReader(imageBody.Bytes())),
		}, nil
	})}

	router := gin.New()
	clock := issuedAt
	router.GET(AGTokenImageDownloadRoute, func(c *gin.Context) {
		serveAGTokenImageDownload(c, client, clock)
	})

	valid := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, parsed.Path, nil)
	request.Header.Set("Accept", "image/*")
	request.Header.Set("Authorization", "Bearer should-not-reach-CDN")
	request.Header.Set("Cookie", "user=should-not-reach-CDN")
	router.ServeHTTP(valid, request)
	require.Equal(t, http.StatusOK, valid.Code)
	require.Equal(t, "image/png", valid.Header().Get("Content-Type"))
	require.Equal(t, "private, no-store", valid.Header().Get("Cache-Control"))
	require.Equal(t, "no-referrer", valid.Header().Get("Referrer-Policy"))
	require.Empty(t, valid.Header().Get("Set-Cookie"))
	require.Equal(t, imageBody.Bytes(), valid.Body.Bytes())

	redirect := httptest.NewRecorder()
	router.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, parsed.Path, nil))
	require.Equal(t, http.StatusBadGateway, redirect.Code)
	require.Empty(t, redirect.Header().Get("Location"))
	require.Equal(t, 2, calls)

	tampered := httptest.NewRecorder()
	ticketOffset := len(agTokenImageDownloadPath) + 5
	replacement := "A"
	if parsed.Path[ticketOffset] == 'A' {
		replacement = "B"
	}
	tamperedPath := parsed.Path[:ticketOffset] + replacement + parsed.Path[ticketOffset+1:]
	router.ServeHTTP(tampered, httptest.NewRequest(http.MethodGet, tamperedPath, nil))
	require.Equal(t, http.StatusNotFound, tampered.Code)

	expired := httptest.NewRecorder()
	clock = issuedAt.Add(agTokenImageDownloadTTL)
	router.ServeHTTP(expired, httptest.NewRequest(http.MethodGet, parsed.Path, nil))
	require.Equal(t, http.StatusNotFound, expired.Code)
	require.Equal(t, 2, calls)
}
