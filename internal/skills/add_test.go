package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixtureClient(t *testing.T) *http.Client {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := "---\nname: foo\ndescription: d\n---\nNEW"
	tw.WriteHeader(&tar.Header{Name: "skills-master/foo/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: "skills-master/foo/SKILL.md", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
	tw.Write([]byte(body))
	tw.Close()
	gz.Close()
	return &http.Client{Transport: rtFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(buf.Bytes()))}, nil
	})}
}

func setup(t *testing.T) (Harness, string) {
	bk := t.TempDir()
	old := backupRoot
	backupRoot = bk
	t.Cleanup(func() { backupRoot = old })
	return Harness{Name: "h", SkillsDir: filepath.Join(t.TempDir(), "skills")}, bk
}

func TestAddInstallsNew(t *testing.T) {
	h, _ := setup(t)
	if err := Add(fixtureClient(t), "o/r", "master", []string{"foo"}, []Harness{h}, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(h.SkillsDir, "foo", "SKILL.md"))
	if err != nil || !strings.Contains(string(b), "NEW") {
		t.Fatalf("not installed: %v %s", err, b)
	}
	ents, _ := os.ReadDir(h.SkillsDir)
	if len(ents) != 1 {
		t.Fatalf("stage dir leaked: %v", ents)
	}
}

func TestAddMissingNameErrors(t *testing.T) {
	h, _ := setup(t)
	if err := Add(fixtureClient(t), "o/r", "master", []string{"foo", "nope"}, []Harness{h}, false, io.Discard); err == nil {
		t.Fatal("want error for missing name")
	}
	if _, err := os.Stat(filepath.Join(h.SkillsDir, "foo")); err == nil {
		t.Fatal("partial install")
	}
}

func TestAddForceBacksUp(t *testing.T) {
	h, bk := setup(t)
	old := filepath.Join(h.SkillsDir, "foo")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "sentinel"), []byte("mine"), 0o644)
	if err := Add(fixtureClient(t), "o/r", "master", []string{"foo"}, []Harness{h}, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(old, "SKILL.md")); !strings.Contains(string(b), "NEW") {
		t.Fatal("new content missing")
	}
	if _, err := os.Stat(filepath.Join(old, "sentinel")); err == nil {
		t.Fatal("old file still in place")
	}
	m, _ := filepath.Glob(filepath.Join(bk, "h", "foo-*", "sentinel"))
	if len(m) != 1 {
		t.Fatalf("sentinel not backed up: %v", m)
	}
}

func TestAddSkipsExisting(t *testing.T) {
	h, _ := setup(t)
	old := filepath.Join(h.SkillsDir, "foo")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "sentinel"), []byte("mine"), 0o644)
	var w bytes.Buffer
	if err := Add(fixtureClient(t), "o/r", "master", []string{"foo"}, []Harness{h}, false, &w); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(old, "sentinel")); err != nil {
		t.Fatal("original lost")
	}
	if _, err := os.Stat(filepath.Join(old, "SKILL.md")); err == nil {
		t.Fatal("overwritten")
	}
	if !strings.Contains(w.String(), "skip") {
		t.Fatalf("no notice: %q", w.String())
	}
}

func TestAddDuplicateNamesForce(t *testing.T) {
	h, _ := setup(t)
	h2 := Harness{Name: "h2", SkillsDir: filepath.Join(t.TempDir(), "skills")}
	os.MkdirAll(filepath.Join(h.SkillsDir, "foo"), 0o755)
	os.WriteFile(filepath.Join(h.SkillsDir, "foo", "SKILL.md"), []byte("OLD"), 0o644)
	if err := Add(fixtureClient(t), "o/r", "master", []string{"foo", "foo"}, []Harness{h, h2}, true, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h2.SkillsDir, "foo", "SKILL.md")); err != nil {
		t.Fatal("second harness not installed")
	}
}
