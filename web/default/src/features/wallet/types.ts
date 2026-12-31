/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
// ============================================================================
// Wallet Type Definitions
// ============================================================================

/**
 * Generic API response
 */
export interface ApiResponse<T = unknown> {
  success?: boolean
  message?: string
  data?: T
}

/**
 * Standard API response types
 */
export type TopupInfoResponse = ApiResponse<TopupInfo>
export type RedemptionResponse = ApiResponse<number>
export type AmountResponse = ApiResponse<string>
export type PaymentResponse = ApiResponse<Record<string, unknown> | string> & {
  url?: string
}
export type StripePaymentResponse = ApiResponse<{ pay_link: string }>
export type AffiliateCodeResponse = ApiResponse<string>

export type AffiliateRewardMode = 'percentage' | 'fixed'
export type AffiliateCashbackFrequency = 'first_qualified' | 'every_topup'

export interface AffiliateEffectiveRule {
  enabled: boolean
  inviter_reward_quota: number
  invitee_reward_quota: number
  registration_reward_trigger:
    | 'disabled'
    | 'registration_success'
    | 'first_qualified_topup'
  reward_mode: AffiliateRewardMode
  cashback_frequency: AffiliateCashbackFrequency
  reward_rate_bps: number
  fixed_reward_quota: number
  unlimited_reward: boolean
  minimum_topup_cents: number
  hold_seconds: number
  minimum_transfer_quota: number
  show_invitee_topups: boolean
  source: 'global' | 'user_override'
}

export interface AffiliateAccount {
  pending_quota: number
  available_quota: number
  transferred_quota: number
  lifetime_earned_quota: number
}

export interface AffiliateCashAccount {
  pending_cents: number
  available_cents: number
  transferred_cents: number
  lifetime_earned_cents: number
}

export interface AffiliateCampaign {
  id: number
  code: string
  name: string
  enabled: boolean
  starts_at: number
  ends_at: number
  inviter_cashback_rate_bps: number
  invitee_bonus_rate_bps: number
  hold_seconds: number
}

export interface AffiliateSummary {
  enabled: boolean
  referral_code: string
  currency: string
  referral_count: number
  qualified_count: number
  next_available_at: number
  lifetime_campaign_bonus_quota: number
  rule: AffiliateEffectiveRule
  account: AffiliateAccount
  cash_account: AffiliateCashAccount
  campaign: AffiliateCampaign
}

export type AffiliateTopUpStatus =
  | 'unqualified'
  | 'pending'
  | 'available'
  | 'transferred'
  | 'adjusted'

export interface AffiliateInviteeTopUp {
  id: number
  reward_id: number
  cash_reward_id: number
  masked_email: string
  invited_at: number
  invitation_code: string
  topup_id: number
  topup_at: number
  paid_cents: number
  reward_mode?: AffiliateRewardMode
  reward_rate_bps: number
  fixed_reward_quota: number
  reward_quota: number
  reward_cents: number
  available_reward_quota: number
  available_reward_cents: number
  transferred_reward_quota: number
  transferred_reward_cents: number
  available_at: number
  status: AffiliateTopUpStatus
  source_agent_user_id?: number
  source_agent_username?: string
  source_agent_email?: string
  legacy_sub_agent_rate: boolean
}

export interface AffiliateBalanceTransfer {
  id: number
  amount_quota: number
  affiliate_balance_before: number
  affiliate_balance_after: number
  user_quota_before: number
  user_quota_after: number
  created_at: number

  amount_cents?: number
  cash_balance_before?: number
  cash_balance_after?: number
  credited_quota?: number
}

export interface PaginatedData<T> {
  items: T[]
  total: number
}

export interface AffiliateInviteeTopUpsQuery {
  page: number
  keyword?: string
  status?: AffiliateTopUpStatus
  startAt?: number
  endAt?: number
}

export interface AffiliateBalanceTransfersQuery {
  page: number
  pageSize: number
}

export type AffiliateSummaryResponse = ApiResponse<AffiliateSummary>
export type AffiliateInviteeTopUpsResponse = ApiResponse<
  PaginatedData<AffiliateInviteeTopUp>
>
export type AffiliateBalanceTransfersResponse = ApiResponse<
  PaginatedData<AffiliateBalanceTransfer>
>
export type AffiliateBalanceTransferResponse =
  ApiResponse<AffiliateBalanceTransfer>
export type CreemPaymentResponse = ApiResponse<{ checkout_url: string }>
export type WaffoPaymentResponse = ApiResponse<
  { payment_url?: string } | string
>
export type WaffoPancakePaymentResponse = ApiResponse<
  | {
      checkout_url?: string
      session_id?: string
      expires_at?: number | string
      order_id?: string
      // Self-service session token + expiry — surfaced by the backend so
      // future flows (refund / cancel from new-api's own UI) can use them
      // without re-issuing checkout. Not consumed by the current handler.
      token?: string
      token_expires_at?: number | string
    }
  | string
>

/**
 * Creem product configuration
 */
export interface CreemProduct {
  /** Product display name */
  name: string
  /** Creem product ID */
  productId: string
  /** Product price */
  price: number
  /** Quota amount to credit */
  quota: number
  /** Currency (USD or EUR) */
  currency: 'USD' | 'EUR'
}

/**
 * Creem payment request
 */
export interface CreemPaymentRequest {
  /** Creem product ID */
  product_id: string
  /** Payment method identifier */
  payment_method: 'creem'
}

/**
 * Payment method configuration
 */
export interface PaymentMethod {
  remark?: string
  /** Display name of payment method */
  name: string
  /** Payment method type identifier */
  type: string
  /** Minimum topup amount for this payment method */
  min_topup?: number
  /** Optional react-icons component name or safe icon URL */
  icon?: string
}

/**
 * Waffo payment method configuration
 */
export interface WaffoPayMethod {
  remark?: string
  /** Display name of payment method */
  name: string
  /** Optional icon path */
  icon?: string
  /** Waffo pay method type */
  payMethodType?: string
  /** Waffo pay method name */
  payMethodName?: string
}

/**
 * Topup configuration information
 */
export interface TopupInfo {
  /** Whether online topup is enabled */
  enable_online_topup: boolean
  /** Whether Stripe topup is enabled */
  enable_stripe_topup: boolean
  /** Available payment methods */
  pay_methods: PaymentMethod[]
  /** Minimum topup amount for online topup */
  min_topup: number
  /** Minimum topup amount for Stripe */
  stripe_min_topup: number
  /** Preset amount options */
  amount_options: number[]
  /** Discount rates by amount */
  discount: Record<number, number>
  /** Optional topup link for purchasing codes */
  topup_link?: string
  /** Whether Creem topup is enabled */
  enable_creem_topup?: boolean
  /** Available Creem products */
  creem_products?: CreemProduct[]
  /** Whether Waffo topup is enabled */
  enable_waffo_topup?: boolean
  /** Available Waffo payment methods */
  waffo_pay_methods?: WaffoPayMethod[]
  /** Minimum topup amount for Waffo */
  waffo_min_topup?: number
  waffo_currency?: string
  /** Whether Waffo Pancake topup is enabled */
  enable_waffo_pancake_topup?: boolean
  /** Minimum topup amount for Waffo Pancake */
  waffo_pancake_min_topup?: number
  /** Whether redemption code usage is enabled */
  enable_redemption?: boolean
  /** Whether compliance confirmation has been completed */
  payment_compliance_confirmed?: boolean
  /** Current compliance terms version */
  payment_compliance_terms_version?: string
}

/**
 * Preset amount option with optional discount
 */
export interface PresetAmount {
  /** Preset amount value */
  value: number
  /** Optional discount rate (0-1) */
  discount?: number
}

/**
 * Redemption code request
 */
export interface RedemptionRequest {
  /** Redemption code key */
  key: string
}

/**
 * Payment request parameters
 */
export interface PaymentRequest extends AmountRequest {
  /** Payment method identifier */
  payment_method: string
  quoted_amount?: string
  quoted_quota?: number
}

/**
 * Waffo payment request parameters
 */
export interface WaffoPaymentRequest {
  /** Topup amount */
  amount: number
  /** Optional server-side Waffo payment method index */
  pay_method_index?: number
}

export type WaffoPancakeCurrency = 'CNY' | 'USD'

export type WaffoPancakeMethod =
  | 'wechat'
  | 'alipay'
  | 'card'
  | 'googlepay'
  | 'applepay'

export type WaffoPancakeAmountRequest = AmountRequest & {
  currency: WaffoPancakeCurrency
  payment_method: WaffoPancakeMethod
}

export type WaffoPancakePaymentRequest = WaffoPancakeAmountRequest & {
  quoted_amount: string
  quoted_quota: number
}

export type PaymentFee = {
  rate_percent: string
  fixed_amount: string
  amount: string
}

export type TopupQuoteResponse = AmountResponse & {
  currency?: WaffoPancakeCurrency
  quota?: number
  payment_fee?: PaymentFee
}

/**
 * Amount calculation request
 */
export interface AmountRequest {
  /** Topup amount to calculate */
  amount: number
  face_value?: boolean
}

/**
 * User wallet data
 */
export interface UserWalletData {
  /** User ID */
  id: number
  /** Username */
  username: string
  /** Current quota balance */
  quota: number
  /** Total used quota */
  used_quota: number
  /** Total request count */
  request_count: number
  /** Affiliate quota (pending rewards) */
  aff_quota: number
  /** Total affiliate quota earned (historical) */
  aff_history_quota: number
  /** Number of successful affiliate invites */
  aff_count: number
  /** User group */
  group: string
}

/**
 * Topup record status
 */
export type TopupStatus = 'success' | 'pending' | 'expired' | 'failed'

/**
 * Topup billing record
 */
export interface TopupRecord {
  /** Record ID */
  id: number
  /** User ID */
  user_id: number
  /** Topup amount (quota) */
  amount: number
  /** Payment amount (actual money paid) */
  money: number
  payment_currency?: WaffoPancakeCurrency
  credited_quota?: number
  /** Trade/order number */
  trade_no: string
  /** Payment method type */
  payment_method: string
  /** Creation timestamp */
  create_time: number
  /** Completion timestamp */
  complete_time?: number
  /** Payment status */
  status: TopupStatus
  can_view_invoice?: boolean
}

/**
 * Billing history response
 */
export interface BillingHistoryResponse {
  items: TopupRecord[]
  total: number
}

/**
 * Complete order request (admin only)
 */
export interface CompleteOrderRequest {
  trade_no: string
}
