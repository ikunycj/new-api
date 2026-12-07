package model

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type PublicSiteDocumentImage struct {
	ID          int            `json:"id" gorm:"primaryKey"`
	FileID      int            `json:"-" gorm:"not null;index"`
	File        PublicSiteFile `json:"-" gorm:"foreignKey:FileID;constraint:OnDelete:CASCADE"`
	Name        string         `json:"name" gorm:"type:varchar(255);not null"`
	ContentType string         `json:"-" gorm:"type:varchar(32);not null"`
	Content     []byte         `json:"-" gorm:"type:bytea;not null"`
	CreatedAt   time.Time      `json:"-"`
}

func ListPublicSiteDocumentImages(fileID int) ([]PublicSiteDocumentImage, error) {
	var file PublicSiteFile
	if err := DB.Select("id").Take(&file, fileID).Error; err != nil {
		return nil, err
	}
	images := []PublicSiteDocumentImage{}
	err := DB.Select("id", "name").Where("file_id = ?", fileID).Order("id ASC").Find(&images).Error
	return images, err
}

func CreatePublicSiteDocumentImage(image *PublicSiteDocumentImage) error {
	err := DB.Session(&gorm.Session{Logger: logger.Discard}).Create(image).Error
	var pgError *pgconn.PgError
	if errors.Is(err, gorm.ErrForeignKeyViolated) || (errors.As(err, &pgError) && pgError.Code == "23503") {
		return gorm.ErrRecordNotFound
	}
	return err
}

func DeletePublicSiteDocumentImage(fileID, imageID int) error {
	result := DB.Where("file_id = ? AND id = ?", fileID, imageID).Delete(&PublicSiteDocumentImage{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func GetPublicSiteDocumentImage(id int) (*PublicSiteDocumentImage, error) {
	var image PublicSiteDocumentImage
	err := DB.Model(&PublicSiteDocumentImage{}).
		Select("public_site_document_images.*").
		Joins("JOIN public_site_files ON public_site_files.id = public_site_document_images.file_id").
		Where("public_site_document_images.id = ? AND public_site_files.hidden = ?", id, false).Take(&image).Error
	if err != nil {
		return nil, err
	}
	return &image, nil
}
