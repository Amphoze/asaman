package skills

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ScanResult lists paths (relative to the scanned dir, slash-separated).
type ScanResult struct {
	Excluded []string // deny-listed; must not be uploaded
	Hits     []string // contents match a secret pattern (or unreadable/non-regular)
}

var denyGlobs = []string{".env*", "*.pem", "*key*", "id_*"}

var secretRes = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN`),
	regexp.MustCompile(`xox[bpas]-`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	// keyword followed by (or following) a long base64/hex run
	regexp.MustCompile(`(?i)(secret|token|api[_-]?key)[^A-Za-z0-9]{0,8}[A-Za-z0-9+/_=-]{20,}`),
	regexp.MustCompile(`(?i)[A-Za-z0-9+/_=-]{20,}[^A-Za-z0-9]{0,8}(secret|token|api[_-]?key)`),
}

// denied reports whether rel lives under .git/ or node_modules/ (any depth)
// or its basename matches a deny glob. Case-insensitive: prefer false positives.
func denied(rel string) bool {
	parts := strings.Split(strings.ToLower(rel), "/")
	for _, p := range parts[:len(parts)-1] {
		if p == ".git" || p == "node_modules" {
			return true
		}
	}
	base := parts[len(parts)-1]
	if base == ".git" || base == "node_modules" {
		return true
	}
	for _, g := range denyGlobs {
		if ok, _ := filepath.Match(g, base); ok {
			return true
		}
	}
	return false
}

// Scan walks dir, classifying files. Excluded files are not content-scanned.
// ponytail: whole-file ReadFile; skill files are small, stream if that changes.
func Scan(dir string) (ScanResult, error) {
	var res ScanResult
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		r, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(r)
		if denied(rel) {
			res.Excluded = append(res.Excluded, rel)
			return nil
		}
		if !d.Type().IsRegular() { // symlink etc.: can't vouch for it
			res.Hits = append(res.Hits, rel)
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, re := range secretRes {
			if re.Match(b) {
				res.Hits = append(res.Hits, rel)
				break
			}
		}
		return nil
	})
	return res, err
}
