package cli

import "testing"

func TestRunSkillsUnknownSub(t *testing.T) {
	if code := runSkills("", []string{"bogus"}); code == 0 {
		t.Fatalf("unknown subcommand should return non-zero, got %d", code)
	}
	if code := runSkills("", nil); code == 0 {
		t.Fatalf("no subcommand should return non-zero, got %d", code)
	}
}

func TestRunCompletionBadShell(t *testing.T) {
	if code := runCompletion([]string{"fish"}); code == 0 {
		t.Fatalf("unknown shell should return non-zero, got %d", code)
	}
}

func TestBoolFlagDoesNotSwallowPositional(t *testing.T) {
	// --force before a name must leave the name as a positional (review fix).
	present, rest := boolFlag([]string{"--force", "review-loop"}, "force")
	if !present {
		t.Fatal("force not detected")
	}
	if len(rest) != 1 || rest[0] != "review-loop" {
		t.Fatalf("positional swallowed: rest=%v", rest)
	}
	// Also absent + name-only.
	if p, r := boolFlag([]string{"review-loop"}, "force"); p || len(r) != 1 {
		t.Fatalf("unexpected: present=%v rest=%v", p, r)
	}
}
