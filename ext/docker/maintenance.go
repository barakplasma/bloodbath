package docker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"pocketone.dev/ext/multisite"
)

// InstanceDir is an instance's folder on the host, the one its container mounts: Instance.Dir, or <DataRoot>/<id>.
func (rt *Runtime) InstanceDir(id string) string {
	if rt.dir != nil {
		if inst, ok := rt.dir.Get(id); ok {
			return rt.folder(inst)
		}
	}
	return filepath.Join(rt.cfg.DataRoot, id)
}

// WithInstanceStopped stops the instance's container (if running), holds its new requests, runs fn with the
// instance folder, then releases them; the next request starts a fresh container. Use it to change an instance's
// files (deploys, restores) or to work on its databases while nothing has them open.
func (rt *Runtime) WithInstanceStopped(ctx context.Context, id string, fn func(dir string) error) error {
	rt.mu.Lock()
	if rt.held == nil {
		rt.held = map[string]chan struct{}{}
	}
	if _, busy := rt.held[id]; busy {
		rt.mu.Unlock()
		return fmt.Errorf("instance %q is %w", id, errUpdating)
	}
	release := make(chan struct{})
	rt.held[id] = release
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		delete(rt.held, id)
		rt.mu.Unlock()
		close(release)
	}()
	if err := rt.stop(ctx, id); err != nil {
		return err
	}
	return fn(rt.InstanceDir(id))
}

// errUpdating: another WithInstanceStopped holds the instance.
var errUpdating = errors.New("already being updated")

// waitHeld blocks while the instance is under maintenance (WithInstanceStopped), up to a minute.
func (rt *Runtime) waitHeld(ctx context.Context, id string) error {
	rt.mu.Lock()
	release := rt.held[id]
	rt.mu.Unlock()
	if release == nil {
		return nil
	}
	select {
	case <-release:
		return nil
	case <-time.After(time.Minute):
		return fmt.Errorf("instance %q: %w", id, fsv1.ErrBusy)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// errHeld: the instance is under maintenance (WithInstanceStopped), so its container isn't started.
var errHeld = errors.New("this instance is being updated; retry shortly")

// StartInstance starts an instance's container now (e.g. after maintenance), instead of on its next request.
func (rt *Runtime) StartInstance(ctx context.Context, inst multisite.Instance) error {
	_, err := rt.ensure(ctx, rt.get(inst.ID), inst)
	return err
}

// Precheck implements [multisite.Prechecker]: a request for an instance under maintenance waits for it (up to 30 s), then
// answers 503 with Retry-After.
func (rt *Runtime) Precheck(w http.ResponseWriter, r *http.Request, inst multisite.Instance) bool {
	rt.mu.Lock()
	release, held := rt.held[inst.ID]
	rt.mu.Unlock()
	if !held {
		return true
	}
	select {
	case <-release:
		return true
	case <-time.After(30 * time.Second):
	case <-r.Context().Done():
		return false
	}
	w.Header().Set("Retry-After", "5")
	http.Error(w, "this instance is being updated; retry shortly", http.StatusServiceUnavailable)
	return false
}

var _ multisite.Prechecker = (*Runtime)(nil)
