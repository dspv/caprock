package main

import (
	"strings"
	"testing"
)

func TestPickIDs(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e"}
	for in, want := range map[string]string{"": "", "all": "abcde", "1,3-5": "acde", "2 2": "b", " ALL ": "abcde"} {
		if got, err := pickIDs(in, ids); err != nil || strings.Join(got, "") != want {
			t.Errorf("pickIDs(%q) = %v %v", in, got, err)
		}
	}
	for _, in := range []string{"0", "6", "3-2", "x", "1-", "-1"} {
		if got, err := pickIDs(in, ids); err == nil {
			t.Errorf("pickIDs(%q) = %v", in, got)
		}
	}
}
