package service

import (
	"context"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestTaskRetryReservesDifferenceAndRefundsEntireHold(t *testing.T) {
	c, info := setupWalletReservationBoundary(t, 100, 100)
	info.UserSetting.BillingPreference = "wallet_only"
	require.Nil(t, PreConsumeBilling(c, 30, info))
	initial := info.Billing
	for _, target := range []int{70, 70, 20} {
		require.Nil(t, PreConsumeBilling(c, target, info))
		require.Same(t, initial, info.Billing)
		require.Equal(t, 70, info.FinalPreConsumedQuota)
		wallet, remaining, used := persistedWalletAndTokenQuota(t, info)
		require.Equal(t, []int{30, 30, 70}, []int{wallet, remaining, used})
	}
	info.Billing.Refund(c)
	info.Billing.Refund(c)
	require.NoError(t, info.Billing.Settle(45))
	require.Eventually(t, func() bool {
		var user model.User
		var token model.Token
		return model.DB.First(&user, info.UserId).Error == nil &&
			model.DB.First(&token, info.TokenId).Error == nil &&
			user.Quota == 100 && token.RemainQuota == 100 && token.UsedQuota == 0
	}, time.Second*3, time.Millisecond*5)
}

func TestTaskRetryRejectsUnfundedAttemptsAndKeepsOriginalHold(t *testing.T) {
	for _, tc := range []struct {
		name          string
		wallet, token int
		freeze        bool
		code          types.ErrorCode
	}{
		{"wallet", 60, 100, false, types.ErrorCodeInsufficientUserQuota},
		{"token", 100, 60, false, types.ErrorCodePreConsumeTokenQuotaFailed},
		{"frozen_gift", 100, 100, true, types.ErrorCodeInsufficientUserQuota},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, info := setupWalletReservationBoundary(t, tc.wallet, tc.token)
			info.UserSetting.BillingPreference = "wallet_only"
			require.Nil(t, PreConsumeBilling(c, 30, info))
			if tc.freeze {
				require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", info.UserId).Update("saas_gift_frozen", true).Error)
			}
			apiErr := PreConsumeBilling(c, 70, info)
			require.NotNil(t, apiErr)
			require.Equal(t, tc.code, apiErr.GetErrorCode())
			require.True(t, types.IsSkipRetryError(apiErr))
			require.Equal(t, 30, info.Billing.GetPreConsumedQuota())
			wallet, remaining, used := persistedWalletAndTokenQuota(t, info)
			require.Equal(t, []int{tc.wallet - 30, tc.token - 30, 30}, []int{wallet, remaining, used})
			require.NoError(t, info.Billing.Settle(20))
			wallet, remaining, used = persistedWalletAndTokenQuota(t, info)
			require.Equal(t, []int{tc.wallet - 20, tc.token - 20, 20}, []int{wallet, remaining, used})
		})
	}
}

func TestAsyncTaskAdjustsUsageOnceWithoutCountingRequests(t *testing.T) {
	for _, tc := range []struct {
		name   string
		actual int
		source string
	}{
		{"full", 0, BillingSourceWallet},
		{"partial", 20, BillingSourceWallet},
		{"supplement", 80, BillingSourceWallet},
		{"subscription_full", 0, BillingSourceSubscription},
		{"subscription_partial", 20, BillingSourceSubscription},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncate(t)
			seedUser(t, 1, 50)
			seedToken(t, 1, 1, "test-async-quota", 50)
			seedChannel(t, 1)
			seedSubscription(t, 1, 1, 100, 50)
			require.NoError(t, model.DB.Model(&model.Token{}).Where("id = ?", 1).Update("used_quota", 50).Error)
			model.UpdateUserUsedQuotaAndRequestCount(1, 50)
			model.UpdateChannelUsedQuota(1, 50)
			task := makeTask(1, 1, 50, 1, tc.source, 1)
			require.NoError(t, model.DB.Create(task).Error)
			if tc.actual == 0 {
				RefundTaskQuota(context.Background(), task, "failed")
				RefundTaskQuota(context.Background(), task, "duplicate")
			} else {
				RecalculateTaskQuota(context.Background(), task, tc.actual, "adjust")
				RecalculateTaskQuota(context.Background(), task, tc.actual, "duplicate")
			}
			var persisted model.Task
			var user model.User
			var channel model.Channel
			require.NoError(t, model.DB.First(&persisted, task.ID).Error)
			require.NoError(t, model.DB.First(&user, 1).Error)
			require.NoError(t, model.DB.First(&channel, 1).Error)
			require.Equal(t, tc.actual, persisted.Quota)
			require.Equal(t, tc.actual, user.UsedQuota)
			require.Equal(t, int64(tc.actual), channel.UsedQuota)
			require.Equal(t, 1, user.RequestCount)
			require.Equal(t, 100-tc.actual, getTokenRemainQuota(t, 1))
			require.Equal(t, tc.actual, getTokenUsedQuota(t, 1))
			if tc.source == BillingSourceWallet {
				require.Equal(t, 100-tc.actual, user.Quota)
			} else {
				require.Equal(t, 50, user.Quota)
				require.Equal(t, int64(tc.actual), getSubscriptionUsed(t, 1))
			}
		})
	}
}

func TestMidjourneyRefundUsesBilledChannelAndToken(t *testing.T) {
	truncate(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Midjourney{}))
	seedUser(t, 1, 50)
	seedToken(t, 1, 1, "test-mj", 50)
	seedChannel(t, 1)
	seedChannel(t, 2)
	model.UpdateUserUsedQuotaAndRequestCount(1, 50)
	model.UpdateChannelUsedQuota(2, 50)
	task := &model.Midjourney{MjId: "test-mj", UserId: 1, TokenId: 1, ChannelId: 1, BillingChannelId: 2, Quota: 50}
	require.NoError(t, task.Insert())
	t.Cleanup(func() { model.DB.Delete(task) })
	require.True(t, RefundMidjourneyQuota(context.Background(), task, "failed"))
	require.True(t, RefundMidjourneyQuota(context.Background(), task, "duplicate"))
	var after model.Midjourney
	var user model.User
	var channel model.Channel
	require.NoError(t, model.DB.First(&after, task.Id).Error)
	require.NoError(t, model.DB.First(&user, 1).Error)
	require.NoError(t, model.DB.First(&channel, 2).Error)
	require.Zero(t, after.Quota)
	require.Equal(t, 2, after.GetBillingChannelId())
	require.Equal(t, 100, user.Quota)
	require.Zero(t, user.UsedQuota)
	require.Zero(t, channel.UsedQuota)
	require.Equal(t, 1, user.RequestCount)
	require.Equal(t, 100, getTokenRemainQuota(t, 1))
	require.Equal(t, 2, getLastLog(t).ChannelId)
	require.Equal(t, 1, getLastLog(t).TokenId)
	legacy := &model.Midjourney{ChannelId: 5}
	require.Equal(t, 5, legacy.GetBillingChannelId())
}

func TestTaskRetrySubscriptionRefundIsOneIdempotentTransaction(t *testing.T) {
	c, info := setupWalletReservationBoundary(t, 0, 100)
	sqlDB, err := model.DB.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	info.UserSetting.BillingPreference = "subscription_only"
	info.RequestId = "subscription-retry-refund"
	info.OriginModelName = "retry-test"
	plan := &model.SubscriptionPlan{Title: "subscription retry", DurationUnit: model.SubscriptionDurationMonth, DurationValue: 1, TotalAmount: 100, QuotaResetPeriod: model.SubscriptionResetNever, Enabled: true}
	require.NoError(t, model.DB.Create(plan).Error)
	sub := &model.UserSubscription{UserId: info.UserId, PlanId: plan.Id, AmountTotal: 100, AmountUsed: 10, StartTime: time.Now().Add(-time.Hour).Unix(), EndTime: time.Now().Add(time.Hour).Unix(), Status: "active"}
	require.NoError(t, model.DB.Create(sub).Error)
	require.Nil(t, PreConsumeBilling(c, 20, info))
	require.Nil(t, PreConsumeBilling(c, 70, info))
	require.Equal(t, int64(80), getSubscriptionUsed(t, sub.Id))
	require.NotNil(t, PreConsumeBilling(c, 95, info))
	require.Equal(t, int64(80), getSubscriptionUsed(t, sub.Id))
	info.Billing.Refund(c)
	require.Eventually(t, func() bool {
		var token model.Token
		return model.DB.First(&token, info.TokenId).Error == nil && token.RemainQuota == 100
	}, time.Second*3, time.Millisecond*5)
	require.Equal(t, int64(10), getSubscriptionUsed(t, sub.Id))
	require.NoError(t, model.RefundSubscriptionPreConsumeWithExtra(info.RequestId, 50))
	require.Equal(t, int64(10), getSubscriptionUsed(t, sub.Id))
}
