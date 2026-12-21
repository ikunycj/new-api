package controller

import (
	"net/http"
	"strconv"

	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

func GetPerfMetricsSummary(c *gin.Context) {
	hours := 24
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil {
			hours = parsed
		}
	}

	access, err := service.LoadSubscriptionAccess(c.GetInt("id"), ratio_setting.GetPricingGroupOrder())
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	groupEnabled := ratio_setting.GetPricingGroupEnabledCopy()
	activeGroups := make([]string, 0, len(groupEnabled)+1)
	for group, enabled := range groupEnabled {
		if enabled && access.Allows(group) {
			activeGroups = append(activeGroups, group)
		}
	}
	activeGroups = append(activeGroups, "auto")
	result, err := perfmetrics.QuerySummaryAll(hours, activeGroups)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func GetPerfMetrics(c *gin.Context) {
	modelName := c.Query("model")
	if modelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "model is required",
		})
		return
	}

	hours := 24
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil {
			hours = parsed
		}
	}

	result, err := perfmetrics.Query(perfmetrics.QueryParams{
		Model: modelName,
		Group: c.Query("group"),
		Hours: hours,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	access, err := service.LoadSubscriptionAccess(c.GetInt("id"), ratio_setting.GetPricingGroupOrder())
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	result.Groups = filterActiveGroups(access, result.Groups)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func filterActiveGroups(access service.SubscriptionAccess, groups []perfmetrics.GroupResult) []perfmetrics.GroupResult {
	groupEnabled := ratio_setting.GetPricingGroupEnabledCopy()
	return lo.Filter(groups, func(g perfmetrics.GroupResult, _ int) bool {
		return groupEnabled[g.Group] && access.Allows(g.Group) || g.Group == "auto"
	})
}
