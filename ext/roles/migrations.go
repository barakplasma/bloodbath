package roles

import (
	"fmt"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
)

// The extension's collection. Its id never changes: accounts' `roles` fields point at it.
const (
	RolesCollection = "_roles_roles"
	RolesId         = "pbc_roles_roles"
)

// many is how many roles an account can have.
const many = 999

// Migrations implements [extkit.Migrator].
func (*Extension) Migrations() []extkit.Migration {
	return []extkit.Migration{{Name: "0001_roles", Up: createRoles, Down: dropRoles}}
}

func createRoles(tx core.App) error {
	roles := core.NewBaseCollection(RolesCollection, RolesId)
	roles.System = true // no rename, no delete, and no API rules: superusers only
	roles.Fields.Add(
		&core.TextField{Id: "rlrl_name", Name: "name", Required: true, Presentable: true, Max: 100, Pattern: `^[a-z][a-z0-9_-]*$`},
		&core.TextField{Id: "rlrl_label", Name: "label", Max: 200},
		&core.TextField{Id: "rlrl_description", Name: "description", Max: 1000},
		&core.JSONField{Id: "rlrl_scopes", Name: "scopes", Help: `The names of the scopes it gives, such as ["posts:publish"].`},
	)
	roles.Fields.Add(
		&core.AutodateField{Id: "rlrl_created", Name: "created", OnCreate: true},
		&core.AutodateField{Id: "rlrl_updated", Name: "updated", OnCreate: true, OnUpdate: true},
	)
	roles.AddIndex("idx_roles_roles_name", true, "name", "")
	if err := tx.Save(roles); err != nil {
		return fmt.Errorf("create %s: %w", RolesCollection, err)
	}
	return nil
}

// checkScopes refuses a role whose scopes aren't a list of names.
func checkScopes(app core.App) {
	app.OnRecordValidate(RolesCollection).BindFunc(func(e *core.RecordEvent) error {
		var names []string
		if err := e.Record.UnmarshalJSONField("scopes", &names); err != nil {
			return validation.Errors{"scopes": validation.NewError("roles_scopes", `Must be a list of names, such as ["posts:publish"].`)}
		}
		for _, name := range names {
			if err := scopesv1.CheckName(name); err != nil {
				return validation.Errors{"scopes": validation.NewError("roles_scopes", err.Error()+".")}
			}
		}
		return e.Next()
	})
}

// dropRoles takes the `roles` fields off the accounts too. It fails while an API rule uses one.
func dropRoles(tx core.App) error {
	accounts, err := tx.FindAllCollections(core.CollectionTypeAuth)
	if err != nil {
		return err
	}
	for _, c := range accounts {
		if !hasRoles(c) {
			continue
		}
		c.Fields.RemoveByName(rolesv1.Field)
		if err := tx.Save(c); err != nil {
			return fmt.Errorf("take roles off %s: %w", c.Name, err)
		}
	}
	c, err := tx.FindCollectionByNameOrId(RolesId)
	if err != nil {
		return err
	}
	c.System = false // a system collection can't be deleted
	if err := tx.SaveNoValidate(c); err != nil {
		return err
	}
	return tx.Delete(c)
}

// hasRoles reports whether the collection's accounts can have roles. A field of the app's own that is called roles
// doesn't count: its accounts may be able to change it.
func hasRoles(c *core.Collection) bool {
	f, ok := c.Fields.GetByName(rolesv1.Field).(*core.RelationField)
	return ok && c.IsAuth() && f.CollectionId == RolesId
}

func turnOn(tx core.App, name string) error {
	c, err := tx.FindCollectionByNameOrId(name)
	if err != nil {
		return fmt.Errorf("there is no collection %q", name)
	}
	if !c.IsAuth() || c.Name == core.CollectionNameSuperusers {
		return fmt.Errorf("%s can't have roles: name an auth collection other than %s", c.Name, core.CollectionNameSuperusers)
	}
	if hasRoles(c) {
		return nil
	}
	if c.Fields.GetByName(rolesv1.Field) != nil {
		return fmt.Errorf("%s has a field %q of its own: rename it first", c.Name, rolesv1.Field)
	}
	c.Fields.Add(&core.RelationField{Id: "roles_of_account", Name: rolesv1.Field, CollectionId: RolesId, MaxSelect: many, Hidden: true,
		Help: "What the account may do. Only superusers can see or change it."})
	return tx.Save(c)
}
