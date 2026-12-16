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

// Setting is a generic group/key/value row shared by all modules, stored in
// the conventional "settings" table and exposed through the generated CRUD
// API at /api/setting. Each module uses its own group (e.g. "llm", "backup").
//
// Note: enabling a module that returns this model claims the /api/setting
// route and the "settings" table for the whole app — do not also register a
// different Setting model.
type Setting struct {
	ID        uint64    `json:"id" otmc:"primary;auto"`
	Group     string    `json:"group" otmc:"required" gorm:"uniqueIndex:idx_module_kv_group_key"`
	Key       string    `json:"key" otmc:"required" gorm:"uniqueIndex:idx_module_kv_group_key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

// KV is a small helper over the module_settings table.
type KV struct {
	db *gorm.DB
}

func NewKV(db *gorm.DB) *KV {
	return &KV{db: db}
}

// Get returns the stored value for (group, key), or "" when absent.
func (k *KV) Get(ctx context.Context, group, key string) string {
	var s Setting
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
	}).Create(&Setting{Group: group, Key: key, Value: value}).Error
}

// SeedDefaults inserts default settings for group if they do not already exist.
func (k *KV) SeedDefaults(ctx context.Context, group string, defaults map[string]string) {
	for key, value := range defaults {
		_ = k.db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "group"}, {Name: "key"}},
			DoNothing: true,
		}).Create(&Setting{Group: group, Key: key, Value: value}).Error
	}
}
