package roles

import (
	"database/sql"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"weak"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// toRoles is every relation from an auth collection's accounts to roles, whatever its name.
func toRoles(c *core.Collection) (out []*core.RelationField) {
	if !c.IsAuth() {
		return nil
	}
	for _, f := range c.Fields {
		if r, ok := f.(*core.RelationField); ok && r.CollectionId == RolesId {
			out = append(out, r)
		}
	}
	return out
}

func shown(r *core.RelationField) bool { return !r.Hidden }

// guardField keeps every relation from an account to its roles hidden. PocketBase refuses a hidden field from anyone but
// a superuser. Shown, it would let whoever may edit an account, usually its owner, give it any role.
func guardField(app core.App) {
	app.OnCollectionValidate().BindFunc(func(e *core.CollectionEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		fields := toRoles(e.Collection)
		if len(fields) > 0 && e.Collection.Name == core.CollectionNameSuperusers {
			return validation.Errors{"fields": validation.NewError("roles_superusers", "Superusers can do everything and can't have roles.")}
		}
		if i := slices.IndexFunc(fields, shown); i >= 0 {
			return validation.Errors{"fields": validation.NewError("roles_hidden", fmt.Sprintf("The field %q must stay hidden: otherwise anyone who may edit an account can give it roles.", fields[i].Name))}
		}
		return nil
	})

	// an import saves without that check, and so can code
	hide := &hook.Handler[*core.CollectionEvent]{Id: "__rolesHide__", Priority: 1000, Func: func(e *core.CollectionEvent) error {
		for _, f := range toRoles(e.Collection) {
			if shown(f) {
				f.Hidden = true
				e.App.Logger().Warn("roles: hid a field that has to stay hidden: accounts could have given themselves roles",
					"collection", e.Collection.Name, "field", f.Name)
			}
		}
		return e.Next()
	}}
	app.OnCollectionCreateExecute().Bind(hide)
	app.OnCollectionUpdateExecute().Bind(hide)

	// and with this extension off nothing checks at all
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		accounts, err := e.App.FindAllCollections(core.CollectionTypeAuth)
		if err != nil {
			return err
		}
		for _, c := range accounts {
			if !slices.ContainsFunc(toRoles(c), shown) {
				continue
			}
			if err := e.App.SaveNoValidate(c); err != nil { // hides it, as above
				return fmt.Errorf("roles: hide the roles of %s: %w", c.Name, err)
			}
		}
		return e.Next()
	})
}

// guardRequests drops what anyone but a superuser sends for an account's roles, also when the field isn't hidden. It
// runs before the app's own hooks, which may give an account roles.
func guardRequests(app core.App) {
	drop := &hook.Handler[*core.RecordRequestEvent]{Id: "__rolesRequests__", Priority: -1000, Func: func(e *core.RecordRequestEvent) error {
		if !e.HasSuperuserAuth() {
			for _, f := range toRoles(e.Record.Collection()) {
				e.Record.Set(f.Name, e.Record.Original().Get(f.Name))
			}
		}
		return e.Next()
	}}
	app.OnRecordCreateRequest().Bind(drop)
	app.OnRecordUpdateRequest().Bind(drop)
}

// assigning is the context key for the account whose roles Assign is saving: they're written even when they are the
// ones the account was loaded with.
type assigning struct{}

// known is the roles the database had when each account object was last saved: a record's Original stays what it was
// loaded with, so an object that is saved twice would look changed the second time. By object, for as long as it lives.
var known sync.Map // weak.Pointer[core.Record] → map[string][]string, by field

func remember(r *core.Record, fields []*core.RelationField) {
	has := map[string][]string{}
	for _, f := range fields {
		has[f.Name] = r.GetStringSlice(f.Name)
	}
	key := weak.Make(r)
	if _, there := known.Swap(key, has); !there {
		runtime.AddCleanup(r, func(key weak.Pointer[core.Record]) { known.Delete(key) }, key)
	}
}

// before is what the account's field had in the database, as far as this object knows.
func before(r, original *core.Record, field string) []string {
	if has, ok := known.Load(weak.Make(r)); ok {
		if v, ok := has.(map[string][]string)[field]; ok {
			return v
		}
	}
	return original.GetStringSlice(field)
}

// keepCurrent makes a save that doesn't change an account's roles leave the ones the database has. PocketBase writes every
// field of a record as it was loaded, so an account that saves itself while a superuser takes a role away would get it back.
func keepCurrent(app core.App) {
	app.OnRecordUpdateExecute().Bind(&hook.Handler[*core.RecordEvent]{
		Id: "__rolesKeepCurrent__", Priority: 1000, // innermost: other hooks may still change them
		Func: func(e *core.RecordEvent) error {
			all := toRoles(e.Record.Collection())
			if len(all) == 0 {
				return e.Next()
			}
			outer, r := e.App, e.Record
			var unchanged []*core.RelationField
			was := map[string][]string{}
			if outer.Context().Value(assigning{}) != r {
				original := r.Original()
				for _, f := range all {
					if had := before(r, original, f.Name); slices.Equal(r.GetStringSlice(f.Name), had) {
						was[f.Name] = had
						unchanged = append(unchanged, f)
					}
				}
			}
			if len(unchanged) == 0 {
				err := e.Next()
				// in a transaction that is undone later, they'd still have to be written the next time
				if err == nil && !outer.IsTransactional() {
					remember(r, all)
				}
				return err
			}
			// reading and writing in one transaction: PocketBase runs one of those at a time
			defer func() { e.App = outer }()
			err := outer.RunInTransaction(func(tx core.App) error {
				now, err := tx.FindRecordById(r.Collection(), fmt.Sprint(r.LastSavedPK()))
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if now != nil {
					for _, f := range unchanged {
						r.SetRaw(f.Name, now.GetRaw(f.Name))
					}
				}
				e.App = tx
				return e.Next()
			})
			if err != nil { // so another try sees them unchanged again
				for _, f := range unchanged {
					r.SetRaw(f.Name, was[f.Name])
				}
				return err
			}
			if len(unchanged) == len(all) || !outer.IsTransactional() {
				remember(r, all)
			}
			return nil
		},
	})
}
