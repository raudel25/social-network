package controllers

import (
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"social-network-api/internal/services"
	"social-network-api/internal/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxPhotoSize = 5 << 20

var allowedImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

// isAllowedImage checks the real content of the file, not the name or the
// Content-Type sent by the client.
func isAllowedImage(header *multipart.FileHeader) bool {
	file, err := header.Open()
	if err != nil {
		return false
	}
	defer file.Close() //nolint:errcheck // only read, nothing to flush

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil {
		return false
	}

	return allowedImageTypes[http.DetectContentType(buffer[:n])]
}

type PhotoController struct {
	photoService *services.PhotoService
	storage      storage.Storage
}

func NewPhotoController(photoService *services.PhotoService, photoStorage storage.Storage) *PhotoController {
	return &PhotoController{photoService: photoService, storage: photoStorage}
}

func (s *PhotoController) GetPhoto(c *gin.Context) {
	id := CheckId(c)
	if !id.Ok() {
		id.Response(c)
		return
	}

	response := s.photoService.GetPhoto(*id.Data)
	if !response.Ok() {
		response.Response(c)
		return
	}

	// Photos in Cloudinary are served by its CDN; they never change, so the
	// browser can keep the redirect
	if response.Data.URL != "" {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Redirect(http.StatusFound, response.Data.URL)
		return
	}

	filePath := response.Data.Filename

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"ok": false, "message": "Photo not found"})
		return
	}

	fileBytes, err := os.ReadFile(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "message": err.Error()})
		return
	}

	c.Data(http.StatusOK, http.DetectContentType(fileBytes), fileBytes)
}

func (s *PhotoController) UploadPhoto(c *gin.Context) {
	// Leave room for the multipart headers around the file
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPhotoSize+1<<20)

	file, err := c.FormFile("file")

	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"ok": false, "message": "Photo must be at most 5 MB"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "message": err.Error()})
		return
	}

	if file.Size > maxPhotoSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"ok": false, "message": "Photo must be at most 5 MB"})
		return
	}

	if !isAllowedImage(file) {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"ok": false, "message": "Photo must be a JPEG, PNG, GIF or WebP image"})
		return
	}

	photo, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "message": err.Error()})
		return
	}
	defer photo.Close() //nolint:errcheck // only read

	stored, err := s.storage.Save(c.Request.Context(), photo, uuid.New().String())
	if err != nil {
		_ = c.Error(fmt.Errorf("saving photo: %w", err))
		c.JSON(http.StatusBadGateway, gin.H{"ok": false, "message": "Could not save the photo"})
		return
	}

	s.photoService.UploadPhoto(stored).Response(c)
}
