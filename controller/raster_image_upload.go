package controller

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	_ "golang.org/x/image/webp"
)

const (
	maxRasterImageBytes  = 5 << 20
	maxRasterImagePixels = 16 << 20
)

type rasterImageUpload struct {
	name        string
	contentType string
	content     []byte
}

func readRasterImageUpload(c *gin.Context) (rasterImageUpload, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRasterImageBytes+(64<<10))
	fileHeader, err := c.FormFile("file")
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	if err != nil {
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			common.ApiErrorMsg(c, "图片大小不能超过 5 MiB")
		} else {
			common.ApiErrorMsg(c, "请选择要上传的图片，使用 file 字段提交完整文件")
		}
		return rasterImageUpload{}, false
	}

	// FormFile normalizes filename paths, so validate the original multipart name.
	_, parameters, err := mime.ParseMediaType(fileHeader.Header.Get("Content-Disposition"))
	name := parameters["filename"]
	if err != nil || !validRasterImageName(name) {
		common.ApiErrorMsg(c, "图片文件名无效，请勿包含路径、控制字符或以点开头")
		return rasterImageUpload{}, false
	}
	format, contentType := rasterImageFormat(name)
	if format == "" {
		common.ApiErrorMsg(c, "仅支持 PNG、JPG、JPEG、WebP 和 GIF 图片")
		return rasterImageUpload{}, false
	}
	if fileHeader.Size > maxRasterImageBytes {
		common.ApiErrorMsg(c, "图片大小不能超过 5 MiB")
		return rasterImageUpload{}, false
	}
	file, err := fileHeader.Open()
	if err != nil {
		common.ApiErrorMsg(c, "读取上传图片失败，请重新上传")
		return rasterImageUpload{}, false
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxRasterImageBytes+1))
	if err != nil {
		common.ApiErrorMsg(c, "读取上传图片失败，请重新上传")
		return rasterImageUpload{}, false
	}
	if len(content) > maxRasterImageBytes {
		common.ApiErrorMsg(c, "图片大小不能超过 5 MiB")
		return rasterImageUpload{}, false
	}
	config, detectedFormat, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || detectedFormat != format {
		common.ApiErrorMsg(c, "图片内容无效，或实际格式与文件扩展名不一致")
		return rasterImageUpload{}, false
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxRasterImagePixels/config.Height {
		common.ApiErrorMsg(c, "图片像素总数不能超过 16777216")
		return rasterImageUpload{}, false
	}
	if _, _, err := image.Decode(bytes.NewReader(content)); err != nil {
		common.ApiErrorMsg(c, "图片内容不完整或无法解码，请重新选择图片")
		return rasterImageUpload{}, false
	}
	return rasterImageUpload{name: name, contentType: contentType, content: content}, true
}

func validRasterImageName(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.TrimSpace(name) == "" ||
		strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) {
		return false
	}
	for _, character := range name {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func rasterImageFormat(name string) (string, string) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "png", "image/png"
	case ".jpg", ".jpeg":
		return "jpeg", "image/jpeg"
	case ".webp":
		return "webp", "image/webp"
	case ".gif":
		return "gif", "image/gif"
	default:
		return "", ""
	}
}
