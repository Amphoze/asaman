package skills

import (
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
}
