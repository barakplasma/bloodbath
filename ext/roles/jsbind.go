package roles

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/js"
)

//go:embed jsbind.d.ts
var jsTypes string

// TypeScript implements [js.Typer]: $roles's declarations, for types.d.ts.
func (*Extension) TypeScript() string { return jsTypes }

// BindJS implements [extkit.JSBinder]: $roles in the app's pb_hooks, pb_migrations and page code, over whatever provides
// roles/v1. Inside a transaction, such as a migration's, a call is part of it.
func (*Extension) BindJS(app core.App, rt js.Runtime) {
	roles := func(ctx context.Context) (rolesv1.Roles, core.App) {
		return rolesv1.Contract.Must(app), extkit.AppFor(ctx, app)
	}
	ns := map[string]any{
		"names": func(ctx context.Context, account *core.Record) ([]string, error) {
			r, app := roles(ctx)
			names, err := r.Names(app, account)
			return names, jsErr("names", err)
		},
		"define": func(ctx context.Context, setup map[string]any) error {
			s, err := parseSetup(setup)
			if err != nil {
				return jsErr("define", err)
			}
			r, app := roles(ctx)
			return jsErr("define", r.Define(app, s))
		},
		"assign": func(ctx context.Context, account *core.Record, names []string) error {
			r, app := roles(ctx)
			return jsErr("assign", r.Assign(app, account, names))
		},
	}
	obj := rt.NewObject()
	var err error
	for name, fn := range ns {
		err = errors.Join(err, obj.Set(name, js.Blocking{Funcs: fn}))
	}
	if err = errors.Join(err, rt.Set("$roles", obj)); err != nil {
		panic(fmt.Errorf("roles: bind JS: %w", err))
	}
}

// parseSetup refuses a key it doesn't know, so a misspelled one isn't lost.
func parseSetup(setup map[string]any) (s rolesv1.Setup, err error) {
	raw, err := json.Marshal(setup)
	if err != nil {
		return s, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	err = d.Decode(&s)
	return s, err
}

func jsErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("$roles.%s: %w", op, err)
}
