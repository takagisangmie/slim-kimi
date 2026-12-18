package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/security"
	"slim-kimi/internal/tools"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fields with ! are required. Compact declarations keep the schema stable across turns.
const catalog = `Read|Read UTF-8 lines. One-based line_offset, negative counts from end.|path! line_offset:i n_lines:i
ReadMediaFile|Inspect a local image.|path!
Write|Write a file, mode overwrite or append. Create parents.|path! content! mode
Edit|Replace an exact, unique substring or all occurrences.|path! old_string! new_string! replace_all:b
Glob|List matching paths, newest first. Supports **, * and ?.|pattern! path
Grep|Search file lines with a Go regular expression.|pattern! path glob ignore_case:b
Bash|Execute a shell command. Foreground timeout in seconds then background.|command! cwd timeout:i run_in_background:b
FetchURL|Retrieve text from an HTTP or HTTPS URL.|url!
TodoList|Get or replace the progress list.|todos:a
AskUserQuestion|Ask the operator a question.|question questions:a
EnterPlanMode|Switch to read-only planning.|
ExitPlanMode|Ask to leave planning and start implementation.|plan
Skill|Load a SKILL.md by directory name.|skill! args
select_tools|Return schemas for selected names.|names:s
Agent|Delegate an isolated read-only investigation.|prompt! description
AgentSwarm|Investigate a batch of strings concurrently. Use {{item}} in the template.|prompt_template! items:s!
TaskList|Show command tasks.|
TaskOutput|Inspect current output.|task_id!
TaskStop|Stop a command tree.|task_id!
WaitFor|Wait up to 90 seconds for a task.|task_id! timeout:i
CreateGoal|Record an objective.|objective!
GetGoal|Read the objective and budget.|
SetGoalBudget|Set a positive turns, tokens or seconds limit.|value:i! unit!
UpdateGoal|Change status to active, blocked or complete.|status!
CronCreate|Schedule a local five-field cron prompt while interactive.|cron! prompt! recurring:b
CronList|List schedules.|
CronDelete|Remove a schedule.|id!`

func builtins(child bool) []provider.Tool {
	var out []provider.Tool
	for _, line := range strings.Split(catalog, "\n") {
		cols := strings.Split(line, "|")
		k := cols[0]
		if child && !slices.Contains([]string{"Read", "ReadMediaFile", "Glob", "Grep"}, k) {
			continue
		}
		props := M{}
		required := []string{}
		for _, field := range strings.Fields(cols[2]) {
			name, kind, _ := strings.Cut(strings.TrimSuffix(field, "!"), ":")
			v := M{"type": "string"}
			switch kind {
			case "i":
				v["type"] = "integer"
			case "b":
				v["type"] = "boolean"
			case "a", "s":
				typ := "object"
				if kind == "s" {
					typ = "string"
				}
				v = M{"type": "array", "items": M{"type": typ}}
			}
			props[name] = v
			if strings.HasSuffix(field, "!") {
				required = append(required, name)
			}
		}
		out = append(out, provider.Tool{Name: k, Description: cols[1], Schema: M{"type": "object", "properties": props, "required": required}})
	}
	return out
}
func (a *Agent) permit(c Block) error {
	name := c.Name
	if c.InputError != "" {
		return errors.New(c.InputError)
	}
	ix := slices.IndexFunc(a.schemas, func(t provider.Tool) bool { return t.Name == name })
	if ix < 0 {
		return fmt.Errorf("unknown tool %q", name)
	}
	req, _ := a.schemas[ix].Schema["required"].([]string)
	for _, key := range req {
		if _, ok := c.Input[key]; !ok {
			return fmt.Errorf("missing field %s", key)
		}
	}
	if props, ok := a.schemas[ix].Schema["properties"].(M); ok && a.remote[name] == nil {
		for k, value := range c.Input {
			prop, ok := props[k].(M)
			if !ok {
				continue
			}
			valid := false
			switch prop["type"] {
			case "string":
				_, valid = value.(string)
			case "integer":
				n, ok := value.(float64)
				valid = ok && n == float64(int(n))
			case "boolean":
				_, valid = value.(bool)
			case "array":
				_, valid = value.([]any)
			}
			if !valid {
				return fmt.Errorf("invalid field %s", k)
			}
		}
	}
	safe := shared(c) && name != "FetchURL" && name != "Bash" || slices.Contains([]string{"select_tools", "Skill", "AskUserQuestion", "EnterPlanMode"}, name)
	if safe {
		return nil
	}
	if a.Plan && name != "ExitPlanMode" && name != "FetchURL" {
		return errors.New("plan mode: request ExitPlanMode first")
	}
	if a.permission == "deny" {
		return errors.New("permission denied")
	}
	if a.permission == "allow" || a.approved[name] || a.approved["*"] {
		return nil
	}
	if a.ask == nil {
		return errors.New("approval required")
	}
	choice, e := a.ask(security.Redact(name + " " + trim(js(c.Input), 800) + " [y once/s tool for session/e enable all for session/n deny]"))
	if e != nil {
		return e
	}
	switch strings.ToLower(choice) {
	case "y":
	case "s":
		a.approved[name] = true
	case "e":
		a.approved["*"] = true
	default:
		return errors.New("approval declined")
	}
	return nil
}
func (a *Agent) batch(ctx context.Context, calls []Block, b *breaker) (Message, bool) {
	var queue scheduler
	var wg sync.WaitGroup
	results := make([]Block, len(calls))
	images := make([]*provider.Image, len(calls))
	blocked := false
	for i, c := range calls {
		warning, stop := b.step(c)
		blocked = blocked || stop
		ready, release := queue.reserve(shared(c))
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ready
			defer release()
			var text string
			var e error
			if stop {
				e = errors.New(warning)
			} else if e = ctx.Err(); e == nil {
				if shared(c) && (c.Name == "FetchURL" || c.Name == "Bash") {
					a.approval.Lock()
					e = a.permit(c)
					a.approval.Unlock()
				} else {
					e = a.permit(c)
				}
				if e == nil {
					text, images[i], e = a.run(ctx, c)
				}
			}
			if e != nil {
				text += "\n" + e.Error()
			}
			if warning != "" && !stop {
				text += "\n" + warning
			}
			results[i] = Block{Type: "tool_result", ToolUseID: c.ID, Content: security.Redact(trim(text, 50000)), IsError: e != nil}
		}()
	}
	wg.Wait()
	for i, im := range images {
		a.emit("tool", M{"name": calls[i].Name, "result": results[i]})
		if im != nil {
			results = append(results, Block{Type: "image", Image: im})
		}
	}
	return Message{Role: "user", Content: results}, blocked
}
func (a *Agent) run(ctx context.Context, c Block) (string, *provider.Image, error) {
	x := c.Input
	p := str(x, "path")
	t := a.files
	var e error
	var text string
	switch c.Name {
	case "Read":
		text, e = t.Read(p, num(x, "line_offset"), num(x, "n_lines"))
	case "ReadMediaFile":
		im, err := t.Image(p)
		return "Image attached", im, err
	case "Edit":
		e = t.Change(p, str(x, "old_string"), str(x, "new_string"), "edit", x["replace_all"] == true)
	case "Write":
		if _, ok := x["content"].(string); !ok {
			return "", nil, errors.New("expected string content")
		}
		e = t.Change(p, "", str(x, "content"), str(x, "mode"), false)
	case "Grep", "Glob":
		text, e = t.Search(ctx, p, str(x, "pattern"), str(x, "glob"), c.Name == "Grep", x["ignore_case"] == true)
	case "Bash":
		dir, err := t.Resolve(str(x, "cwd"))
		if err != nil {
			return "", nil, err
		}
		j, err := t.Jobs.Start(dir, str(x, "command"))
		if err != nil {
			return "", nil, err
		}
		sec := num(x, "timeout")
		if x["run_in_background"] == true {
			if sec > 0 {
				time.AfterFunc(time.Duration(min(sec, 86400))*time.Second, j.Stop)
			}
			text = j.ID
		} else {
			if sec <= 0 {
				sec = 60
			}
			text, e = j.Wait(ctx, time.Duration(min(sec, 300))*time.Second)
		}
	case "TaskList":
		text = t.Jobs.List()
	case "TaskOutput", "TaskStop", "WaitFor":
		j := t.Jobs.Get(str(x, "task_id"))
		if j == nil {
			return "", nil, errors.New("unknown task")
		}
		if c.Name == "TaskStop" {
			j.Stop()
		}
		if c.Name == "WaitFor" {
			_, _ = j.Wait(ctx, time.Duration(max(1, min(90, num(x, "timeout"))))*time.Second)
		}
		text = j.Status() + "\n" + j.Output()
	case "TodoList":
		if v, ok := x["todos"]; ok {
			a.Todos = v
		}
		text = js(a.Todos)
	case "FetchURL":
		text, e = t.Fetch(ctx, str(x, "url"))
	case "AskUserQuestion":
		if a.ask == nil {
			return "", nil, errors.New("no interactive operator")
		}
		text, e = a.ask(first(str(x, "question"), js(x["questions"])))
	case "EnterPlanMode":
		a.Plan = true
	case "ExitPlanMode":
		a.Plan = false
	case "CreateGoal":
		a.Goal = M{"objective": str(x, "objective"), "status": "active"}
	case "GetGoal":
		text = js(a.Goal)
	case "UpdateGoal", "SetGoalBudget":
		if a.Goal == nil {
			return "", nil, errors.New("create a goal first")
		}
		if c.Name == "UpdateGoal" {
			v := str(x, "status")
			if !slices.Contains([]string{"active", "blocked", "complete"}, v) {
				return "", nil, errors.New("invalid status")
			}
			a.Goal["status"] = v
		} else {
			unit := str(x, "unit")
			v := num(x, "value")
			if v < 1 || !slices.Contains([]string{"turns", "tokens", "seconds"}, unit) {
				return "", nil, errors.New("invalid budget")
			}
			a.Goal["unit"] = unit
			a.Goal["value"] = float64(v)
			a.Goal["started"] = float64(time.Now().Unix())
			a.Goal["initial"] = float64(a.Usage.Input + a.Usage.Output)
			a.Goal["turns"] = float64(0)
		}
	case "CronCreate":
		if prompt := strings.TrimSpace(str(x, "prompt")); prompt == "" || strings.HasPrefix(prompt, "/") {
			return "", nil, errors.New("expected a non-command prompt")
		}
		spec := str(x, "cron")
		if _, err := cronMatch(spec, time.Now()); err != nil {
			return "", nil, err
		}
		id := rand.Text()[:8]
		a.Crons = append(a.Crons, Cron{id, spec, str(x, "prompt"), "", x["recurring"] != false})
		text = id
	case "CronList":
		text = js(a.Crons)
	case "CronDelete":
		a.Crons = slices.DeleteFunc(a.Crons, func(k Cron) bool { return k.ID == str(x, "id") })
	case "select_tools":
		var selected []provider.Tool
		names, _ := x["names"].([]any)
		for _, tool := range a.schemas {
			for _, n := range names {
				if n == tool.Name {
					selected = append(selected, tool)
				}
			}
		}
		text = js(selected)
	case "Skill":
		text, e = a.skill(str(x, "skill"), str(x, "args"))
	case "Agent":
		text, e = a.delegate(ctx, str(x, "prompt"))
	case "AgentSwarm":
		items, _ := x["items"].([]any)
		if len(items) == 0 || len(items) > 128 {
			return "", nil, errors.New("expected 1..128 items")
		}
		out := make([]string, len(items))
		pool := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i, v := range items {
			pool <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-pool }()
				item, _ := v.(string)
				template := str(x, "prompt_template")
				if !strings.Contains(template, "{{item}}") {
					template += "\n{{item}}"
				}
				result, err := a.delegate(ctx, strings.ReplaceAll(template, "{{item}}", item))
				if err != nil {
					result = err.Error()
				}
				out[i] = result
			}()
		}
		wg.Wait()
		text = js(out)
	default:
		if peer := a.remote[c.Name]; peer != nil {
			text, e = peer.call(ctx, c.Name, x)
		} else {
			e = errors.New("unavailable tool")
		}
	}
	if text == "" && e == nil {
		text = "OK"
	}
	return text, nil, e
}
func (a *Agent) delegate(ctx context.Context, prompt string) (string, error) {
	child := &Agent{State: State{Model: a.Model}, files: &tools.Tools{Root: a.files.Root}, home: a.home, client: a.client, permission: "deny", child: true, window: a.window, schemas: builtins(true), emit: func(string, any) {}}
	return child.turn(ctx, prompt)
}
func (a *Agent) skill(name, args string) (string, error) {
	if !validID.MatchString(name) {
		return "", errors.New("invalid skill")
	}
	for _, root := range []string{a.files.Root, a.home} {
		for _, d := range []string{".kimi-code", ".agents"} {
			p, e := security.Safe(root, filepath.Join(d, "skills", name, "SKILL.md"), false)
			if e == nil {
				if b, e := os.ReadFile(p); e == nil {
					return strings.ReplaceAll(string(b), "$ARGUMENTS", args), nil
				}
			}
		}
	}
	return "", errors.New("skill not found")
}
func cronMatch(spec string, t time.Time) (bool, error) {
	fields := strings.Fields(spec)
	if len(fields) != 5 {
		return false, errors.New("expected five cron fields")
	}
	match := true
	for i, v := range []int{t.Minute(), t.Hour(), t.Day(), int(t.Month()), int(t.Weekday())} {
		ok := false
		lo := []int{0, 0, 1, 1, 0}[i]
		hi := []int{59, 23, 31, 12, 6}[i]
		for _, bit := range strings.Split(fields[i], ",") {
			r, s, has := strings.Cut(bit, "/")
			step := 1
			if has {
				step, _ = strconv.Atoi(s)
				if step < 1 {
					return false, errors.New("invalid cron step")
				}
			}
			from, to := lo, hi
			if r != "*" {
				l, h, both := strings.Cut(r, "-")
				n, e := strconv.Atoi(l)
				if e != nil {
					return false, e
				}
				from = n
				to = n
				if both {
					to, e = strconv.Atoi(h)
					if e != nil {
						return false, e
					}
				}
			}
			if from < lo || to > hi || to < from {
				return false, errors.New("invalid cron range")
			}
			ok = ok || v >= from && v <= to && (v-from)%step == 0
		}
		match = match && ok
	}
	return match, nil
}
func (a *Agent) due(now time.Time) []string {
	stamp := now.Format("200601021504")
	var prompts []string
	a.Crons = slices.DeleteFunc(a.Crons, func(c Cron) bool {
		ok, _ := cronMatch(c.Spec, now)
		if ok && c.Last != stamp {
			prompts = append(prompts, c.Prompt)
			return !c.Recurring
		}
		return false
	})
	for i := range a.Crons {
		a.Crons[i].Last = stamp
	}
	return prompts
}
func (a *Agent) budget() bool {
	g := a.Goal
	if str(g, "status") != "active" {
		return true
	}
	var used int
	switch str(g, "unit") {
	case "tokens":
		used = a.Usage.Input + a.Usage.Output - num(g, "initial")
	case "seconds":
		used = int(time.Now().Unix()) - num(g, "started")
	case "turns":
		used = num(g, "turns")
	default:
		return true
	}
	if used >= num(g, "value") {
		g["status"] = "blocked"
		return false
	}
	if str(g, "unit") == "turns" {
		g["turns"] = float64(used + 1)
	}
	return true
}
