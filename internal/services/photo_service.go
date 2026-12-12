package services

import (
	"errors"
	"social-network-api/internal/models"
	"social-network-api/internal/pkg"

	"gorm.io/gorm"
)

type PhotoService struct {
	db *gorm.DB
}

func NewPhotoService(db *gorm.DB) *PhotoService {
	return &PhotoService{db: db}
}

func (s *PhotoService) GetPhoto(id uint) *pkg.ApiResponse[models.Photo] {
	var photo models.Photo
	err := s.db.First(&photo, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg.NewNotFound[models.Photo]("Photo not found")
	}
	if err != nil {
		return errorResponse[models.Photo](err)
	}

	return pkg.NewOk(&photo)
}

func (s *PhotoService) UploadPhoto(filename string) *pkg.ApiResponse[uint] {
	photo := models.Photo{Filename: filename}
	if err := s.db.Create(&photo).Error; err != nil {
		return errorResponse[uint](err)
	}

	return pkg.NewOk(&photo.ID)
}
