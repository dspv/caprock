package pocket

import (
	"strings"
	"testing"
)

func TestValidKeyBoundsItsLength(t *testing.T) {
	for n, want := range map[int]bool{7: false, 8: true, 500: true, 501: false} {
		if got := validKey("pk_" + strings.Repeat("a", n)); got != want {
			t.Errorf("%d characters: %v, want %v", n, got, want)
		}
	}
	for _, k := range []string{"", "sk_12345678", "pk_1234 5678", "pk_12345678\n"} {
		if validKey(k) {
			t.Errorf("%q is taken for a key", k)
		}
	}
}
