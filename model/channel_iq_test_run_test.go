package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageChannelIQResultsKeepLatestPerModel(t *testing.T) {
	setupPostgresAnalyticsTestDB(t, &ChannelIQTestRun{})
	rows := []ChannelIQTestRun{{ChannelID: 1, TestModel: "a", CompletedAt: 1}, {ChannelID: 1, TestModel: "a", CompletedAt: 2}, {ChannelID: 1, TestModel: "b", CompletedAt: 3}, {ChannelID: 2, TestModel: "a", CompletedAt: 4}}
	require.NoError(t, DB.Create(&rows).Error)
	latest, err := LatestChannelIQTestRuns(t.Context(), 1, []string{"a", "b"})
	require.NoError(t, err)
	ids := map[string]int64{}
	for _, r := range latest {
		ids[r.TestModel] = r.CompletedAt
	}
	assert.Equal(t, map[string]int64{"a": 2, "b": 3}, ids)
}

func TestPricingGroupDefaultIQTestPublicationPostgres(t *testing.T) {
	setupPricingGroupDB(t)
	ctx := t.Context()
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	first, second := catalog.Groups[0], catalog.Groups[1]
	assert.False(t, first.ShowDefaultIQTest)
	assert.Nil(t, first.DefaultIQTestID)

	run := &ChannelIQTestRun{
		ChannelID: 7, TestModel: "shared-model", Engine: "pelican", Status: IQTestSucceeded,
		CompletedAt: 100, HTML: "first-group-result",
	}
	require.NoError(t, SavePricingGroupIQTest(ctx, first.ID, run))
	first.ShowDefaultIQTest = true
	first.DefaultIQTestID = &run.ID
	saved, err := SavePricingGroup(first)
	require.NoError(t, err)
	assert.Equal(t, first.PricingGroupIQTestDefault, saved.Groups[0].PricingGroupIQTestDefault)

	// A newer preview is not public until the administrator saves the group.
	preview := &ChannelIQTestRun{
		ChannelID: 7, TestModel: "other-model", Engine: "fingerprint", Status: IQTestInconclusive,
		CompletedAt: 200, Analysis: JSONValue(`{"decision":"unscorable"}`),
	}
	require.NoError(t, SavePricingGroupIQTest(ctx, first.ID, preview))
	published, err := GetPricingGroupDefaultIQTest(ctx, first.ID, true)
	require.NoError(t, err)
	require.NotNil(t, published)
	assert.Equal(t, run.HTML, published.HTML)
	summaries, err := PublishedGroupIQTestSummaries(ctx, []string{"2"})
	require.NoError(t, err)
	assert.Empty(t, summaries)

	second.DefaultIQTestID = &run.ID
	_, err = SavePricingGroup(second)
	require.ErrorContains(t, err, "本分组")
	legacy := &ChannelIQTestRun{ChannelID: 7, Source: "group_status", TestModel: run.TestModel, Engine: run.Engine, Status: IQTestSucceeded}
	require.NoError(t, DB.Create(legacy).Error)
	first.DefaultIQTestID = &legacy.ID
	_, err = SavePricingGroup(first)
	require.ErrorContains(t, err, "本分组")

	first.DefaultIQTestID = &preview.ID
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	summaries, err = PublishedGroupIQTestSummaries(ctx, []string{"1", "2"})
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	require.NotNil(t, summaries[first.ID])
	assert.Equal(t, preview.ID, summaries[first.ID].ID)
	assert.JSONEq(t, string(preview.Analysis), string(summaries[first.ID].Analysis))

	first.ShowDefaultIQTest = false
	_, err = SavePricingGroup(first)
	require.NoError(t, err)
	summaries, err = PublishedGroupIQTestSummaries(ctx, []string{"1"})
	require.NoError(t, err)
	assert.Empty(t, summaries)
	hidden, err := GetPricingGroupDefaultIQTest(ctx, first.ID, true)
	require.NoError(t, err)
	assert.Nil(t, hidden)
	retained, err := GetPricingGroupDefaultIQTest(ctx, first.ID, false)
	require.NoError(t, err)
	require.NotNil(t, retained)
	assert.Equal(t, preview.ID, retained.ID)

	// Deleting a channel removes its runs. The remaining group stays editable.
	require.NoError(t, DB.Delete(preview).Error)
	catalog, err = LoadPricingGroupCatalog()
	require.NoError(t, err)
	assert.Nil(t, catalog.Groups[0].DefaultIQTestID)
}

func TestNewPricingGroupCanEnableDefaultIQBeforeConnectingChannels(t *testing.T) {
	setupPricingGroupDB(t)
	catalog, err := LoadPricingGroupCatalog()
	require.NoError(t, err)
	draft := catalog.Groups[0]
	draft.ID, draft.Name, draft.ShowDefaultIQTest = 0, "new", true
	saved, err := SavePricingGroup(draft)
	require.NoError(t, err)
	created := saved.Groups[len(saved.Groups)-1]
	assert.True(t, created.ShowDefaultIQTest)
	assert.Nil(t, created.DefaultIQTestID)
}
