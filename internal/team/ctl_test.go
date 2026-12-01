package team

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/dspv/caprock/internal/secret"
)

func newCtl(t *testing.T) *Controller {
	t.Helper()
	st := openStore(t)
	dir := t.TempDir()
	c := &Controller{DataDir: dir, Store: st, Secret: secret.File{Path: filepath.Join(dir, SecretItem.File)}, Git: fakeGit{}, Version: "test"}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)
	return c
}

func TestControllerFollowsTheEnrolment(t *testing.T) {
	c := newCtl(t)
	if c.Running() {
		t.Fatal("running on a computer that never joined")
	}
	if _, err := c.View(context.Background()); !errors.Is(err, ErrNotEnrolled) {
		t.Errorf("View = %v, want ErrNotEnrolled", err)
	}
	if _, err := c.Preview(context.Background()); !errors.Is(err, ErrNotEnrolled) {
		t.Errorf("Preview = %v, want ErrNotEnrolled", err)
	}

	s := baseState()
	if err := Save(c.DataDir, s); err != nil {
		t.Fatal(err)
	}
	if on, err := c.Reload(context.Background()); err != nil || !on || !c.Running() {
		t.Fatalf("after join: running %v, %v", on, err)
	}
	if on, _ := c.Reload(context.Background()); !on {
		t.Error("a second reload stopped it")
	}

	off := false
	v, err := c.Patch(context.Background(), Patch{Report: &off, Exclude: &[]string{" https://x/y ", "", "https://x/y"}})
	if err != nil || v.Report || len(v.Exclude) != 1 || v.Exclude[0] != "https://x/y" {
		t.Errorf("patch: %+v %v", v, err)
	}

	if err := Forget(context.Background(), c.DataDir, c.Secret); err != nil {
		t.Fatal(err)
	}
	if on, _ := c.Reload(context.Background()); on || c.Running() {
		t.Error("still running after leaving")
	}
}

func TestControllerLeaveAsksTheServerAndStops(t *testing.T) {
	var left bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/team/v1/leave" && r.Header.Get("Authorization") == "Bearer sec" {
			left = true
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c := newCtl(t)
	s := baseState()
	s.Server = srv.URL
	if err := Save(c.DataDir, s); err != nil {
		t.Fatal(err)
	}
	if err := c.Secret.Set(context.Background(), "sec"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	serverErr, err := c.Leave(context.Background(), false)
	if err != nil || serverErr != nil || !left {
		t.Fatalf("leave: %v %v left=%v", serverErr, err, left)
	}
	if c.Running() || Enrolled(c.DataDir) {
		t.Error("still enrolled or running after leave")
	}
}
