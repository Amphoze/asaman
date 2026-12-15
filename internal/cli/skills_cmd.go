package cli

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/amphoze/asaman/internal/skills"
)

const skillsUsage = `usage: asaman skills <list|add|upload> [args]
  list                         list skills in the shared repo
  add <name>... [--force]      install skills into detected harnesses
  upload <name>... [--from <dir>] [--yes] [--dry-run] [--allow-secrets]`

// slugRe matches a GitHub owner/repo slug; rejects path-ish or injection values.
var slugRe = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)

// skillsRepo resolves the shared-skills slug/branch from config, falling back to
// the built-in defaults when no config is available.
func skillsRepo(cfgPath string) (slug, branch string) {
	slug, branch = "amphoze/skills", "master"
	if app, err := loadApp(cfgPath); err == nil {
		if app.Cfg.SkillsRepo != "" {
			slug = app.Cfg.SkillsRepo
		}
		if app.Cfg.SkillsBranch != "" {
			branch = app.Cfg.SkillsBranch
		}
	}
	return
}

// claudeSkillsRoot resolves the default source root for upload, matching add's
// source: $CLAUDE_CONFIG_DIR else ~/.claude, then /skills.
func claudeSkillsRoot() string {
	root := os.Getenv("CLAUDE_CONFIG_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "skills" // no $HOME: let the command fail on a missing dir
		}
		root = filepath.Join(home, ".claude")
	}
	return filepath.Join(root, "skills")
}

func runSkills(cfgPath string, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, skillsUsage)
		return 2
	}
	sub := args[0]
	rest := args[1:]
	slug, branch := skillsRepo(cfgPath)
	if !slugRe.MatchString(slug) {
		fmt.Fprintf(os.Stderr, "skills: invalid repo slug %q (want owner/repo)\n", slug)
		return 1
	}
	client := &http.Client{Timeout: 5 * time.Minute}

	switch sub {
	case "list":
		if err := skills.List(client, slug, branch, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "skills list:", err)
			return 1
		}
		return 0
	case "add":
		_, force, names := flagVal(rest, "force")
		if err := skills.Add(client, slug, branch, names, skills.Detect(), force, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "skills add:", err)
			return 1
		}
		return 0
	case "upload":
		from, _, r1 := flagVal(rest, "from")
		_, yes, r2 := flagVal(r1, "yes")
		_, dry, r3 := flagVal(r2, "dry-run")
		_, allow, names := flagVal(r3, "allow-secrets")
		fromRoot := from
		if fromRoot == "" {
			fromRoot = claudeSkillsRoot()
		}
		if _, err := skills.Upload(names, skills.UploadOpts{
			Slug: slug, Branch: branch, FromRoot: fromRoot,
			Yes: yes, DryRun: dry, AllowSecrets: allow,
		}, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "skills upload:", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, skillsUsage)
		return 2
	}
}

func runCompletion(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: asaman completion <bash|zsh>")
		return 2
	}
	script, err := skills.CompletionScript(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "completion:", err)
		return 2
	}
	fmt.Print(script)
	return 0
}
