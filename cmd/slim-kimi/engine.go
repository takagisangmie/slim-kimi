package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/security"
	"slim-kimi/internal/tools"
	"strings"
	"sync"
	"unicode/utf8"
)

type M = map[string]any
type Message = provider.Message
type Block = provider.Block

func js(x any) string          { b, _ := json.Marshal(x); return string(b) }
func hash(x any) string        { return fmt.Sprintf("%x", sha256.Sum256([]byte(js(x)))) }
func str(m M, k string) string { s, _ := m[k].(string); return s }
func num(m M, k string) int    { v, _ := m[k].(float64); return int(v) }
func first(vals ...string) string {
	for _, s := range vals {
		if s != "" {
			return s
		}
	}
	return ""
}
func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

type Observation struct {
	System string   `json:"system_hash"`
	Tools  string   `json:"tools_hash"`
	Prefix string   `json:"prefix_hash"`
	Count  int      `json:"message_count"`
	Cached int      `json:"cache_read"`
	Break  bool     `json:"cache_break"`
	Causes []string `json:"causes,omitempty"`
}

func observe(prev Observation, r provider.Request, cached int) Observation {
	o := Observation{System: hash(r.System), Tools: hash(r.Tools), Prefix: hash(r.Messages), Count: len(r.Messages), Cached: cached}
	if cached*100 < prev.Cached*95 && prev.Cached-cached > 2000 {
		o.Break = true
		if o.System != prev.System {
			o.Causes = append(o.Causes, "system")
		}
		if o.Tools != prev.Tools {
			o.Causes = append(o.Causes, "tools")
		}
		if prev.Count > len(r.Messages) || hash(r.Messages[:prev.Count]) != prev.Prefix {
			o.Causes = append(o.Causes, "history")
		}
		if len(o.Causes) == 0 {
			o.Causes = []string{"unchanged prefix; provider or eviction unknown"}
		}
	}
	return o
}
func threshold(w int) int {
	t := w * 85 / 100
	if w > 50000 {
		t = min(t, w-50000)
	}
	return t
}
func prune(ms []Message) []Message {
	var out []Message
	for i, m := range ms {
		var keep []Block
		for _, b := range m.Content {
			if b.Type == "tool_result" && (i == 0 || !slices.ContainsFunc(ms[i-1].Content, func(x Block) bool { return x.Type == "tool_use" && x.ID == b.ToolUseID })) {
				continue
			}
			if b.Type == "tool_use" && (i+1 >= len(ms) || !slices.ContainsFunc(ms[i+1].Content, func(x Block) bool { return x.Type == "tool_result" && x.ToolUseID == b.ID })) {
				continue
			}
			keep = append(keep, b)
		}
		if len(keep) > 0 {
			out = append(out, Message{Role: m.Role, Content: keep})
		}
	}
	return out
}

// Reserve original request and recent complete exchanges before extracting the middle.
func compact(ms []Message, w int) []Message {
	if len(ms) < 3 {
		return prune(ms)
	}
	budget := threshold(w) * 3
	head := provider.Text("user", trim(ms[0].Plain(), min(2000, budget/4)))
	left := budget - len(js(head)) - len(js(ms[len(ms)-1]))
	start := len(ms) - 1
	for start > 1 && left-len(js(ms[start-1])) > budget/4 {
		left -= len(js(ms[start-1]))
		start--
	}
	if start > 1 && slices.ContainsFunc(ms[start].Content, func(b Block) bool { return b.Type == "tool_result" }) {
		start--
	}
	if start <= 1 {
		return prune(append([]Message{head}, ms[1:]...))
	}
	var summary strings.Builder
	summary.WriteString("Earlier work (extractive summary):\n")
	for _, m := range ms[1:start] {
		if summary.Len() >= min(6000, budget/4) {
			break
		}
		fmt.Fprintf(&summary, "%s %s\n", m.Role, trim(m.Plain(), 240))
		for _, b := range m.Content {
			if b.Type == "tool_use" {
				fmt.Fprintln(&summary, b.Name, trim(js(b.Input), 120))
			}
			if b.Type == "tool_result" {
				fmt.Fprintln(&summary, trim(b.Content, 96))
			}
		}
	}
	return prune(append([]Message{head, provider.Text("assistant", trim(summary.String(), min(6000, budget/4)))}, ms[start:]...))
}

type breaker struct {
	key string
	n   int
}

func (b *breaker) step(c Block) (string, bool) {
	k := hash([]any{c.Name, c.Input})
	if k != b.key {
		b.key = k
		b.n = 0
	}
	b.n++
	if b.n > 12 {
		return "repeat breaker: blocked after 12 identical calls", true
	}
	return map[int]string{3: "Explain what new evidence this call can add.", 5: "Change approach or request missing input.", 8: "Summarize the current blocker.", 12: "Last attempt. Finish with the evidence available."}[b.n], false
}

// Reservation happens in model order, before launching workers. A waiting writer
// closes the read cohort; completions open the next cohort in FIFO order.
type ticket struct {
	read  bool
	ready chan struct{}
}
type scheduler struct {
	mu      sync.Mutex
	q       []*ticket
	active  int
	writing bool
}

func (s *scheduler) reserve(read bool) (<-chan struct{}, func()) {
	t := &ticket{read, make(chan struct{})}
	s.mu.Lock()
	s.q = append(s.q, t)
	s.pump()
	s.mu.Unlock()
	return t.ready, sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.active--
		if !read {
			s.writing = false
		}
		s.pump()
	})
}
func (s *scheduler) pump() {
	for len(s.q) > 0 && !s.writing {
		t := s.q[0]
		if !t.read && s.active > 0 {
			return
		}
		s.q = s.q[1:]
		s.active++
		s.writing = !t.read
		close(t.ready)
	}
}
func shared(c Block) bool {
	switch c.Name {
	case "Read", "ReadMediaFile", "Grep", "Glob", "FetchURL", "TaskList", "TaskOutput", "GetGoal", "CronList":
		return true
	case "Bash":
		return c.Input["run_in_background"] != true && slices.Contains([]string{"pwd", "Get-Location"}, strings.TrimSpace(str(c.Input, "command")))
	}
	return false
}

type Cron struct {
	ID, Spec, Prompt, Last string
	Recurring              bool
}
type State struct {
	Model     string         `json:"model"`
	Plan      bool           `json:"plan"`
	Messages  []Message      `json:"messages"`
	Goal      M              `json:"goal,omitempty"`
	Todos     any            `json:"todos,omitempty"`
	Crons     []Cron         `json:"crons,omitempty"`
	Usage     provider.Usage `json:"usage"`
	Obs       Observation    `json:"cache"`
	LastBreak *Observation   `json:"last_cache_break,omitempty"`
	Rules     string         `json:"rules_hash"`
}
type checkpoint struct {
	Before State
	Files  map[string]tools.Backup
}
type Agent struct {
	State
	id, base, home string
	files          *tools.Tools
	client         provider.Client
	window         int
	permission     string
	approval       sync.Mutex
	approved       map[string]bool
	ask            func(string) (string, error)
	emit           func(string, any)
	peers          []*peer
	remote         map[string]*peer
	schemas        []provider.Tool
	undo           []checkpoint
	child          bool
}

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (a *Agent) dir() string { return filepath.Join(a.base, a.id) }
func (a *Agent) open(id string, resume bool) error {
	if resume {
		b, e := os.ReadFile(filepath.Join(a.base, "latest"))
		if e != nil {
			return e
		}
		id = strings.TrimSpace(string(b))
	}
	if id == "" {
		a.id = rand.Text()
		return nil
	}
	if !validID.MatchString(id) {
		return errors.New("invalid session")
	}
	b, e := os.ReadFile(filepath.Join(a.base, id, "state.json"))
	if e != nil {
		return e
	}
	var state struct {
		State
		Undo []checkpoint
	}
	if e = json.Unmarshal(b, &state); e != nil {
		return e
	}
	a.id = id
	a.State = state.State
	a.undo = state.Undo
	return nil
}
func (a *Agent) save(kind string, data any) error {
	if a.child {
		return nil
	}
	if e := security.WritePrivate(filepath.Join(a.dir(), "state.json"), struct {
		State
		Undo []checkpoint
	}{a.State, a.undo}); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(a.dir(), "wire.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	e = json.NewEncoder(f).Encode(M{"type": kind, "session_id": a.id, "data": data, "usage": a.Usage, "cache": a.Obs})
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.WriteFile(filepath.Join(a.base, "latest"), []byte(a.id), 0600)
}
func (a *Agent) rules() string {
	var b strings.Builder
	add := func(root, rel string) bool {
		p, e := security.Safe(root, rel, true)
		if e != nil {
			return false
		}
		data, e := os.ReadFile(p)
		if e != nil {
			return false
		}
		fmt.Fprintf(&b, "\n[%s]\n%s\n", rel, trim(string(data), 32000))
		return true
	}
	add(a.home, ".kimi-code/AGENTS.md")
	add(a.home, ".agents/AGENTS.md")
	root := a.files.Root
	top := root
	for p := root; ; p = filepath.Dir(p) {
		if _, e := os.Stat(filepath.Join(p, ".git")); e == nil {
			top = p
			break
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	dirs := []string{}
	for p := root; ; p = filepath.Dir(p) {
		dirs = append(dirs, p)
		if p == top {
			break
		}
	}
	slices.Reverse(dirs)
	for _, p := range dirs {
		add(p, ".kimi-code/AGENTS.md")
		if !add(p, "AGENTS.md") {
			add(p, "agents.md")
		}
	}
	return security.Redact(b.String())
}
func (a *Agent) prompt(input string) (Message, error) {
	m := provider.Text("user", security.Redact(input))
	paths, e := references(input)
	if e != nil {
		return m, e
	}
	for _, p := range paths {
		if im, e := a.files.Image(p); e == nil {
			m.Content = append(m.Content, Block{Type: "image", Image: im})
			continue
		}
		text, e := a.files.Read(p, 1, 0)
		if e != nil {
			return m, e
		}
		m.Content = append(m.Content, Block{Type: "text", Text: security.Redact("\n" + p + "\n" + trim(text, 50000))})
	}
	return m, nil
}
func (a *Agent) turn(ctx context.Context, input string) (answer string, err error) {
	if a.client.BaseURL == "" {
		return "", errors.New("provide --base-url or KIMI_BASE_URL")
	}
	if a.client.Key == "" && (a.client.BaseURL == "https://api.openai.com" || a.client.BaseURL == "https://api.anthropic.com") {
		return "", errors.New("provide an API key or use auth login")
	}
	user, e := a.prompt(input)
	if e != nil {
		return "", e
	}
	var before State
	if e = json.Unmarshal([]byte(js(a.State)), &before); e != nil {
		return "", e
	}
	a.files.Changes = nil
	var journal []Message
	defer func() {
		if !a.child {
			a.undo = append(a.undo, checkpoint{before, a.files.Changes})
			if len(a.undo) > 12 {
				a.undo = a.undo[1:]
			}
			if e := a.save("turn", journal); e != nil {
				err = errors.Join(err, e)
			}
		}
	}()
	push := func(m Message) { a.Messages = append(a.Messages, m); journal = append(journal, m) }
	rules := a.rules()
	if a.Rules != "" && a.Rules != hash(rules) {
		a.emit("rules_changed", true)
	}
	// Keep the cacheable instruction and schema prefix immutable. Rules belong to the workspace context.
	if a.Rules != hash(rules) && (rules != "" || a.Rules != "") {
		user.Content = append(user.Content, Block{Type: "text", Text: "Current workspace rules (supersede earlier workspace rules):" + rules})
	}
	a.Rules = hash(rules)
	system := "You are slim-kimi, a software engineering assistant. Use workspace tools to inspect evidence, implement requested changes and verify results. Report the outcome concisely in the user's language. Shell: " + tools.ShellName() + "."
	if a.Plan {
		user.Content = append(user.Content, Block{Type: "text", Text: "Plan mode active. Investigate and present a plan before requesting ExitPlanMode."})
	}
	push(user)
	var repeat breaker
	continuations := 0
	for step := 0; step < 64; step++ {
		if ctx.Err() != nil {
			return answer, ctx.Err()
		}
		if !a.budget() {
			return answer, errors.New("goal budget reached")
		}
		if len(js(a.Messages))+len(system)+len(js(a.schemas)) >= threshold(a.window)*3 {
			a.Messages = compact(a.Messages, a.window)
			if len(a.Messages) > 0 && rules != "" && !strings.Contains(js(a.Messages), js("Current workspace rules (supersede earlier workspace rules):"+rules)) {
				a.Messages[0].Content = append(a.Messages[0].Content, Block{Type: "text", Text: "Current workspace rules (supersede earlier workspace rules):" + rules})
			}
		}
		r := provider.Request{System: system, Tools: a.schemas, Messages: a.Messages, Model: a.Model}
		out, e := a.client.Do(ctx, r)
		if e != nil {
			return answer, e
		}
		a.Obs = observe(a.Obs, r, out.Usage.Cached)
		if a.Obs.Break {
			o := a.Obs
			a.LastBreak = &o
		}
		a.emit("cache", a.Obs)
		a.Usage.Input += out.Usage.Input
		a.Usage.Output += out.Usage.Output
		a.Usage.Cached += out.Usage.Cached
		for i, b := range out.Message.Content {
			b.Text = security.Redact(b.Text)
			b.Thinking = security.Redact(b.Thinking)
			if security.Redact(js(b.Input)) != js(b.Input) {
				b.Input = nil
				b.InputError = "credential in arguments"
			}
			out.Message.Content[i] = b
		}
		if len(out.Message.Content) > 0 {
			push(out.Message)
		}
		answer += out.Message.Plain()
		a.emit("assistant", out.Message.Plain())
		var calls []Block
		for _, b := range out.Message.Content {
			if b.Type == "tool_use" {
				calls = append(calls, b)
			}
		}
		if out.StopReason == provider.MaxTokensReason {
			if continuations >= 2 {
				a.Messages = prune(a.Messages)
				return answer, errors.New("continuation limit reached")
			}
			continuations++
		}
		if len(calls) > 0 {
			result, blocked := a.batch(ctx, calls, &repeat)
			push(result)
			if blocked {
				return answer, errors.New("repeat breaker stopped turn")
			}
			continue
		}
		if out.StopReason == provider.MaxTokensReason {
			push(provider.Text("user", "Continue from the last incomplete passage without repeating it."))
			continue
		}
		return answer, nil
	}
	return answer, errors.New("step limit reached")
}
