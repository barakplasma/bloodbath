package roles

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/list"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
)

// store is roles/v1 over the extension's collection. It keeps nothing in memory, so a change counts from the next call.
type store struct{}

var _ rolesv1.Roles = store{}

// rolesOf is the ids of an account's roles.
func rolesOf(account *core.Record) []any {
	if account == nil || !hasRoles(account.Collection()) {
		return nil
	}
	return list.ToInterfaceSlice(account.GetStringSlice(rolesv1.Field))
}

// scopesOf is the scopes the account's roles give it, a source for scopes/v1.
func scopesOf(app core.App, account *core.Record) ([]string, error) {
	ids := rolesOf(account)
	if len(ids) == 0 {
		return nil, nil
	}
	var names []string
	err := app.DB().Select("j.value").Distinct(true).
		From(RolesCollection+" r").
		InnerJoin("json_each(CASE WHEN json_valid([[r.scopes]]) THEN [[r.scopes]] ELSE '[]' END) j", nil).
		Where(dbx.In("r.id", ids...)).AndWhere(dbx.HashExp{"j.type": "text"}).
		Column(&names)
	return names, err
}

func (store) Collections(app core.App) ([]string, error) {
	all, err := app.FindAllCollections(core.CollectionTypeAuth)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, c := range all {
		if hasRoles(c) {
			names = append(names, c.Name)
		}
	}
	return names, nil
}

func (store) Names(app core.App, account *core.Record) ([]string, error) {
	return listed(app, account, "[[name]]")
}

func (store) Labels(app core.App, account *core.Record) ([]string, error) {
	return listed(app, account, "COALESCE(NULLIF([[label]], ''), [[name]])")
}

// listed is one value of each of the account's roles, sorted.
func listed(app core.App, account *core.Record, value string) ([]string, error) {
	found := []string{}
	ids := rolesOf(account)
	if len(ids) == 0 {
		return found, nil
	}
	err := app.DB().Select(value + " AS [[value]]").From(RolesCollection).Where(dbx.In("id", ids...)).OrderBy("value").Column(&found)
	return found, err
}

// byName is the roles by name.
func byName(app core.App) (map[string]*core.Record, error) {
	records, err := app.FindAllRecords(RolesId)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*core.Record, len(records))
	for _, r := range records {
		out[r.GetString("name")] = r
	}
	return out, nil
}

func (store) Define(app core.App, setup rolesv1.Setup) error {
	declared, _ := scopesv1.Declared(app)
	return app.RunInTransaction(func(tx core.App) error {
		roles, err := byName(tx)
		if err != nil {
			return err
		}
		c, err := tx.FindCachedCollectionByNameOrId(RolesId)
		if err != nil {
			return err
		}
		for _, role := range setup.Roles {
			if roles[role.Name] != nil {
				continue
			}
			for _, name := range role.Scopes {
				if strings.HasSuffix(name, extkit.AllSuffix) && !slices.ContainsFunc(declared, func(s scopesv1.Scope) bool { return s.Name == name }) {
					return fmt.Errorf("the role %q: there is no scope %q: only an extension's ends in %s, and no extension that is on declares it", role.Name, name, extkit.AllSuffix)
				}
			}
			r := core.NewRecord(c)
			r.Load(map[string]any{"name": role.Name, "label": role.Label, "description": role.Description, "scopes": append([]string{}, role.Scopes...)})
			if err := tx.Save(r); err != nil {
				return fmt.Errorf("the role %q: %w", role.Name, err)
			}
			roles[role.Name] = r
		}
		for _, name := range setup.Collections {
			if err := turnOn(tx, name); err != nil {
				return err
			}
		}
		return nil
	})
}

func (store) Assign(app core.App, account *core.Record, names []string) error {
	if account == nil {
		return errors.New("there is no account to give roles to")
	}
	if c := account.Collection(); !hasRoles(c) {
		return fmt.Errorf("accounts of %s can't have roles: turn them on for it first", c.Name)
	}
	roles, err := byName(app)
	if err != nil {
		return err
	}
	ids := make([]string, len(names))
	for i, name := range names {
		r := roles[name]
		if r == nil {
			return fmt.Errorf("there is no role %q", name)
		}
		ids[i] = r.Id
	}
	account.Set(rolesv1.Field, ids)
	return app.WithContext(context.WithValue(app.Context(), assigning{}, account)).Save(account)
}
