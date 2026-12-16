/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/

package document

import "gorm.io/gorm/clause"

var defaultTemplates = []Template{
	{
		Title: "Procedure Notes",
		Content: `# 📚 {Procedure Name}

## 🌿 Context

{Provide background, context, or rationale for this procedure.}

## 💻 Objective

{Describe the goal and expected outcome of this procedure.}

## 📦 Prerequisites

{List any prerequisites, dependencies, or preconditions.}

## 📋 Steps

### **🧩 Step 1:** {Step 1 name}

{Step 1 description}

` + "```bash\n{command or example}\n```" + `

### **✨ Step 2:** {Step 2 name}

{Step 2 description}

` + "```bash\n{command or example}\n```" + `

### **⚡ Step 3:** {Step 3 name}

{Step 3 description}

## 📖 Checklist

* 🧩 {Checklist item 1}
* ✨ {Checklist item 2}
* ⚡ {Checklist item 3}
* 🚀 {Checklist item 4}

## 🎯 Acceptance Criteria

* {Acceptance criterion 1}
* {Acceptance criterion 2}
* {Acceptance criterion 3}

## 📝 Notes

* {Important consideration, prerequisite, or limitation.}
* {Rollback, backup, or recovery guidance if applicable.}
* {Additional references or documentation links if applicable.}
`,
		DocIcon:     `{"type":"emoji","name":"📚"}`,
		Description: "Template for procedure notes",
		IsSystem:    true,
	},
	{
		Title: "Release Plan",
		Content: `# 🚀 Release {Name}

## ✨ New Features

- [ ] -

## 🧩 Fixes

- [ ] -

## ⚡Improvements

- [ ] -

## ♻️ Refactors

- [ ] -

`,
		DocIcon:     `{"type":"emoji","name":"🚀"}`,
		Description: "Template for release planning",
		IsSystem:    true,
	},
	{
		Title: "Initial Document",
		Content: `# 📚 Initial Document

## 🌿 Context

{Provide background, context, or rationale for this document.}

## 💻 Overview

{Brief description of the document purpose and scope.}

## 🧩 Objectives

* {Objective 1}
* {Objective 2}
* {Objective 3}

## ⚙️ Prerequisites

* {Prerequisite 1}
* {Prerequisite 2}
* {Prerequisite 3}

## 📋 Steps

### **🧩 Step 1:** {Step 1 name}

{Step 1 description}

### **✨ Step 2:** {Step 2 name}

{Step 2 description}

### **⚡ Step 3:** {Step 3 name}

{Step 3 description}

## 🎯 Acceptance Criteria

* {Acceptance criterion 1}
* {Acceptance criterion 2}
* {Acceptance criterion 3}

## 📝 Notes

* {Important consideration, prerequisite, or limitation.}
* {Rollback, backup, or recovery guidance if applicable.}
* {Additional references or documentation links if applicable.}

`,
		DocIcon:     `{"type":"emoji","name":"📚"}`,
		Description: "Template for initial document",
		IsSystem:    true,
	},
	{
		Title: "App Design",
		Content: `# 📚 App Design

## 🌿 Context

{Provide background information, business context, problem statement, or rationale for building this application.}

## ✨ Overview

{Provide a brief description of the application's purpose, scope, and key capabilities.}

## 🎯 Objectives

* {Objective 1}
* {Objective 2}
* {Objective 3}

## 🧑 Target Users

{Who is this application intended for? Describe the primary users, customers, or user groups.}

## ⚙️ Technology Stacks

### 🖥️ Frontend

{Frontend technologies, frameworks, libraries, and tools.}

### 🚀 Backend

{Backend technologies, frameworks, services, and tools.}

### 📦 Deployment

{Infrastructure, cloud providers, containerization, CI/CD, and deployment tools.}

## 📋 Architectures

{Architecture diagram, system overview, component interactions, and high-level design description.}

## 🧩 Modules

### **📄 Module 1:** {Module Name}

{Module description, responsibilities, and key features.}

### **✨ Module 2:** {Module Name}

{Module description, responsibilities, and key features.}

### **⚡ Module 3:** {Module Name}

{Module description, responsibilities, and key features.}

## 🏗️ Database Schemas

{Database schema diagram, entity relationship diagram (ERD), or database design description.}

## 🌐 API Specifications

{API architecture, endpoint list, request/response examples, authentication, and integration details.}

## ⚡ Non-Functional Requirements

{Performance, scalability, security, availability, maintainability, observability, accessibility, localization, and compliance requirements.}

## 📅 Implementation Roadmap

{Project phases, milestones, deliverables, timelines, and deployment strategy.}


`,
		DocIcon:     `{"type":"emoji","name":"📚"}`,
		Description: "Template for application design",
		IsSystem:    true,
	},
	{
		Title: "Add Text Icons (Emoji)",
		Content: `# 📚 Requirements

* Add relevant emoji icons to headings, sections, lists, tables, steps, notes, and key content.
* Preserve the original document structure, formatting, and hierarchy.
* Do not rewrite, remove, or reorder content.
* Use emojis consistently and only where they improve readability.
* Keep tables, code blocks, URLs, JSON, YAML, and commands unchanged.
* Prefer one emoji per heading, step, list item, or important section.

# ✨ Example

` + "```markdown\n# 📚 Procedure Name\n\n## 🌿 Context\n\n## 💻 Steps\n\n1. 🚀 Step 1 description\n2. ✨ Step 2 description\n3. ⚡ Step 3 description\n\n## 📊 Modules\n\n### **📄 Module 1:** Module Name\n### **✨ Module 2:** Module Name\n\n## 📖 Checklist\n\n- 🧩 Checklist item 1\n- ✨ Checklist item 2\n\n## 🎯 Acceptance Criteria\n```" + `
`,
		DocIcon:     `{"type":"emoji","name":"✨"}`,
		Description: "Template for adding emoji icons to text",
		IsSystem:    true,
	},
}

func (m *Module) seedTemplates() {
	for _, tpl := range defaultTemplates {
		_ = m.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "title"}},
			DoNothing: true,
		}).Create(&tpl).Error
	}
}
