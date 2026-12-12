/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/

package document

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	rest "github.com/otmc-sw/rest"
)

// treeItem is one node of the document hierarchy returned by GetTree.
type treeItem struct {
	ID       uint64      `json:"id"`
	Title    string      `json:"title"`
	DocIcon  string      `json:"doc_icon"`
	Children []*treeItem `json:"children"`
}

// GetTree returns the full document hierarchy. Auto-generated CRUD cannot
// express tree shaping, so this stays custom.
func (m *Module) GetTree(c *fiber.Ctx) error {
	q := m.db.Order("id")
	if raw := c.Query("project_id"); raw != "" {
		projectID, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid project_id")
		}
		q = q.Where("project_id = ?", projectID)
	}

	var documents []Document
	if err := q.Find(&documents).Error; err != nil {
		return rest.InternalError("Failed to get document tree", err)
	}

	nodeMap := make(map[uint64]*treeItem)
	for _, doc := range documents {
		nodeMap[doc.ID] = &treeItem{
			ID:       doc.ID,
			Title:    doc.Title,
			DocIcon:  doc.DocIcon,
			Children: []*treeItem{},
		}
	}

	for _, doc := range documents {
		if doc.ParentID == nil {
			continue
		}
		node := nodeMap[doc.ID]
		if node == nil {
			continue
		}
		if parent, ok := nodeMap[*doc.ParentID]; ok && parent != nil {
			parent.Children = append(parent.Children, node)
		}
	}

	var roots []treeItem
	for _, doc := range documents {
		if doc.ParentID == nil {
			if node := nodeMap[doc.ID]; node != nil {
				roots = append(roots, *node)
			}
		}
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    roots,
	})
}

// GetByParent lists direct children of a parent. parent_id = 0 (or missing)
// means root documents (parent_id IS NULL), which the generic equality
// filter cannot express.
func (m *Module) GetByParent(c *fiber.Ctx) error {
	parentID, _ := strconv.ParseUint(c.Params("parent_id"), 10, 64)

	var documents []Document
	q := m.db.Order("id")
	if raw := c.Query("project_id"); raw != "" {
		projectID, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid project_id")
		}
		q = q.Where("project_id = ?", projectID)
	}
	if parentID == 0 {
		q = q.Where("parent_id IS NULL")
	} else {
		q = q.Where("parent_id = ?", parentID)
	}
	if err := q.Find(&documents).Error; err != nil {
		return rest.InternalError("Failed to list documents", err)
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    documents,
	})
}

// DeleteAll wipes the documents table; the generic bulk delete requires an
// explicit id list.
func (m *Module) DeleteAll(c *fiber.Ctx) error {
	if err := m.db.Where("1 = 1").Delete(&Document{}).Error; err != nil {
		return rest.InternalError("Failed to delete documents", err)
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": "All documents deleted",
	})
}
