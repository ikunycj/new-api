package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// InstanceHealth exposes no operator data and does not touch shared stores.
func InstanceHealth(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !service.InstanceReady() {
		c.String(http.StatusServiceUnavailable, "unavailable")
		return
	}
	c.String(http.StatusOK, "ok")
}

func ListSystemInstances(c *gin.Context) {
	instances, err := model.ListSystemInstances()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	now := common.GetTimestamp()
	responses := make([]model.SystemInstanceResponse, 0, len(instances))
	for _, instance := range instances {
		responses = append(responses, instance.ToResponse(now))
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    responses,
	})
}

func UpdateSystemInstanceLimits(c *gin.Context) {
	var input struct {
		NodeName string              `json:"node_name"`
		Limits   map[string]*float64 `json:"limits"`
	}
	if err := common.UnmarshalBodyReusable(c, &input); err != nil || strings.TrimSpace(input.NodeName) == "" || len(input.Limits) != 3 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	// A null value clears a limit. Missing fields must not clear saved values.
	for _, key := range []string{"upload_mbps", "download_mbps", "traffic_gb"} {
		if value, ok := input.Limits[key]; !ok || (value != nil && *value <= 0) {
			common.ApiErrorI18n(c, i18n.MsgInvalidParams)
			return
		}
	}
	limits := model.SystemInstanceLimits{
		UploadMbps:   input.Limits["upload_mbps"],
		DownloadMbps: input.Limits["download_mbps"],
		TrafficGB:    input.Limits["traffic_gb"],
	}
	updated, err := model.UpdateSystemInstanceLimits(input.NodeName, limits)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !updated {
		common.ApiErrorI18n(c, i18n.MsgNotFound)
		return
	}
	common.ApiSuccess(c, limits)
}

func DeleteStaleSystemInstances(c *gin.Context) {
	deletedCount, err := model.DeleteStaleSystemInstances(common.GetTimestamp())
	if err != nil {
		common.ApiError(c, err)
		return
	}

	common.ApiSuccess(c, gin.H{
		"deleted_count": deletedCount,
	})
}

func DeleteStaleSystemInstance(c *gin.Context) {
	nodeName := c.Param("node_name")
	if strings.TrimSpace(nodeName) == "" {
		common.ApiErrorMsg(c, "node name is required")
		return
	}

	deleted, err := model.DeleteStaleSystemInstance(nodeName, common.GetTimestamp())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !deleted {
		common.ApiErrorMsg(c, "instance is not stale or no longer exists")
		return
	}

	common.ApiSuccess(c, gin.H{
		"deleted_count": 1,
	})
}
