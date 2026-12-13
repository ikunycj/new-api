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
