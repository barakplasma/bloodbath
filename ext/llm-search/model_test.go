package llmsearch

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	searchv1 "pocketone.dev/ext/contracts/llm/search/v1"
	"pocketone.dev/ext/extkit"
)

// Switching the embedding model while something else is under way. blood/switch_tests.blood checks every order.

func setModel(t *testing.T, s searchv1.Search, m string) {
	t.Helper()
	if _, err := s.SetModel(ctx, extkit.Internal, searchv1.ModelInput{Model: m}); err != nil {
		t.Error(err)
	}
}

// allFrom fails unless every chunk's vector is from model m and every document is ready.
func allFrom(t *testing.T, app core.App, s searchv1.Search, m string) {
	t.Helper()
	st, err := s.Status(ctx, extkit.Internal)
	if err != nil {
		t.Fatal(err)
	}
	if st.Model != m || st.Chunks == 0 || st.Embedded != st.Chunks {
		t.Errorf("model %s: %d of %d chunks have its vectors", st.Model, st.Embedded, st.Chunks)
	}
	docs, err := app.FindAllRecords(DocumentsCollection)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if d.GetString("status") != StatusReady {
			t.Errorf("%s is %s (%s)", d.GetString("name"), d.GetString("status"), d.GetString("error"))
		}
	}
}

func TestSetModelDuringEmbedding(t *testing.T) {
	app, fe, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "old.md", guide)
	drain(t, app)
	add(t, s, "b", "new.txt", "a heron stands in the marsh")
	fe.during = func() { setModel(t, s, "p/dear") }
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestSetModelDuringFailedEmbedding(t *testing.T) {
	app, fe, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "new.txt", "a heron stands in the marsh")
	fe.during, fe.failNext = func() { setModel(t, s, "p/dear") }, badRequest("the old model is gone")
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestSetModelDuringAdd(t *testing.T) {
	app, _, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "one.txt", "a heron stands in the marsh")
	drain(t, app)
	// the same content again reuses its vector; the model changes while the add waits to write
	sv := of(app)
	sv.work.Lock()
	added, changed := make(chan error, 1), make(chan struct{})
	go func() {
		_, err := s.Add(ctx, extkit.Internal, searchv1.AddInput{Bucket: "b", Name: "two.txt", Text: "a heron stands in the marsh"})
		added <- err
	}()
	time.Sleep(200 * time.Millisecond)
	go func() { setModel(t, s, "p/dear"); close(changed) }()
	select {
	case <-changed:
	case <-time.After(200 * time.Millisecond): // it waits for the add
	}
	sv.work.Unlock()
	<-changed
	if err := <-added; err != nil {
		t.Fatal(err)
	}
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}

func TestSetModelDuringPick(t *testing.T) {
	app, fe, s := setup(t)
	fe.listing = func() { setModel(t, s, "p/dear") }
	if m, err := of(app).currentModel(ctx); err != nil || m != "p/dear" {
		t.Fatalf("picked %q over the model that was set (%v)", m, err)
	}
}

// A switch that fails half way is done in full by the next try.
func TestSetModelRetry(t *testing.T) {
	app, _, s := setup(t)
	if _, err := s.Ensure(ctx, extkit.Internal, searchv1.EnsureInput{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	add(t, s, "b", "one.txt", "a heron stands in the marsh")
	drain(t, app)
	rename := func(from, to string) {
		if _, err := app.DB().NewQuery("ALTER TABLE " + from + " RENAME TO " + to).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	rename(DocumentsCollection, "away")
	if _, err := s.SetModel(ctx, extkit.Internal, searchv1.ModelInput{Model: "p/dear"}); err == nil {
		t.Fatal("no error without the documents table")
	}
	rename("away", DocumentsCollection)
	setModel(t, s, "p/dear")
	drain(t, app)
	allFrom(t, app, s, "p/dear")
}
