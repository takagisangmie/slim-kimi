package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/security"
	"slim-kimi/internal/tools"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const version = "2.10.1-slim.1"
const usage = `slim-kimi 2.10.1-slim.1
  slim-kimi [--provider openai|anthropic|responses] [--base-url URL] [-m MODEL]
            [-p PROMPT] [--output-format text|json|stream-json] [--max-tokens N]
            [--permission ask|allow|deny] [--plan] [-c | -S ID] [-w [NAME]]
            [--cwd DIR] [--mcp-config FILE] [--allow-private-fetch]
  slim-kimi auth login|status|logout [--global] [--provider ...] [--base-url ...]
  slim-kimi acp
  /help for local commands. Credentials are read from stdin or the environment.`

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if e := execute(ctx, os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, plain(security.Redact(e.Error())))
		os.Exit(1)
	}
}

type options struct {
	provider, base, model, session, permission, format, prompt, dir, mcp, tree string
	resume, plan, print, global, private, yes                                  bool
	limit, window                                                              int
}

func parse(args []string) (options, error) {
	var o options
	f := flag.NewFlagSet("slim-kimi", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	for _, v := range []struct {
		k   string
		dst *string
	}{{"provider", &o.provider}, {"base-url", &o.base}, {"m", &o.model}, {"model", &o.model}, {"S", &o.session}, {"session", &o.session}, {"permission", &o.permission}, {"permission-mode", &o.permission}, {"output-format", &o.format}, {"p", &o.prompt}, {"print", &o.prompt}, {"cwd", &o.dir}, {"mcp-config", &o.mcp}, {"w", &o.tree}, {"worktree", &o.tree}} {
		f.StringVar(v.dst, v.k, "", "")
	}
	for _, v := range []struct {
		k   string
		dst *bool
	}{{"c", &o.resume}, {"continue", &o.resume}, {"plan", &o.plan}, {"global", &o.global}, {"allow-private-fetch", &o.private}, {"y", &o.yes}, {"yolo", &o.yes}, {"auto", &o.yes}} {
		f.BoolVar(v.dst, v.k, false, "")
	}
	f.IntVar(&o.limit, "max-tokens", 0, "")
	f.IntVar(&o.window, "context-window", 0, "")
	for i, arg := range args {
		if (arg == "-w" || arg == "--worktree") && (i+1 == len(args) || strings.HasPrefix(args[i+1], "-")) {
			args[i] = arg + "=slim-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		}
		if (arg == "-p" || arg == "--print") && (i+1 == len(args) || strings.HasPrefix(args[i+1], "-")) {
			args[i] = arg + "="
		}
	}
	if e := f.Parse(args); e != nil {
		return o, e
	}
	f.Visit(func(v *flag.Flag) {
		if v.Name == "p" || v.Name == "print" {
			o.print = true
		}
	})
	if len(f.Args()) > 0 {
		o.print = true
		o.prompt = strings.TrimSpace(o.prompt + " " + strings.Join(f.Args(), " "))
	}
	if o.yes {
		o.permission = "allow"
	}
	if o.resume && o.session != "" {
		return o, errors.New("choose -c or -S")
	}
	o.format = first(o.format, "text")
	if !slices.Contains([]string{"text", "json", "stream-json"}, o.format) {
		return o, errors.New("unknown output format")
	}
	return o, nil
}
func settings(root, home string) (map[string]string, error) {
	cfg := map[string]string{}
	p, e := security.Safe(home, ".kimi-code/config.toml", true)
	if e == nil {
		if b, e := os.ReadFile(p); e == nil {
			section := ""
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "[") {
					section = line
					continue
				}
				if section != "" && section != "[slim-kimi]" {
					continue
				}
				k, v, ok := strings.Cut(line, "=")
				if ok {
					v, _, _ = strings.Cut(v, "#")
					cfg[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
				}
			}
		}
	}
	path, e := security.Safe(root, ".kimi-code/config.json", true)
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return cfg, nil
	}
	if e != nil {
		return nil, e
	}
	var project M
	if e = json.Unmarshal(b, &project); e != nil {
		return nil, e
	}
	// A checkout cannot redirect API keys, silently run an MCP server or expand permissions.
	for _, k := range []string{"model", "default_model", "max_tokens", "context_window"} {
		if v, ok := project[k]; ok {
			cfg[k] = fmt.Sprint(v)
		}
	}
	if str(project, "permission") == "deny" {
		cfg["permission"] = "deny"
	}
	return cfg, nil
}
func resolve(root, home string, o *options) (security.Auth, string, error) {
	env := os.Getenv
	var saved security.Auth
	local, e := security.Safe(root, ".slim-kimi/auth.json", true)
	if e != nil {
		return saved, "", e
	}
	global, e := security.Safe(home, ".slim-kimi/auth.json", true)
	if e != nil {
		return saved, "", e
	}
	path := local
	if o.global {
		path = global
	}
	b, e := os.ReadFile(path)
	fromProject := !o.global && e == nil
	if !o.global && os.IsNotExist(e) {
		b, e = os.ReadFile(global)
	}
	if e == nil {
		if e = json.Unmarshal(b, &saved); e != nil {
			return saved, path, e
		}
	} else if !os.IsNotExist(e) {
		return saved, path, e
	}
	cfg, e := settings(root, home)
	if e != nil {
		return saved, path, e
	}
	// A credential file in a checkout must never route a key supplied by the environment.
	if fromProject && (env("KIMI_API_KEY") != "" || env("OPENAI_API_KEY") != "" || env("ANTHROPIC_API_KEY") != "") {
		saved = security.Auth{}
	}
	kind := first(o.provider, env("KIMI_PROVIDER"), cfg["provider"], saved.Provider)
	if kind == "" && env("ANTHROPIC_API_KEY") != "" && env("OPENAI_API_KEY") == "" && env("KIMI_API_KEY") == "" {
		kind = "anthropic"
	}
	kind = first(kind, "openai")
	if !slices.Contains([]string{"openai", "anthropic", "responses"}, kind) {
		return saved, path, errors.New("invalid provider")
	}
	if saved.Provider != kind {
		saved = security.Auth{}
	}
	prefix := "OPENAI"
	defaultBase := "https://api.openai.com"
	defaultModel := "gpt-4.1"
	if kind == "anthropic" {
		prefix = "ANTHROPIC"
		defaultBase = "https://api.anthropic.com"
		defaultModel = "claude-sonnet-4-5"
	}
	key := first(env(prefix+"_API_KEY"), env("KIMI_API_KEY"), saved.Key)
	base := first(o.base, env("KIMI_BASE_URL"), env(prefix+"_BASE_URL"), cfg["base_url"], saved.Base)
	if base == "" && env("KIMI_API_KEY") == "" {
		base = defaultBase
	}
	if key == saved.Key && saved.Base != "" && base != saved.Base && env(prefix+"_API_KEY") == "" && env("KIMI_API_KEY") == "" {
		key = ""
	}
	model := first(o.model, env("KIMI_MODEL"), env(prefix+"_MODEL"), cfg["model"], cfg["default_model"], saved.Model, defaultModel)
	security.Register(key, saved.Key, env("OPENAI_API_KEY"), env("KIMI_API_KEY"), env("ANTHROPIC_API_KEY"))
	o.permission = first(o.permission, env("KIMI_PERMISSION"), cfg["permission"], "ask")
	if !slices.Contains([]string{"allow", "ask", "deny"}, o.permission) {
		return saved, path, errors.New("invalid permission")
	}
	if o.limit == 0 {
		o.limit, _ = strconv.Atoi(first(env("KIMI_MAX_TOKENS"), cfg["max_tokens"], "32768"))
	}
	if o.window == 0 {
		o.window, _ = strconv.Atoi(first(env("KIMI_CONTEXT_WINDOW"), cfg["context_window"], "262000"))
	}
	if o.limit < 1 || o.window < 1000 {
		return saved, path, errors.New("invalid token budget")
	}
	return security.Auth{Provider: kind, Base: base, Model: model, Key: key}, path, nil
}
func execute(ctx context.Context, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-V", "version":
			fmt.Println("slim-kimi", version)
			return nil
		case "--help", "-h", "help":
			fmt.Println(usage)
			return nil
		}
	}
	auth, acp := "", false
	if len(args) > 0 && args[0] == "auth" {
		if len(args) < 2 {
			return errors.New("expected login, status or logout")
		}
		auth = args[1]
		args = args[2:]
	} else if len(args) > 0 && args[0] == "acp" {
		acp = true
		args = args[1:]
	}
	o, e := parse(args)
	if e != nil {
		return e
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	home = first(os.Getenv("SLIM_KIMI_HOME"), home)
	root, e := filepath.Abs(o.dir)
	if e != nil {
		return e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return e
	}
	if security.ProtectedRoot(root) {
		return errors.New("protected workspace")
	}
	if o.tree != "" {
		if !validID.MatchString(o.tree) {
			return errors.New("invalid worktree name")
		}
		path := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-"+o.tree)
		cmd := exec.CommandContext(ctx, "git", "-C", root, "worktree", "add", "-b", o.tree, path, "HEAD")
		cmd.Env = security.Env()
		if e = cmd.Run(); e != nil {
			return e
		}
		root = path
	}
	creds, path, e := resolve(root, home, &o)
	if e != nil {
		return e
	}
	reader := bufio.NewReader(os.Stdin)
	ask := func(q string) (string, error) {
		fmt.Fprint(os.Stderr, plain(security.Redact(q)), " ")
		s, e := reader.ReadString('\n')
		if e == io.EOF && len(s) > 0 {
			e = nil
		}
		return strings.TrimSpace(s), e
	}
	switch auth {
	case "login":
		creds.Key, e = security.ReadKey(ask)
		if e != nil {
			return e
		}
		if creds.Base == "" {
			return errors.New("provide --base-url")
		}
		if e = security.SaveAuth(path, creds); e != nil {
			return e
		}
		fmt.Println("credentials saved")
		return nil
	case "logout":
		e = os.Remove(path)
		if os.IsNotExist(e) {
			e = nil
		}
		if e == nil {
			fmt.Println("saved credentials cleared")
		}
		return e
	case "status":
		fmt.Println(js(creds.Status()))
		return nil
	case "":
	default:
		return errors.New("unknown auth command")
	}
	a := &Agent{home: home, base: filepath.Join(home, ".slim-kimi", "sessions", hash(root)[:24]), files: &tools.Tools{Root: root, Private: o.private}, client: provider.Client{Provider: creds.Provider, BaseURL: creds.Base, Key: creds.Key, MaxTokens: o.limit}, permission: o.permission, approved: map[string]bool{}, window: o.window, schemas: builtins(false)}
	defer a.close()
	if e = a.open(o.session, o.resume); e != nil {
		return e
	}
	a.Model = first(o.model, a.Model, creds.Model)
	a.Plan = a.Plan || o.plan
	if !o.print && !acp {
		a.ask = ask
	}
	a.emit = func(k string, data any) {
		if o.format == "stream-json" && !acp {
			fmt.Println(js(M{"type": k, "data": data, "session_id": a.id}))
		}
	}
	if e = a.connect(ctx, o.mcp); e != nil {
		return e
	}
	if acp {
		return a.acp(ctx, reader)
	}
	run := func(s string, scheduled bool) error {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		var answer string
		var err error
		if scheduled && strings.HasPrefix(s, "/") {
			return errors.New("scheduled local commands disabled")
		}
		if strings.HasPrefix(s, "/") {
			answer, err = a.local(s)
		} else if creds.Base == "" {
			return errors.New("provide --base-url or KIMI_BASE_URL")
		} else {
			if !scheduled {
				a.files.History = append(a.files.History, security.Redact(s))
			}
			answer, err = a.turn(ctx, s)
		}
		if o.format == "text" {
			if answer != "" {
				fmt.Println(plain(security.Redact(answer)))
			}
		} else {
			v := M{"type": "result", "session_id": a.id, "result": security.Redact(answer), "model": a.Model, "plan": a.Plan, "usage": a.Usage, "cache": a.Obs, "last_cache_break": a.LastBreak}
			if err != nil {
				v["error"] = security.Redact(err.Error())
			}
			fmt.Println(js(v))
		}
		return err
	}
	if o.print {
		if o.prompt == "" {
			b, e := io.ReadAll(io.LimitReader(reader, 8<<20))
			if e != nil {
				return e
			}
			o.prompt = string(b)
		}
		return run(o.prompt, false)
	}
	for _, m := range a.Messages {
		if m.Role == "user" && m.Plain() != "" {
			a.files.History = append(a.files.History, m.Plain())
		}
	}
	prompt := promptReader(reader, a.files, ask, o.format != "text")
	fmt.Fprintln(os.Stderr, "slim-kimi", version, "session", a.id, "/help")
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		type line struct {
			s string
			e error
		}
		ch := make(chan line, 1)
		go func() { s, e := prompt("kimi>"); ch <- line{s, e} }()
		var v line
	waiting:
		for {
			select {
			case <-ctx.Done():
				return nil
			case v = <-ch:
				break waiting
			case now := <-ticker.C:
				for _, s := range a.due(now) {
					a.ask = nil
					if e := run(s, true); e != nil {
						fmt.Fprintln(os.Stderr, security.Redact(e.Error()))
					}
					a.ask = ask
				}
			}
		}
		if v.e == io.EOF || v.s == "/exit" {
			return nil
		}
		if v.e != nil {
			return v.e
		}
		if e = run(v.s, false); e != nil {
			fmt.Fprintln(os.Stderr, plain(security.Redact(e.Error())))
		}
	}
}
func (a *Agent) local(s string) (string, error) {
	cmd, arg, _ := strings.Cut(s, " ")
	arg = strings.TrimSpace(arg)
	switch cmd {
	case "/help":
		return commands, nil
	case "/history":
		return strings.Join(a.files.History, "\n"), nil
	case "/cost", "/usage":
		return js(M{"usage": a.Usage, "cache": a.Obs, "last_cache_break": a.LastBreak}), nil
	case "/mcp":
		return js(len(a.remote)) + " MCP tools", nil
	case "/goal":
		return js(a.Goal), nil
	case "/tasks":
		return a.files.Jobs.List(), nil
	case "/skills":
		var names []string
		for _, root := range []string{a.files.Root, a.home} {
			for _, d := range []string{".agents", ".kimi-code"} {
				p, e := security.Safe(root, d+"/skills", false)
				if e != nil {
					continue
				}
				items, _ := os.ReadDir(p)
				for _, f := range items {
					if f.IsDir() {
						names = append(names, f.Name())
					}
				}
			}
		}
		return strings.Join(names, "\n"), nil
	case "/fork":
		a.id = rand.Text()
	case "/model":
		if arg != "" {
			a.Model = security.Redact(arg)
		}
	case "/plan":
		switch arg {
		case "on":
			a.Plan = true
		case "off":
			a.Plan = false
		case "":
			a.Plan = !a.Plan
		default:
			return "", errors.New("expected on or off")
		}
	case "/compact":
		a.Messages = compact(a.Messages, a.window)
		a.Rules = ""
	case "/undo":
		if len(a.undo) == 0 {
			return "", errors.New("no undo history")
		}
		last := a.undo[len(a.undo)-1]
		if e := a.files.Undo(last.Files); e != nil {
			return "", e
		}
		a.State = last.Before
		a.undo = a.undo[:len(a.undo)-1]
	default:
		return "", fmt.Errorf("unknown local command %s, try %s", cmd, nearest(cmd))
	}
	return fmt.Sprintf("%s session=%s model=%s plan=%v", cmd, a.id, a.Model, a.Plan), a.save("local", security.Redact(s))
}
