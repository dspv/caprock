package carry

import (
	"strings"
	"testing"
)

// Key-shaped values are built at run time, so nothing in this file scans as
// a real credential.
var (
	fakeGH  = "gh" + "p_" + strings.Repeat("Ab3d", 9)
	fakeAWS = "AK" + "IA" + strings.Repeat("Q7", 8)
	fakeOAI = "sk" + "-proj-" + strings.Repeat("x9Y", 8)
)

func TestScanSecrets(t *testing.T) {
	rc := strings.Join([]string{
		"# a comment with " + fakeGH, // comments are not scanned
		"export PATH=$HOME/bin:$PATH",
		"export GITHUB_TOKEN=" + fakeGH,
		"export OPENAI_API_KEY='" + fakeOAI + "'",
		"export DB_PASSWORD=hunter2!x",
		"export CLIENT_SECRET=abc",
		"export GH_TOKEN=$(gh auth token)", // read at run time: nothing in the file
		"export NPM_TOKEN=",                // empty
		"alias deploy='AWS_ACCESS=" + fakeAWS + " ./go'",
		"export EDITOR=vim",
		"typeset -x HCLOUD_TOKEN=" + strings.Repeat("h", 20),
		"setenv MY_SECRET value1",
	}, "\n")
	got := ScanSecrets(".zshrc", []byte(rc))
	names := map[string]SecretLine{}
	for _, s := range got {
		names[s.Name] = s
		if strings.Contains(s.Masked, fakeGH) || strings.Contains(s.Masked, fakeOAI) || strings.Contains(s.Masked, fakeAWS) || strings.Contains(s.Masked, "hunter2") {
			t.Errorf("value shown: %q", s.Masked)
		}
		if !strings.HasPrefix(s.ID, ".zshrc:") || len(s.ID) != len(".zshrc:")+12 {
			t.Errorf("id %q", s.ID)
		}
	}
	for _, want := range []string{"GITHUB_TOKEN", "OPENAI_API_KEY", "DB_PASSWORD", "CLIENT_SECRET", "HCLOUD_TOKEN", "MY_SECRET"} {
		if _, ok := names[want]; !ok {
			t.Errorf("%s not flagged: %+v", want, got)
		}
	}
	for _, no := range []string{"PATH", "GH_TOKEN", "NPM_TOKEN", "EDITOR"} {
		if _, ok := names[no]; ok {
			t.Errorf("%s flagged", no)
		}
	}
	// The key inside an alias is caught by its shape.
	shaped := false
	for _, s := range got {
		if strings.HasPrefix(s.Name, "a value shaped like") && s.Line == 9 {
			shaped = true
		}
	}
	if !shaped {
		t.Errorf("the alias's key was not caught: %+v", got)
	}
	if g := names["GITHUB_TOKEN"]; g.Masked != "export GITHUB_TOKEN="+maskDots || g.Line != 3 {
		t.Errorf("masked %+v", g)
	}
}

func TestWithoutSecretsLeavesOutAllButIncluded(t *testing.T) {
	rc := "export A=1\nexport GITHUB_TOKEN=" + fakeGH + "\nexport DB_PASSWORD=hunter2!x\n"
	lines := ScanSecrets(".zshrc", []byte(rc))
	if len(lines) != 2 {
		t.Fatalf("%+v", lines)
	}
	out, left, kept := withoutSecrets(".zshrc", []byte(rc), map[string]bool{lines[1].ID: true})
	if strings.Contains(string(out), fakeGH) || !strings.Contains(string(out), "hunter2!x") {
		t.Fatalf("out %q", out)
	}
	if len(left) != 1 || len(kept) != 1 || !strings.Contains(string(out), "left out a line that looked like a secret (GITHUB_TOKEN)") {
		t.Fatalf("left %v kept %v %q", left, kept, out)
	}
	if strings.Count(string(out), "\n") != strings.Count(rc, "\n") {
		t.Fatal("line count changed")
	}
	// The same line keeps its ID.
	if LineID(".zshrc", "export DB_PASSWORD=hunter2!x") != lines[1].ID {
		t.Fatal("unstable id")
	}
}
