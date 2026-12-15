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
