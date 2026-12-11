package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type AffiliateSiteValues struct {
	SystemName             string
	Logo                   string
	Footer                 string
	About                  string
	HomePageContent        string
	CustomerService        string
	SiteThemeCustomization system_setting.SiteThemeCustomization
}

type AffiliateSiteOverrides struct {
	SystemName             string
	Logo                   string
	Footer                 string
	About                  string
	HomePageContent        string
	CustomerService        string
	SiteThemeCustomization *system_setting.SiteThemeCustomization `json:",omitempty"`
}

type AffiliateSiteInfo struct {
	Domain       string                 `json:"domain"`
	DomainSuffix string                 `json:"domain_suffix"`
	Values       AffiliateSiteOverrides `json:"values"`
}

func defaultAffiliateSiteValues() AffiliateSiteValues {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	theme := siteThemeCustomization
	if theme.CustomColors != nil {
		colors := *theme.CustomColors
		theme.CustomColors = &colors
	}
	return AffiliateSiteValues{
		SystemName: common.SystemName, Logo: common.Logo, Footer: common.Footer,
		About: common.OptionMap["About"], HomePageContent: common.OptionMap["HomePageContent"],
		CustomerService: common.OptionMap["CustomerService"], SiteThemeCustomization: theme,
	}
}

func affiliateSiteDomain(value string) string {
	domain, err := normalizeAffiliateDomain(value)
	if err != nil || !affiliateDomainMatchesServer(domain) {
		return ""
	}
	return domain
}

func affiliateDomainForHost(host string) string {
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}
	if !strings.Contains(strings.TrimSuffix(host, "."), ".") {
		return ""
	}
	return affiliateSiteDomain(host)
}

func affiliateDomainAliases(domain string) []string {
	if base := affiliateServerBaseDomain(); base != "" {
		if label, ok := strings.CutSuffix(domain, "."+base); ok && !strings.Contains(label, ".") {
			return []string{domain, label}
		}
	}
	return []string{domain}
}

func hasConflictingAffiliateDomain(tx *gorm.DB, domain string, userID int) (bool, error) {
	query := tx.Model(&AffiliateUserOverride{}).Where("user_id <> ?", userID)
	label, _, fullDomain := strings.Cut(domain, ".")
	if fullDomain {
		query = query.Where("affiliate_domain IN ?", []string{domain, label})
	} else {
		// Until the server suffix is known, a label also reserves existing full domains with that prefix.
		query = query.Where("(affiliate_domain = ? OR affiliate_domain LIKE ?)", label, label+".%")
	}
	var count int64
	err := query.Count(&count).Error
	return count != 0, err
}

func mergeAffiliateSiteOverrides(values AffiliateSiteValues, siteInfo string) (AffiliateSiteValues, error) {
	var overrides AffiliateSiteOverrides
	if err := common.UnmarshalJsonStr(siteInfo, &overrides); err != nil {
		return values, err
	}
	if strings.TrimSpace(overrides.SystemName) != "" {
		values.SystemName = overrides.SystemName
	}
	if strings.TrimSpace(overrides.Logo) != "" {
		values.Logo = overrides.Logo
	}
	if strings.TrimSpace(overrides.Footer) != "" {
		values.Footer = overrides.Footer
	}
	if strings.TrimSpace(overrides.About) != "" {
		values.About = overrides.About
	}
	if strings.TrimSpace(overrides.HomePageContent) != "" {
		values.HomePageContent = overrides.HomePageContent
	}
	if strings.TrimSpace(overrides.CustomerService) != "" {
		values.CustomerService = overrides.CustomerService
	}
	if overrides.SiteThemeCustomization != nil {
		values.SiteThemeCustomization = *overrides.SiteThemeCustomization
	}
	return values, nil
}

func SiteValuesForHost(host string) (AffiliateSiteValues, error) {
	values := defaultAffiliateSiteValues()
	domain := affiliateDomainForHost(host)
	if domain == "" {
		return values, nil
	}
	var bindings []struct {
		SiteInfo string
		Role     int
		Status   int
	}
	err := DB.Model(&AffiliateUserOverride{}).
		Select("site_info, users.role, users.status").
		Joins("LEFT JOIN users ON users.id = affiliate_user_overrides.user_id AND users.deleted_at IS NULL").
		Where("affiliate_domain IN ?", affiliateDomainAliases(domain)).Limit(2).Scan(&bindings).Error
	if err != nil || len(bindings) != 1 {
		return values, err
	}
	binding := bindings[0]
	if binding.Role != common.RoleAgent || binding.Status != common.UserStatusEnabled || binding.SiteInfo == "" {
		return values, nil
	}
	return mergeAffiliateSiteOverrides(values, binding.SiteInfo)
}

func GetAffiliateSiteInfo(userID int) (AffiliateSiteInfo, error) {
	info := AffiliateSiteInfo{DomainSuffix: affiliateServerBaseDomain()}
	var binding AffiliateUserOverride
	err := DB.Select("affiliate_domain", "site_info").Where("user_id = ?", userID).Limit(1).Find(&binding).Error
	if err != nil {
		return info, err
	}
	info.Domain, err = uniqueAffiliateSiteDomain(DB, userID, binding.AffiliateDomain)
	if err != nil {
		return info, err
	}
	if binding.SiteInfo != "" {
		err = common.UnmarshalJsonStr(binding.SiteInfo, &info.Values)
	}
	return info, err
}

func uniqueAffiliateSiteDomain(tx *gorm.DB, userID int, binding *string) (string, error) {
	if binding == nil {
		return "", nil
	}
	domain := affiliateSiteDomain(*binding)
	if domain == "" {
		return "", nil
	}
	conflict, err := hasConflictingAffiliateDomain(tx, domain, userID)
	if err != nil || conflict {
		return "", err
	}
	return domain, nil
}

var ErrAgentSiteDomainChanged = errors.New("二级域名绑定已变更，请刷新后重新保存")

func UpdateAffiliateSiteInfo(userID int, expectedDomain string, domainLabel *string, changes map[string]json.RawMessage) error {
	for key, raw := range changes {
		switch key {
		case "SiteThemeCustomization":
			if common.GetJsonType(raw) == "null" {
				continue
			}
			theme, err := system_setting.ParseSiteThemeCustomization(string(raw))
			if err != nil {
				return err
			}
			changes[key], err = common.Marshal(theme)
			if err != nil {
				return err
			}
		case "SystemName", "Logo", "Footer", "About", "HomePageContent", "CustomerService":
			var value string
			if common.GetJsonType(raw) != "string" || common.Unmarshal(raw, &value) != nil {
				return fmt.Errorf("%s 必须是文本", key)
			}
			if key == "Logo" && strings.TrimSpace(value) != "" {
				u, err := url.Parse(value)
				if err != nil {
					return errors.New("Logo 地址无效")
				}
				remote := (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
				local := strings.HasPrefix(value, "/logo/") && u.Path == path.Clean(u.Path) && path.Dir(u.Path) == "/logo" && u.RawQuery == "" && u.Fragment == ""
				if !remote && !local {
					return errors.New("Logo 必须为 HTTP(S) 图片地址或 /logo/图片名")
				}
			}
		default:
			return fmt.Errorf("不允许修改字段 %s", key)
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var binding AffiliateUserOverride
		err := lockForUpdate(tx).Select("id", "affiliate_domain", "site_info").Where("user_id = ?", userID).Take(&binding).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if expectedDomain != "" {
				return ErrAgentSiteDomainChanged
			}
			binding.UserID = userID
			binding.UpdatedBy = userID
			binding.ChangeReason = "agent site settings"
		} else if err != nil {
			return err
		}
		currentDomain, err := uniqueAffiliateSiteDomain(tx, userID, binding.AffiliateDomain)
		if err != nil {
			return err
		}
		if currentDomain != expectedDomain {
			return ErrAgentSiteDomainChanged
		}

		updates := map[string]any{}
		if domainLabel != nil {
			updates["affiliate_domain"] = nil
			label := strings.TrimSpace(*domainLabel)
			if label == "" && len(changes) > 0 {
				return errors.New("二级域名为空时不能修改其他配置")
			}
			if label != "" {
				if strings.ContainsAny(label, ".:") {
					return ErrAffiliateDomainInvalid
				}
				domain, err := normalizeAffiliateDomain(label)
				if err != nil {
					return ErrAffiliateDomainInvalid
				}
				conflict, err := hasConflictingAffiliateDomain(tx, domain, userID)
				if err != nil {
					return err
				}
				if conflict {
					return ErrAffiliateDomainTaken
				}
				updates["affiliate_domain"] = domain
			}
		} else if currentDomain == "" {
			return errors.New("请先配置二级域名")
		}
		if len(changes) > 0 {
			fields := map[string]json.RawMessage{}
			if binding.SiteInfo != "" {
				if err := common.UnmarshalJsonStr(binding.SiteInfo, &fields); err != nil {
					return err
				}
			}
			for k, v := range changes {
				if k == "SiteThemeCustomization" {
					if common.GetJsonType(v) == "null" {
						delete(fields, k)
						continue
					}
					fields[k] = v
					continue
				}
				var value string
				if err := common.Unmarshal(v, &value); err != nil {
					return err
				}
				if strings.TrimSpace(value) == "" {
					delete(fields, k)
					continue
				}
				fields[k] = v
			}
			encoded, err := common.Marshal(fields)
			if err != nil {
				return err
			}
			updates["site_info"] = string(encoded)
		}
		if binding.ID == 0 {
			if len(updates) == 0 {
				return nil
			}
			insert := map[string]any{
				"user_id":       userID,
				"updated_by":    userID,
				"updated_at":    time.Now().Unix(),
				"change_reason": "agent site settings",
			}
			for column, value := range updates {
				insert[column] = value
			}
			if err := tx.Table("affiliate_user_overrides").Create(insert).Error; err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_affiliate_user_overrides_affiliate_domain" {
					return ErrAffiliateDomainTaken
				}
				return err
			}
			return nil
		}
		if len(updates) == 0 {
			return nil
		}
		err = tx.Table("affiliate_user_overrides").Where("id = ?", binding.ID).Updates(updates).Error
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_affiliate_user_overrides_affiliate_domain" {
			return ErrAffiliateDomainTaken
		}
		return err
	})
}
