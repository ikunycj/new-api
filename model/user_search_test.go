package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchUsersByKeyword(t *testing.T) {
	setupConsoleSources(t, false)
	require.NoError(t, DB.Omit("AffCode").Create(&[]User{
		{Id: 1234, Username: "Alice_01", DisplayName: "王小明", CreatedIP: "192.0.2.10"},
		{Id: 2, Username: "Bob", Email: "bob@example.org", LastLoginIP: "192.0.2.1"},
		{Id: 3, Username: "Carol", Remark: "折扣50%", LastUsedIP: "2001:db8::1"},
	}).Error)

	for _, tc := range []struct {
		keyword string
		want    []int
	}{
		{"23", []int{1234}},
		{"192.0", []int{1234, 2}},
		{"192.0.2.1", []int{1234, 2}},
		{"  0.2.  ALi  小明 ", []int{1234}},
		{"@EXAMPLE 192.0", []int{2}},
		{"DB8: 折扣", []int{3}},
		{"alice db8", []int{}},
		{"_", []int{1234}},
		{"%", []int{3}},
	} {
		t.Run(tc.keyword, func(t *testing.T) {
			users, total, err := SearchUsers(tc.keyword, "", "", nil, nil, 0, 10, UserSortOptions{})
			require.NoError(t, err)
			assert.Equal(t, int64(len(tc.want)), total)
			ids := make([]int, len(users))
			for i, user := range users {
				ids[i] = user.Id
			}
			assert.Equal(t, tc.want, ids)
		})
	}
}

func TestSearchUsersByIP(t *testing.T) {
	setupConsoleSources(t, true)
	const ip = "198.51.100.1"
	const other = "198.51.100.10"
	require.NoError(t, DB.Omit("AffCode").Create(&[]User{
		{Id: 1, Username: "created", CreatedIP: ip, LastLoginIP: ip},
		{Id: 2, Username: "login", LastLoginIP: ip, Group: "team"},
		{Id: 3, Username: "usage", LastUsedIP: ip, Group: "team"},
		{Id: 4, Username: "login2", LastLoginIP: ip},
		{Id: 5, Username: "usage2", LastUsedIP: ip},
		{Id: 6, Username: "old-login", LastLoginIP: other},
		{Id: 7, Username: "old-usage"},
		{Id: 8, Username: "ipv6", CreatedIP: "2001:db8::1"},
	}).Error)
	// Account search must also work when the separate log database is unavailable.
	LOG_DB = nil

	users, total, err := SearchUsers("", "", ip, nil, nil, 0, 3, UserSortOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(5), total)
	require.Len(t, users, 3)
	assert.Equal(t, []int{5, 4, 3}, []int{users[0].Id, users[1].Id, users[2].Id})

	users, total, err = SearchUsers("", "", ip, nil, nil, 3, 3, UserSortOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(5), total)
	require.Len(t, users, 2)
	assert.Equal(t, []int{2, 1}, []int{users[0].Id, users[1].Id})

	users, total, err = SearchUsers("login", "team", ip, nil, nil, 0, 10, UserSortOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, users, 1)
	assert.Equal(t, 2, users[0].Id)

	users, total, err = SearchUsers("", "", "2001:db8::1", nil, nil, 0, 10, UserSortOptions{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, users, 1)
	assert.Equal(t, 8, users[0].Id)
}

func TestUserSortingBeforePagination(t *testing.T) {
	setupConsoleSources(t, false)
	const ip = "192.0.2.10"
	require.NoError(t, DB.Omit("AffCode").Create(&[]User{
		{Id: 1, Username: "bravo", Quota: 50, CreatedIP: ip, Group: "b"},
		{Id: 2, Username: "charlie", Quota: 10, LastLoginIP: ip, Group: "a"},
		{Id: 3, Username: "alpha", Quota: 50, LastUsedIP: ip, Group: "b"},
		{Id: 4, Username: "delta", Quota: 100, Group: "c"},
	}).Error)
	for _, tc := range []struct {
		by, order string
		page      int
		want      []int
	}{
		{"id", "asc", 1, []int{1, 2}},
		{"quota", "desc", 1, []int{4, 3}},
		{"quota", "desc", 2, []int{1, 2}},
		{"username", "asc", 1, []int{3, 1}},
		{"group", "asc", 1, []int{2, 3}},
		{"not_a_column", "asc", 1, []int{4, 3}},
	} {
		users, total, err := GetAllUsers(&common.PageInfo{Page: tc.page, PageSize: 2}, UserSortOptions{SortBy: tc.by, SortOrder: tc.order})
		require.NoError(t, err)
		assert.Equal(t, int64(4), total)
		require.Len(t, users, 2)
		assert.Equal(t, tc.want, []int{users[0].Id, users[1].Id}, "%s %s page %d", tc.by, tc.order, tc.page)
	}
	users, total, err := SearchUsers("", "", ip, nil, nil, 0, 2, UserSortOptions{SortBy: "quota", SortOrder: "asc"})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	require.Len(t, users, 2)
	assert.Equal(t, []int{2, 3}, []int{users[0].Id, users[1].Id})
}

func TestUserLastUsedSortDoesNotQueryLogs(t *testing.T) {
	setupConsoleSources(t, true)
	require.NoError(t, DB.Omit("AffCode").Create(&[]User{
		{Id: 1, Username: "historical", LastUsedAt: 300},
		{Id: 2, Username: "known", LastUsedAt: 200},
		{Id: 3, Username: "unused"},
	}).Error)
	require.NoError(t, LOG_DB.Migrator().DropTable(&Log{}))
	users, total, err := GetAllUsers(&common.PageInfo{Page: 1, PageSize: 2}, UserSortOptions{SortBy: "last_used_at", SortOrder: "desc"})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	require.Len(t, users, 2)
	assert.Equal(t, []int{1, 2}, []int{users[0].Id, users[1].Id})
	assert.Equal(t, int64(300), users[0].LastUsedAt)
	assert.Equal(t, int64(200), users[1].LastUsedAt)
}
