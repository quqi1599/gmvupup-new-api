package controller

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func wanTestMovie(seconds uint32, handler string) []byte {
	box := func(tag string, data []byte) []byte {
		p := binary.BigEndian.AppendUint32(nil, uint32(len(data)+8))
		return append(append(p, tag...), data...)
	}
	header := make([]byte, 100)
	binary.BigEndian.PutUint32(header[12:16], 1000)
	binary.BigEndian.PutUint32(header[16:20], seconds*1000)
	sample := make([]byte, 78)
	binary.BigEndian.PutUint16(sample[24:], 854)
	binary.BigEndian.PutUint16(sample[26:], 480)
	entries := binary.BigEndian.AppendUint32(make([]byte, 4), 1)
	desc := box("stsd", append(entries, box("avc1", sample)...))
	sizes := box("stsz", binary.BigEndian.AppendUint32(make([]byte, 8), 72))
	media := append(box("hdlr", append(make([]byte, 8), handler...)), box("minf", box("stbl", append(desc, sizes...)))...)
	track := box("trak", box("mdia", media))
	root := box("ftyp", []byte("isom\x00\x00\x00\x01isom"))
	root = append(root, box("mdat", make([]byte, 140000))...)
	return append(root, box("moov", append(box("mvhd", header), track...))...)
}

func TestWanMediaUpload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WAN_MEDIA_DIR", dir)
	t.Setenv("WAN_PUBLIC_BASE_URL", "https://assets.example.org/")
	previous := common.CryptoSecret
	common.CryptoSecret = "test-media-key"
	t.Cleanup(func() { common.CryptoSecret = previous })
	var imageData bytes.Buffer
	require.NoError(t, png.Encode(&imageData, image.NewGray(image.Rect(0, 0, 4, 2))))
	upload := func(uid int, name string, files ...[]byte) *httptest.ResponseRecorder {
		t.Helper()
		var data bytes.Buffer
		w := multipart.NewWriter(&data)
		require.NoError(t, w.WriteField("purpose", "happywan"))
		for _, b := range files {
			p, err := w.CreateFormFile("file", name)
			require.NoError(t, err)
			_, err = p.Write(b)
			require.NoError(t, err)
		}
		require.NoError(t, w.Close())
		rr := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rr)
		c.Request = httptest.NewRequest(http.MethodPost, "https://untrusted.example.com/v1/files", &data)
		c.Request.Header.Set("Content-Type", w.FormDataContentType())
		c.Set("id", uid)
		if uid == 5 {
			c.Set("token_model_limit_enabled", true)
			c.Set("token_model_limit", map[string]bool{"other": true})
		}
		WanUpload(c)
		return rr
	}
	get := func(method, ticket, header string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rr)
		c.Request = httptest.NewRequest(method, "/v1/wan/media/test", nil)
		c.Request.Header.Set("Range", header)
		c.Params = gin.Params{{Key: "ticket", Value: ticket}}
		WanMedia(c)
		return rr
	}
	data := imageData.Bytes()
	assert.Equal(t, 401, upload(0, "x.png", data).Code)
	assert.Equal(t, 403, upload(5, "x.png", data).Code)
	assert.Equal(t, 415, upload(4, "x.html", data).Code)
	assert.Equal(t, 400, upload(4, "x.jpg", data).Code)
	assert.Equal(t, 400, upload(4, "x.png", data, data).Code)
	assert.Equal(t, 400, upload(4, "x.png", data[:len(data)-14]).Code)
	assert.Equal(t, 400, upload(4, "x.mp4", wanTestMovie(46, "vide")).Code)
	assert.Equal(t, 400, upload(4, "x.mov", wanTestMovie(3, "soun")).Code)
	assert.Equal(t, 400, upload(4, "x.mov", []byte("not a movie")).Code)
	broken := bytes.Replace(wanTestMovie(3, "vide"), []byte("stsz"), []byte("free"), 1)
	assert.Equal(t, 400, upload(4, "broken.mp4", broken).Code)
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, files)
	var first string
	for _, tc := range []struct {
		uid              int
		name, kind, mime string
		data             []byte
		duration         float64
	}{
		{1, "../filename.png", "image", "image/png", data, 0},
		{2, "../filename.png", "image", "image/png", data, 0},
		{2, "ref.mp4", "video", "video/mp4", wanTestMovie(3, "vide"), 3},
	} {
		resp := upload(tc.uid, tc.name, tc.data)
		require.Equal(t, 200, resp.Code, resp.Body.String())
		var out struct {
			URL       string
			Type      string
			Duration  float64
			Size      int
			ExpiresAt int64 `json:"expires_at"`
		}
		require.NoError(t, common.Unmarshal(resp.Body.Bytes(), &out))
		assert.Equal(t, tc.kind, out.Type)
		assert.Equal(t, tc.duration, out.Duration)
		assert.Equal(t, len(tc.data), out.Size)
		assert.Greater(t, out.ExpiresAt, time.Now().Unix())
		u, err := url.Parse(out.URL)
		require.NoError(t, err)
		assert.Equal(t, "https", u.Scheme)
		assert.Equal(t, "assets.example.org", u.Host)
		assert.NotContains(t, u.Path, "filename")
		ticket := strings.TrimPrefix(u.Path, "/v1/wan/media/")
		if first == "" {
			first = ticket
		} else {
			assert.NotEqual(t, first, ticket)
		}
		head := get(http.MethodHead, ticket, "")
		require.Equal(t, 200, head.Code)
		assert.Equal(t, tc.mime, head.Header().Get("Content-Type"))
		assert.Empty(t, head.Body.Bytes())
		rr := get(http.MethodGet, ticket, "bytes=3-7")
		require.Equal(t, 206, rr.Code)
		assert.Equal(t, tc.data[3:8], rr.Body.Bytes())
		assert.Equal(t, "nosniff", rr.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, tc.data, get(http.MethodGet, ticket, "").Body.Bytes())
		assert.Equal(t, 404, get(http.MethodGet, ticket+".png", "").Code)
		tampered := []byte(ticket)
		tampered[3] ^= 1
		assert.Equal(t, 404, get(http.MethodGet, string(tampered), "").Code)
	}
	assert.Equal(t, data, get(http.MethodGet, first, "").Body.Bytes())
	assert.Equal(t, 404, get(http.MethodGet, "../missing.png", "").Code)
	files, err = os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 3)
	for _, f := range files {
		info, err := f.Info()
		require.NoError(t, err)
		assert.Zero(t, info.Mode().Perm()&0077)
	}
	cipher, err := wanMediaCipher()
	require.NoError(t, err)
	expiredName := fmt.Sprintf("wm-%d-1-%s.png", time.Now().Add(-time.Minute).Unix(), strings.Repeat("A", 26))
	expired := base64.RawURLEncoding.EncodeToString(cipher.Seal(nil, nil, []byte(expiredName), []byte(".png"))) + ".png"
	expiredPath := filepath.Join(dir, expiredName)
	require.NoError(t, os.WriteFile(expiredPath, data, 0600))
	assert.Equal(t, 404, get(http.MethodGet, expired, "").Code)
	require.Equal(t, 200, upload(2, "x.png", data).Code)
	assert.NoFileExists(t, expiredPath)
	ownerFile := filepath.Join(dir, fmt.Sprintf("wm-%d-7-%s.png", time.Now().Add(time.Hour).Unix(), strings.Repeat("B", 26)))
	require.NoError(t, os.WriteFile(ownerFile, nil, 0600))
	require.NoError(t, os.Truncate(ownerFile, 1_000_000_000))
	assert.Equal(t, 429, upload(7, "x.png", data).Code)
	assert.Equal(t, 200, upload(8, "x.png", data).Code)
	t.Setenv("WAN_PUBLIC_BASE_URL", "http://untrusted.example.org")
	assert.Equal(t, 503, upload(2, "x.png", data).Code)
}
