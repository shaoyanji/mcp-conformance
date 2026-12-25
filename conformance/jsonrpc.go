package conformance

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Envelope is a JSON-RPC 2.0 response.
type Envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ParseEnvelope parses a JSON body or the first data event of an SSE body.
func ParseEnvelope(body []byte, contentType string) (Envelope, error) {
	var env Envelope
	if strings.HasPrefix(strings.ToLower(contentType), "text/event-stream") {
		data, err := firstSSEData(body)
		if err != nil {
			return env, err
		}
		body = data
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return env, fmt.Errorf("invalid JSON: %v", err)
	}
	if env.Result == nil && env.Error == nil {
		return env, errors.New("response has neither result nor error")
	}
	return env, nil
}

func firstSSEData(body []byte) ([]byte, error) {
	sc := bufio.NewScanner(strings.NewReader(string(body)))
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "data:"); ok {
			return []byte(strings.TrimSpace(rest)), nil
		}
	}
	return nil, errors.New("no data event in SSE body")
}

// ValidateTools checks a tools/list result: non-empty tools array, each with
// name, description and an inputSchema of type object.
func ValidateTools(result json.RawMessage) (int, error) {
	var r struct {
		Tools []map[string]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(result, &r); err != nil {
		return 0, fmt.Errorf("result is not an object: %v", err)
	}
	if len(r.Tools) == 0 {
		return 0, errors.New("tools array missing or empty")
	}
	for i, t := range r.Tools {
		var name string
		_ = json.Unmarshal(t["name"], &name)
		if name == "" {
			return 0, fmt.Errorf("tool[%d]: missing name", i)
		}
		var desc string
		_ = json.Unmarshal(t["description"], &desc)
		if desc == "" {
			return 0, fmt.Errorf("tool %q: missing description", name)
		}
		var schema struct {
			Type string `json:"type"`
		}
		if raw, ok := t["inputSchema"]; !ok || json.Unmarshal(raw, &schema) != nil || schema.Type != "object" {
			return 0, fmt.Errorf("tool %q: inputSchema must be an object with type \"object\"", name)
		}
	}
	return len(r.Tools), nil
}

// ValidateInitialize accepts a result with serverInfo or protocolVersion.
func ValidateInitialize(result json.RawMessage) error {
	var r map[string]json.RawMessage
	if err := json.Unmarshal(result, &r); err != nil {
		return fmt.Errorf("result is not an object: %v", err)
	}
	_, a := r["serverInfo"]
	_, b := r["protocolVersion"]
	if !a && !b {
		return errors.New("result has neither serverInfo nor protocolVersion")
	}
	return nil
}

// CallIsError reports whether a tools/call result carries isError:true.
func CallIsError(result json.RawMessage) bool {
	var r struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(result, &r)
	return r.IsError
}
