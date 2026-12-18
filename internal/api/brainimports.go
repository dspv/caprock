package api

import (
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/wearimport"
)

// Limitless and Bee exports in 2nd Brain (03-contracts.md § Wearable exports).
// Machine-only, as importing chats is: an export holds a person's days.

// handleBrainImport is POST /v1/brain/imports?name=: the export file as the body.
func (s *Server) handleBrainImport(w http.ResponseWriter, r *http.Request) {
	tmp, err := os.CreateTemp("", "caprock-brain-import-*")
	if err != nil {
		s.fail(w, err)
		return
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = io.Copy(tmp, http.MaxBytesReader(w, r.Body, chatImportMaxBytes))
	_ = tmp.Close()
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.failCode(w, http.StatusRequestEntityTooLarge, errors.New("the export is larger than 4 GB: leave its audio folder out of the archive"))
			return
		}
		s.failCode(w, http.StatusBadRequest, errors.New("the upload did not arrive whole: "+err.Error()))
		return
	}
	res, err := wearimport.Import(r.Context(), s.d.Store, tmp.Name(), r.URL.Query().Get("name"), s.d.Now())
	if len(res.Sources) > 0 && s.d.Bus != nil {
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "import"}})
	}
	if err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleBrainImports(w http.ResponseWriter, r *http.Request) {
	n, err := store.CountImports(r.Context(), s.d.Store.DB())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memories": n})
}

// handleDeleteBrainImport removes every memory of one export's source.
func (s *Server) handleDeleteBrainImport(w http.ResponseWriter, r *http.Request) {
	source := r.PathValue("source")
	if _, ok := store.ImportProjects[source]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such import"})
		return
	}
	n := 0
	err := s.d.Store.WithTx(r.Context(), func(q store.Querier) error {
		var err error
		n, err = store.DeleteImports(r.Context(), q, source)
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if s.d.Bus != nil {
		s.d.Bus.Publish(bus.Frame{Type: bus.FrameBrain, Data: map[string]any{"op": "import"}})
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": n})
}
