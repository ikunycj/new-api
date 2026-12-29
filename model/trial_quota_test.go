package model

import (
	"math"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrialQuotaPostgres(t *testing.T) {
	setupUsageDatabases(t, false)
	require.NoError(t, DB.AutoMigrate(&User{}, &TrialQuotaClaim{}, &TrialQuotaGrant{}, &AffiliateQuotaAccount{}, &Log{}))
	oldMode, oldWindow, oldAmount := trialQuotaClaimEnabled, newUserQuotaIPWindowMinutes, common.QuotaForNewUser
	t.Cleanup(func() {
		trialQuotaClaimEnabled, newUserQuotaIPWindowMinutes, common.QuotaForNewUser = oldMode, oldWindow, oldAmount
	})
	trialQuotaClaimEnabled, newUserQuotaIPWindowMinutes, common.QuotaForNewUser = true, 60, 100
	const ip = "192.0.2.1"
	register := func(name string) User {
		t.Helper()
		u := User{Username: name, Email: name + "@example.org", EmailVerificationID: common.GetUUID(), CreatedIP: ip, OnboardingVersion: NewUserOnboardingVersion()}
		require.NoError(t, u.Insert(0))
		assert.Zero(t, u.Quota)
		return u
	}
	a, b := register("first"), register("second")
	common.QuotaForNewUser = 200
	challengeA, err := CreateTrialChallenge(a.Id)
	require.NoError(t, err)
	challengeB, err := CreateTrialChallenge(b.Id)
	require.NoError(t, err)
	_, _, err = SubmitTrialQuota(b.Id, challengeA.ChallengeID, ip)
	require.ErrorIs(t, err, ErrTrialUnavailable)
	type result struct {
		claim   TrialQuotaClaim
		created bool
		err     error
	}
	results := make(chan result, 2)
	submit := func(c TrialQuotaClaim, addr string) {
		claim, created, err := SubmitTrialQuota(c.UserID, c.ChallengeID, addr)
		results <- result{claim, created, err}
	}
	go submit(challengeA, ip)
	go submit(challengeB, "::ffff:"+ip)
	var pending, approved TrialQuotaClaim
	for range 2 {
		r := <-results
		require.NoError(t, r.err)
		require.True(t, r.created)
		assert.Equal(t, 100, r.claim.Amount)
		if r.claim.Status == TrialPending {
			pending = r.claim
		} else {
			approved = r.claim
		}
	}
	require.Equal(t, TrialApproved, approved.Status)
	require.Equal(t, TrialPending, pending.Status)
	assert.Equal(t, approved.SubmittedAt, pending.PreviousAt)
	retry, created, err := SubmitTrialQuota(approved.UserID, "", "192.0.2.31")
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, approved, retry)
	page := &common.PageInfo{Page: 1, PageSize: 10}
	count, err := ListTrialTickets(page, TrialPending, ip, 0, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)
	assert.Equal(t, 1, page.Total)
	errs := make(chan error, 2)
	for _, admin := range []int{99, 100} {
		go func() { errs <- DecideTrialQuota(pending.ID, pending.Version, admin, TrialApproved, "") }()
	}
	assert.ElementsMatch(t, []error{nil, ErrTrialProcessed}, []error{<-errs, <-errs})
	var grants int64
	require.NoError(t, DB.Model(&TrialQuotaGrant{}).Count(&grants).Error)
	assert.EqualValues(t, 2, grants)
	for _, id := range []int{a.Id, b.Id} {
		var saved User
		require.NoError(t, DB.First(&saved, id).Error)
		assert.Equal(t, 100, saved.Quota)
	}
	c := register("third")
	challenge, err := CreateTrialChallenge(c.Id)
	require.NoError(t, err)
	require.NoError(t, BindEmailToUser(&c, "updated@example.org"))
	_, _, err = SubmitTrialQuota(c.Id, challenge.ChallengeID, ip)
	require.ErrorIs(t, err, ErrTrialUnavailable)
	challenge, err = CreateTrialChallenge(c.Id)
	require.NoError(t, err)
	third, _, err := SubmitTrialQuota(c.Id, challenge.ChallengeID, ip)
	require.NoError(t, err)
	require.Equal(t, TrialPending, third.Status)
	require.NoError(t, c.ClearBinding("email"))
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TrialApproved, ""), ErrTrialUnavailable)
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TrialRejected, " "), ErrTrialUnavailable)
	require.NoError(t, DecideTrialQuota(third.ID, 1, 99, TrialRejected, "duplicate"))
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TrialApproved, ""), ErrTrialProcessed)
	require.NoError(t, DB.Model(&TrialQuotaClaim{}).Where("id IN ?", []int{pending.ID, approved.ID}).UpdateColumn("submitted_at", common.GetTimestamp()-3600).Error)
	d := register("fourth")
	challenge, err = CreateTrialChallenge(d.Id)
	require.NoError(t, err)
	fourth, _, err := SubmitTrialQuota(d.Id, challenge.ChallengeID, ip)
	require.NoError(t, err)
	assert.Equal(t, TrialPending, fourth.Status, "rejected requests count")
	require.NoError(t, DB.Model(&d).UpdateColumn("quota", math.MaxInt32).Error)
	require.ErrorIs(t, DecideTrialQuota(fourth.ID, 1, 100, TrialApproved, ""), ErrTrialBalance)
	newUserQuotaIPWindowMinutes = 0
	e := register("fifth")
	challenge, err = CreateTrialChallenge(e.Id)
	require.NoError(t, err)
	fifth, _, err := SubmitTrialQuota(e.Id, challenge.ChallengeID, ip)
	require.NoError(t, err)
	assert.Equal(t, TrialApproved, fifth.Status)
	assert.Equal(t, 200, fifth.Amount)
	common.QuotaForNewUser = 0
	zero := register("zero")
	empty, _, err := GetTrialQuota(zero.Id)
	require.NoError(t, err)
	assert.Zero(t, empty.ID)
}
