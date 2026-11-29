/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package module

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ModuleSetting is a generic group/key/value row shared by all modules. Each
// module uses its own group (e.g. "llm", "backup") inside the
// "module_settings" table, keeping module configuration separate from the
// application's own settings table. The struct name is deliberately distinct
// from a typical app "Setting" model so the generated CRUD route
// (/api/module_setting) never collides with the app's /api/setting.
type ModuleSetting struct {
	ID        uint64    `json:"id" otmc:"primary;auto"`
	Group     string    `json:"group" otmc:"required" gorm:"uniqueIndex:idx_module_settings_group_key"`
	Key       string    `json:"key" otmc:"required" gorm:"uniqueIndex:idx_module_settings_group_key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (ModuleSetting) TableName() string { return "module_settings" }

// KV is a small helper over the module_settings table.
type KV struct {
	db *gorm.DB
}

func NewKV(db *gorm.DB) *KV {
	return &KV{db: db}
}

// Get returns the stored value for (group, key), or "" when absent.
func (k *KV) Get(ctx context.Context, group, key string) string {
	var s ModuleSetting
	if err := k.db.WithContext(ctx).Where(`"group" = ? AND "key" = ?`, group, key).First(&s).Error; err != nil {
		return ""
	}
	return s.Value
}

// Set upserts the value for (group, key).
func (k *KV) Set(ctx context.Context, group, key, value string) {
	_ = k.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group"}, {Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&ModuleSetting{Group: group, Key: key, Value: value}).Error
}
