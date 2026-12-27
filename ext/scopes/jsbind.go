package scopes

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/extkit/js"
)

//go:embed jsbind.d.ts
var jsTypes string

// TypeScript implements [js.Typer]: $scopes's declarations, for types.d.ts.
func (*Extension) TypeScript() string { return jsTypes }

// BindJS implements [extkit.JSBinder]: $scopes in the app's pb_hooks and page code, over whatever provides scopes/v1.
func (*Extension) BindJS(app core.App, rt js.Runtime) {
	obj := rt.NewObject()
	err := errors.Join(
		obj.Set("declare", js.NativeFunc(func(c js.Call) (any, error) {
			list, err := parse(c.Arg(0), c.Arg(1))
			if err == nil {
				file, at := js.Place(c)
				err = callsOf(app).declare(app, file, at, list)
			}
			return nil, jsErr("declare", err)
		})),
		obj.Set("can", js.Blocking{Funcs: func(ctx context.Context, auth *core.Record, scope string, value ...string) (bool, error) {
			if len(value) > 0 {
				if value[0] == "" { // nothing isn't every value
					return false, nil
				}
				scope = granttypesv1.JoinScope(scope, value[0])
			}
			can, err := scopesv1.Can(extkit.AppFor(ctx, app), auth, scope)
			return can, jsErr("can", err)
		}}),
		obj.Set("values", js.Blocking{Funcs: func(ctx context.Context, auth *core.Record, scope string) (map[string]any, error) {
			values, all, err := valuesOf(extkit.AppFor(ctx, app), auth, scope)
			return map[string]any{"values": values, "all": all}, jsErr("values", err)
		}}),
		obj.Set("require", func(scope string) any { return Require(scope) }),
		obj.Set("list", func() []map[string]any {
			all := scopesv1.List(app)
			out := make([]map[string]any, len(all))
			for i, s := range all {
				out[i] = asJS(s)
			}
			return out
		}),
		rt.Set("$scopes", obj))
	if err != nil {
		panic(fmt.Errorf("scopes: bind JS: %w", err))
	}
}

func asJS(s scopesv1.Scope) map[string]any {
	list := func(l []string) []string { return append([]string{}, l...) }
	var values any
	if s.Values != nil {
		values = s.Values.Description
	}
	return map[string]any{"name": s.Name, "label": s.Label, "description": s.Description, "group": s.Group, "extension": s.Extension,
		"for": list(s.For), "paths": list(s.Paths), "methods": list(s.Methods), "collections": list(s.Collections), "values": values,
		"assignable": s.Assignable()}
}

// valuesOf is which values of a scope the account may act on: all of them, or those its token is limited to.
func valuesOf(app core.App, auth *core.Record, scope string) (values []string, all bool, err error) {
	values = []string{}
	limit, limited := extkit.AuthLimit(auth)
	if !limited || scopesv1.Within(auth, scope) {
		all, err = scopesv1.Can(app, auth, scope)
		return values, all, err
	}
	held, _ := granttypesv1.ValuesOf(limit, scope)
	for _, v := range held {
		can, err := scopesv1.Can(app, auth, granttypesv1.JoinScope(scope, v))
		if err != nil {
			return values, false, err
		}
		if can {
			values = append(values, v)
		}
	}
	return values, false, nil
}

// Require is a middleware for a route that takes a scope: it refuses a request that isn't signed in, and an account that
// doesn't hold the scope or is limited to others. For a scope with values, some of them are enough: the route checks the
// one it's about.
func Require(scope string) *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id: "scopesRequire_" + scope,
		Func: func(e *core.RequestEvent) error {
			if e.Auth == nil {
				return e.UnauthorizedError("The request requires valid authorization.", nil)
			}
			values, all, err := valuesOf(e.App, e.Auth, scope)
			if err != nil {
				return e.InternalServerError("", err)
			}
			if !all && len(values) == 0 {
				return e.Error(http.StatusForbidden, "This account or its token doesn't have the "+scope+" scope.", nil)
			}
			return e.Next()
		},
	}
}

// calls is what the app's JS declares, by where. Page code runs again from the start when a file of it changes, while the
// app keeps running, and then what it declared before doesn't count.
type calls struct {
	mu   sync.Mutex
	list []call
}

type call struct {
	file, at string
	run      int
	scopes   []scopesv1.Scope
}

func callsOf(app core.App) *calls {
	return app.Store().GetOrSet("ext/scopes.calls", func() any { return &calls{} }).(*calls)
}

func (c *calls) declare(app core.App, file, at string, scopes []scopesv1.Scope) error {
	from := file
	if from != "" && !strings.HasPrefix(from, "pb_") {
		from = "pb_pages/" + from
	}
	for i := range scopes {
		scopes[i].From = from
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := call{file, at, js.RunOf(app, file), scopes}
	next := make([]call, 0, len(c.list)+1)
	for _, old := range c.list {
		if old.file == file && (old.at == at || old.run != now.run) {
			continue // the same call again, or this file as it was
		}
		if old.run != js.RunOf(app, old.file) { // may have moved here
			old.scopes = slices.DeleteFunc(slices.Clone(old.scopes), func(s scopesv1.Scope) bool {
				return slices.ContainsFunc(scopes, func(n scopesv1.Scope) bool { return n.Name == s.Name })
			})
		}
		next = append(next, old)
	}
	next = append(next, now)
	var all []scopesv1.Scope
	for _, x := range next {
		all = append(all, x.scopes...)
	}
	if err := scopesv1.DeclareApp(app, "$scopes.declare", all...); err != nil {
		return err
	}
	c.list = next
	return nil
}

// parse reads { 'posts:publish': 'Publish posts', posts: { label: 'Edit posts', description: '...', for: ['users'] } }, in its
// order, refusing a key it doesn't know.
func parse(named, options js.Value) (list []scopesv1.Scope, err error) {
	group := ""
	if o := options.Object(); o != nil {
		for _, key := range o.Keys() {
			if key != "group" {
				return nil, fmt.Errorf("there is no option %q, only group", key)
			}
		}
		if g := o.Get("group"); !g.Nullish() {
			group = g.String()
		}
	}
	o := named.Object()
	if _, isList := named.Export().([]any); o == nil || isList {
		return nil, errors.New("give it an object of names and what each lets someone do, such as { 'posts:publish': 'Publish posts' }")
	}
	for _, name := range o.Keys() {
		s := scopesv1.Scope{Name: name, Group: group}
		switch v := o.Get(name).Export().(type) {
		case string:
			s.Label = v
		case map[string]any:
			if err := read(&s, v); err != nil {
				return nil, fmt.Errorf("the scope %q: %w", name, err)
			}
		}
		if s.Label == "" {
			return nil, fmt.Errorf("say what %q lets someone do", name)
		}
		list = append(list, s)
	}
	return list, nil
}

func read(s *scopesv1.Scope, from map[string]any) error {
	texts := map[string]*string{"label": &s.Label, "description": &s.Description}
	lists := map[string]*[]string{"for": &s.For, "paths": &s.Paths, "methods": &s.Methods, "collections": &s.Collections}
	for key, v := range from {
		if v == nil {
			continue
		}
		if to := lists[key]; to != nil {
			items, ok := v.([]any)
			for _, item := range items {
				text, isText := item.(string)
				ok = ok && isText
				*to = append(*to, text)
			}
			if !ok {
				return fmt.Errorf("%s must be a list of strings", key)
			}
			continue
		}
		text, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", key)
		}
		switch to := texts[key]; {
		case to != nil:
			*to = text
		case key == "values":
			s.Values = &scopesv1.Values{Description: text}
		default:
			return fmt.Errorf("there is no %q: it can have label, description, for, paths, methods, collections and values", key)
		}
	}
	for i, m := range s.Methods {
		s.Methods[i] = strings.ToUpper(strings.TrimSpace(m))
	}
	return nil
}

func jsErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("$scopes.%s: %w", op, err)
}
