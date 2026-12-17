package service

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------------------
// BillingSession — 统一计费会话
// ---------------------------------------------------------------------------

// BillingSession 封装单次请求的预扣费/结算/退款生命周期。
// 实现 relaycommon.BillingSettler 接口。
type BillingSession struct {
	relayInfo        *relaycommon.RelayInfo
	funding          FundingSource
	preConsumedQuota int  // 实际预扣额度（信任用户可能为 0）
	tokenConsumed    int  // 令牌额度实际扣减量
	tokenBudget      int  // 首次预扣时读到的 Key 可用额度，跨组时保留
	extraReserved    int  // 发送前补充预扣的额度
	trusted          bool // 是否命中信任额度旁路
	fundingSettled   bool // funding.Settle 已成功，资金来源已提交
	settled          bool // Settle 全部完成（资金 + 令牌）
	refunded         bool // Refund 已调用
	mu               sync.Mutex
}

// Settle 根据实际消耗额度进行结算。
// 资金来源和令牌额度分两步提交：若资金来源已提交但令牌调整失败，
// 会标记 fundingSettled 防止 Refund 对已提交的资金来源执行退款。
func (s *BillingSession) Settle(actualQuota int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || s.refunded {
		return nil
	}
	if actualQuota < 0 {
		return fmt.Errorf("actual quota cannot be negative: %d", actualQuota)
	}
	fundingDelta := actualQuota - s.preConsumedQuota
	tokenDelta := actualQuota - s.tokenConsumed
	if s.funding == nil && actualQuota > 0 {
		return fmt.Errorf("billing funding source is missing for non-zero settlement")
	}
	// 1) 调整资金来源（仅在尚未提交时执行，防止重复调用）
	if !s.fundingSettled {
		if s.funding != nil && fundingDelta != 0 {
			if err := s.funding.Settle(fundingDelta); err != nil {
				return err
			}
		}
		s.fundingSettled = true
	}
	// 2) 调整令牌额度
	var tokenErr error
	if !s.relayInfo.IsPlayground {
		if tokenDelta > 0 {
			tokenErr = model.DecreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, tokenDelta)
		} else if tokenDelta < 0 {
			tokenErr = model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, -tokenDelta)
		}
		if tokenErr != nil {
			// 资金来源已提交，令牌调整失败只能记录日志；标记 settled 防止 Refund 误退资金
			common.SysLog(fmt.Sprintf("error adjusting token quota after funding settled (userId=%d, tokenId=%d, delta=%d): %s",
				s.relayInfo.UserId, s.relayInfo.TokenId, tokenDelta, tokenErr.Error()))
		}
	}
	// 3) 更新 relayInfo 上的订阅 PostDelta（用于日志）
	if s.funding != nil && s.funding.Source() == BillingSourceSubscription {
		s.relayInfo.SubscriptionPostDelta += int64(fundingDelta)
	}
	s.tokenConsumed = actualQuota
	s.settled = true
	return tokenErr
}

// Release returns both holds when the request ends without settlement.
func (s *BillingSession) Release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || s.refunded || s.fundingSettled {
		return nil
	}
	if s.funding != nil {
		if err := s.funding.Refund(); err != nil {
			return err
		}
		s.funding = nil
	}
	s.refunded = true
	if s.tokenConsumed > 0 && !s.relayInfo.IsPlayground {
		return model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, s.tokenConsumed)
	}
	return nil
}

func (s *BillingSession) Refund(c *gin.Context) {
	if err := s.Release(); err != nil {
		source := "unknown"
		if s.funding != nil {
			source = s.funding.Source()
		}
		logger.LogError(c, fmt.Sprintf("用户 %d 退回 %s 预扣额度失败: %v", s.relayInfo.UserId, source, err))
	}
}

// NeedsRefund 返回是否存在需要退还的预扣状态。
func (s *BillingSession) NeedsRefund() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.needsRefundLocked()
}

func (s *BillingSession) needsRefundLocked() bool {
	if s.settled || s.refunded || s.fundingSettled {
		// fundingSettled 时资金来源已提交结算，不能再退预扣费
		return false
	}
	if s.tokenConsumed > 0 {
		return true
	}
	// 订阅可能在 tokenConsumed=0 时仍预扣了额度
	if sub, ok := s.funding.(*SubscriptionFunding); ok && sub.preConsumed > 0 {
		return true
	}
	return false
}

// GetPreConsumedQuota 返回实际预扣的额度。
func (s *BillingSession) GetPreConsumedQuota() int {
	return s.preConsumedQuota
}

func (s *BillingSession) Reserve(targetQuota int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if targetQuota < 0 {
		return fmt.Errorf("reserve target quota cannot be negative: %d", targetQuota)
	}
	if s.settled || s.refunded {
		return nil
	}

	fundingDelta := max(0, targetQuota-s.preConsumedQuota)
	tokenDelta := max(0, targetQuota-s.tokenConsumed)
	if fundingDelta == 0 && tokenDelta == 0 {
		return nil
	}
	if s.funding == nil && fundingDelta > 0 {
		return fmt.Errorf("billing funding source is missing")
	}

	if tokenDelta > 0 {
		if err := s.reserveToken(tokenDelta); err != nil {
			return err
		}
	}
	if fundingDelta > 0 {
		if err := s.reserveFunding(fundingDelta); err != nil {
			s.rollbackTokenReserve(tokenDelta)
			return err
		}
	}

	s.preConsumedQuota += fundingDelta
	s.tokenConsumed += tokenDelta
	s.extraReserved += fundingDelta
	s.trusted = false
	s.syncRelayInfo()
	return nil
}

// SwitchFunding replaces the reserved business funding while retaining the
// API-key reservation. API-key quota updates can be asynchronous, so refunding
// and immediately re-reserving that quota can observe a stale cache value.
func (s *BillingSession) SwitchFunding(c *gin.Context, funding FundingSource, targetQuota int) *types.NewAPIError {
	s.mu.Lock()
	defer s.mu.Unlock()
	if targetQuota < 0 {
		return types.NewError(fmt.Errorf("reserve target quota cannot be negative: %d", targetQuota), types.ErrorCodeModelPriceError, types.ErrOptionWithSkipRetry())
	}
	if s.settled || s.refunded || s.fundingSettled {
		return types.NewError(fmt.Errorf("billing session is already closed"), types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
	if s.funding != nil {
		if err := s.funding.Refund(); err != nil {
			return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
		}
	}
	s.funding = funding
	s.preConsumedQuota = 0
	s.extraReserved = 0
	s.fundingSettled = false
	s.trusted = false
	s.syncRelayInfo()
	if funding == nil {
		return nil
	}

	effectiveQuota := targetQuota
	if _, isSubscription := funding.(*SubscriptionFunding); isSubscription {
		effectiveQuota = max(1, effectiveQuota)
	} else if wallet, isWallet := funding.(*WalletFunding); isWallet {
		userQuota, err := model.GetUserQuota(wallet.userId, false)
		if err != nil {
			return types.NewError(err, types.ErrorCodeQueryDataError, types.ErrOptionWithSkipRetry())
		}
		if userQuota <= 0 || userQuota-targetQuota < 0 {
			return types.NewErrorWithStatusCode(
				fmt.Errorf("用户额度不足, 剩余额度: %s, 需要预扣费额度: %s", logger.FormatQuota(userQuota), logger.FormatQuota(targetQuota)),
				types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
				types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		s.relayInfo.UserQuota = userQuota
	} else {
		return types.NewError(fmt.Errorf("unsupported funding source"), types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}

	return s.preConsume(c, effectiveQuota)
}

func billingPreConsumeTokenError(err error) *types.NewAPIError {
	return types.NewErrorWithStatusCode(err, types.ErrorCodePreConsumeTokenQuotaFailed, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
}

func (s *BillingSession) rollbackTokenReserve(delta int) {
	if delta <= 0 || s.relayInfo.IsPlayground {
		return
	}
	if err := model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, delta); err != nil {
		common.SysLog(fmt.Sprintf("error rolling back token quota after funding switch (userId=%d, tokenId=%d, amount=%d): %s", s.relayInfo.UserId, s.relayInfo.TokenId, delta, err.Error()))
	}
}

// ---------------------------------------------------------------------------
// PreConsume — 统一预扣费入口（含信任额度旁路）
// ---------------------------------------------------------------------------

// preConsume 执行预扣费：信任检查 -> 令牌预扣 -> 资金来源预扣。
// 任一步骤失败时原子回滚已完成的步骤。
func (s *BillingSession) preConsume(c *gin.Context, quota int) *types.NewAPIError {
	effectiveQuota := quota

	// ---- 信任额度旁路 ----
	if s.shouldTrust(c) {
		s.trusted = true
		effectiveQuota = 0
		logger.LogInfo(c, fmt.Sprintf("用户 %d 额度充足, 信任且不需要预扣费 (funding=%s)", s.relayInfo.UserId, s.funding.Source()))
	} else if effectiveQuota > 0 {
		logger.LogInfo(c, fmt.Sprintf("用户 %d 需要预扣费 %s (funding=%s)", s.relayInfo.UserId, logger.FormatQuota(effectiveQuota), s.funding.Source()))
	}

	// 换组时保留已预扣的 Key 额度，只有新增部分需要再次扣减。
	tokenDelta := max(0, effectiveQuota-s.tokenConsumed)
	if err := s.reserveToken(tokenDelta); err != nil {
		return err
	}

	// ---- 2) 预扣资金来源 ----
	if err := s.funding.PreConsume(effectiveQuota); err != nil {
		s.rollbackTokenReserve(tokenDelta)
		// TODO: model 层应定义哨兵错误（如 ErrNoActiveSubscription），用 errors.Is 替代字符串匹配
		errMsg := err.Error()
		if strings.Contains(errMsg, "no active subscription") || strings.Contains(errMsg, "subscription quota insufficient") {
			return types.NewErrorWithStatusCode(fmt.Errorf("订阅额度不足或未配置订阅: %s", errMsg), types.ErrorCodeInsufficientUserQuota, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}

	s.preConsumedQuota = effectiveQuota
	s.tokenConsumed += tokenDelta

	// ---- 同步 RelayInfo 兼容字段 ----
	s.syncRelayInfo()

	return nil
}

func (s *BillingSession) reserveFunding(delta int) error {
	switch funding := s.funding.(type) {
	case *WalletFunding:
		userQuota, err := model.GetUserQuota(funding.userId, false)
		if err != nil {
			return types.NewError(err, types.ErrorCodeQueryDataError, types.ErrOptionWithSkipRetry())
		}
		if userQuota < delta {
			return types.NewErrorWithStatusCode(
				fmt.Errorf("用户额度不足, 剩余额度: %s, 需要补充预扣费额度: %s", logger.FormatQuota(userQuota), logger.FormatQuota(delta)),
				types.ErrorCodeInsufficientUserQuota,
				http.StatusForbidden,
				types.ErrOptionWithSkipRetry(),
				types.ErrOptionWithNoRecordErrorLog(),
			)
		}
		if err := model.DecreaseUserQuota(funding.userId, delta, false); err != nil {
			return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
		}
		funding.consumed += delta
		return nil
	case *SubscriptionFunding:
		if err := model.AdjustGroupSubscription(funding.requestId, funding.subscriptionId, int64(delta)); err != nil {
			return types.NewErrorWithStatusCode(
				fmt.Errorf("订阅额度不足或未配置订阅: %s", err.Error()),
				types.ErrorCodeInsufficientUserQuota,
				http.StatusForbidden,
				types.ErrOptionWithSkipRetry(),
				types.ErrOptionWithNoRecordErrorLog(),
			)
		}
		return nil
	default:
		return types.NewError(fmt.Errorf("unsupported funding source: %s", s.funding.Source()), types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
}

func (s *BillingSession) reserveToken(delta int) *types.NewAPIError {
	if delta <= 0 || s.relayInfo.IsPlayground {
		return nil
	}
	info := s.relayInfo
	token, err := model.GetTokenByKey(info.TokenKey, false)
	if err != nil {
		return billingPreConsumeTokenError(err)
	}
	if !info.TokenUnlimited {
		// Redis 和批量更新可能尚未反映本次请求的预扣。两种余额都须足够。
		if s.tokenConsumed == 0 {
			s.tokenBudget = token.RemainQuota
		}
		remaining := min(token.RemainQuota, s.tokenBudget-s.tokenConsumed)
		if remaining < delta {
			return billingPreConsumeTokenError(fmt.Errorf("token quota is not enough, token remain quota: %s, need quota: %s", logger.FormatQuota(remaining), logger.FormatQuota(delta)))
		}
	}
	if err := model.DecreaseTokenQuota(info.TokenId, info.TokenKey, delta); err != nil {
		return billingPreConsumeTokenError(err)
	}
	return nil
}

// shouldTrust 统一信任额度检查，适用于钱包和订阅。
func (s *BillingSession) shouldTrust(c *gin.Context) bool {
	// 异步任务（ForcePreConsume=true）必须预扣全额，不允许信任旁路
	if s.relayInfo.ForcePreConsume {
		return false
	}

	trustQuota := common.GetTrustQuota()
	if trustQuota <= 0 {
		return false
	}

	// 检查令牌是否充足
	tokenTrusted := s.relayInfo.TokenUnlimited
	if !tokenTrusted {
		tokenQuota := c.GetInt("token_quota")
		tokenTrusted = tokenQuota > trustQuota
	}
	if !tokenTrusted {
		return false
	}

	return s.funding.Source() == BillingSourceWallet && s.relayInfo.UserQuota > trustQuota
}

// syncRelayInfo 将 BillingSession 的状态同步到 RelayInfo 的兼容字段上。
func (s *BillingSession) syncRelayInfo() {
	info := s.relayInfo
	info.FinalPreConsumedQuota = s.preConsumedQuota
	info.BillingSource = ""
	if s.funding != nil {
		info.BillingSource = s.funding.Source()
	}

	if sub, ok := s.funding.(*SubscriptionFunding); ok {
		info.SubscriptionRequestID = sub.requestId
		info.SubscriptionId = sub.subscriptionId
		info.SubscriptionPreConsumed = sub.preConsumed + int64(s.extraReserved)
		info.SubscriptionPostDelta = 0
		info.SubscriptionAmountTotal = sub.AmountTotal
		info.SubscriptionAmountUsedAfterPreConsume = sub.AmountUsedAfter + int64(s.extraReserved)
		info.SubscriptionPlanId = sub.PlanId
		info.SubscriptionPlanTitle = sub.PlanTitle
	} else {
		clearSubscriptionInfo(info)
	}
}

func clearSubscriptionInfo(info *relaycommon.RelayInfo) {
	info.SubscriptionId = 0
	info.SubscriptionRequestID = ""
	info.SubscriptionPreConsumed = 0
	info.SubscriptionPostDelta = 0
	info.SubscriptionPlanId = 0
	info.SubscriptionPlanTitle = ""
	info.SubscriptionAmountTotal = 0
	info.SubscriptionAmountUsedAfterPreConsume = 0
}

// NewBillingSession binds all charges to the group selected by the router.
func NewBillingSession(c *gin.Context, relayInfo *relaycommon.RelayInfo, preConsumedQuota int) (*BillingSession, *types.NewAPIError) {
	if relayInfo == nil || preConsumedQuota < 0 {
		return nil, types.NewError(fmt.Errorf("invalid billing request"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	session := &BillingSession{relayInfo: relayInfo}
	if ratio_setting.IsSubscriptionGroup(relayInfo.UsingGroup) {
		preConsumedQuota = max(1, preConsumedQuota)
		session.funding = &SubscriptionFunding{
			requestId: common.GetUUID(), userId: relayInfo.UserId, groupID: ratio_setting.PricingGroupID(relayInfo.UsingGroup),
		}
	} else {
		userQuota, err := model.GetUserQuota(relayInfo.UserId, false)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeQueryDataError, types.ErrOptionWithSkipRetry())
		}
		if userQuota <= 0 {
			return nil, types.NewErrorWithStatusCode(
				fmt.Errorf("用户额度不足, 剩余额度: %s", logger.FormatQuota(userQuota)),
				types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
				types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		if userQuota-preConsumedQuota < 0 {
			return nil, types.NewErrorWithStatusCode(
				fmt.Errorf("预扣费额度失败, 用户剩余额度: %s, 需要预扣费额度: %s", logger.FormatQuota(userQuota), logger.FormatQuota(preConsumedQuota)),
				types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
				types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		relayInfo.UserQuota = userQuota

		session.funding = &WalletFunding{userId: relayInfo.UserId}
	}
	if apiErr := session.preConsume(c, preConsumedQuota); apiErr != nil {
		return nil, apiErr
	}
	return session, nil
}
