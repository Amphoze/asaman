package skills

import (
	"os"
	"path/filepath"
)

// Harness is an installed agent harness whose skills dir we can manage.
type Harness struct{ Name, Root, SkillsDir string }

// Detect returns harnesses whose root dir exists. SkillsDir need not exist yet.
func Detect() []Harness {
	home, homeErr := os.UserHomeDir()
	var out []Harness
	for _, c := range []struct{ name, env, def string }{
		{"Claude Code", "CLAUDE_CONFIG_DIR", ".claude"},
		{"Codex", "CODEX_HOME", ".codex"},
	} {
		root := os.Getenv(c.env)
		if root == "" {
			if homeErr != nil {
				continue // no $HOME: never fall back to a cwd-relative ".claude"
			}
			root = filepath.Join(home, c.def)
		}
		if fi, err := os.Stat(root); err == nil && fi.IsDir() {
			out = append(out, Harness{c.name, root, filepath.Join(root, "skills")})
		}
	}
	return out
}
