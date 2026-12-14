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
/**
 * Billing expression parsing utilities.
 *
 * Parses the backend expressions used by the dynamic pricing breakdown UI.
 *
 * The grammar is intentionally narrow: we only support the shapes that the
 * server emits (tiered pricing + request-rule conditional multipliers), so
 * the regular expressions are exact rather than tolerant of arbitrary
 * expression syntax.
 */

// ---------------------------------------------------------------------------
// Variable registry
// ---------------------------------------------------------------------------

export type BillingVar = {
  key: string
  field: string | null
  tierField: string | null
  label: string
  shortLabel: string
  side: 'input' | 'output' | 'condition'
  isBase?: boolean
  isConditionOnly?: boolean
  group?: string
}

export const BILLING_VARS: BillingVar[] = [
  {
    key: 'p',
    field: 'inputPrice',
    tierField: 'input_unit_cost',
    label: 'Input price',
    shortLabel: 'Input',
    side: 'input',
    isBase: true,
  },
  {
    key: 'c',
    field: 'outputPrice',
    tierField: 'output_unit_cost',
    label: 'Completion price',
    shortLabel: 'Output',
    side: 'output',
    isBase: true,
  },
  {
    key: 'len',
    field: null,
    tierField: null,
    label: 'Input length',
    shortLabel: 'Length',
    side: 'condition',
    isConditionOnly: true,
  },
  {
    key: 'cr',
    field: 'cacheReadPrice',
    tierField: 'cache_read_unit_cost',
    label: 'Cache read price',
    shortLabel: 'Cache Read',
    side: 'input',
    group: 'cache',
  },
  {
    key: 'cc',
    field: 'cacheCreatePrice',
    tierField: 'cache_create_unit_cost',
    label: 'Cache create price',
    shortLabel: 'Cache Write',
    side: 'input',
    group: 'cache',
  },
  {
    key: 'cc1h',
    field: 'cacheCreate1hPrice',
    tierField: 'cache_create_1h_unit_cost',
    label: 'Cache create (1h) price',
    shortLabel: 'Cache Write (1h)',
    side: 'input',
    group: 'cache',
  },
  {
    key: 'cc12h',
    field: 'cacheCreate12hPrice',
    tierField: 'cache_create_12h_unit_cost',
    label: 'Cache create price',
    shortLabel: 'Cache Write',
    side: 'input',
    group: 'cache',
  },
  {
    key: 'img',
    field: 'imagePrice',
    tierField: 'image_unit_cost',
    label: 'Image input price',
    shortLabel: 'Image In',
    side: 'input',
    group: 'media',
  },
  {
    key: 'img_o',
    field: 'imageOutputPrice',
    tierField: 'image_output_unit_cost',
    label: 'Image output price',
    shortLabel: 'Image Out',
    side: 'output',
    group: 'media',
  },
  {
    key: 'ai',
    field: 'audioInputPrice',
    tierField: 'audio_input_unit_cost',
    label: 'Audio input price',
    shortLabel: 'Audio In',
    side: 'input',
    group: 'media',
  },
  {
    key: 'ao',
    field: 'audioOutputPrice',
    tierField: 'audio_output_unit_cost',
    label: 'Audio output price',
    shortLabel: 'Audio Out',
    side: 'output',
    group: 'media',
  },
]

export type BillingUnit = 'token' | 'request'

// A pricing function, not a token variable or a visual-editor condition.
export const FIXED_PRICE_VAR: BillingVar = {
  key: 'fixed',
  field: 'fixedPrice',
  tierField: null,
  label: 'Fixed price (USD)',
  shortLabel: 'Fixed price',
  side: 'input',
}

export function formatBillingVarLabel(
  variable: BillingVar,
  t: (key: string) => string,
  short = true
): string {
  const label = t(short ? variable.shortLabel : variable.label)
  return variable.key === 'cc12h' ? `${label} (cc12h)` : label
}

export function formatBillingPriceUnit(
  unit: BillingUnit,
  imageCount: boolean | undefined,
  t: (key: string) => string,
  tokenUnit: 'K' | 'M' = 'M'
): string {
  if (unit === 'request') return imageCount ? t('Image') : t('request')
  return `1${tokenUnit} ${t('tokens')}`
}

/** Vars that have real price fields (excludes condition-only vars like `len`) */
export const BILLING_PRICING_VARS: BillingVar[] = BILLING_VARS.filter(
  (v) => !v.isConditionOnly
)

/** Vars valid in tier conditions (`p`, `c`, `len`) */
export const BILLING_CONDITION_VARS: string[] = BILLING_VARS.filter(
  (v) => v.isBase || v.isConditionOnly
).map((v) => v.key)

const BILLING_VAR_KEY_TO_FIELD = Object.fromEntries(
  BILLING_PRICING_VARS.map((v) => [v.key, v.field as string])
) as Record<string, string>

export const BILLING_EXTRA_VARS: BillingVar[] = BILLING_VARS.filter(
  (v) => !v.isBase && !v.isConditionOnly
)

export const BILLING_CACHE_VAR_MAP = BILLING_EXTRA_VARS.map((v) => ({
  field: v.tierField as string,
  exprVar: v.key,
}))

const BILLING_VAR_REGEX = new RegExp(
  `\\b(${BILLING_PRICING_VARS.map((v) => v.key).join('|')})\\s*\\*\\s*(-?(?:\\d+\\.?\\d*|\\.\\d+)(?:[eE][+-]?\\d+)?)`,
  'g'
)

// ---------------------------------------------------------------------------
// Request rule constants
// ---------------------------------------------------------------------------

export const SOURCE_PARAM = 'param'
export const SOURCE_HEADER = 'header'
export const SOURCE_TIME = 'time'

export const MATCH_EQ = 'eq'
export const MATCH_CONTAINS = 'contains'
export const MATCH_GT = 'gt'
export const MATCH_GTE = 'gte'
export const MATCH_LT = 'lt'
export const MATCH_LTE = 'lte'
export const MATCH_EXISTS = 'exists'
export const MATCH_RANGE = 'range'

export const TIME_FUNCS = ['hour', 'minute', 'weekday', 'month', 'day'] as const
export type TimeFunc = (typeof TIME_FUNCS)[number]

export const COMMON_TIMEZONES: { value: string; label: string }[] = [
  { value: 'Asia/Shanghai', label: 'UTC+8 Shanghai (Asia/Shanghai)' },
  { value: 'UTC', label: 'UTC' },
  { value: 'America/New_York', label: 'UTC-5 New York (America/New_York)' },
  {
    value: 'America/Los_Angeles',
    label: 'UTC-8 Los Angeles (America/Los_Angeles)',
  },
  { value: 'America/Chicago', label: 'UTC-6 Chicago (America/Chicago)' },
  { value: 'Europe/London', label: 'UTC+0 London (Europe/London)' },
  { value: 'Europe/Berlin', label: 'UTC+1 Berlin (Europe/Berlin)' },
  { value: 'Asia/Tokyo', label: 'UTC+9 Tokyo (Asia/Tokyo)' },
  { value: 'Asia/Singapore', label: 'UTC+8 Singapore (Asia/Singapore)' },
  { value: 'Asia/Seoul', label: 'UTC+9 Seoul (Asia/Seoul)' },
  { value: 'Australia/Sydney', label: 'UTC+10 Sydney (Australia/Sydney)' },
]

const NUMERIC_LITERAL_REGEX = /^-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/

export type ParamHeaderCondition = {
  source: 'param' | 'header'
  path: string
  mode: string
  value: string
}

export type TimeCondition = {
  source: 'time'
  timeFunc: TimeFunc
  timezone: string
  mode: string
  value: string
  rangeStart: string
  rangeEnd: string
}

export type RequestCondition = TimeCondition | ParamHeaderCondition

export type RequestRuleGroup = {
  conditions: RequestCondition[]
  multiplier: string
}

export type TierCondition = {
  var: 'p' | 'c' | 'len'
  op: '<' | '<=' | '>' | '>='
  value: number
}

export type TierTimeSchedule = {
  timezone: string
  weekdayStart: number
  weekdayEnd: number
  windows: Array<{ start: number; end: number }>
  inverted: boolean
}

type ParsedTierPrice = {
  billingUnit: BillingUnit
  fixedPrice?: number
  inputPrice?: number
  outputPrice?: number
  cacheReadPrice?: number
  [field: string]: unknown
}

export type ParsedTier = ParsedTierPrice & {
  label: string
  conditions: TierCondition[]
  conditionExpression?: string
  timeSchedule?: TierTimeSchedule
  imageCount?: boolean
}

// ---------------------------------------------------------------------------
// Tier parser
// ---------------------------------------------------------------------------

function stripExprVersion(exprStr: string): { version: number; body: string } {
  if (!exprStr) return { version: 1, body: '' }
  const m = exprStr.match(/^v(\d+):([\s\S]*)$/)
  if (m) return { version: Number(m[1]), body: m[2] }
  return { version: 1, body: exprStr }
}

function parseTierBody(bodyStr: string): ParsedTierPrice | null {
  const fixed = bodyStr.trim().match(/^fixed\(\s*([^()]+)\s*\)$/)
  if (fixed) {
    const literal = fixed[1].trim()
    const amount = Number(literal)
    if (
      !NUMERIC_LITERAL_REGEX.test(literal) ||
      amount < 0 ||
      !Number.isFinite(amount * 1_000_000)
    ) {
      return null
    }
    return { billingUnit: 'request', fixedPrice: amount }
  }

  const coeffs: Record<string, number> = {}
  const re = new RegExp(BILLING_VAR_REGEX.source, 'g')
  for (const match of bodyStr.matchAll(re)) {
    const price = Number(match[2])
    if (match[1] in coeffs || !Number.isFinite(price) || price < 0) return null
    coeffs[match[1]] = price
  }
  const skeleton = bodyStr.replaceAll(re, 'T')
  if (!/^T(?:\s*\+\s*T)*$/.test(skeleton.trim())) return null
  const tier: ParsedTierPrice = {
    billingUnit: 'token',
  }
  for (const [varName, field] of Object.entries(BILLING_VAR_KEY_TO_FIELD)) {
    // A missing quote is not an explicitly free token category.
    if (varName in coeffs) tier[field] = coeffs[varName]
  }
  return tier
}

function splitTopLevelConditional(
  expression: string
): { condition: string; whenTrue: string; whenFalse: string } | null {
  let depth = 0
  let quote = ''
  let escaped = false
  let question = -1

  for (let index = 0; index < expression.length; index += 1) {
    const character = expression[index]
    if (quote) {
      if (escaped) escaped = false
      else if (character === '\\') escaped = true
      else if (character === quote) quote = ''
      continue
    }
    if (character === '"' || character === "'") {
      quote = character
      continue
    }
    if (character === '(') depth += 1
    else if (character === ')') depth -= 1
    else if (character === '?' && depth === 0) {
      question = index
      break
    }
  }

  if (question < 0) return null

  depth = 0
  quote = ''
  escaped = false
  let nestedQuestions = 0
  for (let index = question + 1; index < expression.length; index += 1) {
    const character = expression[index]
    if (quote) {
      if (escaped) escaped = false
      else if (character === '\\') escaped = true
      else if (character === quote) quote = ''
      continue
    }
    if (character === '"' || character === "'") {
      quote = character
      continue
    }
    if (character === '(') depth += 1
    else if (character === ')') depth -= 1
    else if (depth === 0 && character === '?') nestedQuestions += 1
    else if (depth === 0 && character === ':') {
      if (nestedQuestions === 0) {
        const condition = expression.slice(0, question).trim()
        const whenTrue = expression.slice(question + 1, index).trim()
        const whenFalse = expression.slice(index + 1).trim()
        if (!condition || !whenTrue || !whenFalse) return null
        return { condition, whenTrue, whenFalse }
      }
      nestedQuestions -= 1
    }
  }

  return null
}

function splitTopLevelOr(expression: string): string[] {
  const parts: string[] = []
  let start = 0
  let depth = 0
  let quote = ''
  let escaped = false

  for (let index = 0; index < expression.length; index += 1) {
    const character = expression[index]
    if (quote) {
      if (escaped) escaped = false
      else if (character === '\\') escaped = true
      else if (character === quote) quote = ''
      continue
    }
    if (character === '"' || character === "'") quote = character
    else if (character === '(') depth += 1
    else if (character === ')') depth -= 1
    else if (depth === 0 && expression.slice(index, index + 4) === ' || ') {
      parts.push(expression.slice(start, index).trim())
      start = index + 4
      index += 3
    }
  }

  parts.push(expression.slice(start).trim())
  return parts.filter(Boolean)
}

function combineTierConditions(parent: string[], next: string): string[] {
  return [...parent, `(${next})`]
}

function parseTierTimeSchedule(expression: string): TierTimeSchedule | null {
  let body = unwrapOuterParens(expression)
  let inverted = false
  if (body.startsWith('!(') && hasFullOuterParens(body.slice(1))) {
    inverted = true
    body = unwrapOuterParens(body.slice(1))
  }

  const parts = splitTopLevelAnd(body)
  if (parts.length !== 3) return null

  const weekdayStartMatch = unwrapOuterParens(parts[0]).match(
    /^weekday\("([^"\\]+)"\)\s*>=\s*([\d.eE+-]+)$/
  )
  const weekdayEndMatch = unwrapOuterParens(parts[1]).match(
    /^weekday\("([^"\\]+)"\)\s*<=\s*([\d.eE+-]+)$/
  )
  if (
    !weekdayStartMatch ||
    !weekdayEndMatch ||
    weekdayStartMatch[1] !== weekdayEndMatch[1]
  ) {
    return null
  }

  const weekdayStart = Number(weekdayStartMatch[2])
  const weekdayEnd = Number(weekdayEndMatch[2])
  if (
    !Number.isInteger(weekdayStart) ||
    !Number.isInteger(weekdayEnd) ||
    weekdayStart < 0 ||
    weekdayEnd > 6 ||
    weekdayStart > weekdayEnd
  ) {
    return null
  }

  const windowParts = splitTopLevelOr(unwrapOuterParens(parts[2]))
  if (windowParts.length === 0) return null

  const windows: TierTimeSchedule['windows'] = []
  for (const windowPart of windowParts) {
    const bounds = splitTopLevelAnd(unwrapOuterParens(windowPart))
    if (bounds.length !== 2) return null

    const startMatch = unwrapOuterParens(bounds[0]).match(
      /^hour\("([^"\\]+)"\)\s*>=\s*([\d.eE+-]+)$/
    )
    const endMatch = unwrapOuterParens(bounds[1]).match(
      /^hour\("([^"\\]+)"\)\s*<\s*([\d.eE+-]+)$/
    )
    if (
      !startMatch ||
      !endMatch ||
      startMatch[1] !== weekdayStartMatch[1] ||
      endMatch[1] !== weekdayStartMatch[1]
    ) {
      return null
    }

    const start = Number(startMatch[2])
    const end = Number(endMatch[2])
    if (
      !Number.isInteger(start) ||
      !Number.isInteger(end) ||
      start < 0 ||
      end > 24 ||
      start >= end
    ) {
      return null
    }
    windows.push({ start, end })
  }

  return {
    timezone: weekdayStartMatch[1],
    weekdayStart,
    weekdayEnd,
    windows,
    inverted,
  }
}

export function formatTierTimeCondition(
  tier: ParsedTier,
  t: (key: string) => string
): string | null {
  const schedule = tier.timeSchedule
  if (!schedule) return null

  if (schedule.inverted) {
    return `${t('All other times')} (${schedule.timezone})`
  }
  if (schedule.weekdayStart !== 1 || schedule.weekdayEnd !== 5) return null

  const windows = schedule.windows
    .map(
      ({ start, end }) =>
        `${String(start).padStart(2, '0')}:00–${String(end).padStart(2, '0')}:00`
    )
    .join(', ')
  return `${t('Monday to Friday')}, ${windows} (${schedule.timezone})`
}

export function formatTierLabel(
  label: string,
  t: (key: string) => string
): string {
  if (label === 'peak') return t('Peak period')
  if (label === 'off_peak') return t('Off-peak period')
  return label
}

function parseSimpleTierConditions(expression: string): TierCondition[] | null {
  const parts = splitTopLevelAnd(expression)
  const conditions: TierCondition[] = []
  for (const part of parts) {
    const match = unwrapOuterParens(part).match(
      /^(p|c|len)\s*(<=|<|>=|>)\s*([\d.eE+]+)$/
    )
    if (!match || !Number.isFinite(Number(match[3]))) return null
    conditions.push({
      var: match[1] as TierCondition['var'],
      op: match[2] as TierCondition['op'],
      value: Number(match[3]),
    })
  }
  return conditions.length > 0 ? conditions : null
}

function parseTierLeaf(
  expression: string,
  globalImageCount: boolean
): ParsedTier | null {
  let body = unwrapOuterParens(expression)
  let imageCount = globalImageCount
  const factors = splitTopLevelMultiply(body)
  if (factors.includes('image_count')) {
    if (factors.at(-1) !== 'image_count') return null
    factors.pop()
    body = factors.join(' * ')
    imageCount = true
  }

  const match = body.match(/^tier\("((?:[^"\\]|\\.)*)",\s*([\s\S]+)\)$/)
  if (!match) return null

  let label: string
  try {
    label = JSON.parse(`"${match[1]}"`) as string
  } catch {
    return null
  }
  const prices = parseTierBody(match[2].trim())
  if (!prices) return null
  return { ...prices, label, conditions: [], imageCount }
}

function parseConditionalTierExpression(
  expression: string,
  globalImageCount: boolean,
  parentConditions: string[] = []
): ParsedTier[] | null {
  const body = unwrapOuterParens(expression)
  const conditional = splitTopLevelConditional(body)
  if (conditional) {
    const whenTrue = parseConditionalTierExpression(
      conditional.whenTrue,
      globalImageCount,
      combineTierConditions(parentConditions, conditional.condition)
    )
    const whenFalse = parseConditionalTierExpression(
      conditional.whenFalse,
      globalImageCount,
      combineTierConditions(parentConditions, `!(${conditional.condition})`)
    )
    return whenTrue && whenFalse ? [...whenTrue, ...whenFalse] : null
  }

  const tier = parseTierLeaf(body, globalImageCount)
  if (!tier) return null
  if (parentConditions.length > 0) {
    const conditionExpression = parentConditions.join(' && ')
    const conditions = parseSimpleTierConditions(conditionExpression)
    if (conditions) tier.conditions = conditions
    else tier.conditionExpression = conditionExpression
    tier.timeSchedule = parseTierTimeSchedule(conditionExpression) ?? undefined
  }
  return [tier]
}

export function parseTiersFromExpr(exprStr: string): ParsedTier[] {
  if (!exprStr) return []
  try {
    const split = splitBillingExprAndRequestRules(exprStr)
    const versioned = stripExprVersion(split.billingExpr)
    if (versioned.version !== 1) return []
    let body = unwrapOuterParens(versioned.body)
    let globalImageCount = false
    const imageFactor = body.match(/^([\s\S]+)\s*\*\s*image_count$/)
    if (imageFactor && hasFullOuterParens(imageFactor[1].trim())) {
      body = unwrapOuterParens(imageFactor[1])
      globalImageCount = true
    }
    const condGroup =
      `((?:(?:p|c|len)\\s*(?:<=|<|>=|>)\\s*[\\d.eE+]+)` +
      `(?:\\s*&&\\s*(?:p|c|len)\\s*(?:<=|<|>=|>)\\s*[\\d.eE+]+)*)`
    const tierRe = new RegExp(
      `(?:${condGroup}\\s*\\?\\s*)?tier\\("([^"]*)",\\s*(fixed\\(\\s*[^()]+\\s*\\)|[^()]+)\\)(\\s*\\*\\s*image_count)?`,
      'g'
    )
    const tiers: ParsedTier[] = []
    for (const match of body.matchAll(tierRe)) {
      const prices = parseTierBody(match[3])
      if (!prices) return []
      const conditions: TierCondition[] = []
      for (const cp of (match[1] || '').split(/\s*&&\s*/).filter(Boolean)) {
        const cm = cp.trim().match(/^(p|c|len)\s*(<=|<|>=|>)\s*([\d.eE+]+)$/)
        if (!cm || !Number.isFinite(Number(cm[3]))) return []
        conditions.push({
          var: cm[1] as TierCondition['var'],
          op: cm[2] as TierCondition['op'],
          value: Number(cm[3]),
        })
      }
      tiers.push({
        ...prices,
        billingUnit: prices.billingUnit,
        label: match[2],
        conditions,
        imageCount: globalImageCount || Boolean(match[4]),
      })
    }
    // Only a chain of supported conditional leaves is structured pricing.
    // Unknown arithmetic/functions must keep the raw-expression fallback.
    const skeleton = body.replaceAll(tierRe, (_full, cond) =>
      cond ? '?T' : 'T'
    )
    const supportedShape = /^(?:\?T\s*:\s*)*(?:T|p\s*\*\s*0\s*\+\s*c\s*\*\s*0)$/
    if (tiers.length > 0 && supportedShape.test(skeleton.trim())) return tiers
    return parseConditionalTierExpression(body, globalImageCount) ?? []
  } catch {
    return []
  }
}

export function normalizeTierLabel(label: string | undefined): string {
  if (!label) return ''
  return label
    .replaceAll(/<[=＝]?|≤|＜[=＝]?/g, '<')
    .replaceAll(/>[=＝]?|≥|＞[=＝]?/g, '>')
    .replaceAll(/\s+/g, '')
    .toLowerCase()
}

// ---------------------------------------------------------------------------
// Request rule parser
// ---------------------------------------------------------------------------

function splitTopLevelMultiply(expr: string): string[] {
  const parts: string[] = []
  let start = 0
  let depth = 0
  for (let index = 0; index < expr.length; index += 1) {
    const char = expr[index]
    if (char === '(') depth += 1
    if (char === ')') depth -= 1
    if (depth === 0 && expr.slice(index, index + 3) === ' * ') {
      parts.push(expr.slice(start, index).trim())
      start = index + 3
      index += 2
    }
  }
  parts.push(expr.slice(start).trim())
  return parts.filter(Boolean)
}

function splitTopLevelAnd(expr: string): string[] {
  const parts: string[] = []
  let start = 0
  let depth = 0
  for (let i = 0; i < expr.length; i += 1) {
    const c = expr[i]
    if (c === '(') depth += 1
    if (c === ')') depth -= 1
    if (depth === 0 && expr.slice(i, i + 4) === ' && ') {
      parts.push(expr.slice(start, i).trim())
      start = i + 4
      i += 3
    }
  }
  parts.push(expr.slice(start).trim())
  return parts.filter(Boolean)
}

function parseExprLiteral(raw: string): string | null {
  const text = raw.trim()
  if (text === 'true' || text === 'false') return text
  if (NUMERIC_LITERAL_REGEX.test(text)) return text
  try {
    return JSON.parse(text) as string
  } catch {
    return null
  }
}

function tryParseTimeCondition(expr: string): RequestCondition | null {
  let m = expr.match(
    /^(hour|minute|weekday|month|day)\("([^"]+)"\) >= ([\d.eE+-]+) \|\| \1\("\2"\) < ([\d.eE+-]+)$/
  )
  if (m) {
    return {
      source: 'time',
      timeFunc: m[1] as TimeFunc,
      timezone: m[2],
      mode: MATCH_RANGE,
      value: '',
      rangeStart: m[3],
      rangeEnd: m[4],
    }
  }
  m = expr.match(
    /^\((hour|minute|weekday|month|day)\("([^"]+)"\) >= ([\d.eE+-]+) \|\| \1\("\2"\) < ([\d.eE+-]+)\)$/
  )
  if (m) {
    return {
      source: 'time',
      timeFunc: m[1] as TimeFunc,
      timezone: m[2],
      mode: MATCH_RANGE,
      value: '',
      rangeStart: m[3],
      rangeEnd: m[4],
    }
  }
  m = expr.match(
    /^(hour|minute|weekday|month|day)\("([^"]+)"\) (==|>=|<) ([\d.eE+-]+)$/
  )
  if (m) {
    const opMap: Record<string, string> = {
      '==': MATCH_EQ,
      '>=': MATCH_GTE,
      '<': MATCH_LT,
    }
    return {
      source: 'time',
      timeFunc: m[1] as TimeFunc,
      timezone: m[2],
      mode: opMap[m[3]] || MATCH_EQ,
      value: m[4],
      rangeStart: '',
      rangeEnd: '',
    }
  }
  return null
}

function tryParseRequestCondition(expr: string): RequestCondition | null {
  const tc = tryParseTimeCondition(expr)
  if (tc) return tc

  let m = expr.match(/^header\("([^"]+)"\) != ""$/)
  if (m) return { source: 'header', path: m[1], mode: MATCH_EXISTS, value: '' }

  m = expr.match(/^param\("([^"]+)"\) != nil$/)
  if (m) return { source: 'param', path: m[1], mode: MATCH_EXISTS, value: '' }

  m = expr.match(/^has\(header\("([^"]+)"\), ((?:"(?:[^"\\]|\\.)*"))\)$/)
  if (m) {
    return {
      source: 'header',
      path: m[1],
      mode: MATCH_CONTAINS,
      value: JSON.parse(m[2]) as string,
    }
  }

  m = expr.match(
    /^param\("([^"]+)"\) != nil && has\(param\("([^"]+)"\), ((?:"(?:[^"\\]|\\.)*"))\)$/
  )
  if (m && m[1] === m[2]) {
    return {
      source: 'param',
      path: m[1],
      mode: MATCH_CONTAINS,
      value: JSON.parse(m[3]) as string,
    }
  }

  m = expr.match(
    /^param\("([^"]+)"\) != nil && param\("([^"]+)"\) (>|>=|<|<=) ([\d.eE+-]+)$/
  )
  if (m && m[1] === m[2]) {
    const opMap: Record<string, string> = {
      '>': MATCH_GT,
      '>=': MATCH_GTE,
      '<': MATCH_LT,
      '<=': MATCH_LTE,
    }
    return { source: 'param', path: m[1], mode: opMap[m[3]], value: m[4] }
  }

  m = expr.match(/^(param|header)\("([^"]+)"\) == (.+)$/)
  if (m) {
    const parsedValue = parseExprLiteral(m[3])
    if (parsedValue === null) return null
    return {
      source: m[1] as 'param' | 'header',
      path: m[2],
      mode: MATCH_EQ,
      value: String(parsedValue),
    }
  }

  return null
}

function tryParseRuleGroupFactor(part: string): RequestRuleGroup | null {
  const m = part.match(/^\((.+) \? ([\d.eE+-]+) : 1\)$/s)
  if (!m) return null

  const conditionStr = m[1]
  const multiplier = m[2]
  if (!Number.isFinite(Number(multiplier)) || Number(multiplier) < 0) {
    return null
  }

  const andParts = splitTopLevelAnd(conditionStr)
  const conditions: RequestCondition[] = []
  for (const ap of andParts) {
    const cond = tryParseRequestCondition(ap.trim())
    if (!cond) return null
    conditions.push(cond)
  }
  if (conditions.length === 0) return null
  return { conditions, multiplier }
}

export function tryParseRequestRuleExpr(
  expr: string
): RequestRuleGroup[] | null {
  const trimmed = (expr || '').trim()
  if (!trimmed) return []

  const parts = splitTopLevelMultiply(trimmed)
  const groups: RequestRuleGroup[] = []
  for (const part of parts) {
    const group = tryParseRuleGroupFactor(part)
    if (!group) return null
    groups.push(group)
  }
  return groups
}

// ---------------------------------------------------------------------------
// Combine / split billing expr and request rules
// ---------------------------------------------------------------------------

function hasFullOuterParens(expr: string): boolean {
  if (!expr.startsWith('(') || !expr.endsWith(')')) return false
  let depth = 0
  for (let i = 0; i < expr.length; i += 1) {
    if (expr[i] === '(') depth += 1
    if (expr[i] === ')') depth -= 1
    if (depth === 0 && i < expr.length - 1) return false
  }
  return depth === 0
}

function unwrapOuterParens(expr: string): string {
  let current = (expr || '').trim()
  while (hasFullOuterParens(current)) {
    current = current.slice(1, -1).trim()
  }
  return current
}

export function splitBillingExprAndRequestRules(expr: string): {
  billingExpr: string
  requestRuleExpr: string
} {
  const trimmed = (expr || '').trim()
  if (!trimmed) return { billingExpr: '', requestRuleExpr: '' }

  const parts = splitTopLevelMultiply(trimmed)
  if (parts.length <= 1) return { billingExpr: trimmed, requestRuleExpr: '' }

  const ruleParts: string[] = []
  const baseParts: string[] = []

  parts.forEach((part) => {
    const parsed = tryParseRequestRuleExpr(part)
    if (parsed && parsed.length > 0) {
      ruleParts.push(part)
    } else {
      baseParts.push(part)
    }
  })

  const pricingParts = baseParts.filter((part) => part !== 'image_count')
  if (ruleParts.length === 0 || pricingParts.length !== 1) {
    return { billingExpr: trimmed, requestRuleExpr: '' }
  }

  return {
    billingExpr: unwrapOuterParens(baseParts.join(' * ')),
    requestRuleExpr: ruleParts.join(' * '),
  }
}

export function combineBillingExpr(
  baseExpr: string,
  requestRuleExpr: string
): string {
  const base = (baseExpr || '').trim()
  const rules = (requestRuleExpr || '').trim()
  if (!base) return ''
  if (!rules) return base
  return `(${base}) * ${rules}`
}

// ---------------------------------------------------------------------------
// Editor: empty constructors
// ---------------------------------------------------------------------------

export function createEmptyCondition(): ParamHeaderCondition {
  return { source: 'param', path: '', mode: MATCH_EQ, value: '' }
}

export function createEmptyTimeCondition(): TimeCondition {
  return {
    source: 'time',
    timeFunc: 'hour',
    timezone: 'Asia/Shanghai',
    mode: MATCH_GTE,
    value: '',
    rangeStart: '',
    rangeEnd: '',
  }
}

export function createEmptyRuleGroup(): RequestRuleGroup {
  return { conditions: [createEmptyCondition()], multiplier: '' }
}

export function createEmptyTimeRuleGroup(): RequestRuleGroup {
  return { conditions: [createEmptyTimeCondition()], multiplier: '' }
}

// ---------------------------------------------------------------------------
// Editor: match option helpers
// ---------------------------------------------------------------------------

export type MatchOption = { value: string; labelKey: string }

export function getRequestRuleMatchOptions(source: string): MatchOption[] {
  if (source === SOURCE_TIME) {
    return [
      { value: MATCH_EQ, labelKey: 'Equals' },
      { value: MATCH_GTE, labelKey: 'Greater than or equal' },
      { value: MATCH_LT, labelKey: 'Less than' },
      { value: MATCH_RANGE, labelKey: 'Overnight range' },
    ]
  }
  const base: MatchOption[] = [
    { value: MATCH_EQ, labelKey: 'Equals' },
    { value: MATCH_CONTAINS, labelKey: 'Contains' },
    { value: MATCH_EXISTS, labelKey: 'Exists' },
  ]
  if (source === SOURCE_HEADER) return base
  return [
    ...base,
    { value: MATCH_GT, labelKey: 'Greater than' },
    { value: MATCH_GTE, labelKey: 'Greater than or equal' },
    { value: MATCH_LT, labelKey: 'Less than' },
    { value: MATCH_LTE, labelKey: 'Less than or equal' },
  ]
}

// ---------------------------------------------------------------------------
// Editor: normalize a single condition
// ---------------------------------------------------------------------------

function isTimeFunc(value: unknown): value is TimeFunc {
  return typeof value === 'string' && TIME_FUNCS.includes(value as TimeFunc)
}

export function normalizeCondition(
  cond: Partial<RequestCondition> | null | undefined
): RequestCondition {
  let source: 'param' | 'header' | 'time' = 'param'
  if (cond?.source === 'time') source = 'time'
  else if (cond?.source === 'header') source = 'header'

  if (source === 'time') {
    const timeCond = cond as Partial<TimeCondition> | null | undefined
    const timeFunc: TimeFunc = isTimeFunc(timeCond?.timeFunc)
      ? timeCond.timeFunc
      : 'hour'
    const options = getRequestRuleMatchOptions(SOURCE_TIME)
    const mode = options.some((item) => item.value === timeCond?.mode)
      ? (timeCond?.mode as string)
      : MATCH_GTE
    return {
      source: 'time',
      timeFunc,
      timezone: timeCond?.timezone || 'Asia/Shanghai',
      mode,
      value: timeCond?.value == null ? '' : String(timeCond.value),
      rangeStart:
        timeCond?.rangeStart == null ? '' : String(timeCond.rangeStart),
      rangeEnd: timeCond?.rangeEnd == null ? '' : String(timeCond.rangeEnd),
    }
  }

  const phCond = cond as Partial<ParamHeaderCondition> | null | undefined
  const options = getRequestRuleMatchOptions(source)
  const mode = options.some((item) => item.value === phCond?.mode)
    ? (phCond?.mode as string)
    : MATCH_EQ
  return {
    source,
    path: phCond?.path || '',
    mode,
    value: phCond?.value == null ? '' : String(phCond.value),
  }
}

// ---------------------------------------------------------------------------
// Editor: build expression strings
// ---------------------------------------------------------------------------

function buildExprLiteral(mode: string, value: string): string {
  const text = String(value || '').trim()
  if (mode === MATCH_CONTAINS) return JSON.stringify(text)
  if (text === 'true' || text === 'false') return text
  if (NUMERIC_LITERAL_REGEX.test(text)) return text
  return JSON.stringify(text)
}

function buildTimeConditionExpr(cond: TimeCondition): string {
  const normalized = normalizeCondition(cond) as TimeCondition
  const { timeFunc, timezone, mode } = normalized
  const tz = JSON.stringify(timezone)
  const fn = `${timeFunc}(${tz})`

  if (mode === MATCH_RANGE) {
    const s = normalized.rangeStart.trim()
    const e = normalized.rangeEnd.trim()
    if (!NUMERIC_LITERAL_REGEX.test(s) || !NUMERIC_LITERAL_REGEX.test(e)) {
      return ''
    }
    return `${fn} >= ${s} || ${fn} < ${e}`
  }
  const v = normalized.value.trim()
  if (!NUMERIC_LITERAL_REGEX.test(v)) return ''
  const opMap: Record<string, string> = {
    [MATCH_EQ]: '==',
    [MATCH_GTE]: '>=',
    [MATCH_LT]: '<',
  }
  return `${fn} ${opMap[mode] || '=='} ${v}`
}

function buildRequestConditionExpr(cond: RequestCondition): string {
  if (cond.source === 'time') return buildTimeConditionExpr(cond)
  const normalized = normalizeCondition(cond) as ParamHeaderCondition
  const path = normalized.path.trim()
  if (!path) return ''

  const sourceExpr =
    normalized.source === 'header'
      ? `header(${JSON.stringify(path)})`
      : `param(${JSON.stringify(path)})`

  switch (normalized.mode) {
    case MATCH_EXISTS:
      return normalized.source === 'header'
        ? `${sourceExpr} != ""`
        : `${sourceExpr} != nil`
    case MATCH_CONTAINS:
      return normalized.source === 'header'
        ? `has(${sourceExpr}, ${buildExprLiteral(normalized.mode, normalized.value)})`
        : `${sourceExpr} != nil && has(${sourceExpr}, ${buildExprLiteral(normalized.mode, normalized.value)})`
    case MATCH_GT:
    case MATCH_GTE:
    case MATCH_LT:
    case MATCH_LTE: {
      const opMap: Record<string, string> = {
        [MATCH_GT]: '>',
        [MATCH_GTE]: '>=',
        [MATCH_LT]: '<',
        [MATCH_LTE]: '<=',
      }
      const numText = String(normalized.value).trim()
      if (!NUMERIC_LITERAL_REGEX.test(numText)) return ''
      return `${sourceExpr} != nil && ${sourceExpr} ${opMap[normalized.mode]} ${numText}`
    }
    case MATCH_EQ:
    default:
      return `${sourceExpr} == ${buildExprLiteral(normalized.mode, normalized.value)}`
  }
}

function buildRuleGroupFactor(group: RequestRuleGroup): string {
  const multiplier = (group.multiplier || '').trim()
  if (!NUMERIC_LITERAL_REGEX.test(multiplier)) return ''
  const condExprs = (group.conditions || [])
    .map(buildRequestConditionExpr)
    .filter(Boolean)
  if (condExprs.length === 0) return ''

  const combined =
    condExprs.length === 1
      ? condExprs[0]
      : condExprs.map((e) => (e.includes(' || ') ? `(${e})` : e)).join(' && ')
  return `(${combined} ? ${multiplier} : 1)`
}

export function buildRequestRuleExpr(groups: RequestRuleGroup[]): string {
  return (groups || []).map(buildRuleGroupFactor).filter(Boolean).join(' * ')
}
