/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package module

// Instruction is a named prompt instruction reusable by LLM-powered
// features (generation, formatting, editing), shared across modules.
type Instruction struct {
	ID      uint64 `json:"id" gorm:"primaryKey;autoIncrement" otmc:"primary;auto"`
	Name    string `json:"name" gorm:"uniqueIndex" otmc:"required;unique"`
	Content string `json:"content" otmc:"required"`
}
