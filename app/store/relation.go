/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"gorm.io/gorm"

	"github.com/otmc-sw/rest/app/schema"
)

// relationInput pairs a relation definition with its raw JSON value.
type relationInput struct {
	rel *schema.Relation
	raw json.RawMessage
}

// splitRelations removes relation fields from a JSON request body so the
// remainder can be unmarshalled into the model struct (relations are not
// plain columns). Returns the scalar body and the extracted inputs.
func splitRelations(m *schema.Model, body []byte) ([]byte, []relationInput) {
	if len(m.Relations) == 0 {
		return body, nil
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return body, nil
	}
	var inputs []relationInput
	changed := false
	for _, rel := range m.Relations {
		for _, key := range []string{rel.JSONName, schema.Snake(rel.Name)} {
			if v, ok := raw[key]; ok {
				inputs = append(inputs, relationInput{rel: rel, raw: v})
				delete(raw, key)
				changed = true
				break
			}
		}
	}
	if !changed {
		return body, nil
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return body, nil
	}
	return out, inputs
}

// relationByKey finds the relation matching a JSON body key.
func (r *Repository) relationByKey(key string) *schema.Relation {
	for _, rel := range r.model.Relations {
		if rel.JSONName == key || schema.Snake(rel.Name) == key {
			return rel
		}
	}
	return nil
}

// withPreloads returns a query that preloads every relation tagged
// `otmc:"preload"`.
func (r *Repository) withPreloads(q *gorm.DB) *gorm.DB {
	for _, rel := range r.model.Relations {
		if rel.Preload {
			q = q.Preload(rel.Name)
		}
	}
	return q
}

// preloadInstance reloads a single record with its preloaded relations so
// write responses include them.
func (r *Repository) preloadInstance(ctx context.Context, inst any) {
	hasPreload := false
	for _, rel := range r.model.Relations {
		if rel.Preload {
			hasPreload = true
			break
		}
	}
	if !hasPreload || r.model.Primary == nil {
		return
	}
	ev := reflect.ValueOf(inst).Elem()
	fv := ev.FieldByName(r.model.Primary.GoName)
	if !fv.IsValid() {
		return
	}
	r.withPreloads(r.db.WithContext(ctx).Table(r.model.Table)).First(inst, fv.Interface())
}

// applyRelations resolves relation inputs and replaces the associations on
// the given (already persisted) record.
func (r *Repository) applyRelations(ctx context.Context, inst any, inputs []relationInput) error {
	for _, in := range inputs {
		slice, err := r.resolveRelation(ctx, in.rel, in.raw)
		if err != nil {
			return err
		}
		if err := r.db.WithContext(ctx).Model(inst).Association(in.rel.Name).Replace(slice); err != nil {
			return fmt.Errorf("otmc: set relation %q: %w", in.rel.Name, err)
		}
	}
	return nil
}

// resolveRelation converts a JSON value (scalar or array of scalars) into a
// slice of related model instances. Each element is resolved by the related
// model's primary key first, then by its unique string fields (e.g. a role
// "name").
func (r *Repository) resolveRelation(ctx context.Context, rel *schema.Relation, raw json.RawMessage) (any, error) {
	if r.mgr == nil {
		return nil, fmt.Errorf("otmc: relation %q cannot be resolved", rel.Name)
	}
	repo := r.mgr.Repository(rel.Type)
	if repo == nil {
		return nil, fmt.Errorf("otmc: relation %q target %s is not a registered model", rel.Name, rel.Type.Name())
	}
	var elems []json.RawMessage
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &elems); err != nil {
			return nil, &ValidationError{Field: rel.JSONName, Msg: "must be an array"}
		}
	} else {
		elems = []json.RawMessage{trimmed}
	}
	slice := reflect.New(reflect.SliceOf(rel.Type)).Elem()
	for _, e := range elems {
		elem, err := r.resolveRelationElem(ctx, repo, rel, e)
		if err != nil {
			return nil, err
		}
		slice = reflect.Append(slice, reflect.ValueOf(elem).Elem())
	}
	return slice.Interface(), nil
}

// resolveRelationElem finds one related record for a scalar JSON value.
func (r *Repository) resolveRelationElem(ctx context.Context, repo *Repository, rel *schema.Relation, raw json.RawMessage) (any, error) {
	s := rawToString(raw)
	elem := reflect.New(rel.Type).Interface()
	if id, err := repo.ParseID(s); err == nil {
		if res := repo.base(ctx).Where(repo.pkCond(), id).First(elem); res.Error == nil {
			return elem, nil
		}
	}
	for _, f := range repo.Model().Fields {
		if !f.Unique || f.Kind != reflect.String {
			continue
		}
		elem = reflect.New(rel.Type).Interface()
		if res := repo.base(ctx).Where(repo.quote(f.DBName)+" = ?", s).First(elem); res.Error == nil {
			return elem, nil
		}
	}
	return nil, &ValidationError{Field: rel.JSONName, Msg: fmt.Sprintf("cannot resolve %q", s)}
}
