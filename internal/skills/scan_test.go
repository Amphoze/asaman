package skills

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScanDenyList(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.txt":          "hello",
		".env":           "xoxb-1234567890",
		".env.local":     "x",
		"k.pem":          "x",
		"my_api_key.txt": "x",
		"id_rsa":         "x",
		"node_modules/x": "x",
		".git/config":    "x",
		"sub/.git/HEAD":  "x",
		"sub/Key.md":     "x",
	})
	r, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{".env", ".env.local", "k.pem", "my_api_key.txt", "id_rsa", "node_modules/x", ".git/config", "sub/.git/HEAD", "sub/Key.md"} {
		if !slices.Contains(r.Excluded, w) {
			t.Errorf("want %q excluded, got %v", w, r.Excluded)
		}
	}
	if slices.Contains(r.Excluded, "a.txt") {
		t.Errorf("a.txt wrongly excluded")
	}
	if len(r.Hits) != 0 {
		t.Errorf("excluded files must not be scanned, hits=%v", r.Hits)
	}
}

func TestScanSecretHit(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"slack.md": "token xoxb-123456789012-abcdef",
		"pem.md":   "-----BEGIN RSA PRIVATE KEY-----",
		"aws.md":   "AKIAABCDEFGHIJKLMNOP",
		"gen.md":   `api_key: "A1b2C3d4E5f6G7h8I9j0K1l2M3n4"`,
		"gen2.md":  "SECRET=0123456789abcdef0123456789abcdef",
		"ok.md":    "plain text, mentions a token in prose only",
	})
	r, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"slack.md", "pem.md", "aws.md", "gen.md", "gen2.md"} {
		if !slices.Contains(r.Hits, w) {
			t.Errorf("want %q in hits, got %v", w, r.Hits)
		}
	}
	if slices.Contains(r.Hits, "ok.md") {
		t.Errorf("ok.md false hit")
	}
}

func TestScanClean(t *testing.T) {
	dir := writeFiles(t, map[string]string{"SKILL.md": "---\nname: x\n---\nJust docs."})
	r, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Excluded) != 0 || len(r.Hits) != 0 {
		t.Errorf("want clean, got %+v", r)
	}
}

func TestScanMissesRegression(t *testing.T) {
	d := t.TempDir()
	c := map[string]string{
		"aligned.conf": "secret            = \"abcdefghijklmnopqrstuvwxyz123456\"\n",
		"pw.txt":       "password=Xk29dLqPz81mNcVb7TrYhGs\n",
		"gh.txt":       "x ghp_abcdefghijklmnopqrstuvwxyz0123456789\n",
		"sk.txt":       "K=sk-proj-abcdefghijklmnopqrstuvwxyz0123\n",
		"asia.txt":     "ASIAABCDEFGHIJKLMNOP\n",
		"jwt.txt":      "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijk\n",
	}
	for k, v := range c {
		if err := os.WriteFile(filepath.Join(d, k), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Scan(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Hits) != len(c) {
		t.Fatalf("missed secrets: hits=%v", r.Hits)
	}
}
