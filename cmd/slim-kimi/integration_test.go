package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"slim-kimi/internal/overlay"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStrictMCP(t *testing.T) {
	for _, mode := range []string{"ok", "missing", "wrong"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req M
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
				t.Error(e)
				return
			}
			if r.Header.Get("Accept") != "application/json, text/event-stream" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("headers")
			}
			if req["method"] == "initialize" {
				if mode != "missing" {
					w.Header().Set("Mcp-Session-Id", "ticket")
				}
			} else {
				if r.Header.Get("Mcp-Session-Id") != "ticket" || r.Header.Get("MCP-Protocol-Version") != protocol {
					t.Error("lost session")
				}
				if req["method"] == "notifications/initialized" {
					w.WriteHeader(202)
					return
				}
				if mode == "wrong" {
					w.Header().Set("Mcp-Session-Id", "other")
				}
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(M{"jsonrpc": "2.0", "id": req["id"], "result": M{"protocolVersion": protocol, "content": "pass"}})
		}))
		p := peer{cfg: server{URL: s.URL}, names: map[string]string{"demo": "demo"}}
		e := p.init(t.Context())
		if e == nil {
			_, e = p.call(t.Context(), "demo", M{})
		}
		s.Close()
		if (e == nil) != (mode == "ok") {
			t.Fatalf("%s: %v", mode, e)
		}
	}
}
func TestStdioReconnect(t *testing.T) {
	if slices.Contains(os.Args, "--fixture") {
		scan := bufio.NewScanner(os.Stdin)
		for scan.Scan() {
			var q M
			if json.Unmarshal(scan.Bytes(), &q) != nil {
				os.Exit(4)
			}
			if q["id"] == nil {
				continue
			}
			if q["method"] == "tools/call" {
				if _, e := os.Stat("once"); os.IsNotExist(e) {
					if os.WriteFile("once", []byte("1"), 0600) != nil {
						os.Exit(2)
					}
					os.Exit(0)
				}
			}
			json.NewEncoder(os.Stdout).Encode(M{"jsonrpc": "2.0", "id": q["id"], "result": M{"protocolVersion": protocol, "content": "reconnected"}})
		}
		os.Exit(0)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	p := peer{dir: t.TempDir(), cfg: server{Command: exe, Args: []string{"-test.run=^TestStdioReconnect$", "--", "--fixture"}}, names: map[string]string{"ping": "ping"}}
	defer p.close()
	if e = p.init(t.Context()); e != nil {
		t.Fatal(e)
	}
	if out, e := p.call(t.Context(), "ping", M{}); e != nil || !strings.Contains(out, "reconnected") || p.seq != 6 {
		t.Fatal(out, e, p.seq)
	}
}
func TestBinary(t *testing.T) {
	exe := os.Getenv("KIMI_CLONE_BIN")
	if exe == "" {
		exe = filepath.Join(t.TempDir(), "slim-kimi.exe")
		if out, e := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
	} else if runtime.GOOS == "windows" {
		rg, e := overlay.Extract(exe, t.TempDir())
		if e != nil {
			t.Fatal(e)
		}
		if out, e := exec.Command(rg, "--version").Output(); e != nil || !bytes.Contains(out, []byte("ripgrep")) {
			t.Fatal(e)
		}
	}
	t.Run("ZeroTelemetry", func(t *testing.T) {
		check := func(path string) {
			b, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			b = bytes.ToLower(b)
			for _, s := range strings.Fields("kimi.com kimi.ai kimi.cn moonshot.cn moonshot.ai sentry.io statsig.com datadoghq.com segment.io opentelemetry posthog.com google-analytics.com autoupdater mixpanel.com amplitude.com") {
				if bytes.Contains(b, []byte(s)) {
					t.Errorf("%s contains %s", path, s)
				}
			}
		}
		check(exe)
		for _, d := range []string{"../../cmd", "../../internal"} {
			if e := filepath.WalkDir(d, func(p string, entry os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
					check(p)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
		}
	})
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q M
		if e := json.NewDecoder(r.Body).Decode(&q); e != nil {
			t.Error(e)
		}
		if !strings.HasSuffix(r.URL.Path, "/v1/chat/completions") || r.Header.Get("Authorization") != "Bearer local-test-secret-1234" || q["max_tokens"] != float64(32768) {
			t.Error("provider request")
		}
		if hits.Add(1) == 1 {
			fmt.Fprint(w, `{"choices":[{"message":{"tool_calls":[{"id":"x","type":"function","function":{"name":"Grep","arguments":"{\"pattern\":\"needle\"}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		if !strings.Contains(js(q), "demo.txt:1:needle") {
			t.Error("grep result missing")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"found local-test-secret-1234"},"finish_reason":"stop"}]}`)
	}))
	defer s.Close()
	dir, home := t.TempDir(), t.TempDir()
	run := func(ok bool, input string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), exe, args...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + home, "SLIM_KIMI_HOME=" + home, "USERPROFILE=" + home, "LOCALAPPDATA=" + home, "PATH=" + os.Getenv("PATH"), "KIMI_BASE_URL=" + s.URL, "TMP=" + home, "TEMP=" + home}
		cmd.Stdin = strings.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		if (e == nil) != ok || bytes.Contains(out, []byte("local-test-secret-1234")) || strings.Contains(stderr.String(), "local-test-secret-1234") {
			t.Fatalf("CLI %v: unexpected status or secret disclosure (%v)", args, e)
		}
		return strings.TrimSpace(string(out))
	}
	if got := run(true, "", "--version"); got != "slim-kimi 2.10.1-slim.1" {
		t.Fatal(got)
	}
	if !strings.Contains(run(true, "", "-p", "/help"), "/help") {
		t.Fatal("help")
	}
	run(false, "", "-p", "/nonesuch")
	rpc := run(true, "{\"id\":1,\"method\":\"initialize\"}\n{\"id\":2,\"method\":\"session/new\"}\n{\"id\":3,\"method\":\"xyz\"}\n", "acp")
	if !strings.Contains(rpc, "sessionId") || !strings.Contains(rpc, "-32601") || hits.Load() != 0 {
		t.Fatal(rpc)
	}
	run(true, "local-test-secret-1234\n", "auth", "login", "--global")
	run(true, "", "auth", "status", "--global")
	if runtime.GOOS != "windows" {
		for f, p := range map[string]os.FileMode{".slim-kimi": 0700, ".slim-kimi/auth.json": 0600} {
			st, e := os.Stat(filepath.Join(home, f))
			if e != nil || st.Mode().Perm() != p {
				t.Fatal(f, e)
			}
		}
	}
	if e := os.WriteFile(filepath.Join(dir, "demo.txt"), []byte("needle\n"), 0600); e != nil {
		t.Fatal(e)
	}
	got := run(true, "", "--output-format", "stream-json", "-p", "find term")
	if hits.Load() != 2 || !strings.Contains(got, "system_hash") || !strings.Contains(got, "found") {
		t.Fatal(got)
	}
	run(true, "", "auth", "logout", "--global")
	if _, e := os.Stat(filepath.Join(home, ".slim-kimi/auth.json")); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
