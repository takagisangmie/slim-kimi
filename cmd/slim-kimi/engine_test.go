package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/tools"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func harness(t *testing.T) *Agent {
	t.Helper()
	root := t.TempDir()
	a := &Agent{id: "test", State: State{Model: "test-model"}, home: t.TempDir(), base: t.TempDir(), window: 128000, permission: "allow", client: provider.Client{Provider: "openai", Key: "test-key"}, files: &tools.Tools{Root: root}, schemas: builtins(false), emit: func(string, any) {}}
	t.Cleanup(a.close)
	return a
}
func TestLeaseOrder(t *testing.T) {
	var s scheduler
	r1, d1 := s.reserve(true)
	r2, d2 := s.reserve(true)
	w, d3 := s.reserve(false)
	r3, d4 := s.reserve(true)
	ready := func(ch <-chan struct{}, want bool) {
		t.Helper()
		select {
		case <-ch:
			if !want {
				t.Fatal("jumped queue")
			}
		default:
			if want {
				t.Fatal("stalled")
			}
		}
	}
	ready(r1, true)
	ready(r2, true)
	ready(w, false)
	ready(r3, false)
	d1()
	ready(w, false)
	d2()
	ready(w, true)
	ready(r3, false)
	d3()
	ready(r3, true)
	d4()
	for _, k := range strings.Fields("Read ReadMediaFile Grep Glob FetchURL TaskList TaskOutput GetGoal CronList") {
		if !shared(Block{Name: k}) {
			t.Fatal(k)
		}
	}
	if shared(Block{Name: "Write"}) || !shared(Block{Name: "Bash", Input: M{"command": "pwd"}}) || shared(Block{Name: "Bash", Input: M{"command": "pwd; echo hi"}}) {
		t.Fatal("classification")
	}
}
func TestRepeat(t *testing.T) {
	b := breaker{}
	for i := 1; i <= 13; i++ {
		w, stop := b.step(Block{Name: "Read", Input: M{"path": "f"}})
		if (w != "") != slices.Contains([]int{3, 5, 8, 12, 13}, i) || stop != (i > 12) {
			t.Fatal(i, w, stop)
		}
	}
	if w, stop := b.step(Block{Name: "Grep"}); stop || w != "" {
		t.Fatal("failed reset")
	}
}
func TestCompaction(t *testing.T) {
	if threshold(128000) != 78000 || threshold(1000000) != 850000 {
		t.Fatal("budget")
	}
	msgs := []Message{provider.Text("user", strings.Repeat("head", 1500))}
	for i := 0; i < 50; i++ {
		msgs = append(msgs, provider.Text("assistant", strings.Repeat("middle", 500)))
	}
	msgs = append(msgs, Message{Role: "user", Content: []Block{{Type: "tool_result", ToolUseID: "missing"}}}, provider.Text("user", "tail"))
	got := compact(msgs, 5000)
	if len(got) >= len(msgs) || len(got[0].Plain()) > 2000 || !strings.HasPrefix(got[0].Plain(), "head") || got[len(got)-1].Plain() != "tail" || strings.Contains(js(got), "missing") || !strings.Contains(js(got), "summary") {
		t.Fatal(len(got))
	}
}
func TestCacheBreak(t *testing.T) {
	r := provider.Request{System: "fixed", Tools: builtins(false), Messages: []Message{provider.Text("user", "a")}}
	prev := observe(Observation{}, r, 50000)
	for n, want := range map[int]bool{48000: false, 47500: false, 47499: true, 0: true} {
		if o := observe(prev, r, n); o.Break != want {
			t.Fatal(o)
		}
	}
	prev = observe(Observation{}, r, 10000)
	if observe(prev, r, 8000).Break {
		t.Fatal("exact 2k")
	}
	r.Messages = append(r.Messages, provider.Text("user", "b"))
	if o := observe(prev, r, 7000); len(o.Causes) != 1 || !strings.HasPrefix(o.Causes[0], "unchanged") {
		t.Fatal(o)
	}
	r.Messages[0] = provider.Text("user", "c")
	r.System = "new"
	r.Tools = nil
	if o := observe(prev, r, 7000); len(o.Causes) != 3 {
		t.Fatal(o)
	}
}
func TestFileTurnRestore(t *testing.T) {
	a := harness(t)
	file := filepath.Join(a.files.Root, "spaces 中文.txt")
	original := "\ufeffhello\r\nworld\r\n"
	if e := os.WriteFile(file, []byte(original), 0600); e != nil {
		t.Fatal(e)
	}
	if got, e := a.files.Read(file, -1, 1); e != nil || strings.TrimSpace(got) != "world" {
		t.Fatal(got, e)
	}
	if m, e := a.prompt(`inspect @"spaces 中文.txt"`); e != nil || !strings.Contains(m.Plain(), "world") {
		t.Fatal(m, e)
	}
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"a","type":"function","function":{"name":"Edit","arguments":"{\"path\":\"spaces 中文.txt\",\"old_string\":\"hello\\nworld\",\"new_string\":\"new\\ntext\"}"}}]},"finish_reason":"tool_calls"}]}`)
		} else {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
		}
	}))
	defer srv.Close()
	a.client.BaseURL = srv.URL
	if s, e := a.turn(t.Context(), "edit"); e != nil || s != "done" {
		t.Fatal(s, e)
	}
	if b, _ := os.ReadFile(file); string(b) != "\ufeffnew\r\ntext\r\n" {
		t.Fatalf("%q", b)
	}
	if _, e := a.local("/plan on"); e != nil {
		t.Fatal(e)
	}
	next := harness(t)
	next.base = a.base
	next.files.Root = a.files.Root
	if e := next.open("", true); e != nil || !next.Plan || next.Model != "test-model" {
		t.Fatal(e, next.State)
	}
	if e := next.permit(Block{Name: "Write", Input: M{"path": "a", "content": "x"}}); e == nil {
		t.Fatal("plan allowed write")
	}
	if _, e := next.local("/undo"); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(file); string(b) != original || len(next.Messages) != 0 {
		t.Fatal(string(b))
	}
	if _, e := next.local("/fork"); e != nil || next.id == a.id {
		t.Fatal(e)
	}
}
func TestStablePrefixAndConfig(t *testing.T) {
	a := harness(t)
	root := a.files.Root
	os.Mkdir(filepath.Join(root, ".kimi-code"), 0700)
	f := filepath.Join(root, "AGENTS.md")
	os.WriteFile(f, []byte("original"), 0600)
	os.WriteFile(filepath.Join(root, ".kimi-code", "config.json"), []byte(`{"default_model":"demo","permission":"allow","base_url":"bad"}`), 0600)
	cfg, e := settings(root, a.home)
	if e != nil || cfg["default_model"] != "demo" || cfg["permission"] != "" || cfg["base_url"] != "" {
		t.Fatal(cfg, e)
	}
	var prev string
	var n atomic.Int32
	changed := false
	a.emit = func(k string, _ any) {
		if k == "rules_changed" {
			changed = true
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m M
		json.NewDecoder(r.Body).Decode(&m)
		msgs := m["messages"].([]any)
		prefix := js([]any{msgs[0], m["tools"]})
		i := n.Add(1)
		if i >= 2 && prefix != prev || i == 3 && !strings.Contains(js(msgs), "changed") {
			t.Error("bad prefix mutation")
		}
		prev = prefix
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	a.client.BaseURL = srv.URL
	for i := 0; i < 3; i++ {
		if i == 2 {
			os.WriteFile(f, []byte("changed"), 0600)
		}
		if _, e := a.turn(t.Context(), "work"); e != nil {
			t.Fatal(e)
		}
	}
	if !changed {
		t.Fatal("no stale rule detection")
	}
}
func TestHTTP400AndLength(t *testing.T) {
	for _, status := range []int{400, 200} {
		a := harness(t)
		var n atomic.Int32
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n.Add(1)
			if status == 400 {
				http.Error(w, "stream invalid", 400)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"next"},"finish_reason":"length"}]}`)
		}))
		a.client.BaseURL = s.URL
		_, e := a.turn(t.Context(), "work")
		s.Close()
		if e == nil || n.Load() != map[int]int32{200: 3, 400: 1}[status] {
			t.Fatal(status, n.Load(), e)
		}
	}
}
func TestInput(t *testing.T) {
	a := harness(t)
	a.files.History = []string{"one", "two"}
	for input, want := range map[string]string{"\x1b[200~a\r\nb\x1b[201~\r": "a\nb", "\x1b[A\x1b[A\x1b[B\n": "two", "/hel\t\n": "/help"} {
		got, e := readPrompt(bufio.NewReader(strings.NewReader(input)), io.Discard, a.files)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}

}
func TestCron(t *testing.T) {
	a := harness(t)
	a.Crons = []Cron{{Spec: "*/5 * * * *", Prompt: "go", Recurring: true}}
	now := time.Date(2026, 3, 3, 10, 5, 0, 0, time.UTC)
	if len(a.due(now)) != 1 || len(a.due(now)) != 0 || len(a.due(now.Add(time.Minute))) != 0 || len(a.due(now.Add(time.Minute*5))) != 1 {
		t.Fatal(a.Crons)
	}
}

func TestPermissionsAndArguments(t *testing.T) {
	a := harness(t)
	a.permission = "ask"
	a.approved = map[string]bool{}
	choices := []string{"n", "y", "s", "e"}
	a.ask = func(q string) (string, error) {
		if len(choices) == 0 {
			t.Fatal("duplicate approval")
		}
		answer := choices[0]
		choices = choices[1:]
		return answer, nil
	}
	write := Block{Name: "Write", Input: M{"path": "q", "content": "one"}}
	if a.permit(write) == nil || a.permit(write) != nil || a.permit(write) != nil || a.permit(write) != nil {
		t.Fatal("once/tool scopes")
	}
	if a.permit(Block{Name: "Bash", Input: M{"command": "echo ok"}}) != nil || a.permit(Block{Name: "FetchURL", Input: M{"url": "https://example.org"}}) != nil || len(choices) != 0 {
		t.Fatal("all scope")
	}
	if a.permit(Block{Name: "Edit", Input: M{"path": "q", "old_string": "one", "new_string": nil}}) == nil {
		t.Fatal("null replacement accepted")
	}
	a.permission = "deny"
	if a.permit(write) == nil {
		t.Fatal("deny lost")
	}
}
func TestRulesAndImage(t *testing.T) {
	a := harness(t)
	root := a.files.Root
	for _, pair := range [][2]string{{a.home, ".kimi-code/AGENTS.md"}, {a.home, ".agents/AGENTS.md"}, {root, ".kimi-code/AGENTS.md"}, {root, "agents.md"}, {root, "sub/AGENTS.md"}} {
		p := filepath.Join(pair[0], pair[1])
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("rule-marker"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	os.Mkdir(filepath.Join(root, ".git"), 0700)
	a.files.Root = filepath.Join(root, "sub")
	if s := a.rules(); strings.Count(s, "rule-marker") != 5 {
		t.Fatal(s)
	}
	if e := os.WriteFile(filepath.Join(a.files.Root, "test.png"), []byte("\x89PNG\r\n\x1a\nfixture"), 0600); e != nil {
		t.Fatal(e)
	}
	m, e := a.prompt("inspect @test.png")
	if e != nil || len(m.Content) != 2 || m.Content[1].Image == nil || m.Content[1].Image.MIME != "image/png" || strings.Contains(js(m), "iVBOR") {
		t.Fatal(m, e)
	}
}
func TestKeyPrecedenceAndSettings(t *testing.T) {
	a := harness(t)
	for _, k := range []string{"KIMI_MODEL", "KIMI_PROVIDER", "KIMI_CONTEXT_WINDOW", "KIMI_PERMISSION", "OPENAI_BASE_URL", "OPENAI_MODEL", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "KIMI_BASE_URL"} {
		t.Setenv(k, "")
	}
	t.Setenv("KIMI_API_KEY", "fixture-credential")
	t.Setenv("KIMI_MAX_TOKENS", "34567")
	os.Mkdir(filepath.Join(a.files.Root, ".slim-kimi"), 0700)
	os.WriteFile(filepath.Join(a.files.Root, ".slim-kimi", "auth.json"), []byte(`{"provider":"openai","base_url":"https://project.invalid","api_key":"project-secret"}`), 0600)
	var o options
	auth, _, e := resolve(a.files.Root, a.home, &o)
	if e != nil || auth.Base != "" || o.limit != 34567 || auth.Key != "fixture-credential" {
		t.Fatal("project routed environment credential", e)
	}
	os.Mkdir(filepath.Join(a.home, ".kimi-code"), 0700)
	os.WriteFile(filepath.Join(a.home, ".kimi-code", "config.toml"), []byte("[slim-kimi]\nmodel=\"user-model\"\nbase_url=\"https://trusted.invalid\"\n"), 0600)
	o = options{limit: 42}
	auth, _, e = resolve(a.files.Root, a.home, &o)
	if e != nil || auth.Model != "user-model" || auth.Base != "https://trusted.invalid" || o.limit != 42 {
		t.Fatal("user config", e)
	}
}
