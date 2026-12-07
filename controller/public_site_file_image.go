package controller

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type publicSiteDocumentImage struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

func ListPublicSiteDocumentImages(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	images, err := model.ListPublicSiteDocumentImages(id)
	if err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	result := make([]publicSiteDocumentImage, 0, len(images))
	for _, image := range images {
		result = append(result, publicSiteDocumentImage{image.ID, image.Name, publicSiteDocumentImageURL(image.ID)})
	}
	common.ApiSuccess(c, result)
}

func UploadPublicSiteDocumentImage(c *gin.Context) {
	id, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	upload, ok := readRasterImageUpload(c)
	if !ok {
		return
	}
	image := model.PublicSiteDocumentImage{FileID: id, Name: upload.name, ContentType: upload.contentType, Content: upload.content}
	if err := model.CreatePublicSiteDocumentImage(&image); err != nil {
		respondPublicSiteFileError(c, err)
		return
	}
	common.ApiSuccess(c, publicSiteDocumentImage{image.ID, image.Name, publicSiteDocumentImageURL(image.ID)})
}

func DeletePublicSiteDocumentImage(c *gin.Context) {
	fileID, ok := publicSiteFileID(c)
	if !ok {
		return
	}
	imageID, err := strconv.Atoi(c.Param("image_id"))
	if err != nil || imageID <= 0 {
		common.ApiErrorMsg(c, "无效的图片编号")
		return
	}
	if err := model.DeletePublicSiteDocumentImage(fileID, imageID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "图片已不存在，请刷新列表")
		} else {
			common.SysError("delete site document image: " + err.Error())
			common.ApiErrorMsg(c, "删除图片失败，请重试")
		}
		return
	}
	common.ApiSuccess(c, nil)
}

func ServePublicSiteDocumentImage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.Status(http.StatusNotFound)
		return
	}
	image, err := model.GetPublicSiteDocumentImage(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		common.SysError("read site document image: " + err.Error())
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Header("Content-Type", image.ContentType)
	http.ServeContent(c.Writer, c.Request, image.Name, image.CreatedAt, bytes.NewReader(image.Content))
}

func publicSiteDocumentImageURL(id int) string {
	return "/document-images/" + strconv.Itoa(id)
}
