package skills

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// UploadOpts configures Upload.
type UploadOpts struct {
	Slug, Branch, FromRoot    string
	Yes, DryRun, AllowSecrets bool
}

// execRun runs a command and returns combined output; tests stub it.
var execRun = func(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := c.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// sleep is a seam so fork polling is fast in tests.
var sleep = time.Sleep

// preflight runs every local check (no network/git) and returns the source dirs.
func preflight(names []string, o UploadOpts, w io.Writer) ([]string, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no skill names given")
	}
	var sources []string
	for _, n := range names {
		if err := ValidName(n); err != nil {
			return nil, err
		}
		src := filepath.Join(o.FromRoot, n)
		if fi, err := os.Lstat(src); err != nil {
			return nil, fmt.Errorf("skill %q: %w", n, err)
		} else if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			return nil, fmt.Errorf("skill %q: %s is a symlink or not a directory; upload from the real source with --from <dir containing the skill>", n, src)
		}
		md, err := os.ReadFile(filepath.Join(src, "SKILL.md"))
		if err != nil {
			return nil, fmt.Errorf("skill %q: %w", n, err)
		}
		fmName, desc, err := ParseSkillMeta(md)
		if err != nil {
			return nil, fmt.Errorf("skill %q: %w", n, err)
		}
		if fmName != n {
			return nil, fmt.Errorf("skill %q: frontmatter name %q does not match directory name", n, fmName)
		}
		if strings.TrimSpace(desc) == "" {
			return nil, fmt.Errorf("skill %q: empty description", n)
		}
		res, err := Scan(src)
		if err != nil {
			return nil, err
		}
		skip := toSet(res.Excluded)
		var files []string
		err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(src, p)
			if d.Type()&fs.ModeSymlink != 0 {
				return fmt.Errorf("skill %q: symlink %s not allowed", n, rel)
			}
			if !d.IsDir() && !skip[filepath.ToSlash(rel)] {
				files = append(files, rel)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(files)
		fmt.Fprintf(w, "skill %s:\n", n)
		for _, e := range res.Excluded {
			fmt.Fprintf(w, "  EXCLUDED (deny-list): %s\n", e)
		}
		for _, f := range files {
			fmt.Fprintf(w, "  + %s\n%s", f, firstLines(filepath.Join(src, f), 5))
		}
		if len(res.Hits) > 0 {
			fmt.Fprintf(w, "  SECRET-LIKE CONTENT: %s\n", strings.Join(res.Hits, ", "))
			if !o.AllowSecrets {
				return nil, fmt.Errorf("skill %q: possible secrets in %s (use --allow-secrets to override)", n, strings.Join(res.Hits, ", "))
			}
		}
		sources = append(sources, src)
	}
	return sources, nil
}

func toSet(s []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range s {
		m[filepath.ToSlash(x)] = true
	}
	return m
}

// firstLines previews up to n text lines of a file (indented), empty for binaries.
func firstLines(path string, n int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var b strings.Builder
	sc := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for i := 0; i < n && sc.Scan(); i++ {
		l := Sanitize(sc.Text())
		if len(l) > 120 {
			l = l[:120]
		}
		b.WriteString("      | " + l + "\n")
	}
	return b.String()
}

func copyTree(src, dst string, skip map[string]bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symlink %s not allowed", rel)
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular file %s not allowed", rel)
		}
		if skip[filepath.ToSlash(rel)] {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if fi, err := d.Info(); err == nil && fi.Mode()&0o100 != 0 {
			mode = 0o755
		}
		return os.WriteFile(filepath.Join(dst, rel), data, mode)
	})
}

func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(ls[len(ls)-1])
}

// Upload publishes the named skills to the skills repo via one branch + PR.
func Upload(names []string, o UploadOpts, in io.Reader, w io.Writer) (string, error) {
	sources, err := preflight(names, o, w)
	if err != nil {
		return "", err
	}
	if o.DryRun {
		fmt.Fprintln(w, "dry-run: nothing uploaded")
		return "", nil
	}
	who, err := execRun("gh", "api", "user", "--jq", ".login,.id")
	if err != nil {
		return "", fmt.Errorf("gh not available or not logged in (install https://cli.github.com, then `gh auth login`): %w", err)
	}
	ls := strings.Fields(who)
	if len(ls) < 2 {
		return "", fmt.Errorf("unexpected `gh api user` output: %q", who)
	}
	login, id := ls[0], ls[1]

	if !o.Yes {
		fmt.Fprintf(w, "Publish %s to PUBLIC repo %s as %s? This cannot be recalled. [y/N] ", strings.Join(names, ", "), o.Slug, login)
		line, rerr := bufio.NewReader(in).ReadString('\n')
		if a := strings.TrimSpace(line); a != "y" && a != "Y" {
			if rerr != nil && a == "" {
				return "", fmt.Errorf("aborted: no confirmation on stdin (use --yes to skip the prompt)")
			}
			return "", fmt.Errorf("aborted")
		}
	}

	push, err := execRun("gh", "api", "repos/"+o.Slug, "--jq", ".permissions.push")
	if err != nil {
		return "", err
	}
	canPush := strings.TrimSpace(push) == "true"
	branch := "skills-" + time.Now().UTC().Format("20060102T150405")

	tmp, err := os.MkdirTemp("", "asaman-upload-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	repo := filepath.Join(tmp, "repo")

	cred := []string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential"}
	git := func(args ...string) (string, error) {
		return execRun("git", append(append([]string{}, cred...), args...)...)
	}
	gitIn := func(args ...string) (string, error) {
		return git(append([]string{"-C", repo}, args...)...)
	}
	up := "https://github.com/" + o.Slug + ".git"
	head := branch
	if canPush {
		if _, err := git("clone", "--branch", o.Branch, up, repo); err != nil {
			return "", err
		}
		if _, err := gitIn("checkout", "-b", branch); err != nil {
			return "", err
		}
	} else {
		full, err := execRun("gh", "api", "-X", "POST", "repos/"+o.Slug+"/forks", "--jq", ".full_name")
		if err != nil {
			return "", err
		}
		full = lastLine(full)
		owner, _, ok := strings.Cut(full, "/")
		if !ok {
			return "", fmt.Errorf("unexpected fork name %q", full)
		}
		forkURL := "https://github.com/" + full + ".git"
		var perr error
		for i := 0; i < 10; i++ {
			if _, perr = git("ls-remote", forkURL, "HEAD"); perr == nil {
				break
			}
			sleep(3 * time.Second)
		}
		if perr != nil {
			return "", fmt.Errorf("fork not ready: %w", perr)
		}
		for _, a := range [][]string{
			{"clone", forkURL, repo},
		} {
			if _, err := git(a...); err != nil {
				return "", err
			}
		}
		for _, a := range [][]string{
			{"remote", "add", "upstream", up},
			{"fetch", "upstream"},
			{"checkout", "-b", branch, "upstream/" + o.Branch},
		} {
			if _, err := gitIn(a...); err != nil {
				return "", err
			}
		}
		head = owner + ":" + branch
	}

	for i, n := range names {
		if _, err := os.Stat(filepath.Join(repo, n)); err == nil {
			if _, err := gitIn("rm", "-r", "-q", "--", n); err != nil {
				return "", err
			}
		}
		res, err := Scan(sources[i])
		if err != nil {
			return "", err
		}
		// Re-check Hits at copy time: the source may have changed while the
		// confirm prompt waited on the human, so the preflight scan is stale.
		// Never push a secret that appeared after the preview.
		if len(res.Hits) > 0 && !o.AllowSecrets {
			return "", fmt.Errorf("skill %q: possible secrets in %s appeared since preview (use --allow-secrets to override)", n, strings.Join(res.Hits, ", "))
		}
		if err := copyTree(sources[i], filepath.Join(repo, n), toSet(res.Excluded)); err != nil {
			return "", err
		}
		if _, err := gitIn("add", "-A", "--", n); err != nil {
			return "", err
		}
	}
	st, err := gitIn("status", "--porcelain")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(st) == "" {
		fmt.Fprintln(w, "already up to date; nothing to upload")
		return "", nil
	}

	msg := "skills: add/update " + strings.Join(names, ", ")
	hyg := []string{"-c", "user.name=" + login, "-c", "user.email=" + id + "+" + login + "@users.noreply.github.com",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
	if _, err := gitIn(append(append([]string{}, hyg...), "commit", "-q", "-m", msg)...); err != nil {
		return "", err
	}
	if _, err := gitIn("-c", "core.hooksPath=/dev/null", "push", "origin", branch); err != nil {
		return "", err
	}
	out, err := execRun("gh", "pr", "create", "--repo", o.Slug, "--base", o.Branch,
		"--title", msg, "--body", "Skills: "+strings.Join(names, ", "), "--head", head)
	if err != nil {
		return "", err
	}
	url := lastLine(out)
	fmt.Fprintln(w, url)
	return url, nil
}
