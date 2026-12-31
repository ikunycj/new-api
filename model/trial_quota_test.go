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
	require.NoError(t, DB.AutoMigrate(&User{}, &TrialQuotaClaim{}, &TrialQuotaGrant{}, &AgentApplication{}, &AffiliateQuotaAccount{}, &Log{}))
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
		if r.claim.Status == TicketPending {
			pending = r.claim
		} else {
			approved = r.claim
		}
	}
	require.Equal(t, TicketApproved, approved.Status)
	require.Equal(t, TicketPending, pending.Status)
	assert.Equal(t, approved.SubmittedAt, pending.PreviousAt)
	retry, created, err := SubmitTrialQuota(approved.UserID, "", "192.0.2.31")
	require.NoError(t, err)
	assert.False(t, created)
	assert.Equal(t, approved, retry)
	page := &common.PageInfo{Page: 1, PageSize: 10}
	count, err := ListTickets(page, TicketTrialQuota, TicketPending, ip, 0, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)
	assert.Equal(t, 1, page.Total)
	errs := make(chan error, 2)
	for _, admin := range []int{99, 100} {
		go func() { errs <- DecideTrialQuota(pending.ID, pending.Version, admin, TicketApproved, "") }()
	}
	assert.ElementsMatch(t, []error{nil, ErrTicketProcessed}, []error{<-errs, <-errs})
	var grants int64
	require.NoError(t, DB.Model(&TrialQuotaGrant{}).Count(&grants).Error)
	assert.EqualValues(t, 2, grants)
	for _, id := range []int{a.Id, b.Id} {
		var saved User
		require.NoError(t, DB.First(&saved, id).Error)
		assert.Equal(t, 100, saved.Quota)
	}
	assert.ErrorIs(t, RevokeTrialQuota(approved.ID, approved.Version, 99), ErrTicketRevokeUnavailable, "automatically approved credits are not revocable")
	require.NoError(t, RevokeTrialQuota(pending.ID, 2, 99))
	assert.ErrorIs(t, RevokeTrialQuota(pending.ID, 2, 99), ErrTicketRevokeUnavailable)
	var revoked TrialQuotaClaim
	require.NoError(t, DB.First(&revoked, pending.ID).Error)
	assert.Equal(t, TicketPending, revoked.Status)
	assert.Equal(t, 3, revoked.Version)
	assert.Zero(t, revoked.ReviewerID)
	var remainingGrants int64
	require.NoError(t, DB.Model(&TrialQuotaGrant{}).Where("claim_id = ?", pending.ID).Count(&remainingGrants).Error)
	assert.Zero(t, remainingGrants)
	var rolledBackUser User
	require.NoError(t, DB.First(&rolledBackUser, pending.UserID).Error)
	assert.Zero(t, rolledBackUser.Quota)
	require.NoError(t, DecideTrialQuota(pending.ID, 3, 99, TicketApproved, ""))
	var reapproved TrialQuotaClaim
	require.NoError(t, DB.First(&reapproved, pending.ID).Error)
	assert.Equal(t, TicketApproved, reapproved.Status)
	assert.Equal(t, 4, reapproved.Version)
	previousBatch := common.BatchUpdateEnabled
	t.Cleanup(func() { common.BatchUpdateEnabled = previousBatch })
	common.BatchUpdateEnabled = true
	require.NoError(t, DecreaseUserQuota(pending.UserID, 1, false))
	assert.ErrorIs(t, RevokeTrialQuota(pending.ID, 4, 99), ErrTrialRevokeBalance)
	batchUpdate()
	assert.ErrorIs(t, RevokeTrialQuota(pending.ID, 4, 99), ErrTrialRevokeBalance)
	require.NoError(t, DB.First(&rolledBackUser, pending.UserID).Error)
	assert.Equal(t, 99, rolledBackUser.Quota, "failed revocation must not change the user balance")
	require.NoError(t, DB.First(&reapproved, pending.ID).Error)
	assert.Equal(t, TicketApproved, reapproved.Status, "failed revocation must leave the approval intact")
	require.NoError(t, IncreaseUserQuota(pending.UserID, 11, true))
	require.NoError(t, DecreaseUserQuota(pending.UserID, 10, false))
	require.NoError(t, RevokeTrialQuota(pending.ID, 4, 99))
	require.NoError(t, DB.First(&rolledBackUser, pending.UserID).Error)
	assert.Zero(t, rolledBackUser.Quota)
	batchUpdate()
	require.NoError(t, DB.First(&rolledBackUser, pending.UserID).Error)
	assert.Zero(t, rolledBackUser.Quota, "the same consumption must not be debited twice")
	common.BatchUpdateEnabled = previousBatch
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
	require.Equal(t, TicketPending, third.Status)
	require.NoError(t, c.ClearBinding("email"))
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TicketApproved, ""), ErrTrialUnavailable)
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TicketRejected, " "), ErrTrialUnavailable)
	require.NoError(t, DecideTrialQuota(third.ID, 1, 99, TicketRejected, "duplicate"))
	require.ErrorIs(t, DecideTrialQuota(third.ID, 1, 99, TicketApproved, ""), ErrTicketProcessed)
	require.NoError(t, DB.Model(&TrialQuotaClaim{}).Where("id IN ?", []int{pending.ID, approved.ID}).UpdateColumn("submitted_at", common.GetTimestamp()-3600).Error)
	d := register("fourth")
	challenge, err = CreateTrialChallenge(d.Id)
	require.NoError(t, err)
	fourth, _, err := SubmitTrialQuota(d.Id, challenge.ChallengeID, ip)
	require.NoError(t, err)
	assert.Equal(t, TicketPending, fourth.Status, "rejected requests count")
	require.NoError(t, DB.Model(&d).UpdateColumn("quota", math.MaxInt32).Error)
	require.ErrorIs(t, DecideTrialQuota(fourth.ID, 1, 100, TicketApproved, ""), ErrTrialBalance)
	newUserQuotaIPWindowMinutes = 0
	e := register("fifth")
	challenge, err = CreateTrialChallenge(e.Id)
	require.NoError(t, err)
	fifth, _, err := SubmitTrialQuota(e.Id, challenge.ChallengeID, ip)
	require.NoError(t, err)
	assert.Equal(t, TicketApproved, fifth.Status)
	assert.Equal(t, 200, fifth.Amount)
	common.QuotaForNewUser = 0
	zero := register("zero")
	empty, _, err := GetTrialQuota(zero.Id)
	require.NoError(t, err)
	assert.Zero(t, empty.ID)
}
