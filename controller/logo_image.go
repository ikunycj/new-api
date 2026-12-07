package controller

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type logoImage struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func ListLogoImages(c *gin.Context) {
	names := model.ListLogoImageNames()
	images := make([]logoImage, 0, len(names))
	for _, name := range names {
		images = append(images, logoImage{Name: name, URL: "/logo/" + url.PathEscape(name)})
	}
	common.ApiSuccess(c, images)
}

func UploadLogoImage(c *gin.Context) {
	upload, ok := readRasterImageUpload(c)
	if !ok {
		return
	}

	if err := model.AddLogoImage(upload.name, upload.content); err != nil {
		if errors.Is(err, model.ErrLogoImageExists) || errors.Is(err, model.ErrLogoImageLimit) {
			common.ApiErrorMsg(c, err.Error())
		} else {
			common.SysError("保存徽标图片失败: " + err.Error())
			common.ApiErrorMsg(c, "保存图片失败，请重试")
		}
		return
	}
	common.ApiSuccess(c, logoImage{Name: upload.name, URL: "/logo/" + url.PathEscape(upload.name)})
}

func DeleteLogoImage(c *gin.Context) {
	name := c.Param("name")
	format, _ := rasterImageFormat(name)
	if !validRasterImageName(name) || format == "" {
		common.ApiErrorMsg(c, "图片文件名无效")
		return
	}
	if err := model.DeleteLogoImage(name); err != nil {
		if errors.Is(err, model.ErrLogoImageNotFound) {
			common.ApiErrorMsg(c, err.Error())
		} else {
			common.SysError("删除徽标图片失败: " + err.Error())
			common.ApiErrorMsg(c, "删除图片失败，请刷新列表后重试")
		}
		return
	}
	common.ApiSuccess(c, nil)
}

func ServeLogoImage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	name := c.Param("name")
	_, contentType := rasterImageFormat(name)
	if !validRasterImageName(name) || contentType == "" {
		c.Status(http.StatusNotFound)
		return
	}
	image, found := model.GetLogoImage(name)
	if !found {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Type", contentType)
	http.ServeContent(c.Writer, c.Request, name, image.UploadedAt, bytes.NewReader(image.Content))
}
