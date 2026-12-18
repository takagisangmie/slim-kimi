package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"slices"
	"slim-kimi/internal/provider"
	"slim-kimi/internal/security"
	"slim-kimi/internal/tools"
	"strings"
	"time"
)

const protocol = "2025-03-26"

type server struct {
	URL, Command string
	Args         []string
	Headers      map[string]string
}
type peer struct {
	name, dir, session string
	cfg                server
	proc               *tools.PipeProcess
	lines              *bufio.Scanner
	seq                int
	names              map[string]string
}

func (p *peer) close() {
	if p.proc != nil {
		p.proc.Close()
		p.proc = nil
	}
	p.session = ""
}
func (p *peer) http(ctx context.Context, data []byte, init, notification bool) (io.ReadCloser, string, error) {
	req, e := http.NewRequestWithContext(ctx, "POST", p.cfg.URL, bytes.NewReader(data))
	if e != nil {
		return nil, "", e
	}
	for k, v := range p.cfg.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if !init {
		req.Header.Set("Mcp-Session-Id", p.session)
		req.Header.Set("MCP-Protocol-Version", protocol)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return nil, "", e
	}
	fail := func(reason string) (io.ReadCloser, string, error) {
		res.Body.Close()
		return nil, "", errors.New(reason)
	}
	if res.StatusCode == 404 && !init {
		return fail("expired MCP session")
	}
	if notification {
		if res.StatusCode != 202 {
			return fail("expected notification HTTP 202")
		}
	} else if res.StatusCode != 200 {
		return fail("MCP " + res.Status)
	}
	id := res.Header.Get("Mcp-Session-Id")
	if init {
		if id == "" || strings.IndexFunc(id, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			return fail("invalid Mcp-Session-Id")
		}
		p.session = id
	} else if id != "" && id != p.session {
		return fail("changed Mcp-Session-Id")
	}
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	return res.Body, typ, nil
}
func (p *peer) rpc(ctx context.Context, method string, params M) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	note := strings.HasPrefix(method, "notifications/")
	msg := M{"jsonrpc": "2.0", "method": method, "params": params}
	p.seq++
	if !note {
		msg["id"] = p.seq
	}
	data, e := json.Marshal(msg)
	if e != nil {
		return nil, e
	}
	var single []byte
	var scan *bufio.Scanner
	var sse bool
	if p.cfg.URL != "" {
		body, typ, e := p.http(ctx, data, method == "initialize", note)
		if e != nil {
			return nil, e
		}
		defer body.Close()
		if note {
			return nil, nil
		}
		switch typ {
		case "application/json":
			single, e = io.ReadAll(io.LimitReader(body, 4<<20))
			if e != nil {
				return nil, e
			}
		case "text/event-stream":
			sse = true
			scan = bufio.NewScanner(body)
			scan.Buffer(nil, 4<<20)
		default:
			return nil, errors.New("expected MCP JSON or SSE")
		}
	} else {
		proc := p.proc
		stop := context.AfterFunc(ctx, proc.Close)
		defer stop()
		if _, e := proc.In.Write(append(data, '\n')); e != nil {
			return nil, io.EOF
		}
		if note {
			return nil, nil
		}
		scan = p.lines
	}
	for {
		raw := single
		if scan != nil {
			if !scan.Scan() {
				if scan.Err() != nil {
					return nil, scan.Err()
				}
				return nil, io.EOF
			}
			raw = scan.Bytes()
			if sse {
				if !bytes.HasPrefix(raw, []byte("data:")) {
					continue
				}
				raw = raw[5:]
			}
		}
		var reply struct {
			JSONRPC       string
			ID            *int
			Result, Error json.RawMessage
			Method        string
		}
		if json.Unmarshal(raw, &reply) != nil || reply.JSONRPC != "2.0" {
			return nil, errors.New("invalid MCP envelope")
		}
		if reply.ID == nil && reply.Method != "" && scan != nil {
			continue
		}
		if reply.ID == nil || *reply.ID != p.seq {
			return nil, errors.New("wrong MCP request id")
		}
		if len(reply.Error) > 0 {
			return nil, fmt.Errorf("MCP: %s", reply.Error)
		}
		if len(reply.Result) == 0 {
			return nil, errors.New("missing result")
		}
		return reply.Result, nil
	}
}
func (p *peer) init(ctx context.Context) error {
	p.close()
	if p.cfg.URL == "" {
		proc, e := tools.StartPipe(p.dir, p.cfg.Command, p.cfg.Args, nil)
		if e != nil {
			return e
		}
		p.proc = proc
		p.lines = bufio.NewScanner(proc.Out)
		p.lines.Buffer(nil, 4<<20)
	}
	_, e := p.rpc(ctx, "initialize", M{"protocolVersion": protocol, "capabilities": M{}, "clientInfo": M{"name": "slim-kimi", "version": version}})
	if e != nil {
		return e
	}
	_, e = p.rpc(ctx, "notifications/initialized", M{})
	return e
}
func (p *peer) call(ctx context.Context, name string, args M) (string, error) {
	if p.proc != nil && p.proc.Exited() {
		if e := p.init(ctx); e != nil {
			return "", e
		}
	}
	raw, e := p.rpc(ctx, "tools/call", M{"name": p.names[name], "arguments": args})
	if errors.Is(e, io.EOF) || e != nil && e.Error() == "expired MCP session" {
		if e = p.init(ctx); e != nil {
			return "", e
		}
		raw, e = p.rpc(ctx, "tools/call", M{"name": p.names[name], "arguments": args})
	}
	return string(raw), e
}
func (a *Agent) connect(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var config struct {
		Servers map[string]server `json:"mcpServers"`
	}
	if e = json.Unmarshal(b, &config); e != nil {
		return e
	}
	a.remote = map[string]*peer{}
	for name, cfg := range config.Servers {
		for k, v := range cfg.Headers {
			if security.SecretName(k) {
				security.Register(v, strings.TrimPrefix(v, "Bearer "))
			}
		}
		p := &peer{cfg: cfg, name: name, dir: a.files.Root, names: map[string]string{}}
		a.peers = append(a.peers, p)
		if e = p.init(ctx); e != nil {
			return e
		}
		raw, e := p.rpc(ctx, "tools/list", M{})
		if e != nil {
			return e
		}
		var list struct {
			Tools []struct {
				Name, Description string
				InputSchema       M
			}
		}
		if e = json.Unmarshal(raw, &list); e != nil {
			return e
		}
		for _, t := range list.Tools {
			full := "mcp__" + name + "__" + t.Name
			if a.remote[full] != nil {
				return errors.New("duplicate MCP tool")
			}
			a.remote[full] = p
			p.names[full] = t.Name
			a.schemas = append(a.schemas, provider.Tool{Name: full, Description: t.Description, Schema: t.InputSchema})
		}
	}
	slices.SortFunc(a.schemas, func(x, y provider.Tool) int { return strings.Compare(x.Name, y.Name) })
	return nil
}
func (a *Agent) close() {
	for _, p := range a.peers {
		p.close()
	}
	a.files.Jobs.Close()
}
