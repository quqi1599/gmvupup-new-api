package jsplugin

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const happyWanFileLimit = 200_000_000

var errWanDuration = errors.New("reference_video requires a public HTTPS MP4 or MOV with readable movie duration, 2 to 45 seconds per clip and 45 seconds total")

// Read only the movie header. Skip large mdat boxes by requesting a bounded
// range at the next box, so a reference need not fit the gateway's body buffer.
// Never send channel credentials, input cookies, or client headers to media URLs.
func wanRange(ctx context.Context, client *http.Client, raw string, start int64) ([]byte, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, 0, errWanDuration
	}
	const window = 128 << 10
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+window-1))
	req.Header.Set("Accept-Encoding", "identity")
	res, err := client.Do(req)
	if err != nil {
		return nil, 0, errWanDuration
	}
	defer res.Body.Close()
	size := res.ContentLength
	if res.StatusCode == http.StatusPartialContent {
		var lo, hi int64
		n, e := fmt.Sscanf(res.Header.Get("Content-Range"), "bytes %d-%d/%d", &lo, &hi, &size)
		if e != nil || n != 3 || lo != start || hi < lo || hi >= size || hi-lo >= window {
			return nil, 0, errWanDuration
		}
	} else if res.StatusCode != http.StatusOK || start != 0 {
		return nil, 0, errWanDuration
	}
	if size <= start || size > happyWanFileLimit {
		return nil, 0, errWanDuration
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, window))
	if err != nil || len(data) < 8 || int64(len(data)) > size-start {
		return nil, 0, errWanDuration
	}
	return data, size, nil
}

// ISO BMFF and QuickTime use the same mvhd version 0/1 timescale and duration.
func wanMovieSeconds(ctx context.Context, client *http.Client, raw string) (float64, error) {
	var data []byte
	var offset, base, size, limit int64
	reads := 0
	inMovie := false
	for range 64 {
		if len(data) < 48 && (size == 0 || offset < size) {
			if reads >= 4 {
				return 0, errWanDuration
			}
			b, length, err := wanRange(ctx, client, raw, offset)
			if err != nil || size > 0 && size != length {
				return 0, errWanDuration
			}
			data, base, size = b, offset, length
			if limit == 0 {
				limit = size
			}
			reads++
		}
		if len(data) < 8 || offset >= limit {
			return 0, errWanDuration
		}
		count := uint64(binary.BigEndian.Uint32(data))
		kind := string(data[4:8])
		header := 8
		switch count {
		case 0:
			count = uint64(limit - offset)
		case 1:
			if len(data) < 16 {
				return 0, errWanDuration
			}
			count = binary.BigEndian.Uint64(data[8:])
			header = 16
		}
		if count < uint64(header) || count > uint64(limit-offset) {
			return 0, errWanDuration
		}
		step := int64(count)
		if !inMovie && kind == "moov" {
			inMovie = true
			limit = offset + step
			step = int64(header)
		} else if inMovie && kind == "mvhd" {
			v := data[header:min(len(data), int(count))]
			if len(v) < 20 {
				return 0, errWanDuration
			}
			var ticks uint64
			var scale uint32
			switch v[0] {
			case 0:
				scale = binary.BigEndian.Uint32(v[12:])
				ticks = uint64(binary.BigEndian.Uint32(v[16:]))
			case 1:
				if len(v) < 32 {
					return 0, errWanDuration
				}
				scale = binary.BigEndian.Uint32(v[20:])
				ticks = binary.BigEndian.Uint64(v[24:])
			default:
				return 0, errWanDuration
			}
			if scale == 0 || ticks < 2*uint64(scale) || ticks > 45*uint64(scale) {
				return 0, errWanDuration
			}
			// Some 24 fps encoders include the last frame twice in mvhd.
			// A three-second source read 3.042 in mvhd and 3.000 in both
			// the decoded clip and supplier statement. Round only this small
			// positive excess down. Final provider usage takes precedence.
			unit := uint64(scale)
			if (ticks%unit)*1000 <= 42*unit {
				return float64(ticks / unit), nil
			}
			return float64(ticks) / float64(scale), nil
		}
		offset += step
		data = data[min(int(step), len(data)):]
		if offset-base >= 128<<10 {
			data = nil
		}
	}
	return 0, errWanDuration
}

func measureHappyWan(c *gin.Context) error {
	raw, _ := c.Get("task_request")
	body, ok := raw.(map[string]any)
	if !ok {
		return errWanDuration
	}
	media, _ := body["media"].([]any)
	// Only normalized plugin inputs are accepted. Never trust a caller's duration
	// for the source clip, including on a retried channel selection.
	delete(body, "measuredInputSeconds")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	var total float64
	clips := 0
	for _, entry := range media {
		item, _ := entry.(map[string]any)
		if item["type"] != "reference_video" {
			continue
		}
		clips++
		rawURL, _ := item["url"].(string)
		u, err := url.Parse(rawURL)
		if clips > 10 || err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || strings.Contains(u.Host, "%") || service.ValidateSSRFProtectedFetchURL(rawURL) != nil {
			return errWanDuration
		}
		client := service.GetSSRFProtectedHTTPClient()
		if client == nil {
			return errWanDuration
		}
		seconds, err := wanMovieSeconds(ctx, client, rawURL)
		if err != nil {
			return errWanDuration
		}
		total += seconds
		if total > 45 {
			return errWanDuration
		}
	}
	if clips > 0 {
		body["measuredInputSeconds"] = total
	}
	return nil
}
