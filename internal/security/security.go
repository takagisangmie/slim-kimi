package security

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var secrets struct {
	sync.RWMutex
	keys []string
}

func Register(keys ...string) {
	secrets.Lock()
	defer secrets.Unlock()
	for _, k := range keys {
		if k != "" && !slices.Contains(secrets.keys, k) {
			secrets.keys = append(secrets.keys, k)
			b, _ := json.Marshal(k)
			if v := string(b[1 : len(b)-1]); v != k {
				secrets.keys = append(secrets.keys, v)
			}
		}
	}
	slices.SortFunc(secrets.keys, func(a, b string) int { return len(b) - len(a) })
}
func Redact(s string) string {
	secrets.RLock()
	defer secrets.RUnlock()
	for _, key := range secrets.keys {
		s = strings.ReplaceAll(s, key, "[REDACTED]")
	}
	return s
}

// RedactChunk holds any suffix that might be the start of a split key.
func RedactChunk(s string) (ready, pending string) {
	secrets.RLock()
	defer secrets.RUnlock()
	for _, key := range secrets.keys {
		s = strings.ReplaceAll(s, key, "[REDACTED]")
	}
	end := len(s)
	for _, key := range secrets.keys {
		for i := min(len(s), len(key)-1); i > len(s)-end; i-- {
			if strings.HasSuffix(s, key[:i]) {
				end = len(s) - i
				break
			}
		}
	}
	return s[:end], s[end:]
}
func Env() []string {
	var out []string
	for _, line := range os.Environ() {
		k, _, _ := strings.Cut(line, "=")
		if SecretName(k) {
			continue
		}
		out = append(out, line)
	}
	return out
}

type Auth struct {
	Provider string `json:"provider"`
	Key      string `json:"api_key"`
	Base     string `json:"base_url"`
	Model    string `json:"model"`
}

func (a Auth) Status() Auth {
	if a.Key != "" {
		a.Key = "[REDACTED]"
	}
	return a
}

// Check each existing component, without following symbolic links or junctions.
func Safe(root, path string, internal bool) (string, error) {
	if path == "" {
		path = "."
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsLocal(path) {
			return "", fmt.Errorf("outside workspace: %s", path)
		}
		path = filepath.Join(root, path)
	}
	rel, e := filepath.Rel(root, filepath.Clean(path))
	if e != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("outside workspace: %s", path)
	}
	cur := root
	if rel == "." {
		return cur, nil
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		low := strings.ToLower(part)
		if invalidComponent(part) || !internal && (low == ".git" || low == ".slim-kimi" || low == ".ssh" || low == ".gnupg" || low == ".aws" || low == ".env" || strings.HasPrefix(low, ".env.") || low == "auth.json") {
			return "", fmt.Errorf("protected path: %s", part)
		}
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if isLink(st) {
			return "", fmt.Errorf("linked path rejected: %s", cur)
		}
	}
	return cur, nil
}

// ProtectedRoot checks the entire grant, including components Safe would
// otherwise strip from an absolute path before checking the relative tail.
func ProtectedRoot(dir string) bool {
	for _, part := range strings.Split(filepath.Clean(dir), string(filepath.Separator)) {
		switch strings.ToLower(strings.TrimRight(part, ". ")) {
		case ".git", ".slim-kimi", ".ssh", ".gnupg", ".aws":
			return true
		}
	}
	return false
}

func SecretName(k string) bool {
	k = strings.ToUpper(k)
	for _, v := range []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "COOKIE", "AUTHORIZATION", "BEARER"} {
		if strings.Contains(k, v) {
			return true
		}
	}
	return false
}
