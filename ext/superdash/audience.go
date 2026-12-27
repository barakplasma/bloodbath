package superdash

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	kvv1 "pocketone.dev/ext/contracts/kv/v1"
)

// audienceName is the kv/v1 value with the ids of the auth collections whose accounts may sign in, besides superusers.
// It has ids because a collection can be renamed.
const audienceName = "_superdash/sign-in"

func audience(app core.App) ([]string, error) {
	var ids []string
	_, err := kvv1.GetObject(app, audienceName, &ids)
	return ids, err
}

// SetSignIn lets the accounts of an auth collection sign in to Superdash, or stops them, those who are signed in
// included. A superuser does the same with the Superdash switch on the collection's Sign-in tab.
func SetSignIn(app core.App, collection *core.Collection, on bool) error {
	return app.RunInTransaction(func(tx core.App) error {
		ids, err := audience(tx)
		if err != nil || slices.Contains(ids, collection.Id) == on {
			return err
		}
		if on {
			ids = append(ids, collection.Id)
		} else {
			ids = slices.DeleteFunc(ids, func(id string) bool { return id == collection.Id })
		}
		return kvv1.SetObject(tx, audienceName, ids)
	})
}

// audience is who may sign in now, in the order they were let in. Nobody but superusers when it can't be read.
func (d *dash) audience() []string {
	ids, err := audience(d.app)
	if err != nil {
		d.app.Logger().Error("superdash: reading who may sign in", "error", err)
		return nil
	}
	return ids
}

func (d *dash) allows(c *core.Collection) bool {
	return c.Name == core.CollectionNameSuperusers || slices.Contains(d.audience(), c.Id)
}
