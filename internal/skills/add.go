package skills

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// backupRoot is where --force moves replaced skills; tests override it.
var backupRoot = func() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".asaman", "backups")
}()

const stagePrefix = ".asaman-tmp-"

// Add installs the named skills from slug@branch into every harness.
func Add(client *http.Client, slug, branch string, names []string, harnesses []Harness, force bool, w io.Writer) error {
	if len(names) == 0 {
		return errors.New("no skill names given")
	}
	want := map[string]bool{}
	var uniq []string
	for _, n := range names {
		if err := ValidName(n); err != nil {
			return fmt.Errorf("skill %q: %w", n, err)
		}
		if !want[n] {
			uniq = append(uniq, n)
		}
		want[n] = true
	}
	names = uniq
	if force && !filepath.IsAbs(backupRoot) {
		return fmt.Errorf("cannot resolve a home directory for backups (backup root %q is relative)", backupRoot)
	}
	tgz, cleanup, err := Download(client, slug, branch)
	if err != nil {
		return err
	}
	defer cleanup()
	for _, h := range harnesses {
		if err := addOne(tgz, h, names, want, force, w); err != nil {
			return fmt.Errorf("%s: %w", h.Name, err)
		}
	}
	return nil
}

func addOne(tgz string, h Harness, names []string, want map[string]bool, force bool, w io.Writer) error {
	if err := os.MkdirAll(h.SkillsDir, 0o755); err != nil {
		return err
	}
	sweepStale(h.SkillsDir)
	stage, err := os.MkdirTemp(h.SkillsDir, stagePrefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	got, err := ExtractTo(tgz, stage, want, DefaultLimits)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, g := range got {
		have[g] = true
	}
	for _, n := range names {
		if !have[n] {
			return fmt.Errorf("skill %q not found in repo", n)
		}
	}
	for _, n := range names {
		dst := filepath.Join(h.SkillsDir, n)
		var backup string
		if _, err := os.Lstat(dst); err == nil {
			if !force {
				fmt.Fprintf(w, "%s: skip %s (exists; use --force to replace)\n", h.Name, n)
				continue
			}
			if backup, err = backupDir(dst, h.Name, n); err != nil {
				return fmt.Errorf("backup %s: %w", n, err)
			}
			fmt.Fprintf(w, "%s: backed up %s -> %s\n", h.Name, n, backup)
		}
		if err := os.Rename(filepath.Join(stage, n), dst); err != nil {
			if backup != "" {
				if rerr := moveDir(backup, dst); rerr != nil {
					return fmt.Errorf("install %s: %v; ROLLBACK FAILED, your copy is at %s: %v", n, err, backup, rerr)
				}
			}
			return fmt.Errorf("install %s: %w", n, err)
		}
		fmt.Fprintf(w, "%s: installed %s\n", h.Name, n)
	}
	return nil
}

// backupDir moves src to <backupRoot>/<harness>/<name>-<ts>[-N], never overwriting.
func backupDir(src, harness, name string) (string, error) {
	dir := filepath.Join(backupRoot, harness)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(dir, name+"-"+time.Now().Format("20060102-150405"))
	dst := base
	for i := 1; ; i++ {
		if _, err := os.Lstat(dst); os.IsNotExist(err) {
			break
		}
		dst = fmt.Sprintf("%s-%d", base, i)
	}
	return dst, moveDir(src, dst)
}

// moveDir renames, falling back to copy+remove across devices.
func moveDir(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if err := copyTree(src, dst); err != nil {
		os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		t := filepath.Join(dst, rel)
		switch {
		case fi.IsDir():
			return os.MkdirAll(t, fi.Mode().Perm()|0o700)
		case fi.Mode()&os.ModeSymlink != 0:
			l, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(l, t)
		case fi.Mode().IsRegular():
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(t, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, in); err != nil {
				out.Close()
				return err
			}
			return out.Close()
		}
		return nil
	})
}

// sweepStale removes abandoned stage dirs older than 1h.
func sweepStale(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), stagePrefix) {
			continue
		}
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > time.Hour {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}
