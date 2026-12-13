package controller

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
)

func TestConsoleRollupSchedulesByQuarterHour(t *testing.T) {
	handler := consoleRollupHandler{}
	now := time.Date(2026, 12, 13, 14, 30, 1, 0, time.Local)
	last := &model.SystemTask{CreatedAt: now.Add(-14 * time.Minute).Unix(), UpdatedAt: now.Unix()}
	assert.True(t, handler.Due(now, nil))
	assert.True(t, handler.Due(now, last))
	last.CreatedAt = now.Unix()
	assert.False(t, handler.Due(now.Add(14*time.Minute), last))
	assert.True(t, handler.Due(now.Add(45*time.Minute), last))
}

func TestConsoleRollupContinuesOnlySuccessfulBackfill(t *testing.T) {
	handler := consoleRollupHandler{}
	now := time.Date(2026, 12, 13, 14, 34, 0, 0, time.Local)
	last := &model.SystemTask{
		CreatedAt: now.Add(-time.Minute).Unix(),
		Status:    model.SystemTaskStatusSucceeded,
		Result:    `{"rows":120000,"logs_complete_before":0,"pending":true}`,
	}
	assert.True(t, handler.Due(now, last))
	last.Status = model.SystemTaskStatusFailed
	assert.False(t, handler.Due(now, last))
	assert.True(t, handler.Due(now.Add(11*time.Minute), last))
	last.Status = model.SystemTaskStatusSucceeded
	last.Result = `{"rows":120000,"logs_complete_before":1797141600,"pending":true}`
	assert.False(t, handler.Due(now, last))
	last.Result = `{"rows":1329,"logs_complete_before":1797143400,"pending":false}`
	assert.False(t, handler.Due(now, last))
	assert.True(t, handler.Due(now.Add(11*time.Minute), last))
}
