package services

import (
	"context"
	"net/http"
)

// CoverUploader sube un archivo a Contentful y devuelve el id del Asset publicado.
type CoverUploader interface {
	UploadAsset(ctx context.Context, title, fileName, contentType string, data []byte) (string, error)
}

// CourseCoverService sube la imagen de portada de un curso.
type CourseCoverService interface {
	// UploadCover devuelve el id del Asset, que se manda como coverImageAssetId al
	// crear o editar el curso.
	UploadCover(ctx context.Context, fileName string, data []byte) (string, error)
}

type courseCoverService struct {
	uploader CoverUploader
}

func NewCourseCoverService(uploader CoverUploader) CourseCoverService {
	return &courseCoverService{uploader: uploader}
}

// coverTypes son los formatos de imagen admitidos como portada.
var coverTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

func (s *courseCoverService) UploadCover(ctx context.Context, fileName string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", NewValidationError("la imagen está vacía")
	}
	if len(data) > maxImageBytes {
		return "", NewValidationError("la imagen no debe superar los 5 MB")
	}
	// El tipo sale del contenido: el que declara el navegador se puede falsear.
	contentType := http.DetectContentType(data)
	if !coverTypes[contentType] {
		return "", NewValidationError("la imagen tiene que ser JPG, PNG o WEBP")
	}
	return s.uploader.UploadAsset(ctx, fileName, fileName, contentType, data)
}
