/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
// Package module defines the contract for reusable OTMC application modules
// (LLM, migration/backup, ...). A module bundles its own models, services and
// REST routes; apps enable it through app.Config.Modules.
package module

import (
	"github.com/gofiber/fiber/v2"

	"github.com/otmc-sw/rest/app/store"
)

// Module is a self-contained feature that can be mounted on an OTMC app.
//
// Lifecycle:
//  1. Models() is read during initialization; returned structs are parsed with
//     schema.Parse, auto-migrated and exposed through the generated CRUD API.
//  2. Setup() runs after the database is ready and generated CRUD routes are
//     mounted; it wires services and registers the module's custom routes.
//  3. Shutdown() runs when the application exits; it must be idempotent.
type Module interface {
	// Name is a human-readable identifier used in logs.
	Name() string
	// Models returns pointers to structs that should be migrated and exposed
	// via the auto-generated CRUD endpoints. May return nil.
	Models() []any
	// Setup initializes the module against the live store and mounts routes
	// under prefix (e.g. "/api").
	Setup(app *fiber.App, prefix string, mgr *store.Manager) error
	// Shutdown releases resources (schedulers, connections). Must be safe to
	// call multiple times and when Setup was never called.
	Shutdown()
}
