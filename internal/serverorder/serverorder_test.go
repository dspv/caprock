package serverorder

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/peers"
)

const script = "#!/bin/sh\n# Caprock server setup (ADR-109)\nCAPROCK_JOIN_KEY='cj1-test'\n"

// site is a stand-in for caprock.dev: it records each request and answers
// with answer.
func site(t *testing.T, answer func(w http.ResponseWriter, r *http.Request, body []byte)) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.Path+" "+string(b))
		answer(w, r, b)
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestRegisterSendsTheOrderAndNothingElse(t *testing.T) {
	id, err := NewID()
	if err != nil || !ValidID(id) {
		t.Fatalf("id %q: %v", id, err)
	}
	srv, seen := site(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		_ = json.NewEncoder(w).Encode(map[string]string{"pay_url": "https://buy.stripe.com/abc?client_reference_id=" + Reference("24", id)})
	})
	pay, err := Register(context.Background(), srv.Client(), srv.URL, id, "24", Monthly, script)
	if err != nil || !strings.HasPrefix(pay, "https://buy.stripe.com/abc") {
		t.Fatalf("register = %q, %v", pay, err)
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "POST /api/server-order {") {
		t.Fatalf("requests = %v", *seen)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(strings.SplitN((*seen)[0], " ", 3)[2]), &body)
	if len(body) != 4 || body["order_id"] != id || body["size"] != "24" || body["period"] != Monthly || body["setup"] != script {
		t.Fatalf("body = %v", body)
	}
}

// A yearly order goes with period "year" and the same reference: caprock.dev
// keeps the period with the order, so the link's reference never changed.
func TestRegisterAYearlyOrder(t *testing.T) {
	id, _ := NewID()
	srv, seen := site(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		_ = json.NewEncoder(w).Encode(map[string]string{"period": "year", "pay_url": "https://buy.stripe.com/yearly?client_reference_id=" + Reference("48", id)})
	})
	if _, err := Register(context.Background(), srv.Client(), srv.URL, id, "48", Yearly, script); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains((*seen)[0], `"period":"year"`) {
		t.Fatalf("sent %s", (*seen)[0])
	}
	if _, err := Register(context.Background(), srv.Client(), srv.URL, id, "48", "week", script); err == nil || len(*seen) != 1 {
		t.Error("a period not sold was sent")
	}
	if PeriodOr("") != Monthly || PeriodOr(Yearly) != Yearly {
		t.Error("an order kept before yearly is not monthly")
	}
	for _, s := range Sizes {
		// Two months free, as the screen says (ADR-114, 2026-11-29).
		if s.YearUSD != 10*s.PriceUSD {
			t.Errorf("%s: $%d a year is not ten months of $%d", s.ID, s.YearUSD, s.PriceUSD)
		}
	}
}

func TestRegisterRefusesAPaymentLinkThatIsNotThisOrdersAtStripe(t *testing.T) {
	id, _ := NewID()
	for _, pay := range []string{
		"https://evil.example/pay?client_reference_id=" + Reference("24", id),
		"http://buy.stripe.com/abc?client_reference_id=" + Reference("24", id),
		"https://buy.stripe.com/abc?client_reference_id=" + Reference("48", id),
		"https://buy.stripe.com/abc",
	} {
		srv, _ := site(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
			_ = json.NewEncoder(w).Encode(map[string]string{"pay_url": pay})
		})
		if _, err := Register(context.Background(), srv.Client(), srv.URL, id, "24", Monthly, script); err == nil {
			t.Errorf("%s was taken", pay)
		}
	}
	if len(Reference("48", id)) > 200 || strings.ContainsAny(Reference("48", id), ".") {
		t.Error("the reference is not one Stripe keeps")
	}
}

func TestRegisterSaysNotOnSaleAndNeverEchoesTheScript(t *testing.T) {
	id, _ := NewID()
	srv, _ := site(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"not_on_sale"}`))
	})
	if _, err := Register(context.Background(), srv.Client(), srv.URL, id, "24", Monthly, script); !errors.Is(err, ErrNotOnSale) {
		t.Fatalf("503: %v", err)
	}
	srv2, _ := site(t, func(w http.ResponseWriter, _ *http.Request, b []byte) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(append([]byte(`{"error":"bad `), append(b, []byte(`"}`)...)...))
	})
	_, err := Register(context.Background(), srv2.Client(), srv2.URL, id, "24", Monthly, script)
	if err == nil || strings.Contains(err.Error(), "cj1-") {
		t.Fatalf("400: %v", err)
	}
	if _, err := Register(context.Background(), srv.Client(), srv.URL, "nope", "24", Monthly, script); err == nil {
		t.Error("a bad id was sent")
	}
	if _, err := Register(context.Background(), srv.Client(), srv.URL, id, "16", Monthly, script); err == nil {
		t.Error("a size not sold was sent")
	}
}

func TestReadTheStatus(t *testing.T) {
	id, _ := NewID()
	srv, _ := site(t, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		if r.URL.Path == "/api/server-order/"+id {
			_, _ = w.Write([]byte(`{"status":"running","size":"24","period":"year","stops_at":1800000000}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	r, err := Read(context.Background(), srv.Client(), srv.URL, id)
	if err != nil || r.Status != Running || r.StopsAt != 1800000000 || r.Period != Yearly {
		t.Fatalf("read = %+v, %v", r, err)
	}
	other, _ := NewID()
	if r, err := Read(context.Background(), srv.Client(), srv.URL, other); err != nil || r.Status != Unknown {
		t.Fatalf("404 = %+v, %v", r, err)
	}
	odd, _ := site(t, func(w http.ResponseWriter, _ *http.Request, _ []byte) { _, _ = w.Write([]byte(`{"status":"owned"}`)) })
	if r, _ := Read(context.Background(), odd.Client(), odd.URL, id); r.Status != Unknown {
		t.Fatalf("a status not known here = %+v", r)
	}
}

func TestTheStoreKeepsOrdersInA0600File(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	kept := &peers.KeptJoinKey{Sign: []byte("s"), Hash: []byte("h"), Relay: "wss://r", Expires: 2}
	if err := s.Update(func(o []Order) []Order {
		return append(o, Order{ID: "a", Size: "24", CreatedAt: 1, Key: kept}, Order{ID: "b", Size: "48", CreatedAt: 3})
	}); err != nil {
		t.Fatal(err)
	}
	got, err := Open(dir).List()
	if err != nil || len(got) != 2 || got[0].ID != "b" || got[1].Key == nil || got[1].Key.Relay != "wss://r" {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(dir, File))
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", fi.Mode())
		}
	}
	_ = s.Update(func([]Order) []Order { return nil })
	if _, err := os.Stat(filepath.Join(dir, File)); !os.IsNotExist(err) {
		t.Fatalf("an empty list left the file: %v", err)
	}
}

func TestSizesArePricedAndKnown(t *testing.T) {
	for _, s := range Sizes {
		if s.PriceUSD <= 0 || s.Memory == "" {
			t.Errorf("%+v", s)
		}
		if got, ok := SizeByID(s.ID); !ok || got != s {
			t.Errorf("SizeByID(%q)", s.ID)
		}
	}
	if _, ok := SizeByID("16"); ok {
		t.Error("a size not sold is known")
	}
}
