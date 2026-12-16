package remote_test

import "testing"

// A computer renamed while it waits at the relay says the new name to the
// next phone or computer that connects (2026-12-17): the Welcome is where a
// phone already paired learns it.
func TestTheWelcomeSaysTheNameSetSince(t *testing.T) {
	r := newRig(t)
	if r.host.Name() != "mini" {
		t.Fatalf("name = %q", r.host.Name())
	}
	r.host.SetName("MBP-M5")
	c := r.client(t, 0)
	if status, _, _ := get(t, c, "GET", "/v1/echo", map[string]string{"X-Caprock-Device": "tok"}, ""); status != 200 {
		t.Fatalf("status %d", status)
	}
	if st := c.State(); st.Name != "MBP-M5" {
		t.Fatalf("the welcome said %q", st.Name)
	}
}
