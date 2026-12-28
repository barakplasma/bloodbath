package standard_test

import (
	"path/filepath"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/extkit/locallink"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/standard"
)

// A single app that serves can be found from its data folder until it stops.
func TestServingAppLeavesALink(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "pb_data")
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: dataDir, HideStartBanner: true})
	if err := standard.New().Register(app, jsvm.Config{HooksDir: filepath.Join(filepath.Dir(dataDir), "pb_hooks")}); err != nil {
		t.Fatal(err)
	}
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if info, err := locallink.Find(dataDir); info != nil || err != nil {
		t.Fatalf("a command alone: %+v, %v", info, err)
	}
	app.OnServe().BindFunc(func(e *core.ServeEvent) error { e.InstallerFunc = nil; return e.Next() })
	served := make(chan error, 1)
	go func() { served <- apis.Serve(app, apis.ServeConfig{HttpAddr: "127.0.0.1:0"}) }()
	var info *locallink.Info
	for end := time.Now().Add(20 * time.Second); info == nil; time.Sleep(20 * time.Millisecond) {
		select {
		case err := <-served:
			t.Fatalf("the server ended: %v", err)
		default:
		}
		var err error
		if info, err = locallink.Find(dataDir); info == nil && time.Now().After(end) {
			t.Fatal("no link: ", err)
		}
	}
	if err := app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ClearBootstrap() }); err != nil {
		t.Error(err)
	}
	if err := <-served; err != nil {
		t.Error(err)
	}
	if info, err := locallink.Find(dataDir); info != nil || err != nil {
		t.Errorf("after it stopped: %+v, %v", info, err)
	}
}
