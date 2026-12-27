package controller

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
)

const (
	wanImageBytes = 30_000_000
	wanVideoBytes = 200_000_000
	wanMediaTTL   = 6 * time.Hour
)

var (
	wanFormats = map[string]string{
		".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp",
		".mp4": "video/mp4", ".mov": "video/quicktime",
	}
	wanStoredFile  = regexp.MustCompile(`^wm-([0-9]{10})-([0-9]{1,20})-([A-Z2-7]{26})\.(jpg|jpeg|png|webp|mp4|mov)$`)
	wanUploadSlots = make(chan struct{}, 4)
	wanPublishMu   sync.Mutex
	errWanFull     = errors.New("Temporary media storage limit reached")
)

func wanDirectory() string {
	if d := os.Getenv("WAN_MEDIA_DIR"); d != "" {
		return d
	}
	return "/data/wan-media"
}

func wanPublicBase() string {
	base := os.Getenv("WAN_PUBLIC_BASE_URL")
	configured := base != ""
	if !configured {
		base = system_setting.ServerAddress
	}
	if service.ValidateTaskArtifactBaseURL(base) != nil {
		return ""
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.Path != "" && u.Path != "/" {
		return ""
	}
	if u.Scheme == "https" && (u.Port() == "" || u.Port() == "443") {
		return strings.TrimSuffix(base, "/")
	}
	// Cleartext is only allowed with an explicit loopback development setting.
	if configured && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1") {
		return strings.TrimSuffix(base, "/")
	}
	return ""
}

// The uploader's id, storage name and expiry stay opaque to the provider.
// The public, reusable read capability carries no login or API credentials.
func wanMediaCipher() (cipher.AEAD, error) {
	if common.CryptoSecret == "" {
		return nil, errors.New("Missing media ticket secret")
	}
	key := sha256.Sum256([]byte("wan-media-v1\x00" + common.CryptoSecret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Serialize the capacity check and atomic publish for this single-node store.
// Only files created by this feature are eligible for expiry cleanup.
func publishWanFile(temp, name string, uid int, size int64, expires time.Time) error {
	wanPublishMu.Lock()
	defer wanPublishMu.Unlock()
	dir := filepath.Dir(temp)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	now := time.Now()
	owner := strconv.Itoa(uid)
	var mine, total int64
	var owned, count int
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		old := e.Name()
		if strings.HasPrefix(old, ".wan-upload-") {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
				_ = os.Remove(filepath.Join(dir, old))
			}
			continue
		}
		parts := wanStoredFile.FindStringSubmatch(old)
		if parts == nil {
			continue
		}
		expiry, _ := strconv.ParseInt(parts[1], 10, 64)
		if expiry <= now.Unix() {
			if err := os.Remove(filepath.Join(dir, old)); err == nil || os.IsNotExist(err) {
				continue
			}
		}
		info, err := e.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		count++
		total += info.Size()
		if parts[2] == owner {
			mine += info.Size()
			owned++
		}
	}
	if owned >= 64 || count >= 4096 || mine+size > 1_000_000_000 || total+size > 8_000_000_000 {
		return errWanFull
	}
	dst := filepath.Join(dir, name)
	if err := os.Rename(temp, dst); err != nil {
		return err
	}
	time.AfterFunc(time.Until(expires), func() { _ = os.Remove(dst) })
	return nil
}

func wanUploadError(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, gin.H{"error": gin.H{"message": message, "code": "wan_media_error"}})
}

// WanUpload accepts a single multipart file for the HappyWan video endpoint.
// Stream to a private temporary file; never use the client name as a path.
func WanUpload(c *gin.Context) {
	uid := c.GetInt("id")
	if uid <= 0 {
		wanUploadError(c, 401, "Authentication required")
		return
	}
	if c.GetBool("token_model_limit_enabled") {
		raw, _ := c.Get("token_model_limit")
		limits, _ := raw.(map[string]bool)
		if !limits["happywan"] {
			wanUploadError(c, 403, "The key does not allow HappyWan")
			return
		}
	}
	base := wanPublicBase()
	aead, err := wanMediaCipher()
	if err != nil || base == "" {
		wanUploadError(c, 503, "Media hosting is not configured")
		return
	}
	select {
	case wanUploadSlots <- struct{}{}:
		defer func() { <-wanUploadSlots }()
	default:
		wanUploadError(c, 429, "Too many active uploads")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, wanVideoBytes+(1<<20))
	reader, err := c.Request.MultipartReader()
	if err != nil {
		wanUploadError(c, 400, "Send multipart/form-data with one file field")
		return
	}
	var temp, ext string
	var size int64
	var duration float64
	for parts := 0; ; parts++ {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil || parts >= 3 {
			wanUploadError(c, 400, "Invalid multipart upload")
			return
		}
		if part.FormName() == "purpose" && part.FileName() == "" {
			b, readErr := io.ReadAll(io.LimitReader(part, 129))
			if readErr != nil || len(b) > 128 {
				wanUploadError(c, 400, "Invalid upload purpose")
				return
			}
			continue
		}
		if part.FormName() != "file" || temp != "" || part.FileName() == "" {
			wanUploadError(c, 400, "Provide exactly one file in the file field")
			return
		}
		ext = strings.ToLower(filepath.Ext(part.FileName()))
		mimeType := wanFormats[ext]
		if mimeType == "" {
			wanUploadError(c, 415, "Supported formats are JPG, PNG, WebP, MP4 and MOV")
			return
		}
		limit := int64(wanImageBytes)
		if strings.HasPrefix(mimeType, "video/") {
			limit = wanVideoBytes
		}
		dir := wanDirectory()
		if !filepath.IsAbs(dir) || os.MkdirAll(dir, 0700) != nil {
			wanUploadError(c, 503, "Temporary storage unavailable")
			return
		}
		f, err := os.CreateTemp(dir, ".wan-upload-")
		if err != nil {
			wanUploadError(c, 503, "Temporary storage unavailable")
			return
		}
		temp = f.Name()
		defer os.Remove(temp)
		size, err = io.Copy(f, io.LimitReader(part, limit+1))
		var tooBig *http.MaxBytesError
		if size > limit || errors.As(err, &tooBig) {
			_ = f.Close()
			wanUploadError(c, 413, "Upload limit exceeded (30 MB per image, 200 MB per video)")
			return
		}
		if err != nil || size == 0 {
			_ = f.Close()
			wanUploadError(c, 400, "Empty or incomplete upload")
			return
		}
		duration, err = service.ValidateWanMedia(f, size, ext)
		closeErr := f.Close()
		if err != nil {
			wanUploadError(c, 400, err.Error())
			return
		}
		if closeErr != nil {
			wanUploadError(c, 503, "Temporary storage unavailable")
			return
		}
	}
	if temp == "" {
		wanUploadError(c, 400, "Missing file")
		return
	}
	expires := time.Now().Add(wanMediaTTL).Truncate(time.Second)
	id := rand.Text()
	name := fmt.Sprintf("wm-%d-%d-%s%s", expires.Unix(), uid, id, ext)
	if err := publishWanFile(temp, name, uid, size, expires); err != nil {
		if errors.Is(err, errWanFull) {
			wanUploadError(c, 429, errWanFull.Error())
			return
		}
		wanUploadError(c, 503, "Temporary storage unavailable")
		return
	}
	sealed := aead.Seal(nil, nil, []byte(name), []byte(ext))
	ticket := base64.RawURLEncoding.EncodeToString(sealed) + ext
	kind, _, _ := strings.Cut(wanFormats[ext], "/")
	c.JSON(http.StatusOK, gin.H{"id": "file-" + id, "object": "file", "url": base + "/v1/wan/media/" + ticket, "type": kind, "expires_at": expires.Unix(), "size": size, "duration": duration})
}

// WanMedia allows uncredentialed GET, HEAD and byte ranges for one encrypted
// capability until expiry. Do not reflect client filenames or upstream headers.
func WanMedia(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Header("Referrer-Policy", "no-referrer")
	ticket := c.Param("ticket")
	if len(ticket) > 192 || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
		c.AbortWithStatus(404)
		return
	}
	ext := filepath.Ext(ticket)
	aead, err := wanMediaCipher()
	if err != nil || wanFormats[ext] == "" {
		c.AbortWithStatus(404)
		return
	}
	blob, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimSuffix(ticket, ext))
	if err != nil {
		c.AbortWithStatus(404)
		return
	}
	data, err := aead.Open(nil, nil, blob, []byte(ext))
	name := string(data)
	if err != nil || !strings.HasSuffix(name, ext) {
		c.AbortWithStatus(404)
		return
	}
	parts := wanStoredFile.FindStringSubmatch(name)
	if parts == nil {
		c.AbortWithStatus(404)
		return
	}
	expires, _ := strconv.ParseInt(parts[1], 10, 64)
	if expires <= time.Now().Unix() {
		c.AbortWithStatus(404)
		return
	}
	f, err := os.OpenInRoot(wanDirectory(), name)
	if err != nil {
		c.AbortWithStatus(404)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		c.AbortWithStatus(404)
		return
	}
	c.Header("Content-Type", wanFormats[ext])
	http.ServeContent(c.Writer, c.Request, "asset"+ext, stat.ModTime(), f)
}
