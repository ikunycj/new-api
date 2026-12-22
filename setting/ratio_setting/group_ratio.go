package ratio_setting

import (
	"errors"
	"maps"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/config"
)

var defaultGroupRatio = map[string]float64{
	"default": 1,
	"vip":     1,
	"svip":    1,
}

const (
	PricingGroupTypeNormal       = "normal"
	PricingGroupTypeSubscription = "subscription"
	PricingGroupRetryModeFixed   = "fixed"
	// PricingGroupRetryModeActiveChannels is the legacy persisted value. It is
	// accepted and normalized to follow_channels when configurations load.
	PricingGroupRetryModeActiveChannels = "active_channels"
	PricingGroupRetryModeFollowChannels = "follow_channels"
	MaxPricingGroupRetryTimes           = 100
	// The values below are the initial strategy IDs. They are not an enum:
	// administrators may create arbitrary strategy IDs and names.
	PricingGroupRoutingStrategyPriceFirst = "price_first"
	PricingGroupRoutingStrategyBalanced   = "balanced"
	PricingGroupRoutingStrategyStable     = "stable"
	// MaxPricingGroupRemarkLength bounds administrator-provided text returned
	// to users when they select a group for an API key.
	MaxPricingGroupRemarkLength = 255
	// MaxPricingGroupDisplayNameLength bounds the optional administrator-facing
	// label. The persisted group key remains the stable internal identity.
	MaxPricingGroupDisplayNameLength = 255
)

type PricingGroupRetryPolicy struct {
	Mode       string `json:"mode"`
	RetryTimes int    `json:"retry_times"`
}

// PricingGroupRoutingStrategy is an independent strategy definition. Strategy
// contains the stable catalog ID for runtime use and is intentionally omitted
// from JSON; the ID is the key in PricingGroupRoutingConfiguration.Strategies.
// Weights are relative values and are stored as entered.
type PricingGroupRoutingStrategy struct {
	Strategy                string   `json:"-"`
	Name                    string   `json:"name"`
	MinPriceMultiplier      *float64 `json:"min_price_multiplier,omitempty"`
	MaxPriceMultiplier      *float64 `json:"max_price_multiplier,omitempty"`
	MinDailyCacheHitRate    *float64 `json:"min_daily_cache_hit_rate,omitempty"` // Percent, 0 to 100.
	MaxRecentTestTTFTMs     *float64 `json:"max_recent_test_ttft_ms,omitempty"`
	PriceWeight             float64  `json:"price_weight"`
	AvailabilityWeight      float64  `json:"availability_weight"`
	LoadWeight              float64  `json:"load_weight"`
	TTFTWeight              float64  `json:"ttft_weight"`
	RecentTestTTFTWeight    float64  `json:"recent_test_ttft_weight"`
	IQTestConfidenceWeight  float64  `json:"iq_test_confidence_weight"`
	DailyCacheHitRateWeight float64  `json:"daily_cache_hit_rate_weight"`
}

func (s PricingGroupRoutingStrategy) HasChannelLimits() bool {
	return s.MinPriceMultiplier != nil || s.MaxPriceMultiplier != nil ||
		s.MinDailyCacheHitRate != nil || s.MaxRecentTestTTFTMs != nil
}

func (s PricingGroupRoutingStrategy) UsesDailyCacheHitRate() bool {
	return s.DailyCacheHitRateWeight > 0 || s.MinDailyCacheHitRate != nil
}

func (s PricingGroupRoutingStrategy) AllowsPriceMultiplier(price float64, perRequest bool) bool {
	return (s.MinPriceMultiplier == nil || price >= *s.MinPriceMultiplier) &&
		(perRequest || s.MaxPriceMultiplier == nil || price <= *s.MaxPriceMultiplier)
}

func (s PricingGroupRoutingStrategy) clone() PricingGroupRoutingStrategy {
	if s.MinPriceMultiplier != nil {
		s.MinPriceMultiplier = common.GetPointer(*s.MinPriceMultiplier)
	}
	if s.MaxPriceMultiplier != nil {
		s.MaxPriceMultiplier = common.GetPointer(*s.MaxPriceMultiplier)
	}
	if s.MinDailyCacheHitRate != nil {
		s.MinDailyCacheHitRate = common.GetPointer(*s.MinDailyCacheHitRate)
	}
	if s.MaxRecentTestTTFTMs != nil {
		s.MaxRecentTestTTFTMs = common.GetPointer(*s.MaxRecentTestTTFTMs)
	}
	return s
}

// WithNormalizedWeights returns a copy on the 100-point scale used for routing scores.
func (s PricingGroupRoutingStrategy) WithNormalizedWeights() (PricingGroupRoutingStrategy, error) {
	weights := [...]*float64{
		&s.PriceWeight, &s.AvailabilityWeight, &s.LoadWeight, &s.TTFTWeight,
		&s.RecentTestTTFTWeight, &s.IQTestConfidenceWeight, &s.DailyCacheHitRateWeight,
	}
	var largest float64
	for _, w := range weights {
		if *w < 0 || math.IsNaN(*w) || math.IsInf(*w, 0) {
			return PricingGroupRoutingStrategy{}, errors.New("策略 " + s.Strategy + " 的调度权重必须是有限的非负数")
		}
		largest = max(largest, *w)
	}
	if largest == 0 {
		return PricingGroupRoutingStrategy{}, errors.New("策略 " + s.Strategy + " 至少需要一项大于 0 的调度权重")
	}
	// Scale first: individually finite weights can overflow when added directly.
	var total float64
	for _, w := range weights {
		*w /= largest
		total += *w
	}
	for _, w := range weights {
		*w = *w / total * 100
	}
	return s, nil
}

// PricingGroupRoutingConfiguration stores the strategy catalog separately
// from per-group references. A strategy can therefore be reused by many
// pricing groups and can exist without being assigned to a group.
type PricingGroupRoutingConfiguration struct {
	Strategies    map[string]PricingGroupRoutingStrategy `json:"strategies"`
	GroupBindings map[string]string                      `json:"group_bindings"`
}

func DefaultPricingGroupRoutingStrategy() PricingGroupRoutingStrategy {
	return PricingGroupRoutingStrategy{
		Strategy:               PricingGroupRoutingStrategyBalanced,
		PriceWeight:            40,
		AvailabilityWeight:     40,
		LoadWeight:             20,
		TTFTWeight:             0,
		RecentTestTTFTWeight:   0,
		IQTestConfidenceWeight: 0,
	}
}

func PricingGroupRoutingStrategyPreset(strategy string) PricingGroupRoutingStrategy {
	result := DefaultPricingGroupRoutingStrategy()
	switch strings.TrimSpace(strategy) {
	case PricingGroupRoutingStrategyPriceFirst:
		result.Strategy = PricingGroupRoutingStrategyPriceFirst
		result.PriceWeight, result.AvailabilityWeight, result.LoadWeight, result.TTFTWeight, result.RecentTestTTFTWeight, result.IQTestConfidenceWeight = 65, 20, 15, 0, 0, 0
	case PricingGroupRoutingStrategyStable:
		result.Strategy = PricingGroupRoutingStrategyStable
		result.PriceWeight, result.AvailabilityWeight, result.LoadWeight, result.TTFTWeight, result.RecentTestTTFTWeight, result.IQTestConfidenceWeight = 20, 60, 20, 0, 0, 0
	}
	return result
}

// DefaultPricingGroupRoutingStrategies returns the initial catalog. These are
// ordinary CRUD records; the IDs are merely stable defaults and are not
// restricted during validation.
func DefaultPricingGroupRoutingStrategies() map[string]PricingGroupRoutingStrategy {
	result := make(map[string]PricingGroupRoutingStrategy, 3)
	for _, id := range []string{
		PricingGroupRoutingStrategyPriceFirst,
		PricingGroupRoutingStrategyBalanced,
		PricingGroupRoutingStrategyStable,
	} {
		strategy := PricingGroupRoutingStrategyPreset(id)
		switch id {
		case PricingGroupRoutingStrategyPriceFirst:
			strategy.Name = "价格优先"
		case PricingGroupRoutingStrategyBalanced:
			strategy.Name = "均衡"
		case PricingGroupRoutingStrategyStable:
			strategy.Name = "稳定"
		}
		result[id] = strategy
	}
	return result
}

type PricingGroupTag struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type PricingGroupIQTestDefault struct {
	ShowDefaultIQTest bool   `json:"show_default_iq_test" gorm:"not null;default:false"`
	DefaultIQTestID   *int64 `json:"default_iq_test_id"`
}

type PricingGroupConfiguration struct {
	GroupIDs                map[string]int
	GroupTypes              map[string]string
	GroupLogoTypes          map[string]int
	GroupIQTestDefaults     map[string]PricingGroupIQTestDefault
	GroupRatios             map[string]float64
	GroupEnabled            map[string]bool
	GroupDisplayNames       map[string]string
	GroupRemarks            map[string]string
	Tags                    []PricingGroupTag
	GroupTags               map[string][]PricingGroupTag
	GroupOrder              []string
	RetryPolicies           map[string]PricingGroupRetryPolicy
	RoutingStrategies       map[string]PricingGroupRoutingStrategy
	RoutingStrategyBindings map[string]string
	GroupModelAllowlist     map[string][]string
}

type pricingGroupSnapshot struct {
	groupIDs                map[string]int
	groupTypes              map[string]string
	groupLogoTypes          map[string]int
	groupRatios             map[string]float64
	groupEnabled            map[string]bool
	groupRemarks            map[string]string
	groupTags               map[string][]PricingGroupTag
	groupOrder              []string
	retryPolicies           map[string]PricingGroupRetryPolicy
	routingStrategies       map[string]PricingGroupRoutingStrategy
	routingStrategyBindings map[string]string
	groupModelAllowlist     map[string][]string
}

var pricingGroupSnapshotValue atomic.Pointer[pricingGroupSnapshot]
var pricingGroupSnapshotUpdateMutex sync.Mutex
var pricingGroupDisplayNamesValue atomic.Value

type groupRatioConfigValue struct{}
type pricingGroupRemarkConfigValue struct{}
type pricingGroupRetryPolicyConfigValue struct{}
type pricingGroupRoutingStrategyConfigValue struct{}

type GroupRatioSetting struct {
	GroupRatio                  *groupRatioConfigValue                  `json:"group_ratio"`
	PricingGroupRemark          *pricingGroupRemarkConfigValue          `json:"pricing_group_remark"`
	PricingGroupRetryPolicy     *pricingGroupRetryPolicyConfigValue     `json:"pricing_group_retry_policy"`
	PricingGroupRoutingStrategy *pricingGroupRoutingStrategyConfigValue `json:"pricing_group_routing_strategy"`
}

var groupRatioSetting GroupRatioSetting

func init() {
	pricingGroupDisplayNamesValue.Store(map[string]string{})
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		nil, nil, nil,
		defaultGroupRatio,
		defaultPricingGroupEnabled(defaultGroupRatio),
		map[string]string{},
		[]string{"default", "vip", "svip"},
		nil,
		defaultPricingGroupRoutingStrategies(),
		map[string]string{
			"default": PricingGroupRoutingStrategyBalanced,
			"vip":     PricingGroupRoutingStrategyBalanced,
			"svip":    PricingGroupRoutingStrategyBalanced,
		},
		nil,
		nil,
	))
	groupRatioSetting = GroupRatioSetting{
		GroupRatio:                  &groupRatioConfigValue{},
		PricingGroupRemark:          &pricingGroupRemarkConfigValue{},
		PricingGroupRetryPolicy:     &pricingGroupRetryPolicyConfigValue{},
		PricingGroupRoutingStrategy: &pricingGroupRoutingStrategyConfigValue{},
	}

	config.GlobalConfig.Register("group_ratio_setting", &groupRatioSetting)
}

func newPricingGroupSnapshot(
	ids map[string]int,
	types map[string]string,
	logoTypes map[string]int,
	ratios map[string]float64,
	enabled map[string]bool,
	remarks map[string]string,
	order []string,
	retryPolicies map[string]PricingGroupRetryPolicy,
	routingStrategies map[string]PricingGroupRoutingStrategy,
	routingStrategyBindings map[string]string,
	modelAllowlist map[string][]string,
	tags map[string][]PricingGroupTag,
) *pricingGroupSnapshot {
	ratioCopy := make(map[string]float64, len(ratios))
	groupIDs := make(map[string]int, len(ids))
	groupTypes := make(map[string]string, len(ratios))
	groupLogoTypes := make(map[string]int, len(ratios))
	groupTags := make(map[string][]PricingGroupTag, len(tags))
	for group, ratio := range ratios {
		if id := ids[group]; id > 0 {
			groupIDs[group] = id
		}
		groupTypes[group] = types[group]
		if groupTypes[group] == "" {
			groupTypes[group] = PricingGroupTypeNormal
		}
		groupLogoTypes[group] = logoTypes[group]
		if groupLogoTypes[group] == 0 {
			groupLogoTypes[group] = constant.ChannelTypeAdvancedCustom
		}
		ratioCopy[group] = ratio
		if len(tags[group]) > 0 {
			groupTags[group] = append([]PricingGroupTag(nil), tags[group]...)
		}
	}
	enabledCopy := make(map[string]bool, len(enabled))
	for group, groupEnabled := range enabled {
		enabledCopy[group] = groupEnabled
	}
	remarksCopy := make(map[string]string, len(remarks))
	for group, remark := range remarks {
		if _, exists := ratioCopy[group]; !exists {
			continue
		}
		remarksCopy[group] = strings.TrimSpace(remark)
	}
	policyCopy := make(map[string]PricingGroupRetryPolicy, len(retryPolicies))
	for group, policy := range retryPolicies {
		policyCopy[group] = policy
	}
	strategyCopy := make(map[string]PricingGroupRoutingStrategy, len(routingStrategies))
	for group, strategy := range routingStrategies {
		// The map key is the only persisted identity. Ignore any stale value
		// supplied in the in-memory struct and keep runtime IDs coherent.
		strategy.Strategy = group
		strategyCopy[group] = strategy.clone()
	}
	bindingCopy := make(map[string]string)
	for group, strategyID := range routingStrategyBindings {
		bindingCopy[group] = strategyID
	}
	modelAllowlistCopy := make(map[string][]string, len(modelAllowlist))
	for group, models := range modelAllowlist {
		if _, exists := ratioCopy[group]; exists {
			modelAllowlistCopy[group] = append([]string(nil), models...)
			sort.Strings(modelAllowlistCopy[group])
		}
	}

	configuredOrder := append([]string(nil), order...)
	ordered := make([]string, 0, len(ratioCopy))
	seen := make(map[string]struct{}, len(ratioCopy))
	for _, group := range configuredOrder {
		if _, exists := ratioCopy[group]; !exists {
			continue
		}
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		ordered = append(ordered, group)
	}
	remaining := make([]string, 0, len(ratioCopy)-len(ordered))
	for group := range ratioCopy {
		if _, exists := seen[group]; !exists {
			remaining = append(remaining, group)
		}
	}
	sort.Strings(remaining)
	ordered = append(ordered, remaining...)

	return &pricingGroupSnapshot{
		groupIDs:                groupIDs,
		groupTypes:              groupTypes,
		groupLogoTypes:          groupLogoTypes,
		groupRatios:             ratioCopy,
		groupEnabled:            enabledCopy,
		groupRemarks:            remarksCopy,
		groupTags:               groupTags,
		groupOrder:              ordered,
		retryPolicies:           policyCopy,
		routingStrategies:       strategyCopy,
		routingStrategyBindings: bindingCopy,
		groupModelAllowlist:     modelAllowlistCopy,
	}
}

func currentPricingGroupSnapshot() *pricingGroupSnapshot {
	return pricingGroupSnapshotValue.Load()
}

func (groupRatioConfigValue) MarshalJSON() ([]byte, error) {
	return common.Marshal(currentPricingGroupSnapshot().groupRatios)
}

func (*groupRatioConfigValue) UnmarshalJSON(data []byte) error {
	return UpdateGroupRatioByJSONString(string(data))
}

func (pricingGroupRemarkConfigValue) MarshalJSON() ([]byte, error) {
	return common.Marshal(currentPricingGroupSnapshot().groupRemarks)
}

func (*pricingGroupRemarkConfigValue) UnmarshalJSON(data []byte) error {
	return UpdatePricingGroupRemarkByJSONString(string(data))
}

func (pricingGroupRetryPolicyConfigValue) MarshalJSON() ([]byte, error) {
	return common.Marshal(currentPricingGroupSnapshot().retryPolicies)
}

func (*pricingGroupRetryPolicyConfigValue) UnmarshalJSON(data []byte) error {
	return UpdatePricingGroupRetryPolicyByJSONString(string(data))
}

func (pricingGroupRoutingStrategyConfigValue) MarshalJSON() ([]byte, error) {
	snapshot := currentPricingGroupSnapshot()
	return common.Marshal(PricingGroupRoutingConfiguration{
		Strategies:    snapshot.routingStrategies,
		GroupBindings: snapshot.routingStrategyBindings,
	})
}

func (*pricingGroupRoutingStrategyConfigValue) UnmarshalJSON(data []byte) error {
	return UpdatePricingGroupRoutingStrategyByJSONString(string(data))
}

func GetGroupRatioCopy() map[string]float64 {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]float64, len(snapshot.groupRatios))
	for group, ratio := range snapshot.groupRatios {
		result[group] = ratio
	}
	return result
}

func PricingGroupID(name string) int {
	return currentPricingGroupSnapshot().groupIDs[name]
}

func IsSubscriptionGroup(name string) bool {
	return currentPricingGroupSnapshot().groupTypes[name] == PricingGroupTypeSubscription
}

func GetPricingGroupTypesCopy() map[string]string {
	return maps.Clone(currentPricingGroupSnapshot().groupTypes)
}

func GetPricingGroupLogoType(name string) int {
	return currentPricingGroupSnapshot().groupLogoTypes[name]
}

func GetPricingGroupLogoTypesCopy() map[string]int {
	return maps.Clone(currentPricingGroupSnapshot().groupLogoTypes)
}

func GetPricingGroupTags(group string) []PricingGroupTag {
	return append([]PricingGroupTag{}, currentPricingGroupSnapshot().groupTags[group]...)
}

func GetPricingGroupIDsCopy() map[string]int {
	return maps.Clone(currentPricingGroupSnapshot().groupIDs)
}

func ContainsGroupRatio(name string) bool {
	_, ok := currentPricingGroupSnapshot().groupRatios[name]
	return ok
}

// GetPricingGroupRemark returns the administrator-provided display text for a
// pricing group. An empty string means that no remark was configured.
func GetPricingGroupRemark(name string) string {
	return currentPricingGroupSnapshot().groupRemarks[strings.TrimSpace(name)]
}

// GetPricingGroupRemarkCopy returns an independent copy of all configured
// pricing-group remarks.
func GetPricingGroupRemarkCopy() map[string]string {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]string, len(snapshot.groupRemarks))
	for group, remark := range snapshot.groupRemarks {
		result[group] = remark
	}
	return result
}

// GetPricingGroupDisplayName returns the configured administrator-facing label
// for a pricing group. An empty result means that the internal key should be
// used as the display value.
func GetPricingGroupDisplayName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	displayNames, _ := pricingGroupDisplayNamesValue.Load().(map[string]string)
	return displayNames[name]
}

// GetPricingGroupDisplayNameOrName resolves the display label while preserving
// the existing group key as the fallback for old configurations.
func GetPricingGroupDisplayNameOrName(name string) string {
	name = strings.TrimSpace(name)
	if displayName := GetPricingGroupDisplayName(name); displayName != "" {
		return displayName
	}
	return name
}

// GetPricingGroupDisplayNameCopy returns an independent copy of all configured
// pricing-group display labels.
func GetPricingGroupDisplayNameCopy() map[string]string {
	displayNames, _ := pricingGroupDisplayNamesValue.Load().(map[string]string)
	result := make(map[string]string, len(displayNames))
	for group, displayName := range displayNames {
		result[group] = displayName
	}
	return result
}

func PricingGroupDisplayName2JSONString() string {
	data, err := common.Marshal(GetPricingGroupDisplayNameCopy())
	if err != nil {
		return "{}"
	}
	return string(data)
}

// UpdatePricingGroupDisplayNameByJSONString validates and applies the optional
// display-name mapping. Empty/whitespace values are omitted so reads naturally
// fall back to the stable internal group key.
func UpdatePricingGroupDisplayNameByJSONString(jsonStr string) error {
	displayNames, err := parsePricingGroupDisplayNames(
		jsonStr,
		currentPricingGroupSnapshot().groupRatios,
	)
	if err != nil {
		return err
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	pricingGroupDisplayNamesValue.Store(displayNames)
	return nil
}

func PricingGroupRemark2JSONString() string {
	data, err := common.Marshal(currentPricingGroupSnapshot().groupRemarks)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func UpdatePricingGroupRemarkByJSONString(jsonStr string) error {
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	remarks, err := parsePricingGroupRemarks(jsonStr, snapshot.groupRatios)
	if err != nil {
		return err
	}
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		snapshot.groupRatios,
		snapshot.groupEnabled,
		remarks,
		snapshot.groupOrder,
		snapshot.retryPolicies,
		snapshot.routingStrategies,
		snapshot.routingStrategyBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	return nil
}

func GetPricingGroupEnabledCopy() map[string]bool {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]bool, len(snapshot.groupEnabled))
	for group, enabled := range snapshot.groupEnabled {
		result[group] = enabled
	}
	return result
}

func IsPricingGroupEnabled(name string) bool {
	return currentPricingGroupSnapshot().groupEnabled[strings.TrimSpace(name)]
}

func PricingGroupEnabled2JSONString() string {
	data, err := common.Marshal(currentPricingGroupSnapshot().groupEnabled)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func UpdatePricingGroupEnabledByJSONString(jsonStr string) error {
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	enabled, err := parsePricingGroupEnabled(jsonStr, snapshot.groupRatios)
	if err != nil {
		return err
	}
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		snapshot.groupRatios,
		enabled,
		snapshot.groupRemarks,
		snapshot.groupOrder,
		snapshot.retryPolicies,
		snapshot.routingStrategies,
		snapshot.routingStrategyBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	return nil
}

func GroupRatio2JSONString() string {
	data, err := common.Marshal(currentPricingGroupSnapshot().groupRatios)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func UpdateGroupRatioByJSONString(jsonStr string) error {
	ratios, err := parseGroupRatios(jsonStr)
	if err != nil {
		return err
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	enabled := make(map[string]bool, len(ratios))
	for group := range ratios {
		groupEnabled, exists := snapshot.groupEnabled[group]
		if !exists {
			groupEnabled = true
		}
		enabled[group] = groupEnabled
	}
	displayNames, err := normalizePricingGroupDisplayNames(
		GetPricingGroupDisplayNameCopy(),
		ratios,
	)
	if err != nil {
		return err
	}
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		ratios,
		enabled,
		snapshot.groupRemarks,
		snapshot.groupOrder,
		snapshot.retryPolicies,
		snapshot.routingStrategies,
		snapshot.routingStrategyBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	pricingGroupDisplayNamesValue.Store(displayNames)
	return nil
}

func GetPricingGroupRetryPolicy(group string) (PricingGroupRetryPolicy, bool) {
	group = strings.TrimSpace(group)
	snapshot := currentPricingGroupSnapshot()
	if policy, exists := snapshot.retryPolicies[group]; exists {
		return policy, true
	}
	if _, exists := snapshot.groupRatios[group]; !exists {
		return PricingGroupRetryPolicy{}, false
	}
	return PricingGroupRetryPolicy{Mode: PricingGroupRetryModeFollowChannels}, true
}

func GetPricingGroupRetryPolicyCopy() map[string]PricingGroupRetryPolicy {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]PricingGroupRetryPolicy, len(snapshot.retryPolicies))
	for group, policy := range snapshot.retryPolicies {
		result[group] = policy
	}
	return result
}

func GetPricingGroupRoutingStrategy(group string) (PricingGroupRoutingStrategy, bool) {
	group = strings.TrimSpace(group)
	snapshot := currentPricingGroupSnapshot()
	if strategyID, bound := snapshot.routingStrategyBindings[group]; bound {
		if strategy, exists := snapshot.routingStrategies[strategyID]; exists {
			if strategy.Strategy == "" {
				strategy.Strategy = strategyID
			}
			// Name is catalog metadata for the admin UI. Runtime scoring only
			// consumes the ID and weights.
			strategy.Name = ""
			return strategy.clone(), true
		}
	}
	if _, exists := snapshot.groupRatios[group]; !exists {
		return PricingGroupRoutingStrategy{}, false
	}
	// A malformed or partially loaded configuration must not take routing
	// down. The persisted configuration validator rejects this state; runtime
	// callers still receive the documented balanced default while it is being
	// repaired.
	return DefaultPricingGroupRoutingStrategy(), true
}

func GetPricingGroupRoutingStrategyCopy() map[string]PricingGroupRoutingStrategy {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]PricingGroupRoutingStrategy, len(snapshot.routingStrategies))
	for strategyID, strategy := range snapshot.routingStrategies {
		if strategy.Strategy == "" {
			strategy.Strategy = strategyID
		}
		result[strategyID] = strategy.clone()
	}
	return result
}

// GetPricingGroupRoutingStrategyBindingsCopy returns the independent
// pricing-group -> strategy ID references.
func GetPricingGroupRoutingStrategyBindingsCopy() map[string]string {
	snapshot := currentPricingGroupSnapshot()
	result := make(map[string]string, len(snapshot.routingStrategyBindings))
	for group, strategyID := range snapshot.routingStrategyBindings {
		result[group] = strategyID
	}
	return result
}

// GetPricingGroupRoutingConfiguration returns a deep copy suitable for an
// admin editor or API response.
func GetPricingGroupRoutingConfiguration() PricingGroupRoutingConfiguration {
	snapshot := currentPricingGroupSnapshot()
	strategies := make(map[string]PricingGroupRoutingStrategy, len(snapshot.routingStrategies))
	for strategyID, strategy := range snapshot.routingStrategies {
		if strategy.Strategy == "" {
			strategy.Strategy = strategyID
		}
		strategies[strategyID] = strategy.clone()
	}
	bindings := make(map[string]string, len(snapshot.routingStrategyBindings))
	for group, strategyID := range snapshot.routingStrategyBindings {
		bindings[group] = strategyID
	}
	return PricingGroupRoutingConfiguration{Strategies: strategies, GroupBindings: bindings}
}

func PricingGroupRoutingStrategy2JSONString() string {
	data, err := common.Marshal(GetPricingGroupRoutingConfiguration())
	if err != nil {
		return `{"strategies":{},"group_bindings":{}}`
	}
	return string(data)
}

func UpdatePricingGroupRoutingStrategyByJSONString(jsonStr string) error {
	configuration, err := ParsePricingGroupRoutingConfiguration(
		jsonStr,
		currentPricingGroupSnapshot().groupRatios,
	)
	if err != nil {
		return err
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		snapshot.groupRatios,
		snapshot.groupEnabled,
		snapshot.groupRemarks,
		snapshot.groupOrder,
		snapshot.retryPolicies,
		configuration.Strategies,
		configuration.GroupBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	return nil
}

func PricingGroupRetryPolicy2JSONString() string {
	data, err := common.Marshal(currentPricingGroupSnapshot().retryPolicies)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func UpdatePricingGroupRetryPolicyByJSONString(jsonStr string) error {
	policies, err := parsePricingGroupRetryPolicies(jsonStr)
	if err != nil {
		return err
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		snapshot.groupRatios,
		snapshot.groupEnabled,
		snapshot.groupRemarks,
		snapshot.groupOrder,
		policies,
		snapshot.routingStrategies,
		snapshot.routingStrategyBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	return nil
}

func ApplyPricingGroupConfiguration(configuration *PricingGroupConfiguration) {
	if configuration == nil {
		return
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		configuration.GroupIDs, configuration.GroupTypes, configuration.GroupLogoTypes,
		configuration.GroupRatios,
		configuration.GroupEnabled,
		configuration.GroupRemarks,
		configuration.GroupOrder,
		configuration.RetryPolicies,
		configuration.RoutingStrategies,
		configuration.RoutingStrategyBindings,
		configuration.GroupModelAllowlist,
		configuration.GroupTags,
	))
	if displayNames, err := normalizePricingGroupDisplayNames(
		configuration.GroupDisplayNames,
		configuration.GroupRatios,
	); err == nil {
		pricingGroupDisplayNamesValue.Store(displayNames)
	}
}

func ParsePricingGroupConfiguration(groupRatioJSON, groupEnabledJSON, groupOrderJSON, retryPolicyJSON, routingStrategyJSON string, optionalJSON ...string) (*PricingGroupConfiguration, error) {
	ratioMap, err := parseGroupRatios(groupRatioJSON)
	if err != nil {
		return nil, err
	}
	enabledMap, err := parsePricingGroupEnabled(groupEnabledJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	order, err := parsePricingGroupOrder(groupOrderJSON)
	if err != nil {
		return nil, err
	}
	if len(order) != len(ratioMap) {
		return nil, errors.New("定价分组顺序必须包含全部定价分组")
	}
	for _, group := range order {
		if _, exists := ratioMap[group]; !exists {
			return nil, errors.New("定价分组顺序包含不存在的分组: " + group)
		}
	}

	retryPolicies, err := parsePricingGroupRetryPolicies(retryPolicyJSON)
	if err != nil {
		return nil, err
	}
	if len(retryPolicies) != len(ratioMap) {
		return nil, errors.New("重试策略必须覆盖全部定价分组")
	}
	for group := range retryPolicies {
		if _, exists := ratioMap[group]; !exists {
			return nil, errors.New("重试策略包含不存在的定价分组: " + group)
		}
	}

	routingConfiguration, err := ParsePricingGroupRoutingConfiguration(routingStrategyJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	remarkJSON, displayNameJSON := pricingGroupOptionalJSON(optionalJSON)
	remarks, err := parsePricingGroupRemarks(remarkJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	displayNames, err := parsePricingGroupDisplayNames(displayNameJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	var modelAllowlist map[string][]string
	if len(optionalJSON) > 2 && optionalJSON[2] != "" {
		modelAllowlist, err = ParsePricingGroupModelAllowlist(optionalJSON[2], ratioMap)
		if err != nil {
			return nil, err
		}
	}

	var groupTypes map[string]string
	if len(optionalJSON) > 3 && optionalJSON[3] != "" {
		if err := common.UnmarshalJsonStr(optionalJSON[3], &groupTypes); err != nil {
			return nil, err
		}
		if groupTypes == nil {
			return nil, errors.New("定价分组类型必须是 JSON 对象")
		}
		if err := validatePricingGroupMapCoverage("定价分组类型", ratioMap, groupTypes); err != nil {
			return nil, err
		}
		for name, groupType := range groupTypes {
			if groupType != PricingGroupTypeNormal && groupType != PricingGroupTypeSubscription {
				return nil, errors.New("分组 " + name + " 的定价分组类型无效")
			}
		}
	}
	var groupLogoTypes map[string]int
	if len(optionalJSON) > 4 {
		if err := common.UnmarshalJsonStr(optionalJSON[4], &groupLogoTypes); err != nil || groupLogoTypes == nil {
			return nil, errors.New("分组图标必须是渠道类型编号组成的 JSON 对象")
		}
		if err := validatePricingGroupMapCoverage("分组图标", ratioMap, groupLogoTypes); err != nil {
			return nil, err
		}
		for name, logoType := range groupLogoTypes {
			if _, ok := constant.ChannelTypeNames[logoType]; !ok || logoType == constant.ChannelTypeUnknown {
				return nil, errors.New("分组 " + name + " 的图标类型无效")
			}
		}
	}
	return &PricingGroupConfiguration{
		GroupLogoTypes:          groupLogoTypes,
		GroupTypes:              groupTypes,
		GroupRatios:             ratioMap,
		GroupEnabled:            enabledMap,
		GroupDisplayNames:       displayNames,
		GroupRemarks:            remarks,
		GroupOrder:              order,
		RetryPolicies:           retryPolicies,
		RoutingStrategies:       routingConfiguration.Strategies,
		RoutingStrategyBindings: routingConfiguration.GroupBindings,
		GroupModelAllowlist:     modelAllowlist,
	}, nil
}

// ParsePersistedPricingGroupConfiguration loads independently stored
// pricing-group options. An absent enabled map initializes every configured
// group to enabled. An absent routing configuration is initialized to the
// built-in catalog; a non-empty value must use the current catalog/bindings
// shape and is never interpreted as the retired per-group strategy map.
func ParsePersistedPricingGroupConfiguration(groupRatioJSON, groupEnabledJSON, groupOrderJSON, retryPolicyJSON, routingStrategyJSON string, optionalJSON ...string) (*PricingGroupConfiguration, error) {
	ratioMap, err := parseGroupRatios(groupRatioJSON)
	if err != nil {
		return nil, err
	}
	var enabledMap map[string]bool
	if strings.TrimSpace(groupEnabledJSON) == "" {
		enabledMap = defaultPricingGroupEnabled(ratioMap)
	} else {
		enabledMap, err = parsePricingGroupEnabled(groupEnabledJSON, ratioMap)
		if err != nil {
			return nil, err
		}
	}
	order, err := parsePricingGroupOrder(groupOrderJSON)
	if err != nil {
		return nil, err
	}
	retryPolicies, err := parsePricingGroupRetryPolicies(retryPolicyJSON)
	if err != nil {
		return nil, err
	}
	if len(retryPolicies) == 0 {
		retryPolicies = defaultPricingGroupRetryPolicies(ratioMap)
	} else if err := validatePricingGroupMapCoverage("重试策略", ratioMap, retryPolicies); err != nil {
		return nil, err
	}

	var routingConfiguration PricingGroupRoutingConfiguration
	trimmedRoutingJSON := strings.TrimSpace(routingStrategyJSON)
	if trimmedRoutingJSON == "" || trimmedRoutingJSON == "{}" || trimmedRoutingJSON == "null" {
		routingConfiguration = defaultPricingGroupRoutingConfiguration(ratioMap)
	} else {
		routingConfiguration, err = ParsePricingGroupRoutingConfiguration(routingStrategyJSON, ratioMap)
	}
	if err != nil {
		return nil, err
	}
	remarkJSON, displayNameJSON := pricingGroupOptionalJSON(optionalJSON)
	remarks, err := parsePricingGroupRemarks(remarkJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	displayNames, err := parsePricingGroupDisplayNames(displayNameJSON, ratioMap)
	if err != nil {
		return nil, err
	}
	modelAllowlist := map[string][]string{}
	if len(optionalJSON) > 2 {
		// The snapshot discards entries for groups removed by an older node.
		modelAllowlist, err = ParsePricingGroupModelAllowlist(optionalJSON[2], nil)
		if err != nil {
			return nil, err
		}
	}

	snapshot := newPricingGroupSnapshot(
		nil, nil, nil,
		ratioMap,
		enabledMap,
		remarks,
		order,
		retryPolicies,
		routingConfiguration.Strategies,
		routingConfiguration.GroupBindings,
		modelAllowlist,
		nil,
	)

	return &PricingGroupConfiguration{
		GroupLogoTypes:          snapshot.groupLogoTypes,
		GroupRatios:             snapshot.groupRatios,
		GroupEnabled:            snapshot.groupEnabled,
		GroupDisplayNames:       displayNames,
		GroupRemarks:            snapshot.groupRemarks,
		GroupOrder:              snapshot.groupOrder,
		RetryPolicies:           snapshot.retryPolicies,
		RoutingStrategies:       snapshot.routingStrategies,
		RoutingStrategyBindings: snapshot.routingStrategyBindings,
		GroupModelAllowlist:     snapshot.groupModelAllowlist,
	}, nil
}

func defaultPricingGroupEnabled(ratios map[string]float64) map[string]bool {
	result := make(map[string]bool, len(ratios))
	for group := range ratios {
		result[group] = true
	}
	return result
}

func parsePricingGroupEnabled(jsonStr string, ratios map[string]float64) (map[string]bool, error) {
	var enabled map[string]bool
	if err := common.UnmarshalJsonStr(jsonStr, &enabled); err != nil {
		return nil, err
	}
	if enabled == nil {
		return nil, errors.New("定价分组启用状态必须是 JSON 对象")
	}
	if err := validatePricingGroupMapCoverage("启用状态", ratios, enabled); err != nil {
		return nil, err
	}
	return enabled, nil
}

func parsePricingGroupRemarks(jsonStr string, ratios map[string]float64) (map[string]string, error) {
	trimmed := strings.TrimSpace(jsonStr)
	if trimmed == "" || trimmed == "null" {
		return map[string]string{}, nil
	}
	var raw map[string]string
	if err := common.UnmarshalJsonStr(jsonStr, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("定价分组备注必须是 JSON 对象")
	}
	remarks := make(map[string]string, len(raw))
	for group, remark := range raw {
		if group == "" || group != strings.TrimSpace(group) {
			return nil, errors.New("定价分组备注包含无效的分组名")
		}
		// Old persisted maps may retain entries for groups that have since
		// been removed. Ignore those entries while loading/updating the
		// canonical snapshot instead of making the whole pricing config fail.
		if ratios != nil {
			if _, exists := ratios[group]; !exists {
				continue
			}
		}
		remark = strings.TrimSpace(remark)
		if utf8.RuneCountInString(remark) > MaxPricingGroupRemarkLength {
			return nil, errors.New("定价分组备注不能超过 255 个字符: " + group)
		}
		remarks[group] = remark
	}
	return remarks, nil
}

func pricingGroupOptionalJSON(optionalJSON []string) (string, string) {
	remarkJSON := "{}"
	displayNameJSON := "{}"
	if len(optionalJSON) > 0 && strings.TrimSpace(optionalJSON[0]) != "" {
		remarkJSON = optionalJSON[0]
	}
	if len(optionalJSON) > 1 && strings.TrimSpace(optionalJSON[1]) != "" {
		displayNameJSON = optionalJSON[1]
	}
	return remarkJSON, displayNameJSON
}

func parsePricingGroupDisplayNames(jsonStr string, ratios map[string]float64) (map[string]string, error) {
	trimmed := strings.TrimSpace(jsonStr)
	if trimmed == "" || trimmed == "null" {
		return map[string]string{}, nil
	}
	var raw map[string]string
	if err := common.UnmarshalJsonStr(jsonStr, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("定价分组显示名称必须是 JSON 对象")
	}
	return normalizePricingGroupDisplayNames(raw, ratios)
}

func normalizePricingGroupDisplayNames(raw map[string]string, ratios map[string]float64) (map[string]string, error) {
	result := make(map[string]string, len(raw))
	for group, displayName := range raw {
		if group == "" || group != strings.TrimSpace(group) {
			return nil, errors.New("定价分组显示名称包含无效的分组名")
		}
		// Stale entries are ignored when a group has been removed, matching the
		// existing remark-map compatibility behavior.
		if ratios != nil {
			if _, exists := ratios[group]; !exists {
				continue
			}
		}
		displayName = strings.TrimSpace(displayName)
		if utf8.RuneCountInString(displayName) > MaxPricingGroupDisplayNameLength {
			return nil, errors.New("定价分组显示名称不能超过 255 个字符: " + group)
		}
		if displayName != "" {
			result[group] = displayName
		}
	}
	return result, nil
}

func defaultPricingGroupRetryPolicies(ratios map[string]float64) map[string]PricingGroupRetryPolicy {
	result := make(map[string]PricingGroupRetryPolicy, len(ratios))
	for group := range ratios {
		result[group] = PricingGroupRetryPolicy{Mode: PricingGroupRetryModeFollowChannels}
	}
	return result
}

func validatePricingGroupMapCoverage[T any](label string, ratios map[string]float64, values map[string]T) error {
	if len(values) != len(ratios) {
		return errors.New(label + "必须覆盖全部定价分组")
	}
	for group := range values {
		if _, exists := ratios[group]; !exists {
			return errors.New(label + "包含不存在的定价分组: " + group)
		}
	}
	return nil
}

func parsePricingGroupRetryPolicies(jsonStr string) (map[string]PricingGroupRetryPolicy, error) {
	var policies map[string]PricingGroupRetryPolicy
	if err := common.UnmarshalJsonStr(jsonStr, &policies); err != nil {
		return nil, err
	}
	if policies == nil {
		return nil, errors.New("定价分组重试策略必须是 JSON 对象")
	}
	for group, policy := range policies {
		if group == "" || group != strings.TrimSpace(group) {
			return nil, errors.New("定价分组重试策略包含无效的分组名")
		}
		switch policy.Mode {
		case PricingGroupRetryModeFixed:
			if policy.RetryTimes < 0 || policy.RetryTimes > MaxPricingGroupRetryTimes {
				return nil, errors.New("分组 " + group + " 的固定重试次数必须在 0 到 100 之间")
			}
		case PricingGroupRetryModeFollowChannels, PricingGroupRetryModeActiveChannels:
			policy.RetryTimes = 0
			policy.Mode = PricingGroupRetryModeFollowChannels
			policies[group] = policy
		default:
			return nil, errors.New("分组 " + group + " 的重试模式无效")
		}
	}
	return policies, nil
}

// ParsePricingGroupRoutingConfiguration validates the independently managed
// strategy catalog and its group references. Passing nil groupRatios validates
// only the catalog shape; otherwise every pricing group must have exactly one
// binding and every binding must reference an existing strategy.
func ParsePricingGroupRoutingConfiguration(
	jsonStr string,
	groupRatios map[string]float64,
) (PricingGroupRoutingConfiguration, error) {
	type rawRoutingStrategy struct {
		MinPriceMultiplier      *float64 `json:"min_price_multiplier"`
		MaxPriceMultiplier      *float64 `json:"max_price_multiplier"`
		MinDailyCacheHitRate    *float64 `json:"min_daily_cache_hit_rate"`
		MaxRecentTestTTFTMs     *float64 `json:"max_recent_test_ttft_ms"`
		Name                    *string  `json:"name"`
		PriceWeight             *float64 `json:"price_weight"`
		AvailabilityWeight      *float64 `json:"availability_weight"`
		LoadWeight              *float64 `json:"load_weight"`
		TTFTWeight              *float64 `json:"ttft_weight"`
		RecentTestTTFTWeight    *float64 `json:"recent_test_ttft_weight"`
		IQTestConfidenceWeight  *float64 `json:"iq_test_confidence_weight"`
		DailyCacheHitRateWeight float64  `json:"daily_cache_hit_rate_weight"`
	}
	type rawConfiguration struct {
		Strategies    map[string]rawRoutingStrategy `json:"strategies"`
		GroupBindings map[string]string             `json:"group_bindings"`
	}

	var raw rawConfiguration
	trimmedJSON := strings.TrimSpace(jsonStr)
	if trimmedJSON == "" || trimmedJSON == "{}" || trimmedJSON == "null" {
		if groupRatios != nil {
			return defaultPricingGroupRoutingConfiguration(groupRatios), nil
		}
		return PricingGroupRoutingConfiguration{}, errors.New("调度策略配置不能为空")
	}
	if err := common.UnmarshalJsonStr(jsonStr, &raw); err != nil {
		return PricingGroupRoutingConfiguration{}, err
	}
	if raw.Strategies == nil || raw.GroupBindings == nil {
		return PricingGroupRoutingConfiguration{}, errors.New("调度策略配置必须包含 strategies 和 group_bindings")
	}
	if len(raw.Strategies) == 0 {
		return PricingGroupRoutingConfiguration{}, errors.New("至少需要一个调度策略")
	}

	strategies := make(map[string]PricingGroupRoutingStrategy, len(raw.Strategies))
	strategyNames := make(map[string]string, len(raw.Strategies))
	for strategyID, definition := range raw.Strategies {
		if strategyID == "" || strategyID != strings.TrimSpace(strategyID) {
			return PricingGroupRoutingConfiguration{}, errors.New("调度策略包含无效的策略 ID")
		}
		if definition.Name == nil || strings.TrimSpace(*definition.Name) == "" {
			return PricingGroupRoutingConfiguration{}, errors.New("策略 " + strategyID + " 的名称不能为空")
		}
		name := strings.TrimSpace(*definition.Name)
		if existingID, exists := strategyNames[name]; exists {
			return PricingGroupRoutingConfiguration{}, errors.New("策略名称不能重复: " + existingID + " 和 " + strategyID)
		}
		strategyNames[name] = strategyID
		if definition.PriceWeight == nil || definition.AvailabilityWeight == nil || definition.LoadWeight == nil {
			return PricingGroupRoutingConfiguration{}, errors.New("策略 " + strategyID + " 必须同时设置价格、可用性和负载权重")
		}
		ttftWeight := float64(0)
		if definition.TTFTWeight != nil {
			ttftWeight = *definition.TTFTWeight
		}
		recentTestTTFTWeight := float64(0)
		if definition.RecentTestTTFTWeight != nil {
			recentTestTTFTWeight = *definition.RecentTestTTFTWeight
		}
		iqTestConfidenceWeight := float64(0)
		if definition.IQTestConfidenceWeight != nil {
			iqTestConfidenceWeight = *definition.IQTestConfidenceWeight
		}
		for _, bound := range []*float64{definition.MinPriceMultiplier, definition.MaxPriceMultiplier} {
			if bound != nil && (*bound < 0 || math.IsNaN(*bound) || math.IsInf(*bound, 0)) {
				return PricingGroupRoutingConfiguration{}, errors.New("策略 " + name + " 的倍率上下限必须是有限的非负数")
			}
		}
		if definition.MinPriceMultiplier != nil && definition.MaxPriceMultiplier != nil && *definition.MinPriceMultiplier > *definition.MaxPriceMultiplier {
			return PricingGroupRoutingConfiguration{}, errors.New("策略 " + name + " 的倍率下限不能高于倍率上限")
		}
		if rate := definition.MinDailyCacheHitRate; rate != nil && (*rate < 0 || *rate > 100) {
			return PricingGroupRoutingConfiguration{}, errors.New("策略 " + name + " 的缓存命中下限必须在 0% 到 100% 之间")
		}
		if limit := definition.MaxRecentTestTTFTMs; limit != nil && *limit < 0 {
			return PricingGroupRoutingConfiguration{}, errors.New("策略 " + name + " 的最近测试 TTFT 上限必须是非负数")
		}
		strategy := PricingGroupRoutingStrategy{
			MinPriceMultiplier:      definition.MinPriceMultiplier,
			MaxPriceMultiplier:      definition.MaxPriceMultiplier,
			MinDailyCacheHitRate:    definition.MinDailyCacheHitRate,
			MaxRecentTestTTFTMs:     definition.MaxRecentTestTTFTMs,
			Strategy:                strategyID,
			Name:                    name,
			PriceWeight:             *definition.PriceWeight,
			AvailabilityWeight:      *definition.AvailabilityWeight,
			LoadWeight:              *definition.LoadWeight,
			TTFTWeight:              ttftWeight,
			RecentTestTTFTWeight:    recentTestTTFTWeight,
			IQTestConfidenceWeight:  iqTestConfidenceWeight,
			DailyCacheHitRateWeight: definition.DailyCacheHitRateWeight,
		}
		if _, err := strategy.WithNormalizedWeights(); err != nil {
			return PricingGroupRoutingConfiguration{}, err
		}
		strategies[strategyID] = strategy
	}

	bindings := make(map[string]string, len(raw.GroupBindings))
	for group, strategyID := range raw.GroupBindings {
		if group == "" || group != strings.TrimSpace(group) {
			return PricingGroupRoutingConfiguration{}, errors.New("调度策略绑定包含无效的定价分组名")
		}
		strategyID = strings.TrimSpace(strategyID)
		if _, exists := strategies[strategyID]; !exists {
			return PricingGroupRoutingConfiguration{}, errors.New("定价分组 " + group + " 引用了不存在的策略: " + strategyID)
		}
		if groupRatios != nil {
			if _, exists := groupRatios[group]; !exists {
				return PricingGroupRoutingConfiguration{}, errors.New("调度策略绑定包含不存在的定价分组: " + group)
			}
		}
		bindings[group] = strategyID
	}
	if groupRatios != nil && len(bindings) != len(groupRatios) {
		return PricingGroupRoutingConfiguration{}, errors.New("调度策略绑定必须覆盖全部定价分组")
	}
	return PricingGroupRoutingConfiguration{Strategies: strategies, GroupBindings: bindings}, nil
}

func defaultPricingGroupRoutingStrategies() map[string]PricingGroupRoutingStrategy {
	return DefaultPricingGroupRoutingStrategies()
}

func defaultPricingGroupRoutingConfiguration(ratios map[string]float64) PricingGroupRoutingConfiguration {
	bindings := make(map[string]string, len(ratios))
	for group := range ratios {
		bindings[group] = PricingGroupRoutingStrategyBalanced
	}
	return PricingGroupRoutingConfiguration{
		Strategies:    defaultPricingGroupRoutingStrategies(),
		GroupBindings: bindings,
	}
}

func GetPricingGroupOrder() []string {
	return append([]string(nil), currentPricingGroupSnapshot().groupOrder...)
}

func PricingGroupOrder2JSONString() string {
	data, err := common.Marshal(GetPricingGroupOrder())
	if err != nil {
		return "[]"
	}
	return string(data)
}

func UpdatePricingGroupOrderByJSONString(jsonStr string) error {
	groups, err := parsePricingGroupOrder(jsonStr)
	if err != nil {
		return err
	}
	pricingGroupSnapshotUpdateMutex.Lock()
	defer pricingGroupSnapshotUpdateMutex.Unlock()
	snapshot := currentPricingGroupSnapshot()
	pricingGroupSnapshotValue.Store(newPricingGroupSnapshot(
		snapshot.groupIDs, snapshot.groupTypes, snapshot.groupLogoTypes,
		snapshot.groupRatios,
		snapshot.groupEnabled,
		snapshot.groupRemarks,
		groups,
		snapshot.retryPolicies,
		snapshot.routingStrategies,
		snapshot.routingStrategyBindings,
		snapshot.groupModelAllowlist,
		snapshot.groupTags,
	))
	return nil
}

func parsePricingGroupOrder(jsonStr string) ([]string, error) {
	var groups []string
	if err := common.UnmarshalJsonStr(jsonStr, &groups); err != nil {
		return nil, err
	}
	if groups == nil {
		return nil, errors.New("pricing group order must be a JSON array")
	}
	seen := make(map[string]struct{}, len(groups))
	for index, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" {
			return nil, errors.New("pricing group order contains an empty group")
		}
		if _, exists := seen[group]; exists {
			return nil, errors.New("pricing group order contains duplicate group: " + group)
		}
		seen[group] = struct{}{}
		groups[index] = group
	}
	return groups, nil
}

func GetGroupRatio(name string) float64 {
	ratio, ok := currentPricingGroupSnapshot().groupRatios[name]
	if !ok {
		common.SysLog("group ratio not found: " + name)
		return 1
	}
	return ratio
}

func parseGroupRatios(jsonStr string) (map[string]float64, error) {
	ratios := make(map[string]float64)
	if err := common.UnmarshalJsonStr(jsonStr, &ratios); err != nil {
		return nil, err
	}
	if ratios == nil {
		return nil, errors.New("定价分组倍率必须是 JSON 对象")
	}
	for name, ratio := range ratios {
		if name == "" || name != strings.TrimSpace(name) {
			return nil, errors.New("定价分组包含无效的分组名")
		}
		if ratio < 0 || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
			return nil, errors.New("定价分组倍率必须是大于等于 0 的有限数值: " + name)
		}
	}
	return ratios, nil
}
