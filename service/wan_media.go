package service

import (
	"encoding/binary"
	"errors"

	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"

	"github.com/abema/go-mp4"
	_ "golang.org/x/image/webp"
)

// WanMovieHeaderSeconds reads a QuickTime or ISO BMFF mvhd payload (version
// 0/1). Upload previews and remote preflight must agree on the same duration.
func WanMovieHeaderSeconds(v []byte) (float64, bool) {
	if len(v) < 20 {
		return 0, false
	}
	var ticks uint64
	var scale uint32
	switch v[0] {
	case 0:
		scale = binary.BigEndian.Uint32(v[12:])
		ticks = uint64(binary.BigEndian.Uint32(v[16:]))
	case 1:
		if len(v) < 32 {
			return 0, false
		}
		scale = binary.BigEndian.Uint32(v[20:])
		ticks = binary.BigEndian.Uint64(v[24:])
	default:
		return 0, false
	}
	unit := uint64(scale)
	if unit == 0 || ticks < 2*unit || ticks > 45*unit {
		return 0, false
	}
	// Some 24 fps encoders include the last frame twice in mvhd.
	// Round only this small positive excess down. Final provider usage prevails.
	if (ticks%unit)*1000 <= 42*unit {
		return float64(ticks / unit), true
	}
	return float64(ticks) / float64(unit), true
}

var errWanMovie = errors.New("Use an MP4 or MOV with a video track, readable duration and 2–45 seconds of footage")

// Read only fixed-size headers. Skip media payloads and unknown containers;
// neither box sizes nor nested user data determine our allocations.
func wanFileSeconds(file *os.File, size int64) (float64, error) {
	var seconds float64
	var media, video, videoHandler, visualDescription, samples bool
	count := 0
	var inspect func(int64, int64, string) error
	inspect = func(offset, end int64, parent string) error {
		for offset < end {
			count++
			if end-offset < 8 || count > 512 {
				return errWanMovie
			}
			section := io.NewSectionReader(file, offset, end-offset)
			b, err := mp4.ReadBoxInfo(section)
			if err != nil || b.Size < b.HeaderSize || b.Size > uint64(end-offset) {
				return errWanMovie
			}
			next := offset + int64(b.Size)
			n := int64(b.Size - b.HeaderSize)
			kind := string(b.Type[:])
			if offset == 0 && kind != "ftyp" {
				return errWanMovie
			}
			switch parent + "/" + kind {
			case "/ftyp":
				var brand [4]byte
				if offset != 0 || n < 8 || n > 4096 {
					return errWanMovie
				}
				if _, err := io.ReadFull(section, brand[:]); err != nil {
					return errWanMovie
				}
				switch string(brand[:]) {
				case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "iso7", "iso8", "iso9", "mp41", "mp42", "avc1", "M4V ", "qt  ", "MSNV", "F4V ", "dash":
				default:
					return errWanMovie
				}
			case "/moov", "moov/trak", "trak/mdia", "mdia/minf", "minf/stbl":
				if kind == "mdia" {
					videoHandler, visualDescription, samples = false, false, false
				}

				if err := inspect(offset+int64(b.HeaderSize), next, kind); err != nil {
					return err
				}
				if kind == "mdia" && videoHandler && visualDescription && samples {
					video = true
				}
			case "stbl/stsd":
				// ISO VisualSampleEntry width and height are at bytes 32..35
				// from its start, after the full-box header and entry count.
				var description [44]byte
				if n >= 44 {
					if _, err := io.ReadFull(section, description[:]); err != nil {
						return errWanMovie
					}
					length := int64(binary.BigEndian.Uint32(description[8:]))
					visualDescription = binary.BigEndian.Uint32(description[4:]) > 0 && length >= 86 && length <= n-8 &&
						binary.BigEndian.Uint16(description[40:]) > 0 && binary.BigEndian.Uint16(description[42:]) > 0
				}
			case "stbl/stsz", "stbl/stz2":
				var sizes [12]byte
				if n < 12 {
					return errWanMovie
				}
				if _, err := io.ReadFull(section, sizes[:]); err != nil {
					return errWanMovie
				}
				samples = binary.BigEndian.Uint32(sizes[8:]) > 0
			case "/mdat":
				media = media || n > 0
			case "moov/mvhd":
				var buf [32]byte
				if seconds != 0 || n < 32 {
					return errWanMovie
				}
				if _, err := io.ReadFull(section, buf[:]); err != nil {
					return errWanMovie
				}
				value, ok := WanMovieHeaderSeconds(buf[:])
				if !ok {
					return errWanMovie
				}
				seconds = value
			case "mdia/hdlr":
				var handler [12]byte
				if n < 12 {
					return errWanMovie
				}
				if _, err := io.ReadFull(section, handler[:]); err != nil {
					return errWanMovie
				}
				videoHandler = string(handler[8:]) == "vide"
			}
			offset = next
		}
		return nil
	}
	if inspect(0, size, "") != nil || !media || !video || seconds == 0 {
		return 0, errWanMovie
	}
	return seconds, nil
}

// Serialize large decodes so simultaneous uploads cannot multiply pixel memory.
var wanImageDecode = make(chan struct{}, 1)

// ValidateWanMedia verifies the actual file, not the client-supplied MIME type.
// An image has zero duration. The subsequent video billing pass independently
// re-measures the reference and ignores all client-provided input durations.
func ValidateWanMedia(file *os.File, size int64, ext string) (float64, error) {
	if ext == ".mp4" || ext == ".mov" {
		return wanFileSeconds(file, size)
	}
	expected := map[string]string{".jpg": "jpeg", ".jpeg": "jpeg", ".webp": "webp", ".png": "png"}[ext]
	cfg, format, err := image.DecodeConfig(io.NewSectionReader(file, 0, size))
	if err != nil || expected == "" || format != expected {
		return 0, errors.New("Use a valid JPEG, PNG or WebP image with a matching file extension")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 8192*8192 {
		return 0, errors.New("Image dimensions exceed the supported pixel limit")
	}
	wanImageDecode <- struct{}{}
	defer func() { <-wanImageDecode }()
	if _, _, err = image.Decode(io.NewSectionReader(file, 0, size)); err != nil {
		return 0, errors.New("The image is incomplete or damaged")
	}
	return 0, nil
}
