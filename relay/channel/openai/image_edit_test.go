package openai

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// TestConvertImageEditRequestMultipart verifies that ConvertImageRequest
// re-serializes multipart image edit requests with all fields (including
// stream) and the file intact, both when the form was already parsed and when
// it must be re-parsed from the reusable body.
func TestConvertImageEditRequestMultipart(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newMultipartContext := func(t *testing.T, prompt string) *gin.Context {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("model", "gpt-image-1"))
		require.NoError(t, writer.WriteField("prompt", prompt))
		require.NoError(t, writer.WriteField("stream", "true"))
		require.NoError(t, writer.WriteField("partial_images", "3"))
		part, err := writer.CreateFormFile("image", "input.png")
		require.NoError(t, err)
		_, err = part.Write([]byte("fake image"))
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("complexity", "low"))
		for _, name := range []string{"mask", "markup"} {
			part, err := writer.CreateFormFile(name, name+".png")
			require.NoError(t, err)
			_, err = part.Write([]byte("fake " + name))
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())

		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())
		return c
	}

	convertAndReplay := func(t *testing.T, c *gin.Context, prompt string) {
		info := &relaycommon.RelayInfo{
			RelayMode: relayconstant.RelayModeImagesEdits,
		}
		request := dto.ImageRequest{
			Model:  "gpt-image-1",
			Prompt: prompt,
			Stream: common.GetPointer(true),
		}

		converted, err := (&Adaptor{}).ConvertImageRequest(c, info, request)
		require.NoError(t, err)
		convertedBody, ok := converted.(*bytes.Buffer)
		require.True(t, ok)

		replayedRequest := httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(convertedBody.Bytes()))
		replayedRequest.Header.Set("Content-Type", c.Request.Header.Get("Content-Type"))
		require.NoError(t, replayedRequest.ParseMultipartForm(32<<20))

		require.Equal(t, "gpt-image-1", replayedRequest.PostForm.Get("model"))
		require.Equal(t, prompt, replayedRequest.PostForm.Get("prompt"))
		require.Equal(t, "true", replayedRequest.PostForm.Get("stream"))
		require.Equal(t, "3", replayedRequest.PostForm.Get("partial_images"))
		require.Len(t, replayedRequest.MultipartForm.File["image"], 1)
		require.Equal(t, "low", replayedRequest.PostForm.Get("complexity"))
		require.Len(t, replayedRequest.MultipartForm.File["mask"], 1)
		require.Len(t, replayedRequest.MultipartForm.File["markup"], 1)

		file, err := replayedRequest.MultipartForm.File["image"][0].Open()
		require.NoError(t, err)
		defer file.Close()
		fileBytes, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, []byte("fake image"), fileBytes)
	}

	t.Run("with pre-parsed form", func(t *testing.T) {
		prompt := "edit this image"
		c := newMultipartContext(t, prompt)
		require.NoError(t, c.Request.ParseMultipartForm(32<<20))

		convertAndReplay(t, c, prompt)
	})

	t.Run("re-parses reusable body when form is missing", func(t *testing.T) {
		prompt := "edit without pre-parsed form"
		c := newMultipartContext(t, prompt)

		storage, err := common.GetBodyStorage(c)
		require.NoError(t, err)
		c.Request.Body = io.NopCloser(storage)
		c.Request.MultipartForm = nil
		c.Request.PostForm = nil

		convertAndReplay(t, c, prompt)
	})
}

// Exercise the same deserialize, copy, model mapping and marshal boundaries as
// /v1/images. AGToken uses size for the resolution tier and aspect_ratio for shape.
func TestAGTokenAspectRatioRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		route              int
		model, ratio, base string
		keep               bool
	}{
		{2, "gemini-nano-banana-3", "9:16", "https://agtoken.vip", true},
		{1, "gpt-image-2.6-flare", "16:9", "https://agtoken.vip/", true},
		{2, "gemini-nano-banana-3", "1:1", "https://agtoken.vip", true},
		{2, "gemini-nano-banana-3", "9:16", "https://example.com", false},
		{9, "gemini-nano-banana-3", "9:16", "https://agtoken.vip", false},
		{2, "other", "9:16", "https://agtoken.vip", false},
	} {
		for _, mode := range []int{relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
			c.Request.Header.Set("Content-Type", "application/json")
			original, err := common.Marshal(map[string]any{"model": "public-name", "prompt": "Bag", "size": "2k", "aspect_ratio": tc.ratio, "n": 1, "unknown_extension": true, "parameters": map[string]any{"n": 12}})
			require.NoError(t, err)
			var input dto.ImageRequest
			require.NoError(t, common.Unmarshal(original, &input))
			request, err := common.DeepCopy(&input)
			require.NoError(t, err)
			request.SetModelName(tc.model)
			info := &relaycommon.RelayInfo{RelayMode: mode, ChannelMeta: &relaycommon.ChannelMeta{ChannelId: tc.route, ChannelBaseUrl: tc.base, UpstreamModelName: tc.model}}
			out, err := (&Adaptor{}).ConvertImageRequest(c, info, *request)
			require.NoError(t, err)
			encoded, err := common.Marshal(out)
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, common.Unmarshal(encoded, &got))
			require.Equal(t, tc.model, got["model"])
			require.Equal(t, "2k", got["size"])
			require.EqualValues(t, 1, got["n"])
			require.NotContains(t, got, "unknown_extension")
			require.NotContains(t, got, "parameters")
			if tc.keep {
				require.Equal(t, tc.ratio, got["aspect_ratio"])
			} else {
				require.NotContains(t, got, "aspect_ratio")
			}
		}
	}
}
