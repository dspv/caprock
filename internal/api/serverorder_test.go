package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/serverorder"
)

type fakeOrders struct {
	sizes   []string
	periods []string
	dropped []string
	err     error
}

func (f *fakeOrders) NewServerOrder(_ context.Context, size, period string) (ServerOrderMade, error) {
	f.sizes = append(f.sizes, size)
	f.periods = append(f.periods, period)
	if f.err != nil {
		return ServerOrderMade{}, f.err
	}
	return ServerOrderMade{ID: strings.Repeat("a", 32), Size: size, Period: period, PayURL: "https://buy.stripe.com/x?client_reference_id=server-" + size + "-" + strings.Repeat("a", 32), ExpiresAt: 1}, nil
}

func (f *fakeOrders) ServerOrders(context.Context) (ServerOrderList, error) {
	return ServerOrderList{Orders: []ServerOrderView{{ID: strings.Repeat("a", 32), Size: "24", Status: serverorder.Booting}}}, nil
}

func (f *fakeOrders) DropServerOrder(id string) error {
	f.dropped = append(f.dropped, id)
	return f.err
}

// ADR-114: a ready server is ordered from the machine itself, its sizes come
// with the list, and no paired device may order, list or drop one.
func TestServerOrderFromTheMachineOnly(t *testing.T) {
	fo := &fakeOrders{}
	s, _, viewer, controller := pairedPhones(t, Deps{Orders: fo})

	w := serve(s, local("POST", "/v1/machines/server-order", `{"size":"48"}`))
	var made ServerOrderMade
	if err := json.Unmarshal(w.Body.Bytes(), &made); err != nil || w.Code != 200 || made.Size != "48" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("order: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "cj1-") {
		t.Fatalf("the answer carries a key: %s", w.Body)
	}
	if w := serve(s, local("POST", "/v1/machines/server-order", `{"size":"24","period":"year"}`)); w.Code != 200 || !strings.Contains(w.Body.String(), `"period":"year"`) {
		t.Fatalf("yearly: %d %s", w.Code, w.Body)
	}
	if strings.Join(fo.periods, ",") != "month,year" {
		t.Fatalf("periods = %v: a body without one is not monthly", fo.periods)
	}
	for _, body := range []string{`{"size":"16"}`, `{}`, "not json", `{"size":"24","period":"week"}`} {
		if w := serve(s, local("POST", "/v1/machines/server-order", body)); w.Code != 400 {
			t.Fatalf("%s: %d", body, w.Code)
		}
	}
	if len(fo.sizes) != 2 {
		t.Fatalf("a refused body reached the daemon: %v", fo.sizes)
	}
	fo.err = serverorder.ErrNotOnSale
	if w := serve(s, local("POST", "/v1/machines/server-order", `{"size":"24"}`)); w.Code != 503 {
		t.Fatalf("not on sale: %d", w.Code)
	}
	fo.err = ErrOrderBusy
	if w := serve(s, local("POST", "/v1/machines/server-order", `{"size":"24"}`)); w.Code != 409 {
		t.Fatalf("busy: %d", w.Code)
	}
	fo.err = nil

	w = serve(s, local("GET", "/v1/machines/server-orders", ""))
	var list ServerOrderList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || w.Code != 200 || len(list.Orders) != 1 || len(list.Sizes) != len(serverorder.Sizes) {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	if w := serve(s, local("DELETE", "/v1/machines/server-orders/"+strings.Repeat("a", 32), "{}")); w.Code != 200 || len(fo.dropped) != 1 {
		t.Fatalf("drop: %d %s", w.Code, w.Body)
	}
	fo.err = ErrNoOrder
	if w := serve(s, local("DELETE", "/v1/machines/server-orders/x", "{}")); w.Code != 404 {
		t.Fatalf("drop unknown: %d", w.Code)
	}

	for _, tok := range []string{viewer.Token, controller.Token} {
		for _, r := range [][3]string{{"POST", "/v1/machines/server-order", `{"size":"24"}`}, {"GET", "/v1/machines/server-orders", ""}, {"DELETE", "/v1/machines/server-orders/x", "{}"}} {
			if w := serve(s, fromDevice(r[0], r[1], r[2], tok)); w.Code != 403 && w.Code != 401 {
				t.Fatalf("a device %s %s: %d", r[0], r[1], w.Code)
			}
		}
	}
}

// Without the daemon's side the list is empty but still names the sizes.
func TestServerOrdersWithoutTheDaemonsSide(t *testing.T) {
	s, _, _, _ := pairedPhones(t, Deps{})
	w := serve(s, local("GET", "/v1/machines/server-orders", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"orders":[]`) || !strings.Contains(w.Body.String(), `"price_usd":39`) || !strings.Contains(w.Body.String(), `"year_usd":390`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := serve(s, local("POST", "/v1/machines/server-order", `{"size":"24"}`)); w.Code != 501 {
		t.Fatalf("order: %d", w.Code)
	}
}

type fakeAdvisor struct{ fakeOrders }

func (f *fakeAdvisor) ServerAdvice(context.Context) ServerAdvice {
	return ServerAdvice{Advice: serverorder.Advice{Recommend: "48", Reason: "You ran up to 9 agents at once"}, Suggest: true, SuggestReason: "This Mac ran short of memory 4 times in the last day."}
}

// The advice is the daemon's, answered to the machine itself only; a build
// without it says why there is no recommendation.
func TestServerAdviceFromTheMachineOnly(t *testing.T) {
	s, _, viewer, _ := pairedPhones(t, Deps{Orders: &fakeAdvisor{}})
	w := serve(s, local("GET", "/v1/machines/server-advice", ""))
	var adv ServerAdvice
	if err := json.Unmarshal(w.Body.Bytes(), &adv); err != nil || w.Code != 200 || adv.Recommend != "48" || !adv.Suggest || adv.SuggestReason == "" {
		t.Fatalf("advice: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"recommend":"48"`) || !strings.Contains(w.Body.String(), `"stats":`) {
		t.Fatalf("the advice is not flat: %s", w.Body)
	}
	if w := serve(s, fromDevice("GET", "/v1/machines/server-advice", "", viewer.Token)); w.Code != 403 && w.Code != 401 {
		t.Fatalf("a device read the advice: %d", w.Code)
	}

	s, _, _, _ = pairedPhones(t, Deps{Orders: &fakeOrders{}})
	w = serve(s, local("GET", "/v1/machines/server-advice", ""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"no_advice"`) || strings.Contains(w.Body.String(), `"suggest":true`) {
		t.Fatalf("without an advisor: %d %s", w.Code, w.Body)
	}
}
