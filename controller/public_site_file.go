package controller

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"golang.org/x/text/language"
	"gorm.io/gorm"
)

const (
	maxPublicSiteFileBytes        = 1 << 20
	maxPublicSiteFilePriority     = 1<<31 - 1
	invalidPublicSiteFilePriority = "优先级必须为 0 到 2147483647 之间的整数"
)

var publicSiteDocumentLanguages = []language.Tag{
	language.SimplifiedChinese,
	language.English,
	language.French,
	language.Japanese,
	language.Russian,
	language.Vietnamese,
	language.TraditionalChinese,
}

var publicSiteDocumentLanguageMatcher = language.NewMatcher(publicSiteDocumentLanguages)

var publicSiteDocumentOtherCategories = []string{
	"其他",
	"Other",
	"Autre",
	"その他",
	"Другое",
	"Khác",
	"其他",
}

type publicSiteFileRequest struct {
	Name       string  `json:"name"`
	Path       string  `json:"path"`
	Content    *string `json:"content"`
	Hidden     bool    `json:"hidden"`
	ShowInDocs bool    `json:"show_in_docs"`
	Category   string  `json:"category"`
	Priority   int     `json:"priority"`
}

func publicSiteDocumentOrder(c *gin.Context) model.PublicSiteDocumentOrder {
	_, index := language.MatchStrings(publicSiteDocumentLanguageMatcher, c.DefaultQuery("locale", "zh-CN"))
	return model.PublicSiteDocumentOrder{
		Language:      publicSiteDocumentLanguages[index],
		OtherCategory: publicSiteDocumentOtherCategories[index],
	}
}

func ListPublicSiteDocuments(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	docs, err := model.ListPublicSiteDocuments(publicSiteDocumentOrder(c))
	if err != nil {
		common.SysError("list site documents: " + err.Error())
		c.Status(http.StatusInternalServerError)
		return
	}
	common.ApiSuccess(c, docs)
}

func GetPublicSiteDocument(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	route := strings.TrimSuffix(c.Query("path"), "/")
	if (route != "/docs" && !strings.HasPrefix(route, "/docs/")) || model.ValidatePublicSiteFilePath(route) != nil {
		c.Status(http.StatusNotFound)
		return
	}
	doc, err := model.GetPublicSiteDocument(route)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		common.SysError("read site document: " + err.Error())
		c.Status(http.StatusInternalServerError)
		return
	}
	page := struct {
		model.PublicSiteDocumentEntry
		HTML       string `json:"html"`
		Standalone bool   `json:"standalone,omitempty"`
	}{
		PublicSiteDocumentEntry: doc.PublicSiteDocumentEntry,
		Standalone:              strings.EqualFold(service.PublicSiteDocumentExtension(doc.Name), ".html"),
	}
	if !page.Standalone {
		markup, err := service.RenderPublicSiteDocument(c.Request, doc.Name, doc.Content)
		if err != nil {
			common.SysError("render site document: " + err.Error())
			c.Status(http.StatusInternalServerError)
			return
		}
		page.HTML = string(markup)
	}
	common.ApiSuccess(c, page)
}

func ListPublicSiteFiles(c *gin.Context) {
	page := common.GetPageQuery(c)
	if page.Page < 1 || page.PageSize < 1 {
		common.ApiErrorMsg(c, "无效的分页参数")
		return
	}
	files, total, err := model.ListPublicSiteFilesPage(
		c.Query("keyword"),
		page.GetStartIdx(),
		page.GetPageSize(),
		publicSiteDocumentOrder(c),
	)
	if err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	page.SetItems(files)
	page.SetTotal(int(total))
	common.ApiSuccess(c, page)
}

func publicSiteFileRoute(input string) (string, string) {
	route := strings.TrimSpace(input)
	if route == "" {
		return "", "请输入路由。"
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	if route != "/" {
		route = strings.TrimSuffix(route, "/")
	}
	err := model.ValidatePublicSiteFilePath(route)
	if errors.Is(err, model.ErrReservedSitePath) {
		return route, "路由冲突，该路径已由系统使用。"
	}
	if err != nil {
		return route, "路由格式有误，请填写站内路径，例如 /docs/guide。"
	}
	return route, ""
}

func CheckPublicSiteFilePath(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	route, message := publicSiteFileRoute(c.Query("path"))
	if message == "" {
		owner, err := model.PublicSiteFilePathOwner(route)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			respondPublicSiteFileError(c, err)
			return
		}
		if err == nil && strconv.Itoa(owner.ID) != c.Query("id") {
			message = "路由冲突，该路径已被文档「" + owner.Name + "」使用。"
		} else if err != nil && route == "/docs" {
			message = "路由冲突，该路径保留给文档首页。"
		}
	}
	common.ApiSuccess(c, gin.H{"message": message})
}

func CreatePublicSiteFile(c *gin.Context) {
	file, ok := readPublicSiteFile(c)
	if !ok {
		return
	}
	if file.Path == "/docs" {
		common.ApiErrorMsg(c, "此路由保留给文档首页")
		return
	}
	if err := model.CreatePublicSiteFile(file); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, file)
}

func UpdatePublicSiteFile(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	file, ok := readPublicSiteFile(c)
	if !ok {
		return
	}
	file.ID = id
	if err := model.UpdatePublicSiteFile(file); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func UpdatePublicSiteFileVisibility(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	var request struct {
		Hidden *bool `json:"hidden"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || common.Unmarshal(data, &request) != nil || request.Hidden == nil {
		common.ApiErrorMsg(c, "请选择显示或隐藏")
		return
	}
	if err := model.UpdatePublicSiteFileVisibility(id, *request.Hidden); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func UpdatePublicSiteFileDocsVisibility(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	var request struct {
		ShowInDocs *bool `json:"show_in_docs"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || common.Unmarshal(data, &request) != nil || request.ShowInDocs == nil {
		common.ApiErrorMsg(c, "请选择是否在文档展示")
		return
	}
	if err := model.UpdatePublicSiteFileDocsVisibility(id, *request.ShowInDocs); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func UpdatePublicSiteFilePriority(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	var request struct {
		Priority *int `json:"priority"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || common.Unmarshal(data, &request) != nil || request.Priority == nil || !validPublicSiteFilePriority(*request.Priority) {
		common.ApiErrorMsg(c, invalidPublicSiteFilePriority)
		return
	}
	if err := model.UpdatePublicSiteFilePriority(id, *request.Priority); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func validPublicSiteFilePriority(priority int) bool {
	return priority >= 0 && priority <= maxPublicSiteFilePriority
}

func DeletePublicSiteFile(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	if err := model.DeletePublicSiteFile(id); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func publicSiteFileID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "无效的文件编号")
		return 0, false
	}
	return id, true
}

func readPublicSiteFile(c *gin.Context) (*model.PublicSiteFile, bool) {
	// An escaped character in the JSON string may take up to six bytes.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6*maxPublicSiteFileBytes+(8<<10))
	data, err := io.ReadAll(c.Request.Body)
	var request publicSiteFileRequest
	if err != nil || common.Unmarshal(data, &request) != nil || request.Content == nil {
		common.ApiErrorMsg(c, "请提交有效的文档名、路由和内容，文档内容不能超过 1 MiB")
		return nil, false
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len(name) > 255 || strings.ContainsFunc(name, unicode.IsControl) {
		common.ApiErrorMsg(c, "请输入文档名，不能超过 255 字节或包含控制字符。")
		return nil, false
	}
	route, message := publicSiteFileRoute(request.Path)
	if message != "" {
		common.ApiErrorMsg(c, message)
		return nil, false
	}
	category := strings.TrimSpace(request.Category)
	if len(category) > 150 || strings.ContainsFunc(category, unicode.IsControl) {
		common.ApiErrorMsg(c, "目录名称不能超过 150 字节或包含控制字符")
		return nil, false
	}
	if !validPublicSiteFilePriority(request.Priority) {
		common.ApiErrorMsg(c, invalidPublicSiteFilePriority)
		return nil, false
	}
	content := *request.Content
	if len(content) > maxPublicSiteFileBytes || strings.ContainsRune(content, 0) {
		common.ApiErrorMsg(c, "文件内容不能超过 1 MiB 或包含空字符")
		return nil, false
	}
	return &model.PublicSiteFile{
		Name: name, Path: route, Content: content, Hidden: request.Hidden,
		ShowInDocs: request.ShowInDocs, Category: category, Priority: request.Priority,
	}, true
}

func respondPublicSiteFileError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrPublicSiteFilePathTaken):
		common.ApiErrorMsg(c, "路由冲突，该路径已被其他文档使用。")
	case errors.Is(err, gorm.ErrRecordNotFound):
		common.ApiErrorMsg(c, "文件已不存在，请刷新列表")
	default:
		common.SysError("public site file operation failed: " + err.Error())
		common.ApiErrorMsg(c, "文件操作失败，请重试")
	}
}
