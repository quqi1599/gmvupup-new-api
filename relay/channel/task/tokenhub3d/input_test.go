package tokenhub3d

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHy3DInlineImageValidation(t *testing.T) {
	makePNG := func(w, h int) []byte {
		var imageBytes bytes.Buffer
		require.NoError(t, png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, w, h))))
		return imageBytes.Bytes()
	}
	inline := func(encoded string) []byte {
		return []byte(`{"model":"hy-3d-3.6","image_base64":"` + encoded + `"}`)
	}
	valid := makePNG(128, 5000)
	encoded := base64.StdEncoding.EncodeToString(valid)
	require.NoError(t, validateInput(inline(encoded)))
	require.ErrorContains(t, validateInput(inline(encoded+"!")), "valid base64")
	require.ErrorContains(t, validateInput(inline(base64.StdEncoding.EncodeToString([]byte("text")))), "JPEG, PNG or WebP")
	require.ErrorContains(t, validateInput(inline(base64.StdEncoding.EncodeToString(makePNG(127, 128)))), "128 and 5000")
	large := make([]byte, 6_000_001)
	copy(large, valid)
	require.ErrorContains(t, validateInput(inline(base64.StdEncoding.EncodeToString(large))), "at most 6 MB")
}

func TestHy3DGenerationOptions(t *testing.T) {
	const front = `{"model":"hy-3d-3.6","image_url":"https://example.com/front.png"`
	const side = `,"multi_view_images":[{"view_type":"back","view_image_url":"https://example.com/back.png"}]`
	for _, tc := range []struct {
		name, fields, err string
	}{
		{name: "multi-view Normal keeps explicit zero and false", fields: side + `,"ao_strength":0,"face_strict_mode":false,"enable_pbr":false,"tex_res":"8k","tex_fmt":"jpg"`},
		{name: "Geometry ignores texture controls", fields: `,"generate_type":"Geometry","ao_strength":0,"face_count":1000,"result_format":"stl"`},
		{name: "face_count upper bound", fields: `,"face_count":2000000`},
		{name: "style only applies to text", fields: `,"style":"cartoon"`, err: "style is unavailable"},
		{name: "case-sensitive generation mode", fields: `,"generate_type":"normal"`, err: "generate_type"},
		{name: "face_count must be an integer", fields: `,"face_count":1000.5`, err: "face_count"},
		{name: "face_count lower bound", fields: `,"face_count":999`, err: "face_count"},
		{name: "omission selects default GLB", fields: `,"result_format":"glb"`, err: "result_format"},
		{name: "single-view AO is invalid", fields: `,"ao_strength":0`, err: "requires multi-view"},
		{name: "AO range", fields: side + `,"ao_strength":1.1`, err: "between 0 and 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateInput([]byte(front + tc.fields + "}"))
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.err)
			}
		})
	}
}
