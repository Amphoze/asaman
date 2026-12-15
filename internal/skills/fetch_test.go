package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type ent struct {
	name string
	typ  byte
	body string
	link string
}

func mkTgz(t *testing.T, ents []ent) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range ents {
		if e.typ == 0 {
			e.typ = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: 0o4755, Linkname: e.link}
		if e.typ == tar.TypeXGlobalHeader {
			h.Mode, h.PAXRecords = 0, map[string]string{"comment": "abc"}
		}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	p := filepath.Join(t.TempDir(), "x.tgz")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"", ".", "..", "-x", ".git", "a/b"} {
		if ValidName(n) == nil {
			t.Errorf("%q should be invalid", n)
		}
	}
	for _, n := range []string{"review-loop", "a_b.c"} {
		if err := ValidName(n); err != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
}

func TestExtractToRejectsEscape(t *testing.T) {
	for _, bad := range []string{"skills-master/x/../../evil", "/etc/evil", "skills-master//abs", "skills-master/x/../y"} {
		tgz := mkTgz(t, []ent{{name: "skills-master/x/SKILL.md", body: "hi"}, {name: bad, body: "e"}})
		dest := filepath.Join(t.TempDir(), "d")
		if _, err := ExtractTo(tgz, dest, nil, DefaultLimits); err == nil {
			t.Errorf("%q: expected error", bad)
		}
		if _, err := os.Stat(filepath.Join(dest, "x", "SKILL.md")); err == nil {
			t.Errorf("%q: partial extraction left behind", bad)
		}
	}
}

func TestExtractToRejectsSymlink(t *testing.T) {
	for _, typ := range []byte{tar.TypeSymlink, tar.TypeLink} {
		tgz := mkTgz(t, []ent{{name: "skills-master/x/SKILL.md", body: "hi"}, {name: "skills-master/x/l", typ: typ, link: "/etc/passwd"}})
		dest := filepath.Join(t.TempDir(), "d")
		if _, err := ExtractTo(tgz, dest, nil, DefaultLimits); err == nil {
			t.Errorf("type %c: expected error", typ)
		}
		if _, err := os.Stat(filepath.Join(dest, "x")); err == nil {
			t.Errorf("type %c: partial extraction", typ)
		}
	}
}

func TestExtractToBomb(t *testing.T) {
	tgz := mkTgz(t, []ent{{name: "s-m/x/SKILL.md", body: "this is way more than ten bytes"}})
	if _, err := ExtractTo(tgz, t.TempDir(), nil, Limits{MaxBytes: 10, MaxEntries: 100}); err == nil {
		t.Error("expected bytes limit error")
	}
	tgz = mkTgz(t, []ent{{name: "s-m/x/a", body: "1"}, {name: "s-m/x/b", body: "1"}, {name: "s-m/x/c", body: "1"}})
	if _, err := ExtractTo(tgz, t.TempDir(), nil, Limits{MaxBytes: 1 << 20, MaxEntries: 2}); err == nil {
		t.Error("expected entries limit error")
	}
}

func TestExtractToOkWantAndModes(t *testing.T) {
	tgz := mkTgz(t, []ent{
		{name: "pax_global_header", typ: tar.TypeXGlobalHeader},
		{name: "skills-master/", typ: tar.TypeDir},
		{name: "skills-master/README.md", body: "r"},
		{name: "skills-master/.github/w.yml", body: "w"},
		{name: "skills-master/a/SKILL.md", body: "A"},
		{name: "skills-master/a/sub/f.txt", body: "F"},
		{name: "skills-master/b/SKILL.md", body: "B"},
	})
	dest := filepath.Join(t.TempDir(), "d")
	got, err := ExtractTo(tgz, dest, map[string]bool{"a": true}, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("extracted=%v", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "b")); err == nil {
		t.Error("b should not be extracted")
	}
	fi, err := os.Stat(filepath.Join(dest, "a", "sub", "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		t.Errorf("special bits kept: %v", fi.Mode())
	}
	dest2 := filepath.Join(t.TempDir(), "d")
	got, err = ExtractTo(tgz, dest2, nil, DefaultLimits)
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("all: %v %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dest2, ".github")); err == nil {
		t.Error(".github should be skipped")
	}
}

func TestReadMeta(t *testing.T) {
	tgz := mkTgz(t, []ent{
		{name: "skills-master/README.md", body: "r"},
		{name: "skills-master/foo/SKILL.md", body: "---\nname: foo\ndescription: Bar baz\n---\nbody"},
		{name: "skills-master/bad/SKILL.md", body: "---\nname: other\ndescription: x\n---\n"},
		{name: "skills-master/nofm/SKILL.md", body: "no frontmatter"},
		{name: "skills-master/empty/x.txt", body: "x"},
	})
	got, err := ReadMeta(tgz)
	if err != nil {
		t.Fatal(err)
	}
	if want := []SkillMeta{{"foo", "Bar baz"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestSanitizeStripsEscape(t *testing.T) {
	if g := Sanitize("a\x1b[31mb\x07"); g != "ab" {
		t.Errorf("got %q", g)
	}
	if g := Sanitize("x\x1b]0;title\x07y\n"); g != "xy" {
		t.Errorf("got %q", g)
	}
}

// Real GNU-tar PAX 1.0 sparse archive (~450 B compressed, w/foo/big declares 300 MiB).
// capReader only counts physical bytes, so the cap must also bound declared sizes.
const sparseTgzB64 = "H4sIAAAAAAAAA+2X3U7CMBTHd72n2BOMtqcfcMGtH5EYE+IDVKk6wxjZMCM8vd0WdI4xQNlQOb+bQ3pYTpv2/z+t37vTyyujJyZOeqnTCsQiOc+jpRoJBeZQAZQwrrhSDqHE/nC8ZTvT+cpbstCxnUoXtX4hQLxwEYRmSNVAARekr3wQbCC4oMK1Wd2YfdyePfXKkH1Ie+3XyDSulMgiVYKU45qK/pkA4nii/al96l+H85doZbb+b1e+am5/hLTs/09R1EaNw/2fUsbQ/7ug3v9l7uHqW/6//vbUK0P2Ic1E33IPONz/ASig/3dBsf+lHjC+uR6N/HByxBqH+z8DG9D/O6De/5WUSgLd4v+l7lDj/+tvT70yZB8K/bcg+hK5/iVv8P+q/u1Zsv7fiSbP3P+XqNOzZqP/PwTPx66xq/8D4dX3X2YX2P87gDHv8vbeT+Y6Towf6tcoHlK3MhrM7Chx2aA8OtO28xfHx54ZF6CcjI2eJsHKDMF6uWJ9Qtz6m4ZofGmKxpuGwJfmjyk20O7cON+4i2BqfCoplxyOZgU7+j/dfP8pxjj2/y6wd/wPhRJUEoIgCIIgCIIgyL/lHS8xDmsAKAAA"

func TestExtractToSparseBomb(t *testing.T) {
	raw, _ := base64.StdEncoding.DecodeString(sparseTgzB64)
	p := filepath.Join(t.TempDir(), "s.tgz")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if _, err := ExtractTo(p, dest, nil, Limits{1 << 20, 100}); err == nil {
		t.Fatal("sparse bomb accepted")
	}
	if es, _ := os.ReadDir(dest); len(es) != 0 {
		t.Fatalf("partial output: %v", es)
	}
}
