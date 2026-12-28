package core_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

// storedRecordFiles lists the files in the record dir (without thumbs and attrs).
func storedRecordFiles(t *testing.T, app core.App, record *core.Record) []string {
	t.Helper()

	fsys, err := app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()

	prefix := record.BaseFilesPath() + "/"
	objects, err := fsys.List(prefix)
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, obj := range objects {
		name := strings.TrimPrefix(obj.Key, prefix)
		if !strings.Contains(name, "/") && !strings.HasSuffix(name, ".attrs") {
			names = append(names, name)
		}
	}
	return names
}

// checkOnlyReferencedFiles fails if the stored files differ from the ones in the db row.
func checkOnlyReferencedFiles(t *testing.T, app core.App, record *core.Record, field string) {
	t.Helper()

	latest, err := app.FindRecordById(record.Collection().Id, record.Id)
	if err != nil {
		t.Fatal(err)
	}
	referenced := map[string]bool{}
	for _, name := range latest.GetStringSlice(field) {
		referenced[name] = true
	}

	stored := storedRecordFiles(t, app, record)
	orphans := 0
	for _, name := range stored {
		if referenced[name] {
			delete(referenced, name)
		} else {
			orphans++
		}
	}
	if orphans > 0 {
		t.Errorf("%d of the %d stored files belong to no record", orphans, len(stored))
	}
	if len(referenced) > 0 {
		t.Errorf("the record points at files missing from the storage: %v", referenced)
	}
}

// newFilesRecord creates a record with one initial file in the specified field.
func newFilesRecord(t *testing.T, app core.App, field string) *core.Record {
	t.Helper()

	collection := core.NewBaseCollection("files_test")
	collection.Fields.Add(
		&core.TextField{Name: "title"},
		&core.FileField{Name: "file", MaxSelect: 1},
		&core.FileField{Name: "many", MaxSelect: 99},
	)
	if err := app.Save(collection); err != nil {
		t.Fatal(err)
	}

	record := core.NewRecord(collection)
	record.Set("title", "initial")
	record.Set(field, newTestFile(t, "initial.txt"))
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	return record
}

func newTestFile(t *testing.T, name string) *filesystem.File {
	t.Helper()

	f, err := filesystem.NewFileFromBytes([]byte(name), name)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// runParallel starts workers goroutines that each call fn rounds times.
func runParallel(t *testing.T, workers, rounds int, fn func(worker, round int) error) {
	t.Helper()

	var wg sync.WaitGroup
	start := make(chan struct{})
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for r := range rounds {
				if err := fn(w, r); err != nil {
					t.Errorf("worker %d round %d: %v", w, r, err)
				}
			}
		}()
	}
	close(start)
	wg.Wait()
}

func TestFileFieldParallelReplace(t *testing.T) {
	errRollback := errors.New("rollback")

	replace := func(t *testing.T, app core.App, id string, field string, w, r int) error {
		record, err := app.FindRecordById("files_test", id)
		if err != nil {
			return err
		}
		record.Set(field, newTestFile(t, fmt.Sprintf("w%d_%d.txt", w, r)))
		return app.Save(record)
	}

	scenarios := []struct {
		name  string
		field string
		save  func(t *testing.T, app core.App, id string, field string, w, r int) error
	}{
		{"plain saves", "file", replace},
		{"plain saves of a multiple file field", "many", replace},
		{"plain saves mixed with transactions", "file", func(t *testing.T, app core.App, id, field string, w, r int) error {
			if w%2 == 0 {
				return replace(t, app, id, field, w, r)
			}
			return app.RunInTransaction(func(txApp core.App) error {
				return replace(t, txApp, id, field, w, r)
			})
		}},
		{"plain saves mixed with rolled back transactions", "file", func(t *testing.T, app core.App, id, field string, w, r int) error {
			if w%2 == 0 {
				return replace(t, app, id, field, w, r)
			}
			err := app.RunInTransaction(func(txApp core.App) error {
				if err := replace(t, txApp, id, field, w, r); err != nil {
					return err
				}
				return errRollback
			})
			if errors.Is(err, errRollback) {
				return nil
			}
			return err
		}},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			app, _ := tests.NewTestApp()
			defer app.Cleanup()

			record := newFilesRecord(t, app, s.field)
			runParallel(t, 8, 10, func(w, r int) error {
				return s.save(t, app, record.Id, s.field, w, r)
			})

			checkOnlyReferencedFiles(t, app, record, s.field)
		})
	}
}

// A save that doesn't touch the file must not delete the one another save has just stored.
func TestFileFieldStaleUnrelatedSave(t *testing.T) {
	// note: without IgnoreUnchangedFields (the default, also for the records API) the stale save
	// writes the old file name back, which is a lost update and not part of this fix
	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	record := newFilesRecord(t, app, "file")

	stale, err := app.FindRecordById("files_test", record.Id)
	if err != nil {
		t.Fatal(err)
	}
	stale.IgnoreUnchangedFields(true)

	fresh, err := app.FindRecordById("files_test", record.Id)
	if err != nil {
		t.Fatal(err)
	}

	// the replacement lands after the stale save was validated and before its db write
	app.OnRecordUpdateExecute("files_test").BindFunc(func(e *core.RecordEvent) error {
		if e.Record == stale {
			fresh.Set("file", newTestFile(t, "replacement.txt"))
			if err := app.Save(fresh); err != nil {
				return err
			}
		}
		return e.Next()
	})

	stale.Set("title", "changed")
	if err := app.Save(stale); err != nil {
		t.Fatal(err)
	}

	checkOnlyReferencedFiles(t, app, record, "file")
}

// The record is deleted while its replacement file uploads.
func TestFileFieldReplaceOnDeletedRecord(t *testing.T) {
	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	record := newFilesRecord(t, app, "file")

	// runs between the upload and the db write
	app.OnModelUpdateExecute("files_test").BindFunc(func(e *core.ModelEvent) error {
		if _, err := app.NonconcurrentDB().NewQuery("DELETE FROM files_test").Execute(); err != nil {
			return err
		}
		return e.Next()
	})

	record.Set("file", newTestFile(t, "late.txt"))
	saveErr := app.Save(record)

	for _, name := range storedRecordFiles(t, app, record) {
		if strings.HasPrefix(name, "late") {
			t.Errorf("%q was stored for a deleted record (save error: %v)", name, saveErr)
		}
	}
}

// A hook can move the db write into its own transaction by replacing the event app.
func TestFileFieldReplaceInHookTransaction(t *testing.T) {
	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	record := newFilesRecord(t, app, "file")

	app.OnRecordUpdateExecute("files_test").BindFunc(func(e *core.RecordEvent) error {
		originalApp := e.App
		defer func() { e.App = originalApp }()

		return e.App.RunInTransaction(func(txApp core.App) error {
			e.App = txApp
			return e.Next()
		})
	})

	record.Set("file", newTestFile(t, "replacement.txt"))
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}

	checkOnlyReferencedFiles(t, app, record, "file")
}

// A hook can write the row itself instead of calling e.Next().
func TestFileFieldReplaceWithHookWrite(t *testing.T) {
	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	record := newFilesRecord(t, app, "file")

	app.OnModelUpdateExecute("files_test").BindFunc(func(e *core.ModelEvent) error {
		data, err := e.Model.(*core.Record).DBExport(e.App)
		if err != nil {
			return err
		}
		_, err = e.App.NonconcurrentDB().Update("files_test", data, dbx.HashExp{"id": e.Model.PK()}).Execute()
		return err
	})

	record.Set("file", newTestFile(t, "replacement.txt"))
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}

	checkOnlyReferencedFiles(t, app, record, "file")
}

type customFileField struct {
	core.FileField
}

func (f *customFileField) Type() string { return "customFile" }

// A custom field type can embed FileField.
func TestFileFieldReplaceCustomType(t *testing.T) {
	core.Fields["customFile"] = func() core.Field { return &customFileField{} }
	defer delete(core.Fields, "customFile")

	app, _ := tests.NewTestApp()
	defer app.Cleanup()

	collection := core.NewBaseCollection("files_test")
	collection.Fields.Add(&customFileField{core.FileField{Name: "file"}})
	if err := app.Save(collection); err != nil {
		t.Fatal(err)
	}

	record := core.NewRecord(collection)
	for _, name := range []string{"initial.txt", "replacement.txt"} {
		record.Set("file", newTestFile(t, name))
		if err := app.Save(record); err != nil {
			t.Fatal(err)
		}
	}

	checkOnlyReferencedFiles(t, app, record, "file")
}
