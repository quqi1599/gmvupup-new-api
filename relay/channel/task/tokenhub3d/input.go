package tokenhub3d

import (
	"bufio"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/dto"
	"github.com/tidwall/gjson"
	_ "golang.org/x/image/webp"
)

func validateInput(data []byte) error {
	root := gjson.ParseBytes(data)
	model := root.Get("model")
	if !gjson.ValidBytes(data) || !uniqueFields(root) || model.Type != gjson.String || model.Str == "" {
		return errors.New("expected a JSON object with unique fields and a model name")
	}
	if root.Get("prompt").Exists() || root.Get("stream").Exists() {
		return errors.New("Hy3D 3.6 accepts images in asynchronous task mode")
	}
	if root.Get("style").Exists() {
		return errors.New("style is unavailable for Hy3D 3.6 image inputs")
	}
	imageURL, encoded, views := root.Get("image_url"), root.Get("image_base64"), root.Get("multi_view_images")
	if imageURL.Exists() == encoded.Exists() {
		return errors.New("provide exactly one of image_url and image_base64")
	}
	if imageURL.Exists() && (imageURL.Type != gjson.String || !dto.TokenHub3DHTTPURL(imageURL.Str)) {
		return errors.New("image_url must be an absolute HTTP or HTTPS URL")
	}
	if encoded.Exists() {
		if err := validateInlineImage(encoded); err != nil {
			return err
		}
	}
	if views.Exists() {
		if !imageURL.Exists() {
			return errors.New("multi_view_images needs a front image_url")
		}
		if err := validateViews(views); err != nil {
			return err
		}
	}
	return validateGenerationOptions(root, views.Exists())
}

func validateInlineImage(encoded gjson.Result) error {
	if encoded.Type != gjson.String {
		return errors.New("image_base64 must be a string")
	}
	const maxImageBytes = 6_000_000
	decoder := base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded.Str))
	limited := &io.LimitedReader{R: decoder, N: maxImageBytes + 1}
	reader := bufio.NewReader(limited)
	config, format, err := image.DecodeConfig(reader)
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return errors.New("image_base64 must encode a JPEG, PNG or WebP image")
	}
	if config.Width < 128 || config.Height < 128 || config.Width > 5000 || config.Height > 5000 {
		return errors.New("image_base64 dimensions must be between 128 and 5000 pixels per side")
	}
	if _, err = io.Copy(io.Discard, reader); err != nil || limited.N == 0 {
		return errors.New("image_base64 must be valid base64 and decode to at most 6 MB")
	}
	return nil
}

func validateViews(views gjson.Result) error {
	list := views.Array()
	if !views.IsArray() || len(list) == 0 {
		return errors.New("multi_view_images must contain at least one reference image")
	}
	seen := map[string]bool{}
	for _, view := range list {
		kind, ref := view.Get("view_type"), view.Get("view_image_url")
		if !uniqueFields(view) || kind.Type != gjson.String || ref.Type != gjson.String ||
			!dto.TokenHub3DHTTPURL(ref.Str) || seen[kind.Str] {
			return errors.New("each reference needs a distinct view_type and an absolute view_image_url")
		}
		switch kind.Str {
		case "back", "left", "right", "top", "bottom", "left_front", "right_front":
			seen[kind.Str] = true
		default:
			return errors.New("unknown multi_view_images view_type")
		}
	}
	return nil
}

func validateGenerationOptions(root gjson.Result, multiView bool) error {
	mode := root.Get("generate_type")
	if mode.Exists() && (mode.Type != gjson.String || (mode.Str != "Normal" && mode.Str != "Geometry")) {
		return errors.New("generate_type must be Normal or Geometry")
	}
	if value := root.Get("face_count"); value.Exists() {
		count, err := strconv.ParseInt(value.Raw, 10, 64)
		if err != nil || count < 1000 || count > 2_000_000 {
			return errors.New("face_count must be an integer from 1000 to 2000000")
		}
	}
	if value := root.Get("face_strict_mode"); value.Exists() && !value.IsBool() {
		return errors.New("face_strict_mode must be a boolean")
	}
	if format := root.Get("result_format"); format.Exists() &&
		(format.Type != gjson.String || (format.Str != "stl" && format.Str != "usdz" && format.Str != "fbx")) {
		return errors.New("result_format must be stl, usdz or fbx, or omitted for the default formats")
	}
	if mode.Str == "Geometry" {
		// The provider ignores texture controls in geometry mode.
		return nil
	}
	for _, field := range []string{"enable_pbr", "seam_less", "bake_lighting"} {
		if value := root.Get(field); value.Exists() && !value.IsBool() {
			return errors.New(field + " must be a boolean")
		}
	}
	if value := root.Get("tex_res"); value.Exists() && (value.Type != gjson.String ||
		(value.Str != "2k" && value.Str != "4k" && value.Str != "8k")) {
		return errors.New("tex_res must be 2k, 4k or 8k")
	}
	if value := root.Get("tex_fmt"); value.Exists() && (value.Type != gjson.String ||
		(value.Str != "png" && value.Str != "jpeg" && value.Str != "jpg" && value.Str != "webp")) {
		return errors.New("tex_fmt must be png, jpeg, jpg or webp")
	}
	if value := root.Get("ao_strength"); value.Exists() &&
		(!multiView || value.Type != gjson.Number || value.Num < 0 || value.Num > 1) {
		return errors.New("ao_strength must be between 0 and 1 and requires multi-view input in Normal mode")
	}
	return nil
}

func uniqueFields(root gjson.Result) bool {
	if !root.IsObject() {
		return false
	}
	fields := map[string]bool{}
	unique := true
	root.ForEach(func(key, _ gjson.Result) bool {
		unique = !fields[key.Str]
		fields[key.Str] = true
		return unique
	})
	return unique
}
