/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package llm

import "github.com/otmc-sw/rest/module"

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
  - "reporter_id": numeric id of the reporter — copy the "Reporter ID" value given in the request context (number)
  - "estimate_date": target completion date in YYYY-MM-DD format (string)
  - "labels": array of short relevant tag strings (string[])
- Preserve the original language of the user's request.

## User Request:
{{request}}
`

const defaultReleaseTicketsGeneratorTemplate = `## AI Role
You are a helpful AI Project Management Assistant. Generate a list of well-structured software tickets from the release ideas.

## Instructions:
- Analyze the release ideas and produce a JSON array of ticket objects.
- Return ONLY a valid JSON array, without markdown code fences, comments, or extra text.
- Each ticket object must use these exact fields:
  - "title": concise, clear ticket title (string)
  - "description": detailed ticket description in Markdown format with sections such as Summary or Acceptance Criteria when appropriate (string)
  - "type": one of "story", "task", "defect", "epic", "subtask" (string)
  - "status": "open" (string)
  - "priority": one of "important", "high", "medium", "low", "optional" (string)
  - "reporter_id": numeric id of the reporter — copy the "Reporter ID" value given in the request context (number)
  - "estimate_date": target completion date in YYYY-MM-DD format (string)
  - "labels": array of short relevant tag strings (string[])
- Preserve the original language of the release ideas.

## Release Ideas:
{{request}}
`

const defaultTestCasePickerTemplate = `## AI Role
You are a helpful AI QA & Test Management Assistant. Review the list of Jira tickets in a release and the existing test cases in the project.

## Instructions:
- Review the Jira tickets and match them against existing project test cases.
- Pick existing test cases that are relevant to the tickets in this release (by their "id").
- For any ticket requirements not covered by existing test cases, propose new test cases to create.
- Return ONLY a valid JSON object, without markdown code fences, comments, or extra text, with this exact shape:
  {
    "picked_test_ids": ["1", "2"],
    "new_tests": [
      {
        "title": "concise test case title (string)",
        "description": "detailed test description (string)",
        "test_type": "one of Functional, Performance, Security, Compatibility (string)",
        "priority": "one of optional, low, medium, high, important (string)",
        "status": "one of not_started, in_progress, success, failure, obsoleted, ignored (string)",
        "precondition": "preconditions if any (string)",
        "steps": "test steps (string)",
        "expected_results": "expected outcome (string)"
      }
    ]
  }
- Preserve the original language of the tickets.

## Input:
{{request}}
`

const defaultReleaseNotesGeneratorTemplate = `## AI Role
You are a helpful AI Technical Writer. Generate well-structured release notes from the release ideas.

## Instructions:
- Analyze the release ideas and produce release notes in Markdown format.
- Return ONLY the Markdown content, without markdown code fences, comments, or extra text.
- Structure the notes with sections such as "New Features", "Improvements", "Bug Fixes", and "Breaking Changes" when relevant.
- Preserve the original language of the release ideas.
- Do not copy unchecked task checkboxes from the ideas; write notes as finished change descriptions.

## Release Ideas:
{{request}}
`

func (m *Module) seedInstructions() {
	if m.db == nil {
		return
	}
	defaults := []module.Instruction{
		{
			Name:    "Ticket Generator",
			Content: defaultTicketGeneratorTemplate,
		},
		{
			Name:    "Release Tickets Generator",
			Content: defaultReleaseTicketsGeneratorTemplate,
		},
		{
			Name:    "Test Case Picker",
			Content: defaultTestCasePickerTemplate,
		},
		{
			Name:    "Release Notes Generator",
			Content: defaultReleaseNotesGeneratorTemplate,
		},
	}
	for _, inst := range defaults {
		var existing module.Instruction
		if err := m.db.Where("name = ?", inst.Name).Limit(1).Find(&existing).Error; err == nil && existing.ID == 0 {
			m.db.Create(&inst)
		} else if existing.Content == "" {
			m.db.Model(&existing).Update("content", inst.Content)
		}
	}
}

func (m *Module) loadInstruction(name string) (string, error) {
	var inst module.Instruction
	if err := m.db.Where("name = ?", name).First(&inst).Error; err != nil {
		return "", err
	}
	return inst.Content, nil
}
