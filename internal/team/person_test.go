package team

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dspv/caprock/teamapi"
)

func TestNewPersonCodeIsRandomAndValid(t *testing.T) {
	a, b := NewPersonCode(), NewPersonCode()
	if len(a) != 22 || a == b {
		t.Fatalf("codes %q %q", a, b)
	}
	for _, c := range []string{a, b} {
		if err := CheckPersonCode(c); err != nil {
			t.Errorf("a made code is refused: %v", err)
		}
	}
}

func TestCheckPersonCodeRefusesOtherShapes(t *testing.T) {
	for _, bad := range []string{
		"",
		"short",
		"q3Zb0x_7Lr2Vd9Kp4WmT8A=",   // padded
		"q3Zb0x_7Lr2Vd9Kp4WmT8",     // 21
		"q3Zb0x+7Lr2Vd9Kp4WmT8A",    // standard alphabet
		"q3Zb0x_7Lr2Vd9Kp4WmT8B",    // non-zero trailing bits
		"dev@example.com_xxxxxxx",   // an email is not a code
		"q3Zb0x_7Lr2Vd9Kp4WmT8A\n",  // trailing newline
		"q3Zb0x_7Lr2Vd9Kp4WmT8Aq3Z", // too long
	} {
		if err := CheckPersonCode(bad); err == nil {
			t.Errorf("%q accepted", bad)
		} else if !strings.Contains(err.Error(), "not a person code") {
			t.Errorf("%q: unclear error %v", bad, err)
		}
	}
}

func TestParseJoinLink(t *testing.T) {
	const code = "q3Zb0x_7Lr2Vd9Kp4WmT8A"
	cases := []struct {
		raw, base, token, person string
	}{
		{"https://teams.example.com", "https://teams.example.com", "", ""},
		{"https://teams.example.com/#ct_tok", "https://teams.example.com/", "ct_tok", ""},
		{"https://teams.example.com/#ct_tok&person=" + code, "https://teams.example.com/", "ct_tok", code},
		{"https://teams.example.com/#person=" + code, "https://teams.example.com/", "", code},
	}
	for _, c := range cases {
		base, token, person, err := ParseJoinLink(c.raw)
		if err != nil || base != c.base || token != c.token || person != c.person {
			t.Errorf("%s: %q %q %q %v", c.raw, base, token, person, err)
		}
	}
	if _, _, _, err := ParseJoinLink("https://teams.example.com/#ct_tok&person=nope"); err == nil {
		t.Error("a bad person code in the link was accepted")
	}
	if _, _, _, err := ParseJoinLink("https://teams.example.com/#ct_tok&who=x"); err == nil {
		t.Error("an unknown link part was accepted")
	}
}

func TestStatusAndEnrolCarryThePerson(t *testing.T) {
	st := State{Server: "https://teams.example.com", MachineID: "m1", Person: "q3Zb0x_7Lr2Vd9Kp4WmT8A"}
	b, err := json.Marshal(teamapi.EnrolRequest{Token: "t", MachineID: st.MachineID, Person: st.Person, Status: StatusOf(st, "0.0.0")})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["person"] != st.Person || got["status"].(map[string]any)["person"] != st.Person {
		t.Errorf("enrol = %s", b)
	}
	if s := StatusOf(st, "0.0.0"); s.Minor != teamapi.Minor {
		t.Errorf("minor = %d", s.Minor)
	}
	// A machine joined before 1.3 has no code and sends no field.
	b, _ = json.Marshal(teamapi.EnrolRequest{Token: "t", MachineID: "m", Status: StatusOf(State{}, "0.0.0")})
	if strings.Contains(string(b), "person") {
		t.Errorf("an empty person code was sent: %s", b)
	}
}
