package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slim-kimi/internal/security"
	"strings"
)

func (a *Agent) acp(ctx context.Context, r io.Reader) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, 8<<20)
	send := func(m M) error { m["jsonrpc"] = "2.0"; return json.NewEncoder(os.Stdout).Encode(m) }
	for scan.Scan() {
		var q struct {
			ID     json.RawMessage
			Method string
			Params M
		}
		if json.Unmarshal(scan.Bytes(), &q) != nil {
			if e := send(M{"id": nil, "error": M{"code": -32700, "message": "invalid JSON"}}); e != nil {
				return e
			}
			continue
		}
		if q.ID == nil {
			continue
		}
		res := M{"id": q.ID}
		var err error
		switch q.Method {
		case "initialize":
			res["result"] = M{"protocolVersion": 1, "agentInfo": M{"name": "slim-kimi", "version": version}, "agentCapabilities": M{"loadSession": true}}
		case "session/new":
			a.id = rand.Text()
			a.State = State{Model: a.Model, Plan: a.Plan}
			a.undo = nil
			err = a.save("new", nil)
			res["result"] = M{"sessionId": a.id}
		case "session/load":
			err = a.open(str(q.Params, "sessionId"), false)
			res["result"] = M{}
		case "session/prompt":
			if str(q.Params, "sessionId") != a.id {
				err = fmt.Errorf("unknown session")
				break
			}
			var b strings.Builder
			parts, _ := q.Params["prompt"].([]any)
			for _, v := range parts {
				m, _ := v.(M)
				b.WriteString(str(m, "text"))
			}
			input := strings.TrimSpace(b.String())
			var text string
			if strings.HasPrefix(input, "/") {
				text, err = a.local(input)
			} else {
				text, err = a.turn(ctx, input)
			}
			if err == nil {
				err = send(M{"method": "session/update", "params": M{"sessionId": a.id, "update": M{"sessionUpdate": "agent_message_chunk", "content": M{"type": "text", "text": security.Redact(text)}}}})
			}
			res["result"] = M{"stopReason": "end_turn"}
		default:
			res["error"] = M{"code": -32601, "message": "method not found"}
		}
		if err != nil {
			delete(res, "result")
			res["error"] = M{"code": -32603, "message": security.Redact(err.Error())}
		}
		if e := send(res); e != nil {
			return e
		}
	}
	return scan.Err()
}
