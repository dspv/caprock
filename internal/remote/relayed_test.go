package remote

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The relay's mark is this process's: a request the Host replayed carries
// it, and no header value made outside the process passes for it — not
// Via, not a copied-looking value (ADR-127).
func TestRelayedMarkIsThisProcesss(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/handovers/1/approve", nil)
	if Relayed(r) {
		t.Fatal("a bare request reads as relayed")
	}
	r.Header.Set("Via", viaHeader)
	r.Header.Set(RelayHeader, "caprock-relayed-v1")
	if Relayed(r) {
		t.Fatal("a forged mark reads as relayed")
	}
	SetRelayed(r.Header)
	if !Relayed(r) {
		t.Fatal("the Host's own mark does not read as relayed")
	}
	if requestHeaders[RelayHeader] {
		t.Fatal("a client of the channel may send the mark itself")
	}
}
