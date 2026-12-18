package model

import (
	"cmp"
	"errors"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var ErrPublicSiteFilePathTaken = errors.New("public site file path already exists")

type PublicSiteFile struct {
	ID         int    `json:"id" gorm:"primaryKey"`
	Name       string `json:"name" gorm:"type:varchar(255);not null"`
	Path       string `json:"path" gorm:"type:varchar(512);not null;uniqueIndex:idx_public_site_files_path"`
	Content    string `json:"content" gorm:"type:text;not null"`
	Hidden     bool   `json:"hidden" gorm:"not null"`
	ShowInDocs bool   `json:"show_in_docs" gorm:"not null;default:false"`
	Category   string `json:"category" gorm:"type:varchar(150);not null;default:''"`
	Priority   int    `json:"priority" gorm:"not null;default:0;check:public_site_files_priority_nonnegative,priority >= 0"`
}

var ErrReservedSitePath = errors.New("reserved site path")

func ValidatePublicSiteFilePath(route string) error {
	if len(route) > 512 || !strings.HasPrefix(route, "/") ||
		path.Clean(route) != route || strings.ContainsAny(route, "%?#\\") || strings.ContainsFunc(route, unicode.IsControl) {
		return errors.New("invalid site path")
	}
	// The client router also matches built-in pages without regard to case.
	reservedPath := strings.ToLower(route)
	switch reservedPath {
	case "/", "/index.html", "/favicon.png", "/logo.png", "/logo.webp", "/logo-28.webp", "/logo-56.webp", "/pay-card.png", "/pay-apple.png", "/pay-google.png", "/waffo-logo-dark.svg", "/waffo-logo-light.svg":
		return ErrReservedSitePath
	case "/about", "/rankings", "/user-agreement", "/privacy-policy",
		"/setup", "/forgot-password", "/sign-in", "/sign-up", "/register", "/reset", "/otp", "/user/reset",
		"/401", "/403", "/404", "/500", "/503",
		"/admin-console", "/channels", "/chat2link", "/group-management", "/keys", "/playground",
		"/profile", "/redemption-codes", "/subscriptions", "/system-info", "/agent/system-info", "/users", "/wallet":
		return ErrReservedSitePath
	case "/docs":
		if route != "/docs" {
			return ErrReservedSitePath
		}
	case "/docs/ai-model":
		return ErrReservedSitePath
	}
	first, rest, _ := strings.Cut(reservedPath[1:], "/")
	switch first {
	case "api", "v1", "v1beta", "static", "assets", "prerender", "logo", "document-images", "pg", "mj", "suno", "kling", "jimeng",
		"dashboard", "chat", "errors", "models", "oauth", "pricing", "system-settings", "usage-logs":
		return ErrReservedSitePath
	}
	second, _, _ := strings.Cut(rest, "/")
	if second == "mj" {
		return ErrReservedSitePath
	}
	return nil
}

func PublicSiteFilePathOwner(route string) (PublicSiteDocumentEntry, error) {
	var owner PublicSiteDocumentEntry
	err := DB.Model(&PublicSiteFile{}).Select("id", "name").Where("path = ?", route).Take(&owner).Error
	return owner, err
}

func ListPublicSiteFiles() ([]PublicSiteFile, error) {
	files := []PublicSiteFile{}
	err := DB.Order("path ASC").Find(&files).Error
	return files, err
}

func ListPublicSiteFilesPage(keyword string, offset, pageSize int, order PublicSiteDocumentOrder) ([]PublicSiteFile, int64, error) {
	files := []PublicSiteFile{}
	query := DB.Model(&PublicSiteFile{})
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		query = query.Where(
			`strpos(lower(name), lower(?)) > 0
			 OR strpos(lower(path), lower(?)) > 0
			 OR strpos(lower(COALESCE(NULLIF(category, ''), ?)), lower(?)) > 0`,
			keyword, keyword, order.OtherCategory, keyword,
		)
	}

	// Sort directory metadata first so only the requested page loads file contents.
	entries, err := order.listEntries(query)
	if err != nil {
		return nil, 0, err
	}
	total := int64(len(entries))
	if offset < 0 || offset >= len(entries) {
		return files, total, nil
	}
	page := entries[offset:][:min(pageSize, len(entries)-offset)]
	ids := make([]int, len(page))
	position := make(map[int]int, len(page))
	for i, entry := range page {
		ids[i] = entry.ID
		position[entry.ID] = i
	}
	if err := DB.Where("id IN ?", ids).Find(&files).Error; err != nil {
		return nil, 0, err
	}
	slices.SortFunc(files, func(a, b PublicSiteFile) int {
		return cmp.Compare(position[a.ID], position[b.ID])
	})
	return files, total, nil
}

func GetPublicSiteFileByPath(path string) (*PublicSiteFile, error) {
	var file PublicSiteFile
	if err := DB.Where("path = ?", path).Take(&file).Error; err != nil {
		return nil, err
	}
	return &file, nil
}

func CreatePublicSiteFile(file *PublicSiteFile) error {
	result := DB.Session(&gorm.Session{Logger: logger.Discard}).Create(file)
	return publicSiteFileWriteError(result)
}

func UpdatePublicSiteFile(file *PublicSiteFile) error {
	result := DB.Session(&gorm.Session{Logger: logger.Discard}).Model(file).
		Where("(path = ?) = ?", "/docs", file.Path == "/docs").
		Select("Name", "Path", "Content", "ShowInDocs", "Category", "Priority").Updates(file)
	return publicSiteFileWriteError(result)
}

func UpdatePublicSiteFileVisibility(id int, hidden bool) error {
	result := DB.Model(&PublicSiteFile{ID: id}).Update("hidden", hidden)
	return publicSiteFileWriteError(result)
}

func UpdatePublicSiteFileDocsVisibility(id int, showInDocs bool) error {
	result := DB.Model(&PublicSiteFile{ID: id}).Update("show_in_docs", showInDocs)
	return publicSiteFileWriteError(result)
}

func UpdatePublicSiteFilePriority(id, priority int) error {
	result := DB.Model(&PublicSiteFile{ID: id}).Update("priority", priority)
	return publicSiteFileWriteError(result)
}

func DeletePublicSiteFile(id int) error {
	return publicSiteFileWriteError(DB.Delete(&PublicSiteFile{}, id))
}

type PublicSiteDocumentEntry struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Priority int    `json:"priority"`
}

type PublicSiteDocumentPage struct {
	PublicSiteDocumentEntry
	Content string `json:"-"`
}

type PublicSiteDocumentOrder struct {
	Language      language.Tag
	OtherCategory string
}

func (order PublicSiteDocumentOrder) listEntries(query *gorm.DB) ([]PublicSiteDocumentEntry, error) {
	docs := []PublicSiteDocumentEntry{}
	if err := query.Find(&docs).Error; err != nil {
		return nil, err
	}
	collator := collate.New(order.Language)
	slices.SortFunc(docs, func(a, b PublicSiteDocumentEntry) int {
		first := cmp.Or(a.Category, order.OtherCategory)
		second := cmp.Or(b.Category, order.OtherCategory)
		if first != second {
			// Distinct labels form distinct groups even if the locale considers them equivalent.
			return cmp.Or(collator.CompareString(first, second), strings.Compare(first, second))
		}
		if a.Priority != b.Priority {
			return cmp.Compare(b.Priority, a.Priority)
		}
		if byName := collator.CompareString(a.Name, b.Name); byName != 0 {
			return byName
		}
		return cmp.Or(collator.CompareString(a.Path, b.Path), strings.Compare(a.Path, b.Path))
	})
	return docs, nil
}

func ListPublicSiteDocuments(order PublicSiteDocumentOrder) ([]PublicSiteDocumentEntry, error) {
	return order.listEntries(DB.Model(&PublicSiteFile{}).Where("show_in_docs = ? AND hidden = ?", true, false))
}

func GetPublicSiteDocument(route string) (*PublicSiteDocumentPage, error) {
	var doc PublicSiteDocumentPage
	if err := DB.Model(&PublicSiteFile{}).Where("path = ? AND hidden = ?", route, false).Take(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

func publicSiteFileWriteError(result *gorm.DB) error {
	if result.Error != nil {
		var pgError *pgconn.PgError
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) ||
			(errors.As(result.Error, &pgError) && pgError.ConstraintName == "idx_public_site_files_path" && pgError.Code == "23505") {
			return ErrPublicSiteFilePathTaken
		}
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
