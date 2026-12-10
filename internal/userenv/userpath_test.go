package userenv

import (
	"runtime"
	"testing"
)

// The user's Path gets a folder at the end, once: an entry already there —
// in another case, with a trailing separator, or written with a %VAR% that
// expands to it — is left alone, and a %VAR% entry is kept as written.
func TestAppendPathEntry(t *testing.T) {
	expand := func(s string) string {
		if s == `%LOCALAPPDATA%\Programs\nodejs` {
			return `C:\Users\me\AppData\Local\Programs\nodejs`
		}
		return s
	}
	dir := `C:\Users\me\AppData\Local\Programs\nodejs`
	for _, c := range []struct {
		cur, want string
		added     bool
	}{
		{"", dir, true},
		{`%USERPROFILE%\.local\bin;;`, `%USERPROFILE%\.local\bin;` + dir, true},
		{`c:\users\ME\appdata\local\programs\NODEJS\`, `c:\users\ME\appdata\local\programs\NODEJS\`, false},
		{`%LOCALAPPDATA%\Programs\nodejs;C:\x`, `%LOCALAPPDATA%\Programs\nodejs;C:\x`, false},
	} {
		got, added := AppendPathEntry(c.cur, dir, expand)
		if got != c.want || added != c.added {
			t.Errorf("AppendPathEntry(%q) = %q, %v; want %q, %v", c.cur, got, added, c.want, c.added)
		}
	}
}

func TestExpandWinKeepsWhatItCannotExpand(t *testing.T) {
	t.Setenv("CAPROCK_TEST_DIR", `C:\d`)
	if got := expandWin(`%CAPROCK_TEST_DIR%\bin;%NOPE_NOT_SET_X%\a;50%`); got != `C:\d\bin;%NOPE_NOT_SET_X%\a;50%` {
		t.Fatalf("%q", got)
	}
}

// Off Windows there is no user Path in a registry to write: it fails and
// changes nothing.
func TestAddUserPathOnlyOnWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("writes the real HKCU on Windows; its logic is AppendPathEntry")
	}
	if added, err := AddUserPath(`C:\x`); err == nil || added {
		t.Fatalf("added %v, err %v", added, err)
	}
}
