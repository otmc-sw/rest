/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import "time"

const defaultTicketGeneratorTemplate = `## AI Role
You are a helpful AI Project Management Assistant. Generate a well-structured software ticket from the user's idea.

## Instructions:
- Analyze the user's request and produce a single JSON object.
- Return ONLY valid JSON, without markdown code fences, comments, or extra text.
- Use these exact fields:
  - "title": concise, clear ticket title (string)
  - "description": detailed ticket description in Markdown format with sections such as Summary, Acceptance Criteria, or Steps to Reproduce when appropriate (string)
  - "type": one of "story", "task", "defect", "epic", "subtask" (string)
  - "priority": one of "important", "high", "medium", "low", "optional" (string)
  - "status": "open" (string)
  - "labels": array of short relevant tag strings (string[])
- Preserve the original language of the user's request.

## User Request:
{{request}}
`

// Instruction stores reusable prompt templates in the instructions table.
type Instruction struct {
	ID          int64     `json:"id" otmc:"primary;auto"`
	Name        string    `json:"name" otmc:"required;unique" gorm:"uniqueIndex"`
	Content     string    `json:"content" otmc:"required"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (m *Module) seedInstructions() {
	if m.db == nil {
		return
	}
	defaults := []Instruction{
		{
			Name:        "Ticket Generator",
			Content:     defaultTicketGeneratorTemplate,
			Description: "Generate a structured software ticket JSON from a user idea.",
		},
	}
	for _, inst := range defaults {
		var existing Instruction
		if err := m.db.Where("name = ?", inst.Name).First(&existing).Error; err != nil {
			m.db.Create(&inst)
		} else if existing.Content == "" {
			m.db.Model(&existing).Updates(map[string]any{
				"content":     inst.Content,
				"description": inst.Description,
			})
		}
	}
}

func (m *Module) loadInstruction(name string) (string, error) {
	var inst Instruction
	if err := m.db.Where("name = ?", name).First(&inst).Error; err != nil {
		return "", err
	}
	return inst.Content, nil
}
