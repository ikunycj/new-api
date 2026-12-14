package authz

import (
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

// SeedBuiltInRoles installs the permission catalog in a fresh main database.
func SeedBuiltInRoles(db *gorm.DB) error {
	for _, spec := range builtInRoles {
		role := model.AuthzRole{
			Key:         spec.Key,
			Name:        spec.Name,
			Description: spec.Description,
			BuiltIn:     spec.BuiltIn,
			Enabled:     true,
			Sort:        spec.Sort,
		}
		if err := db.Create(&role).Error; err != nil {
			return err
		}
		if spec.Superuser {
			continue
		}
		for _, permission := range PermissionsForRole(spec.Key) {
			rule := newRule("p", []string{RoleSubject(spec.Key), permission.Resource, permission.Action, EffectAllow})
			if err := db.Create(&rule).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
