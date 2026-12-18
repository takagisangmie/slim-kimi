package tools

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slim-kimi/internal/overlay"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/security"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Tools struct {
	Root     string
	Private  bool
	History  []string
	Changes  map[string]Backup
	Jobs     Jobs
	observed sync.Map // absolute path -> sha256 at last read or own write
}
type Backup struct {
	Existed bool
	Before  []byte
	Mode    fs.FileMode
	After   [32]byte
}

func (t *Tools) Resolve(path string) (string, error) { return security.Safe(t.Root, path, false) }
func load(p string) ([]byte, error) {
	st, e := os.Stat(p)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > 12<<20 {
		return nil, fmt.Errorf("expected regular file up to 12 MiB")
	}
	return os.ReadFile(p)
}
func (t *Tools) Read(path string, offset, n int) (string, error) {
	p, e := t.Resolve(path)
	if e != nil {
		return "", e
	}
	b, e := load(p)
	if e != nil {
		return "", e
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("not UTF-8 text")
	}
	t.observed.Store(p, sha256.Sum256(b))
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if offset < 0 {
		offset = len(lines) + offset + 1
	}
	i := min(len(lines), max(offset-1, 0))
	j := len(lines)
	if n > 0 && n < j-i {
		j = i + n
	}
	return strings.Join(lines[i:j], "\n"), nil
}
func (t *Tools) Image(path string) (*provider.Image, error) {
	p, e := t.Resolve(path)
	if e != nil {
		return nil, e
	}
	b, e := load(p)
	if e != nil {
		return nil, e
	}
	typ := http.DetectContentType(b)
	switch typ {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return nil, fmt.Errorf("unsupported image")
	}
	return &provider.Image{MIME: typ, Data: base64.StdEncoding.EncodeToString(b)}, nil
}
func (t *Tools) Change(path, old, content, mode string, all bool) error {
	p, e := t.Resolve(path)
	if e != nil {
		return e
	}
	prev, e := load(p)
	exists := e == nil
	if !exists && !os.IsNotExist(e) {
		return e
	}
	if oldHash, ok := t.observed.Load(p); ok && (!exists || oldHash != sha256.Sum256(prev)) {
		return fmt.Errorf("file changed since last read, read again before writing: %s", path)
	}
	perm := fs.FileMode(0644)
	if exists {
		st, e := os.Stat(p)
		if e != nil {
			return e
		}
		perm = st.Mode().Perm()
	}
	next := []byte(content)
	switch mode {
	case "append":
		next = append(bytes.Clone(prev), next...)
	case "edit":
		if !exists || old == "" || !utf8.Valid(prev) {
			return fmt.Errorf("edit requires a text file and old_string")
		}
		src := string(prev)
		if strings.Contains(src, "\r\n") {
			crlf := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n") }
			old = crlf(old)
			content = crlf(content)
		}
		count := strings.Count(src, old)
		if count == 0 || count > 1 && !all {
			return fmt.Errorf("%d matches: provide unique context or replace_all", count)
		}
		next = []byte(strings.ReplaceAll(src, old, content))
	case "", "overwrite":
	default:
		return fmt.Errorf("unknown mode")
	}
	if len(next) > 12<<20 {
		return fmt.Errorf("file limit exceeded")
	}
	if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return e
	}
	if t.Changes == nil {
		t.Changes = map[string]Backup{}
	}
	b, ok := t.Changes[p]
	if !ok {
		b = Backup{Existed: exists, Before: prev, Mode: perm}
	}
	if e = replace(p, next, perm); e != nil {
		return e
	}
	b.After = sha256.Sum256(next)
	t.Changes[p] = b
	t.observed.Store(p, b.After)
	return nil
}
func replace(p string, b []byte, mode fs.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".slim-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(mode); e == nil {
		_, e = f.Write(b)
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), p)
}
func (t *Tools) Undo(changes map[string]Backup) error {
	for p, v := range changes {
		safe, e := t.Resolve(p)
		if e != nil || safe != p {
			return fmt.Errorf("invalid backup path")
		}
		cur, e := load(p)
		if e != nil || sha256.Sum256(cur) != v.After {
			return fmt.Errorf("external edit: %s", p)
		}
	}
	for p, v := range changes {
		var e error
		t.observed.Delete(p)
		if v.Existed {
			e = replace(p, v.Before, v.Mode)
		} else {
			e = os.Remove(p)
		}
		if e != nil {
			return e
		}
	}
	return nil
}

type match struct {
	path  string
	mtime time.Time
}

func (t *Tools) Search(ctx context.Context, root, pattern, glob string, grep, fold bool) (string, error) {
	dir, e := t.Resolve(root)
	if e != nil {
		return "", e
	}
	var rx *regexp.Regexp
	if grep {
		if fold {
			pattern = "(?i)" + pattern
		}
		rx, e = regexp.Compile(pattern)
		if e != nil {
			return "", e
		}
	} else {
		glob = pattern
	}
	glob = filepath.ToSlash(glob)
	g := regexp.QuoteMeta(glob)
	g = strings.ReplaceAll(g, `\*\*/`, `(.*/)?`)
	g = strings.ReplaceAll(g, `\*\*`, `.*`)
	g = strings.ReplaceAll(g, `\*`, `[^/]*`)
	g = strings.ReplaceAll(g, `\?`, `[^/]`)
	globRX, e := regexp.Compile("^" + g + "$")
	if e != nil {
		return "", e
	}
	var files []match
	e = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if _, err = t.Resolve(p); err != nil {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if glob != "" && !globRX.MatchString(filepath.ToSlash(rel)) && !globRX.MatchString(d.Name()) {
			return nil
		}
		st, err := d.Info()
		if err == nil && st.Mode().IsRegular() {
			files = append(files, match{p, st.ModTime()})
		}
		return nil
	})
	if e != nil {
		return "", e
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].mtime.After(files[j].mtime) })
	var out strings.Builder
	rg := ""
	// Avoid spawning a process per file on large trees.
	if grep && len(files) <= 32 {
		rg, _ = overlay.SearchBinary()
	}
	for _, m := range files {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if out.Len() > 50000 {
			break
		}
		path, _ := filepath.Rel(t.Root, m.path)
		path = filepath.ToSlash(path)
		if !grep {
			fmt.Fprintln(&out, path)
			continue
		}
		b, e := load(m.path)
		if e != nil || bytes.IndexByte(b, 0) >= 0 {
			continue
		}
		// Feed only validated content to rg. Never let an external walker bypass root checks.
		if rg != "" {
			cmd := exec.CommandContext(ctx, rg, "--no-config", "--color=never", "-n", "-e", pattern, "-")
			cmd.Env = security.Env()
			cmd.Stdin = bytes.NewReader(b)
			var buf bytes.Buffer
			cmd.Stdout = &buf
			err := cmd.Run()
			if err == nil {
				for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
					fmt.Fprintln(&out, path+":"+line)
				}
				continue
			}
			if ex, ok := err.(*exec.ExitError); ok && ex.ExitCode() == 1 {
				continue
			}
		}
		for i, line := range bytes.Split(b, []byte{'\n'}) {
			if rx.Match(line) {
				fmt.Fprintf(&out, "%s:%d:%s\n", path, i+1, line)
				if out.Len() > 50000 {
					break
				}
			}
		}
	}
	return out.String(), nil
}
