package controller

import (
	"encoding/json"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func GetAffiliateSiteInfo(c *gin.Context) {
	info, err := model.GetAffiliateSiteInfo(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, info)
}

func UpdateAffiliateSiteInfo(c *gin.Context) {
	var request struct {
		ExpectedDomain *string                    `json:"expected_domain" binding:"required"`
		Domain         *string                    `json:"domain"`
		Values         map[string]json.RawMessage `json:"values"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateAffiliateSiteInfo(c.GetInt("id"), *request.ExpectedDomain, request.Domain, request.Values); err != nil {
		common.ApiError(c, err)
		return
	}
	GetAffiliateSiteInfo(c)
}
