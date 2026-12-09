/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package app

import (
	"fmt"
	"reflect"

	"github.com/otmc-sw/rest/app/schema"
	"github.com/otmc-sw/rest/module"
	"github.com/otmc-sw/rest/module/document"
	"github.com/otmc-sw/rest/module/llm"
	"github.com/otmc-sw/rest/module/migration"
)

// Modules selects the built-in OTMC modules to enable. A nil field disables
// the module; a non-nil (possibly zero) config enables it with defaults:
//
//	app.New(app.Config{
//	    Modules: app.Modules{
//	        Document:   &document.Config{},
//	        LLM:        &llm.Config{TemplateResolver: ...},
//	        Migration:  &migration.Config{FilenamePrefix: "myapp"},
//	    },
//	})
type Modules struct {
	Document  *document.Config
	LLM       *llm.Config
	Migration *migration.Config
}

// enabledModules instantiates the configured modules.
func (ms Modules) enabled() []module.Module {
	var mods []module.Module
	if ms.Document != nil {
		mods = append(mods, document.New(*ms.Document))
	}
	if ms.LLM != nil {
		mods = append(mods, llm.New(*ms.LLM))
	}
	if ms.Migration != nil {
		mods = append(mods, migration.New(*ms.Migration))
	}
	return mods
}

// moduleModels collects the models declared by all enabled modules,
// deduplicated by Go type (several modules may share module.Setting).
func moduleModels(mods []module.Module) ([]*schema.Model, error) {
	var out []*schema.Model
	seen := map[reflect.Type]bool{}
	for _, m := range mods {
		for _, raw := range m.Models() {
			t := reflect.TypeOf(raw)
			if t == nil {
				continue
			}
			if t.Kind() == reflect.Ptr {
				t = t.Elem()
			}
			if seen[t] {
				continue
			}
			seen[t] = true
			sm, err := schema.Parse(raw)
			if err != nil {
				return nil, fmt.Errorf("otmc: parse %s module model: %w", m.Name(), err)
			}
			out = append(out, sm)
		}
	}
	return out, nil
}
