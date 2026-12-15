package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigSkillsDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "asaman.toml")
	if err := os.WriteFile(p, []byte("canonical = \"/tmp/AGENTS.md\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.SkillsRepo != "amphoze/skills" {
		t.Errorf("SkillsRepo = %q, want amphoze/skills", c.SkillsRepo)
	}
	if c.SkillsBranch != "master" {
		t.Errorf("SkillsBranch = %q, want master", c.SkillsBranch)
	}
}
