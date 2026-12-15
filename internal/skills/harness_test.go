package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectHonorsEnv(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", tmp)
	t.Setenv("CODEX_HOME", filepath.Join(tmp, "nope"))
	var claude, codex bool
	for _, h := range Detect() {
		switch h.Name {
		case "Claude Code":
			claude = true
			if h.Root != tmp || h.SkillsDir != filepath.Join(tmp, "skills") {
				t.Errorf("bad claude harness: %+v", h)
			}
		case "Codex":
			codex = true
		}
	}
	if !claude {
		t.Error("Claude Code not detected")
	}
	if codex {
		t.Error("Codex should be absent")
	}
	// Detection is on the root, not skills/: a fresh install has no skills/ yet.
	if _, err := os.Stat(filepath.Join(tmp, "skills")); !os.IsNotExist(err) {
		t.Fatal("precondition: skills/ should not exist in this test")
	}
}

// With no $HOME and no env override, a harness must NOT be detected via a
// cwd-relative ".claude"/".codex" path.
func TestDetectNoHomeNoRelative(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("HOME", "")
	// Run from a dir that contains a decoy .claude to prove it's not picked up.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, h := range Detect() {
		t.Errorf("no harness should be detected without $HOME, got %+v", h)
	}
}
