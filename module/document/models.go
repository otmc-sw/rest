/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/

// Package document provides a reusable document-management module for OTMC
// applications: a hierarchical document tree plus reusable templates and
// prompt instructions.
//
// Enable it via app.Config.Modules.Document; the module exposes the
// Document/Template/Instruction models through the generated CRUD API and
// mounts the custom routes that CRUD cannot express:
//
//	GET    /documents/tree              full document hierarchy
//	GET    /documents/parent/:parent_id direct children (0 = roots)
//	DELETE /documents                   delete all documents
package document

import "time"

// Document is a node in the document tree. ParentID nil marks a root.
type Document struct {
	ID        uint64    `json:"id" otmc:"primary;auto"`
	ParentID  *uint64   `json:"parent_id" gorm:"index"`
	DocType   string    `json:"doc_type" gorm:"default:document;index"`
	DocStatus string    `json:"doc_status" gorm:"default:draft;index"`
	Title     string    `json:"title" otmc:"required"`
	Content   string    `json:"content"`
	DocIcon   string    `json:"doc_icon"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Document) TableName() string { return "documents" }

// Template is a reusable document template, optionally used to seed new
// documents or by the LLM formatter.
type Template struct {
	ID          uint64    `json:"id" otmc:"primary;auto"`
	Title       string    `json:"title" otmc:"required;unique"`
	Content     string    `json:"content"`
	DocIcon     string    `json:"doc_icon"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system" gorm:"default:0"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Template) TableName() string { return "templates" }

// Instruction is a named prompt instruction reusable by LLM-powered
// features (generation, formatting, editing).
type Instruction struct {
	ID      uint64 `json:"id" otmc:"primary;auto"`
	Name    string `json:"name" otmc:"required;unique"`
	Content string `json:"content" otmc:"required"`
}

func (Instruction) TableName() string { return "instructions" }
