// Package skills fetches, inspects and installs agent skills from a GitHub repo tarball.
package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type SkillMeta struct{ Name, Description string }

type Limits struct {
	MaxBytes   int64
	MaxEntries int
}

var DefaultLimits = Limits{64 << 20, 10000}

var (
	nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	escRe  = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b.`)
)

// ValidName: safe single path segment for a skill dir.
func ValidName(name string) error {
	if !nameRe.MatchString(name) || name == "." || name == ".." || name[0] == '-' || name[0] == '.' {
		return fmt.Errorf("invalid skill name %q", name)
	}
	return nil
}

// Sanitize strips ANSI/OSC escapes and ASCII control characters.
func Sanitize(s string) string {
	s = escRe.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// ParseSkillMeta reads YAML frontmatter between leading "---" fences.
func ParseSkillMeta(skillMD []byte) (name, description string, err error) {
	b := bytes.TrimPrefix(skillMD, []byte("\xef\xbb\xbf"))
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return "", "", errors.New("no frontmatter")
	}
	b = b[4:]
	end := bytes.Index(b, []byte("\n---"))
	if end < 0 {
		return "", "", errors.New("unterminated frontmatter")
	}
	var fm struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal(b[:end], &fm); err != nil {
		return "", "", fmt.Errorf("frontmatter: %w", err)
	}
	return fm.Name, fm.Description, nil
}

// capReader errors (not EOF) once more than max bytes have been read.
type capReader struct {
	r    io.Reader
	left int64
}

var errTooBig = errors.New("archive exceeds size limit")

func (c *capReader) Read(p []byte) (int, error) {
	if c.left < 0 {
		return 0, errTooBig
	}
	if int64(len(p)) > c.left+1 {
		p = p[:c.left+1]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if c.left < 0 {
		return 0, errTooBig
	}
	return n, err
}

// Download fetches the branch tarball to a temp file.
func Download(client *http.Client, slug, branch string) (string, func(), error) {
	url := "https://github.com/" + slug + "/archive/refs/heads/" + branch + ".tar.gz"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", "asaman")
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	f, err := os.CreateTemp("", "asaman-skills-*.tgz")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.Remove(f.Name()) }
	_, err = io.Copy(f, &capReader{r: resp.Body, left: DefaultLimits.MaxBytes})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return f.Name(), cleanup, nil
}

// splitEntry strips the first path segment and rejects absolute/".." paths
// BEFORE any Clean. rel=="" means the entry is the wrapper itself (skip).
func splitEntry(name string) (rel string, err error) {
	if strings.HasPrefix(name, "/") || strings.ContainsRune(name, '\\') || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("hostile path %q", name)
	}
	_, rest, _ := strings.Cut(name, "/")
	if strings.HasPrefix(rest, "/") {
		return "", fmt.Errorf("absolute path in %q", name)
	}
	var segs []string
	for _, s := range strings.Split(rest, "/") {
		switch s {
		case "..":
			return "", fmt.Errorf("path escape in %q", name)
		case ".", "":
		default:
			segs = append(segs, s)
		}
	}
	// first segment itself must not be ".."/absolute: covered by the prefix check above
	if strings.HasPrefix(name, "..") && !strings.Contains(name, "/") {
		return "", fmt.Errorf("path escape in %q", name)
	}
	return strings.Join(segs, "/"), nil
}

func openTgz(path string, max int64) (*tar.Reader, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return tar.NewReader(&capReader{r: gz, left: max}), func() { gz.Close(); f.Close() }, nil
}

// ReadMeta lists top-level skills (<dir>/SKILL.md) with sanitized descriptions.
func ReadMeta(tgzPath string) ([]SkillMeta, error) {
	tr, closeFn, err := openTgz(tgzPath, DefaultLimits.MaxBytes)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	var out []SkillMeta
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if n >= DefaultLimits.MaxEntries {
			return nil, errors.New("archive exceeds entry limit")
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		rel, err := splitEntry(h.Name)
		if err != nil {
			continue
		}
		dir, file, ok := strings.Cut(rel, "/")
		if !ok || file != "SKILL.md" || ValidName(dir) != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, 1<<20))
		if err != nil {
			return nil, err
		}
		name, desc, err := ParseSkillMeta(b)
		if err != nil || name != dir {
			fmt.Fprintf(os.Stderr, "warning: skipping skill %q: bad frontmatter or name mismatch\n", dir)
			continue
		}
		first, _, _ := strings.Cut(strings.TrimSpace(desc), "\n")
		out = append(out, SkillMeta{Name: dir, Description: Sanitize(strings.TrimSpace(first))})
	}
	return out, nil
}

type plan struct {
	rel  string
	dir  bool
	mode os.FileMode
}

// scan validates the whole archive (nothing is written) and returns the selected entries.
func scan(tgzPath string, want map[string]bool, lim Limits) ([]plan, []string, error) {
	tr, closeFn, err := openTgz(tgzPath, lim.MaxBytes)
	if err != nil {
		return nil, nil, err
	}
	defer closeFn()
	var plans []plan
	seen := map[string]bool{}
	var tops []string
	var logical int64 // sum of declared sizes: sparse (PAX 1.0) holes inflate past the capReader
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if n >= lim.MaxEntries {
			return nil, nil, errors.New("archive exceeds entry limit")
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		rel, err := splitEntry(h.Name)
		if err != nil {
			return nil, nil, err
		}
		top, _, nested := strings.Cut(rel, "/")
		if rel == "" || (!nested && h.Typeflag != tar.TypeDir) {
			continue // wrapper dir or top-level file (README.md etc.)
		}
		if want != nil && !want[top] || want == nil && ValidName(top) != nil {
			continue
		}
		switch h.Typeflag {
		case tar.TypeReg:
			if logical += h.Size; h.Size < 0 || logical > lim.MaxBytes {
				return nil, nil, errTooBig
			}
			if _, err := io.Copy(io.Discard, tr); err != nil { // enforces byte cap
				return nil, nil, err
			}
			plans = append(plans, plan{rel: rel, mode: os.FileMode(h.Mode)&0o777 | 0o600})
		case tar.TypeDir:
			plans = append(plans, plan{rel: rel, dir: true})
		default:
			return nil, nil, fmt.Errorf("disallowed entry type %q for %q", string(h.Typeflag), h.Name)
		}
		if !seen[top] {
			seen[top] = true
			tops = append(tops, top)
		}
	}
	return plans, tops, nil
}

// ExtractTo extracts wanted top-level skill dirs (want==nil: all) into destDir.
// The archive is fully validated first; any hostile entry aborts with nothing written.
func ExtractTo(tgzPath, destDir string, want map[string]bool, lim Limits) ([]string, error) {
	plans, tops, err := scan(tgzPath, want, lim)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	tr, closeFn, err := openTgz(tgzPath, lim.MaxBytes)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	var created []string
	fail := func(err error) ([]string, error) {
		for i := len(created) - 1; i >= 0; i-- {
			os.Remove(created[i])
		}
		return nil, err
	}
	mk := func(dir string) error { // MkdirAll that records what it created
		var missing []string
		for d := dir; d != root; d = filepath.Dir(d) {
			if _, err := os.Stat(d); err == nil {
				break
			}
			missing = append(missing, d)
		}
		for i := len(missing) - 1; i >= 0; i-- {
			if err := os.Mkdir(missing[i], 0o755); err != nil {
				return err
			}
			created = append(created, missing[i])
		}
		return nil
	}
	idx := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail(err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		rel, _ := splitEntry(h.Name)
		if idx >= len(plans) || plans[idx].rel != rel {
			continue
		}
		p := plans[idx]
		idx++
		target := filepath.Join(root, filepath.FromSlash(p.rel))
		if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return fail(fmt.Errorf("path escape %q", p.rel))
		}
		if p.dir {
			if err := mk(target); err != nil {
				return fail(err)
			}
			continue
		}
		if err := mk(filepath.Dir(target)); err != nil {
			return fail(err)
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, p.mode)
		if err != nil {
			return fail(err)
		}
		created = append(created, target)
		_, err = io.Copy(f, tr)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fail(err)
		}
	}
	sortStrings(tops)
	return tops, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
