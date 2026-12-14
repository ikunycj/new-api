package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestUpdateUserRolePostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run role update tests")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { assert.NoError(t, tx.Rollback().Error) })
	schema := fmt.Sprintf("user_role_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	require.NoError(t, tx.AutoMigrate(&model.User{}, &model.UserGroup{}, &model.Log{}, &model.CasbinRule{}, &model.AuthzRole{}, &model.AffiliateUserOverride{}, &model.AffiliateSubAgent{}))
	previousDB, previousLogDB, previousRedis := model.DB, model.LOG_DB, common.RedisEnabled
	model.DB, model.LOG_DB, common.RedisEnabled = tx, tx, false
	t.Cleanup(func() { model.DB, model.LOG_DB, common.RedisEnabled = previousDB, previousLogDB, previousRedis })
	require.NoError(t, authz.SeedBuiltInRoles(tx))
	require.NoError(t, authz.Init(tx))
	require.NoError(t, tx.Create(&model.UserGroup{Name: "default"}).Error)
	users := []model.User{
		{Username: "root", Role: common.RoleRootUser, AffCode: "root"},
		{Username: "admin", Role: common.RoleAdminUser, AffCode: "admin"},
		{Username: "member", Role: common.RoleCommonUser, AffCode: "member"},
	}
	require.NoError(t, tx.Create(&users).Error)
	root, admin, member := users[0], users[1], users[2]

	router := gin.New()
	router.Use(sessions.Sessions("test", cookie.NewStore([]byte("role-test-session-key"))))
	// The asynchronous fallback audit writer cannot share this test's single transaction.
	router.Use(func(c *gin.Context) { markAuditLogged(c) })
	router.GET("/login/:index", func(c *gin.Context) {
		index, err := strconv.Atoi(c.Param("index"))
		require.NoError(t, err)
		user := users[index]
		s := sessions.Default(c)
		s.Set("id", user.Id)
		s.Set("username", user.Username)
		s.Set("role", user.Role)
		s.Set("status", user.Status)
		require.NoError(t, s.Save())
	})
	router.PUT("/user", middleware.AdminAuth(), UpdateUser)
	router.GET("/admin", middleware.AdminAuth(), func(c *gin.Context) { common.ApiSuccess(c, nil) })
	router.GET("/agent", middleware.AgentAuth(), func(c *gin.Context) { common.ApiSuccess(c, nil) })
	cookies := map[int]*http.Cookie{}
	for i, user := range users {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/login/%d", i), nil))
		cookies[user.Id] = w.Result().Cookies()[0]
	}
	request := func(operator model.User, method, path string, data map[string]any, success bool) {
		t.Helper()
		body, err := common.Marshal(data)
		require.NoError(t, err)
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.AddCookie(cookies[operator.Id])
		req.Header.Set("New-Api-User", strconv.Itoa(operator.Id))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var result struct {
			Success bool
			Message string
		}
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &result))
		require.Equal(t, success, result.Success, result.Message)
	}

	patch := map[string]any{"id": member.Id, "username": member.Username, "role": common.RoleRootUser}
	request(root, http.MethodPut, "/user", patch, false)
	patch["role"] = common.RoleAgent
	request(admin, http.MethodPut, "/user", patch, true)
	request(member, http.MethodGet, "/agent", nil, true)
	request(member, http.MethodGet, "/admin", nil, false)
	var count int64
	require.NoError(t, tx.Model(&model.AffiliateUserOverride{}).Where("user_id = ?", member.Id).Count(&count).Error)
	assert.EqualValues(t, 1, count)
	patch["role"] = common.RoleAdminUser
	request(admin, http.MethodPut, "/user", patch, false)
	patch["admin_permissions"] = map[string]any{"channel": map[string]bool{"sensitive_write": true}}
	request(root, http.MethodPut, "/user", patch, true)
	request(member, http.MethodGet, "/admin", nil, true)
	request(member, http.MethodGet, "/agent", nil, false)
	require.NoError(t, tx.Model(&model.AffiliateUserOverride{}).Where("user_id = ?", member.Id).Count(&count).Error)
	assert.Zero(t, count)
	assert.True(t, authz.Can(member.Id, common.RoleAdminUser, authz.ChannelSensitiveWrite))
	patch["role"] = common.RoleCommonUser
	delete(patch, "admin_permissions")
	request(root, http.MethodPut, "/user", patch, true)
	request(member, http.MethodGet, "/admin", nil, false)
	assert.Empty(t, authz.ExplicitUserOverrides(member.Id))
	request(root, http.MethodPut, "/user", map[string]any{"id": admin.Id, "username": admin.Username, "role": common.RoleCommonUser}, true)
	request(admin, http.MethodGet, "/admin", nil, false)
	request(root, http.MethodPut, "/user", map[string]any{"id": root.Id, "username": root.Username, "role": common.RoleAdminUser}, false)
}
