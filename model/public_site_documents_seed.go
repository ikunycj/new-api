package model

import (
	"embed"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

//go:embed public_site_documents
var publicSiteDocuments embed.FS

var documentImagePlaceholder = regexp.MustCompile(`\./images/([a-z0-9/.-]+)`)

func seedPublicSiteDocuments(db *gorm.DB) error {
	return db.Session(&gorm.Session{Logger: logger.Discard}).Transaction(func(tx *gorm.DB) error {
		const assets = "public_site_documents/"
		manifest, err := publicSiteDocuments.ReadFile(assets + "manifest.json")
		if err != nil {
			return err
		}
		var entries []struct {
			Source   string `json:"source"`
			Name     string `json:"name"`
			Path     string `json:"path"`
			Category string `json:"category"`
			Priority int    `json:"priority"`
		}
		if err := common.Unmarshal(manifest, &entries); err != nil {
			return err
		}
		for _, entry := range entries {
			source, err := publicSiteDocuments.ReadFile(assets + entry.Source)
			if err != nil {
				return err
			}
			file := PublicSiteFile{
				Name: entry.Name, Path: entry.Path, Content: string(source),
				ShowInDocs: true, Category: entry.Category, Priority: entry.Priority,
			}
			result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "path"}}, DoNothing: true}).Create(&file)
			if result.Error != nil {
				return fmt.Errorf("import document %s: %w", entry.Path, result.Error)
			}
			if result.RowsAffected == 0 {
				continue
			}

			imageURLs := make(map[string]string)
			for _, match := range documentImagePlaceholder.FindAllStringSubmatch(file.Content, -1) {
				if _, exists := imageURLs[match[0]]; exists {
					continue
				}
				content, err := publicSiteDocuments.ReadFile(assets + "images/" + match[1])
				if err != nil {
					return err
				}
				image := PublicSiteDocumentImage{
					FileID: file.ID, Name: path.Base(match[1]),
					ContentType: http.DetectContentType(content), Content: content,
				}
				if err := tx.Create(&image).Error; err != nil {
					return fmt.Errorf("import document image %s: %w", match[1], err)
				}
				imageURLs[match[0]] = "/document-images/" + strconv.Itoa(image.ID)
			}
			if len(imageURLs) > 0 {
				content := documentImagePlaceholder.ReplaceAllStringFunc(file.Content, func(match string) string {
					return imageURLs[match]
				})
				if err := tx.Model(&file).Update("content", content).Error; err != nil {
					return fmt.Errorf("link images in document %s: %w", entry.Path, err)
				}
			}
		}
		return nil
	})
}
