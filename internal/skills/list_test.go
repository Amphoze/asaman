package skills

import (
	"bytes"
	"strings"
	"testing"
)

func TestListFormats(t *testing.T) {
	p := mkTgz(t, []ent{
		{name: "skills-master/foo/SKILL.md", body: "---\nname: foo\ndescription: Bar baz\n---\nx"},
		{name: "skills-master/longer-name/SKILL.md", body: "---\nname: longer-name\ndescription: Qux\n---\nx"},
	})
	var b bytes.Buffer
	if err := listFromTarball(p, &b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, s := range []string{"foo", "Bar baz", "longer-name", "Qux"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in %q", s, out)
		}
	}
	for _, r := range strings.ReplaceAll(out, "\n", "") {
		if r < 0x20 || r == 0x7f {
			t.Errorf("control char %q", r)
		}
	}
	// aligned: descriptions start at the same column
	l := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if strings.Index(l[0], "Bar") != strings.Index(l[1], "Qux") {
		t.Errorf("not aligned: %q", out)
	}
}

func TestListEmpty(t *testing.T) {
	p := mkTgz(t, []ent{{name: "skills-master/README.md", body: "x"}})
	var b bytes.Buffer
	if err := listFromTarball(p, &b); err != nil || !strings.Contains(b.String(), "no skills") {
		t.Fatalf("%v %q", err, b.String())
	}
}
