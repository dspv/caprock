package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/brainbackup"
	"github.com/dspv/caprock/internal/secret"
	"github.com/dspv/caprock/internal/store"
)

// memBackupServer is the site's brain-backup functions reduced to what the
// routes need; nothing here reaches caprock.dev.
func memBackupServer(t *testing.T) *httptest.Server {
	var mu sync.Mutex
	objs := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if brainbackup.AccountFor(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) != parts[0] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case len(parts) == 1 && r.Method == http.MethodGet:
			var b strings.Builder
			b.WriteString(`{"backups":[`)
			n := 0
			for k := range objs {
				if a, id, _ := strings.Cut(k, "/"); a == parts[0] {
					if n > 0 {
						b.WriteString(",")
					}
					b.WriteString(`{"id":"` + id + `","size":1}`)
					n++
				}
			}
			b.WriteString(`]}`)
			_, _ = io.WriteString(w, b.String())
		case len(parts) == 2 && r.Method == http.MethodPut:
			objs[parts[0]+"/"+parts[1]], _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		case len(parts) == 2 && r.Method == http.MethodGet:
			_, _ = w.Write(objs[parts[0]+"/"+parts[1]])
		case len(parts) == 1 && r.Method == http.MethodDelete:
			for k := range objs {
				if strings.HasPrefix(k, parts[0]+"/") {
					delete(objs, k)
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBrainBackupRoutes(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	e.api.d.BrainBackup = &brainbackup.Service{
		Store: e.st, Secret: secret.File{Path: filepath.Join(dir, "k")}, DataDir: dir,
		Client: &brainbackup.Client{Base: memBackupServer(t).URL},
	}
	if _, _, err := store.InsertBrainNode(context.Background(), e.st.DB(), store.BrainNode{Kind: store.BrainIdea, Title: "Remember the backup"}, 1); err != nil {
		t.Fatal(err)
	}

	var st brainbackup.Status
	if code := e.get(t, "/v1/brain/backup", &st); code != http.StatusOK || st.On || st.HasKey {
		t.Fatalf("GET: %d %+v", code, st)
	}
	var on struct {
		Key    string             `json:"key"`
		Status brainbackup.Status `json:"status"`
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/on", "", &on); code != http.StatusOK || on.Key == "" || !on.Status.Pending {
		t.Fatalf("on: %d %+v", code, on)
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/confirm", "", &st); code != http.StatusOK || !st.On {
		t.Fatalf("confirm: %d %+v", code, st)
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/now", "", &st); code != http.StatusOK || st.LastID == "" {
		t.Fatalf("now: %d %+v", code, st)
	}
	var l brainbackup.Listing
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/list", `{"key":"`+on.Key+`"}`, &l); code != http.StatusOK || len(l.Backups) != 1 {
		t.Fatalf("list: %d %+v", code, l)
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/list", `{"key":"not a key"}`, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("list with a bad key: %d", code)
	}
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/restore", `{"id":"`+l.Backups[0].ID+`","mode":"wipe"}`, nil); code != http.StatusBadRequest {
		t.Fatalf("restore with a bad mode: %d", code)
	}
	var res brainbackup.RestoreResult
	if code := e.send(t, http.MethodPost, "/v1/brain/backup/restore", `{"id":"`+l.Backups[0].ID+`","mode":"replace"}`, &res); code != http.StatusOK || res.Added != 1 || res.Removed != 1 {
		t.Fatalf("restore: %d %+v", code, res)
	}
	if code := e.send(t, http.MethodDelete, "/v1/brain/backup/cloud", "", &st); code != http.StatusOK || st.HasKey || st.On {
		t.Fatalf("delete: %d %+v", code, st)
	}

	// From off the machine (a forwarded request), refused.
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/v1/brain/backup", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("a forwarded request reached the backup")
	}
}
