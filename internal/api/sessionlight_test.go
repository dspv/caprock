package api

import (
	"testing"
)

// `light=1` is the phone chat tab's header: the same detail with `events`
// and `files` empty (never null), and every figure the header reads intact.
// Without the flag the detail is what it always was.
func TestSessionDetailLightLeavesOutEventsAndFiles(t *testing.T) {
	e := newEnv(t)
	e.seed(t, t.TempDir())

	var full SessionDetail
	if code := e.get(t, "/v1/sessions/s1", &full); code != 200 {
		t.Fatalf("detail: %d", code)
	}
	if len(full.Events) == 0 || len(full.Files) == 0 {
		t.Fatalf("full detail: %d events, %d files; want both", len(full.Events), len(full.Files))
	}

	var light SessionDetail
	if code := e.get(t, "/v1/sessions/s1?light=1", &light); code != 200 {
		t.Fatalf("light detail: %d", code)
	}
	if light.Events == nil || len(light.Events) != 0 {
		t.Fatalf("light events = %v, want []", light.Events)
	}
	if light.Files == nil || len(light.Files) != 0 {
		t.Fatalf("light files = %v, want []", light.Files)
	}
	if light.SessionID != full.SessionID || light.Stats != full.Stats || light.Model != full.Model || light.Status != full.Status {
		t.Fatalf("light header = %+v, want the full one's %+v", light.SessionSummary, full.SessionSummary)
	}
	if light.CostSeries == nil || len(light.CostSeries.Points) != len(full.CostSeries.Points) {
		t.Fatalf("light cost series = %+v, want the full one's", light.CostSeries)
	}
}
