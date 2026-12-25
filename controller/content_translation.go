package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func ListContentTranslations(c *gin.Context) {
	locale := c.Query("locale")
	translations, err := model.ListPricingGroupTranslations(locale)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, translations)
}

type savePricingGroupTranslationsRequest struct {
	SourceLocale       string                                         `json:"source_locale"`
	Revision           string                                         `json:"revision"`
	TranslationChanges map[string]model.PricingGroupTranslationChange `json:"translation_changes"`
}

func SavePricingGroupTranslations(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "定价分组 ID 无效")
		return
	}
	field := c.Param("field")
	var request savePricingGroupTranslationsRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorMsg(c, "翻译内容无效")
		return
	}
	if err := model.SavePricingGroupTranslationChanges(id, field, request.SourceLocale, request.Revision, request.TranslationChanges); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{}})
}
