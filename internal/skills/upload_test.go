package skills

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkSkill(t *testing.T, root, dir, fmName, extraFile, extra string) {
	t.Helper()
	d := filepath.Join(root, dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + fmName + "\ndescription: Does a thing\n---\nbody\n"
	os.WriteFile(filepath.Join(d, "SKILL.md"), []byte(md), 0o644)
	if extraFile != "" {
		os.WriteFile(filepath.Join(d, extraFile), []byte(extra), 0o644)
	}
}

func TestPreflightNameMismatch(t *testing.T) {
	root := t.TempDir()
	mkSkill(t, root, "foo", "bar", "", "")
	_, err := preflight([]string{"foo"}, UploadOpts{FromRoot: root}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("want name mismatch error")
	}
}

func TestPreflightSecretBlocks(t *testing.T) {
	root := t.TempDir()
	mkSkill(t, root, "foo", "foo", "notes.md", "tok xoxb-1234567890-abcdefghij\n")
	_, err := preflight([]string{"foo"}, UploadOpts{FromRoot: root, Yes: true}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "notes.md") {
		t.Fatalf("want error naming notes.md, got %v", err)
	}
	if _, err := preflight([]string{"foo"}, UploadOpts{FromRoot: root, AllowSecrets: true}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestPreflightRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	mkSkill(t, root, "real", "real", "", "")
	os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "foo"))
	if _, err := preflight([]string{"foo"}, UploadOpts{FromRoot: root}, &bytes.Buffer{}); err == nil {
		t.Fatal("want symlink error")
	}
}

func TestUploadDryRunNoExec(t *testing.T) {
	root := t.TempDir()
	mkSkill(t, root, "foo", "foo", ".env", "A=1")
	old := execRun
	defer func() { execRun = old }()
	execRun = func(string, ...string) (string, error) {
		t.Fatal("execRun must not be called on dry-run")
		return "", nil
	}
	var w bytes.Buffer
	url, err := Upload([]string{"foo"}, UploadOpts{FromRoot: root, DryRun: true}, strings.NewReader(""), &w)
	if err != nil || url != "" {
		t.Fatalf("url=%q err=%v", url, err)
	}
	if !strings.Contains(w.String(), "SKILL.md") || !strings.Contains(w.String(), ".env") {
		t.Fatalf("output missing file list/excluded: %s", w.String())
	}
}

func TestUploadNonTtyNoYesAborts(t *testing.T) {
	root := t.TempDir()
	mkSkill(t, root, "foo", "foo", "", "")
	old := execRun
	defer func() { execRun = old }()
	var calls []string
	execRun = func(n string, a ...string) (string, error) {
		calls = append(calls, n+" "+strings.Join(a, " "))
		if len(a) > 1 && a[0] == "api" && a[1] == "user" {
			return "me\n1\n", nil
		}
		t.Fatalf("unexpected exec after abort: %v", a)
		return "", nil
	}
	_, err := Upload([]string{"foo"}, UploadOpts{Slug: "o/s", Branch: "master", FromRoot: root}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil {
		t.Fatal("want abort error")
	}
}
