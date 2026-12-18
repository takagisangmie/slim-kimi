package tools

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slim-kimi/internal/security"
	"strings"
	"testing"
	"time"
)

func TestWorkspace(t *testing.T) {
	f := Tools{Root: t.TempDir()}
	t.Setenv("KIMI_DISABLE_EMBEDDED_RG", "1")
	for _, p := range []string{"../x", ".git/config", ".env.local", ".slim-kimi/auth.json", filepath.Join(t.TempDir(), "file")} {
		if _, e := f.Resolve(p); e == nil {
			t.Fatal(p)
		}
	}
	for _, v := range []struct{ p, mode string }{{"a", "overwrite"}, {"z/b", "overwrite"}, {"z/b", "append"}} {
		if e := f.Change(v.p, "", "value\n", v.mode, false); e != nil {
			t.Fatal(e)
		}
	}
	past := time.Now().Add(-time.Hour)
	if e := os.Chtimes(filepath.Join(f.Root, "a"), past, past); e != nil {
		t.Fatal(e)
	}
	if s, e := f.Search(t.Context(), ".", "**/*", "", false, false); e != nil || s != "z/b\na\n" {
		t.Fatal(s, e)
	}
	if s, e := f.Search(t.Context(), ".", "VALUE", "**/b", true, true); e != nil || s != "z/b:1:value\nz/b:2:value\n" {
		t.Fatal(s, e)
	}
	if e := os.WriteFile(filepath.Join(f.Root, "a"), []byte("external"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := f.Undo(f.Changes); e == nil {
		t.Fatal("overwrote an external edit")
	}
	if _, e := os.Stat(filepath.Join(f.Root, "z/b")); e != nil {
		t.Fatal("partial rollback")
	}
}
func TestNetworkAndCredentials(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "local-ok") }))
	defer s.Close()
	var f Tools
	if _, e := f.Fetch(t.Context(), s.URL); e == nil {
		t.Fatal("private target")
	}
	f.Private = true
	if out, e := f.Fetch(t.Context(), s.URL); e != nil || !strings.Contains(out, "local-ok") {
		t.Fatal(out, e)
	}
	t.Setenv("DEMO_API_KEY", "super-secret-123")
	security.Register("super-secret-123")
	if strings.Contains(strings.Join(security.Env(), "\n"), "super-secret-123") || security.Redact("super-secret-123") != "[REDACTED]" {
		t.Fatal("leak")
	}
}

func TestReadChangeNotification(t *testing.T) {
	f := Tools{Root: t.TempDir()}
	p := filepath.Join(f.Root, "test.txt")
	if e := os.WriteFile(p, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := f.Read("test.txt", 1, 1); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("updated"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := f.Change("test.txt", "", "overwrite", "overwrite", false); e == nil {
		t.Fatal("stale read")
	}
	if _, e := f.Read("test.txt", 1, 1); e != nil {
		t.Fatal(e)
	}
	if e := f.Change("test.txt", "updated", "done", "edit", false); e != nil {
		t.Fatal(e)
	}
}
