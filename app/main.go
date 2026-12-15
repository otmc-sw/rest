/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
// Package otmc is a struct-driven application framework.
//
// Developers define Go structs and an otmc.Config; OTMC builds the
// database schema, repositories and REST endpoints automatically.
//
//	app := otmc.New(otmc.Config{Name: "My App", Port: 5007, Database: ...})
//	app.Register(&models.Role{}, &models.User{})
//	app.Run()
//
// Models are exposed at routes matching their struct names in snake_case:
// - Role struct -> /api/role
// - User struct -> /api/user
package app

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/otmc-sw/logger"

	"github.com/otmc-sw/rest/app/handlers"
	"github.com/otmc-sw/rest/app/schema"
	"github.com/otmc-sw/rest/app/store"
	"github.com/otmc-sw/rest/module"
)

// HandlerFunc is a function that registers custom routes on the Fiber app.
// It receives the Fiber app instance, the API prefix, and the store manager.
type HandlerFunc func(app *fiber.App, prefix string, store *store.Manager)

// Config configures the application.
type Config struct {
	Name      string
	Port      int    // default 5007
	APIPrefix string // default "/api"
	Debug     bool
	Banner    string // optional startup banner file path
	// InitialData is an optional glob pattern for init SQL files
	// (e.g., "db/init/*.sql") executed after table migrations.
	InitialData string
	// DevData is an optional glob pattern for dev-only SQL files
	// (e.g., "db/dev/*.sql"). It is skipped when Production is set.
	DevData string
	// MigrationData is an optional glob pattern for migration SQL files
	// (e.g., "db/migration/*.sql"). It runs after InitialData and DevData.
	MigrationData string

	Database DatabaseConfig

	// Production selects the built-frontend location: ./frontend/dist inside the
	// working directory (prod layout) vs ../frontend/dist (dev monorepo layout).
	// StaticDir overrides the location explicitly; when set (or Production is
	// true) a missing directory logs a warning, otherwise static serving is
	// skipped silently when no dist folder exists.
	Production bool
	StaticDir  string

	// InitialDirs are created (MkdirAll) at startup, before the database
	// connects, e.g. data/, logs/ directories. App entries are appended to
	// the built-in defaults ("data/logs", "data/backups").
	InitialDirs []string
	// FileLog writes logs to the given file path; parent directories are
	// created automatically. Empty keeps console-only logging.
	FileLog string

	// UploadDir is the destination directory of the built-in
	// POST {APIPrefix}/file/upload endpoint and the root used to resolve
	// file ids when FileResolver is nil. Default "data/uploads".
	// Files are stored under it with no size or content-type checks.
	UploadDir string
	// FileResolver resolves the ":id" parameter of the built-in file routes
	// (GET/PUT {APIPrefix}/file/{download,preview,read,update}/:id and
	// POST {APIPrefix}/file/upload/:id) to an on-disk path — a file path for
	// the file routes, a directory for uploads. When nil, the id is treated
	// as a name directly under UploadDir.
	FileResolver handlers.FileResolver
	// FileUploadHook runs after each successful POST
	// {APIPrefix}/file/upload/:id upload; id is the raw route parameter.
	FileUploadHook handlers.FileUploadHook
	// BodyLimit caps the request body size in bytes (Fiber default is 4MB,
	// too small for file uploads). Default 1GB.
	BodyLimit int

	// Modules enables built-in OTMC modules (LLM, database migration/backup).
	// Each module mounts its own REST routes under APIPrefix.
	Modules Modules
}

// DatabaseConfig describes the database connection.
type DatabaseConfig struct {
	Driver string // "sqlite" (default) | "postgres" | "mysql"
	DSN    string // e.g. "./data/app.db", or postgres/mysql DSN
}

// App is a running OTMC application.
type App struct {
	cfg      Config
	models   []any
	fiber    *fiber.App
	store    *store.Manager
	schema   []*schema.Model
	handlers []HandlerFunc
	modules  []module.Module
}

// Standard CLI flags parsed by Runner: -P production mode, -d debug, -p port.
// They override the matching Config fields only when explicitly passed.
var (
	cliProd  bool
	cliDebug bool
	cliPort  int
	cliOnce  sync.Once
)

// parseCLI registers and parses the standard flags once, then applies the
// ones that were explicitly set onto this app's config.
func (a *App) parseCLI() {
	cliOnce.Do(func() {
		flag.BoolVar(&cliProd, "P", a.cfg.Production, "Run in production mode")
		flag.BoolVar(&cliDebug, "d", a.cfg.Debug, "Enable debug mode")
		flag.IntVar(&cliPort, "p", a.cfg.Port, "Port")
		flag.Parse()
	})
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "P":
			a.cfg.Production = cliProd
		case "d":
			a.cfg.Debug = cliDebug
		case "p":
			a.cfg.Port = cliPort
		}
	})
}

// defaultInitialDirs are always created at startup; Config.InitialDirs are
// appended on top.
var defaultInitialDirs = []string{
	"data/logs",
	"data/backups",
}

// New creates an application with the given configuration.
func New(cfg Config) *App {
	if cfg.Port <= 0 {
		cfg.Port = 5007
	}
	if cfg.APIPrefix == "" {
		cfg.APIPrefix = "/api"
	}
	if cfg.Name == "" {
		cfg.Name = "OTMC Application"
	}
	if cfg.BodyLimit <= 0 {
		cfg.BodyLimit = 1 << 30 // 1GB
	}
	cfg.InitialDirs = append(append([]string{}, defaultInitialDirs...), cfg.InitialDirs...)
	return &App{cfg: cfg}
}

// Register adds models (pointers to structs) whose tables, repositories and
// REST endpoints will be generated automatically.
func (a *App) Register(models ...any) *App {
	a.models = append(a.models, models...)
	return a
}

// RegisterHandlers adds custom handler functions that can register additional
// routes on the Fiber app. Handlers are called after auto-generated CRUD routes.
func (a *App) RegisterHandlers(handlers ...HandlerFunc) *App {
	a.handlers = append(a.handlers, handlers...)
	return a
}

// Fiber returns the underlying Fiber app (available after Run starts building,
// mainly for tests and advanced customization).
func (a *App) Fiber() *fiber.App { return a.fiber }

// Store returns the database manager (available after Run starts).
func (a *App) Store() *store.Manager { return a.store }

// Run builds the schema, migrates the database, registers all routes and
// serves until SIGINT/SIGTERM. It blocks.
func (a *App) Runner() error {
	a.parseCLI()
	if a.cfg.Banner != "" {
		if bannerContent, err := os.ReadFile(a.cfg.Banner); err == nil {
			fmt.Println(string(bannerContent))
		} else {
			logger.Warn("⚠️  Could not read banner file: %v", err)
		}
	}

	logger.Info("✨ Initializing %s...", a.cfg.Name)

	if err := a.Prepare(); err != nil {
		return err
	}

	if a.cfg.Debug {
		logger.SetLevel(logger.DebugLevel)
		logger.Debug("🐛 Debug mode enabled.")
	}
	if err := a.Initializer(); err != nil {
		return err
	}

	addr := fmt.Sprintf(":%d", a.cfg.Port)
	go func() {
		logger.Info("🚀 Server starting at http://localhost%s", addr)
		if err := a.fiber.Listen(addr); err != nil {
			logger.Error("❌ otmc: server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("🛑 Shutdown signal received.")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	logger.Info("⏳ Shutting down server...")
	if err := a.fiber.ShutdownWithContext(ctx); err != nil {
		a.shutdownModules()
		return err
	}
	a.shutdownModules()
	return nil
}

// shutdownModules stops every enabled module. Safe to call multiple times.
func (a *App) shutdownModules() {
	for _, m := range a.modules {
		m.Shutdown()
	}
}

// Shutdown stops the modules started during initialization. It is called
// automatically by Runner on exit; exposed for tests and embedded use.
func (a *App) Shutdown() {
	a.shutdownModules()
}

// Prepare creates InitialDirs and configures file logging before anything else
// runs, so startup logs are captured too.
func (a *App) Prepare() error {
	for _, dir := range a.cfg.InitialDirs {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("otmc: create initial dir %q: %w", dir, err)
		}
		logger.Info("📂 Directory ready: %s", dir)
	}
	if a.cfg.FileLog != "" {
		if dir := filepath.Dir(a.cfg.FileLog); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("otmc: create log dir %q: %w", dir, err)
			}
		}
		logger.Configure(logger.WithFile(a.cfg.FileLog))
		logger.Info("📝 Logging to file: %s", a.cfg.FileLog)
	}
	return nil
}

// build performs schema parsing, DB migration and route registration.
// Exposed internally so tests can exercise it without blocking on Listen.
func (a *App) Initializer() error {
	if len(a.models) > 0 {
		logger.Info("📝 Parsing %d model(s)...", len(a.models))
		for _, m := range a.models {
			model, err := schema.Parse(m)
			if err != nil {
				return err
			}
			a.schema = append(a.schema, model)
			logger.Info("✅ Model parsed: %s (table: %s)", model.Name, model.Table)
		}
	} else {
		logger.Info("📋 No models registered.")
	}

	driver := a.cfg.Database.Driver
	if driver == "" {
		driver = "sqlite"
	}
	logger.Info("💾 Connecting to %s database...", driver)
	mgr, err := store.Open(store.Config{
		Driver: a.cfg.Database.Driver,
		DSN:    a.cfg.Database.DSN,
	})
	if err != nil {
		return err
	}
	logger.Info("✅ Database connection established.")
	a.store = mgr

	if len(a.schema) > 0 {
		logger.Info("📚  Migrating %d table(s)...", len(a.schema))
		if err := mgr.Register(a.schema...); err != nil {
			return err
		}
		for _, model := range a.schema {
			logger.Info("✅ Table %s ready.", model.Table)
		}
	}

	// Instantiate enabled modules and migrate their models before initial
	// data loads, so module tables exist when InitialData SQL runs and their
	// repositories are picked up by RegisterRoutes below.
	a.modules = a.cfg.Modules.enabled()
	if len(a.modules) > 0 {
		logger.Info("🧩 %d module(s) enabled.", len(a.modules))
		models, err := moduleModels(a.modules)
		if err != nil {
			return err
		}
		if len(models) > 0 {
			if err := mgr.Register(models...); err != nil {
				return err
			}
			for _, model := range models {
				logger.Info("✅ Module table %s ready.", model.Table)
			}
		}
	}

	// Load data files in order: init -> dev (dev mode only) -> migration (last).
	if a.cfg.InitialData != "" {
		if err := a.InitialDataLoader(mgr); err != nil {
			return err
		}
	}
	if a.cfg.DevData != "" {
		if a.cfg.Production {
			logger.Info("📋 Skipping dev data files (production mode).")
		} else if err := a.sqlDataLoader(mgr, a.cfg.DevData, "dev data"); err != nil {
			return err
		}
	}
	if a.cfg.MigrationData != "" {
		if err := a.sqlDataLoader(mgr, a.cfg.MigrationData, "migration data"); err != nil {
			return err
		}
	}

	logger.Info("🧩 Initializing web server...")
	a.fiber = fiber.New(fiber.Config{
		AppName:      a.cfg.Name,
		BodyLimit:    a.cfg.BodyLimit,
		IdleTimeout:  30 * time.Second,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	})
	a.fiber.Use(recover.New())
	a.fiber.Use(func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		logger.Request(c.Method(), c.OriginalURL(), c.Response().StatusCode(), time.Since(start), c.IP())
		return err
	})
	a.fiber.Use(cors.New(cors.Config{
		AllowOriginsFunc: func(origin string) bool { return true },
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization,X-Request-ID",
		AllowCredentials: true,
	}))

	a.fiber.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "app": a.cfg.Name})
	})

	logger.Info("🌐 Registering API routes under %s...", a.cfg.APIPrefix)
	handlers.RegisterRoutes(a.fiber, a.cfg.APIPrefix, mgr.Repositories())
	logger.Info("✅ API routes registered.")

	// Register custom handlers if any
	if len(a.handlers) > 0 {
		logger.Info("🔧 Registering %d custom handler(s)...", len(a.handlers))
		for _, handler := range a.handlers {
			handler(a.fiber, a.cfg.APIPrefix, mgr)
		}
		logger.Info("✅ Custom handlers registered.")
	}

	// Built-in file endpoints; mounted after custom handlers so apps
	// can override them via RegisterHandlers.
	handlers.FileRoutesRegister(a.fiber, a.cfg.APIPrefix, a.cfg.UploadDir, a.cfg.FileResolver, a.cfg.FileUploadHook)
	handlers.UploadStaticRegister(a.fiber, a.cfg.UploadDir)

	// Setup modules after custom handlers so module routes can rely on the
	// store being fully wired; module models were already migrated above.
	for _, m := range a.modules {
		logger.Info("🧩 Setting up module: %s", m.Name())
		if err := m.Setup(a.fiber, a.cfg.APIPrefix, mgr); err != nil {
			a.shutdownModules()
			return fmt.Errorf("otmc: setup module %s: %w", m.Name(), err)
		}
	}

	// Serve the built frontend last so API and custom routes always win.
	handlers.StaticRegister(a.fiber, a.cfg.StaticDir, a.cfg.Production)

	return nil
}

// InitialDataLoader loads and executes SQL files matching the InitialData pattern.
func (a *App) InitialDataLoader(mgr *store.Manager) error {
	return a.sqlDataLoader(mgr, a.cfg.InitialData, "initial data")
}

// sqlDataLoader loads and executes SQL files matching the given pattern.
func (a *App) sqlDataLoader(mgr *store.Manager, pattern, label string) error {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to glob %s pattern: %w", label, err)
	}
	if len(matches) == 0 {
		logger.Info("📋 No %s files found matching %s", label, pattern)
		return nil
	}

	logger.Info("📦 Loading %d %s file(s)...", len(matches), label)
	for _, file := range matches {
		sqlContent, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("failed to read %s file %s: %w", label, file, err)
		}
		if err := mgr.GormDB().Exec(string(sqlContent)).Error; err != nil {
			return fmt.Errorf("failed to execute %s from %s: %w", label, file, err)
		}
		logger.Info("✅ %s loaded from %s", label, file)
	}
	return nil
}
