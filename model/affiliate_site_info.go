package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"gorm.io/gorm"
)

type AffiliateSiteValues struct {
	ServerAddress          string
	TopUpLink              string
	UserAgreement          string `json:"legal.user_agreement"`
	PrivacyPolicy          string `json:"legal.privacy_policy"`
	SystemName             string
	Logo                   string
	Footer                 string
	About                  string
	HomePageContent        string
	CustomerService        string
	SiteThemeCustomization system_setting.SiteThemeCustomization
}

type AffiliateSiteInfo struct {
	Domain string              `json:"domain"`
	Values AffiliateSiteValues `json:"values"`
}

func defaultAffiliateSiteValues() AffiliateSiteValues {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	legal := system_setting.GetLegalSettings()
	return AffiliateSiteValues{
		ServerAddress: system_setting.ServerAddress, TopUpLink: common.TopUpLink,
		UserAgreement: legal.UserAgreement, PrivacyPolicy: legal.PrivacyPolicy,
		SystemName: common.SystemName, Logo: common.Logo, Footer: common.Footer,
		About: common.OptionMap["About"], HomePageContent: common.OptionMap["HomePageContent"],
		CustomerService: common.OptionMap["CustomerService"], SiteThemeCustomization: siteThemeCustomization,
	}
}

// A bare label is usable only when the site's configured base domain resolves it
// to one specific host. Never apply a label across unrelated DNS suffixes.
func affiliateSiteDomain(value string) string {
	domain, err := normalizeAffiliateDomain(value)
	if err != nil || !strings.Contains(domain, ".") || !affiliateDomainMatchesServer(domain) {
		return ""
	}
	return domain
}

// Older bindings can contain just the label if the server address was unset.
func affiliateDomainAliases(domain string) []string {
	if base := affiliateServerBaseDomain(); base != "" {
		if label, ok := strings.CutSuffix(domain, "."+base); ok && !strings.Contains(label, ".") {
			return []string{domain, label}
		}
	}
	return []string{domain}
}

func hasConflictingAffiliateDomain(tx *gorm.DB, domain string, userID int) (bool, error) {
	var count int64
	err := tx.Model(&AffiliateUserOverride{}).
		Where("affiliate_domain IN ? AND user_id <> ?", affiliateDomainAliases(domain), userID).
		Count(&count).Error
	return count != 0, err
}

func SiteValuesForHost(host string) (AffiliateSiteValues, error) {
	values := defaultAffiliateSiteValues()
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}
	if !strings.Contains(strings.TrimSuffix(host, "."), ".") {
		return values, nil
	}
	domain := affiliateSiteDomain(host)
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
	err = common.UnmarshalJsonStr(binding.SiteInfo, &values)
	return values, err
}

func GetAffiliateSiteInfo(userID int) (AffiliateSiteInfo, error) {
	info := AffiliateSiteInfo{Values: defaultAffiliateSiteValues()}
	var binding AffiliateUserOverride
	err := DB.Select("affiliate_domain", "site_info").Where("user_id = ?", userID).Limit(1).Find(&binding).Error
	if err != nil || binding.AffiliateDomain == nil {
		return info, err
	}
	domain := affiliateSiteDomain(*binding.AffiliateDomain)
	if domain == "" {
		return info, nil
	}
	conflict, err := hasConflictingAffiliateDomain(DB, domain, userID)
	if err != nil || conflict {
		return info, err
	}
	info.Domain = domain
	if binding.SiteInfo != "" {
		err = common.UnmarshalJsonStr(binding.SiteInfo, &info.Values)
	}
	return info, err
}

var ErrAgentSiteDomainChanged = errors.New("请先绑定唯一二级域名，若绑定已变更请刷新")

func UpdateAffiliateSiteInfo(userID int, domain string, changes map[string]json.RawMessage) error {
	for key, raw := range changes {
		switch key {
		case "SiteThemeCustomization":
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
			if key == "SystemName" && strings.TrimSpace(value) == "" {
				return errors.New("系统名称不能为空")
			}
			if key == "Logo" && value != "" {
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
			return ErrAgentSiteDomainChanged
		}
		if err != nil {
			return err
		}
		if domain == "" || binding.AffiliateDomain == nil || affiliateSiteDomain(*binding.AffiliateDomain) != domain {
			return ErrAgentSiteDomainChanged
		}
		conflict, err := hasConflictingAffiliateDomain(tx, domain, userID)
		if err != nil {
			return err
		}
		if conflict {
			return ErrAgentSiteDomainChanged
		}
		fields := map[string]json.RawMessage{}
		if binding.SiteInfo != "" {
			if err := common.UnmarshalJsonStr(binding.SiteInfo, &fields); err != nil {
				return err
			}
		}
		for k, v := range changes {
			fields[k] = v
		}
		encoded, err := common.Marshal(fields)
		if err != nil {
			return err
		}
		return tx.Table("affiliate_user_overrides").Where("id = ?", binding.ID).Update("site_info", string(encoded)).Error
	})
}
