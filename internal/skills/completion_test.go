package skills

import (
	"strings"
	"testing"
)

func TestCompletionBash(t *testing.T) {
	s, err := CompletionScript("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"complete -F", "skills", "import-csess", "--allow-secrets", "list add upload"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
}

func TestCompletionZsh(t *testing.T) {
	s, err := CompletionScript("zsh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s, "#compdef asaman") {
		t.Error("missing #compdef asaman")
	}
	for _, w := range []string{"skills", "--dry-run", "list add upload"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
}

func TestCompletionBadShell(t *testing.T) {
	if _, err := CompletionScript("fish"); err == nil {
		t.Fatal("expected error")
	}
}
