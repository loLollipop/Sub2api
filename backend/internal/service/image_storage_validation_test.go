package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImageResultUploaderRejectsUntrustedImageBytes(t *testing.T) {
	oversized := append([]byte(nil), pngBytes...)
	binary.BigEndian.PutUint32(oversized[16:20], 20000)
	binary.BigEndian.PutUint32(oversized[29:33], crc32.ChecksumIEEE(oversized[12:29]))
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"SVG", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)},
		{"HTML with image header", []byte("<html>not an image</html>")},
		{"header only", []byte("\x89PNG\r\n\x1a\nfake-png-payload")},
		{"truncated pixels", pngBytes[:40]},
		{"oversized dimensions", oversized},
	} {
		for _, source := range []string{"b64", "data", "download"} {
			t.Run(tc.name+"/"+source, func(t *testing.T) {
				storage := &fakeImageStorage{}
				uploader := NewImageResultUploader(storage, "images/", 0, newStaticImageDownloadClient("image/png", tc.data))
				item := map[string]string{"b64_json": base64.StdEncoding.EncodeToString(tc.data)}
				if source == "data" {
					item = map[string]string{"url": "data:image/png;base64," + item["b64_json"]}
				}
				if source == "download" {
					item = map[string]string{"url": "https://images.example.test/image.png"}
				}
				payload, err := json.Marshal(map[string]any{"data": []map[string]string{item}})
				require.NoError(t, err)
				_, err = uploader.Rewrite(context.Background(), "validation", payload)
				require.Error(t, err)
				require.Empty(t, storage.saved)
			})
		}
	}
	storage := &fakeImageStorage{}
	uploader := NewImageResultUploader(storage, "images/", 3, nil)
	_, err := uploader.Rewrite(context.Background(), "bounded", json.RawMessage(`{"data":[{"b64_json":"Zm91cg=="}]}`))
	require.ErrorContains(t, err, "exceeds 3 bytes")
	require.Empty(t, storage.saved)
}

func TestImageResultUploaderAcceptsDecodedBitmapFormats(t *testing.T) {
	for _, tc := range []struct {
		name        string
		encode      func(*bytes.Buffer) error
		contentType string
	}{
		{"JPEG", func(b *bytes.Buffer) error { return jpeg.Encode(b, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil) }, "image/jpeg"},
		{"GIF", func(b *bytes.Buffer) error { return gif.Encode(b, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil) }, "image/gif"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			require.NoError(t, tc.encode(&b))
			got, err := validateImageBytes(b.Bytes())
			require.NoError(t, err)
			require.Equal(t, tc.contentType, got)
		})
	}
}
