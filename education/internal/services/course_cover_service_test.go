package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCoverUploader struct {
	contentType string
	calls       int
	err         error
}

func (f *fakeCoverUploader) UploadAsset(_ context.Context, _, _, contentType string, _ []byte) (string, error) {
	f.calls++
	f.contentType = contentType
	return "asset-1", f.err
}

func TestCourseCoverService_UploadCover(t *testing.T) {
	for contentType, data := range map[string]string{
		"image/jpeg": "\xff\xd8\xff\xe0resto",
		"image/png":  "\x89PNG\r\n\x1a\nresto",
		"image/webp": "RIFF\x00\x00\x00\x00WEBPVP8 ",
	} {
		up := &fakeCoverUploader{}
		id, err := NewCourseCoverService(up).UploadCover(context.Background(), "foto", []byte(data))
		require.NoError(t, err)
		assert.Equal(t, "asset-1", id)
		assert.Equal(t, contentType, up.contentType)
	}
}

func TestCourseCoverService_UploadCover_Invalida(t *testing.T) {
	grande := append([]byte("\xff\xd8\xff"), make([]byte, maxImageBytes)...)
	for nombre, data := range map[string][]byte{
		"vacía":                  nil,
		"más de 5 MB":            grande,
		"html con extensión jpg": []byte("<html><script>alert(1)</script></html>"),
		"pdf":                    []byte("%PDF-1.7"),
	} {
		t.Run(nombre, func(t *testing.T) {
			up := &fakeCoverUploader{}
			_, err := NewCourseCoverService(up).UploadCover(context.Background(), "foto.jpg", data)
			assert.True(t, IsValidationError(err))
			assert.Zero(t, up.calls)
		})
	}
}

func TestCourseCoverService_UploadCover_ErrorDeContentful(t *testing.T) {
	up := &fakeCoverUploader{err: errors.New("caído")}
	_, err := NewCourseCoverService(up).UploadCover(context.Background(), "foto.jpg", []byte("\xff\xd8\xff\xe0"))
	assert.ErrorContains(t, err, "caído")
}
