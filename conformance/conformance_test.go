package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const secret = "s3cret-token"

type fake struct {
	noAuth    bool // do not enforce auth
	badTools  bool
	noStatus  bool
	wrongErr  bool // unknown method returns -32000
	toolError bool
	sse       bool
	acceptQ   bool
	acceptHdr string // header accepted besides Bearer
}

func (f fake) handler() http.Handler {
	authed := func(r *http.Request) bool {
		if f.noAuth {
			return true
		}
		if r.Header.Get("Authorization") == "Bearer "+secret {
			return true
		}
		if f.acceptHdr != "" && r.Header.Get(f.acceptHdr) == secret {
			return true
		}
		return f.acceptQ && r.URL.Query().Get("token") == secret
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			http.Error(w, "unauthorized", 401)
			return
		}
		if r.Method == http.MethodGet {
			if r.URL.Path != "/healthz" {
				http.NotFound(w, r)
				return
			}
			if f.noStatus {
				w.Write([]byte(`{"ok":true}`))
				return
			}
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			out["result"] = map[string]any{"serverInfo": map[string]any{"name": "x"}}
		case "ping":
			out["result"] = map[string]any{}
		case "tools/list":
			tool := map[string]any{"name": "t", "description": "d", "inputSchema": map[string]any{"type": "object"}}
			if f.badTools {
				delete(tool, "inputSchema")
			}
			out["result"] = map[string]any{"tools": []any{tool}}
		case "tools/call":
			out["result"] = map[string]any{"isError": f.toolError}
		default:
			code := -32601
			if f.wrongErr {
				code = -32000
			}
			out["error"] = map[string]any{"code": code, "message": "nope"}
		}
		b, _ := json.Marshal(out)
		if f.sse {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte("event: message\ndata: " + string(b) + "\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
}

func run(t *testing.T, f fake, cfg Config) Report {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	cfg.URL = srv.URL + "/"
	cfg.Timeout = 5 * time.Second
	rep, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func status(r Report, name string) Status {
	for _, c := range r.Checks {
		if c.Name == name {
			return c.Status
		}
	}
	return "missing"
}

func TestRunPassing(t *testing.T) {
	rep := run(t, fake{acceptHdr: "X-Kiro-Token", acceptQ: true}, Config{Token: secret})
	if !rep.OK || rep.Summary.Fail != 0 {
		t.Fatalf("expected ok: %+v", rep.Checks)
	}
	if rep.Bagua.Trigram != "li" || rep.Bagua.Tag() != "[bagua:li:101:5:evidenced-policy:ground]" {
		t.Fatalf("bagua = %+v", rep.Bagua)
	}
	for _, n := range []string{"anonymous-401", "health-json", "token-bearer", "token-x-kiro-token", "token-query", "wrong-token-401", "initialize", "ping", "tools-list", "unknown-method", "malformed-json"} {
		if status(rep, n) != StatusPass {
			t.Errorf("%s = %s", n, status(rep, n))
		}
	}
	if status(rep, "tools-call") != StatusSkip {
		t.Error("tools-call should be skipped by default")
	}
}

func TestTokenForms(t *testing.T) {
	tests := []struct {
		name    string
		profile string
		f       fake
		check   string
		want    Status
	}{
		{"kiro header ok", "kiro", fake{acceptHdr: "X-Kiro-Token"}, "token-x-kiro-token", StatusPass},
		{"kiro header rejected", "kiro", fake{}, "token-x-kiro-token", StatusFail},
		{"fleet header ok", "fleet", fake{acceptHdr: "X-Fleet-Token"}, "token-x-fleet-token", StatusPass},
		{"fleet profile does not use kiro header", "fleet", fake{acceptHdr: "X-Kiro-Token"}, "token-x-fleet-token", StatusFail},
		{"query ok", "generic", fake{acceptQ: true}, "token-query", StatusPass},
		{"query rejected", "generic", fake{}, "token-query", StatusFail},
		{"bearer ok", "generic", fake{}, "token-bearer", StatusPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := run(t, tc.f, Config{Token: secret, Profile: tc.profile})
			if got := status(rep, tc.check); got != tc.want {
				t.Fatalf("%s = %s, want %s", tc.check, got, tc.want)
			}
		})
	}
}

func TestAuthChecks(t *testing.T) {
	tests := []struct {
		name  string
		f     fake
		cfg   Config
		check string
		want  Status
	}{
		{"anon 401 passes", fake{}, Config{Token: secret}, "anonymous-401", StatusPass},
		{"anon 200 with token fails", fake{noAuth: true}, Config{Token: secret}, "anonymous-401", StatusFail},
		{"anon 200 without token skips", fake{noAuth: true}, Config{}, "anonymous-401", StatusSkip},
		{"wrong token not rejected", fake{noAuth: true}, Config{Token: secret}, "wrong-token-401", StatusFail},
		{"no token skips forms", fake{noAuth: true}, Config{}, "token-bearer", StatusSkip},
		{"missing status field", fake{noStatus: true}, Config{Token: secret}, "health-json", StatusFail},
		{"bad token fails health", fake{}, Config{Token: "nope"}, "health-json", StatusFail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := run(t, tc.f, tc.cfg)
			if got := status(rep, tc.check); got != tc.want {
				t.Fatalf("%s = %s, want %s (%+v)", tc.check, got, tc.want, rep.Checks)
			}
		})
	}
}

func TestRPCChecks(t *testing.T) {
	tests := []struct {
		name  string
		f     fake
		cfg   Config
		check string
		want  Status
	}{
		{"bad tool shape", fake{badTools: true}, Config{Token: secret}, "tools-list", StatusFail},
		{"wrong error code", fake{wrongErr: true}, Config{Token: secret}, "unknown-method", StatusFail},
		{"sse transport", fake{sse: true}, Config{Token: secret}, "tools-list", StatusPass},
		{"tool call ok", fake{}, Config{Token: secret, Tool: "t"}, "tools-call", StatusPass},
		{"tool call isError", fake{toolError: true}, Config{Token: secret, Tool: "t"}, "tools-call", StatusFail},
		{"malformed json 400", fake{}, Config{Token: secret}, "malformed-json", StatusPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := run(t, tc.f, tc.cfg)
			if got := status(rep, tc.check); got != tc.want {
				t.Fatalf("%s = %s, want %s", tc.check, got, tc.want)
			}
		})
	}
}

func TestBaguaFromRun(t *testing.T) {
	if rep := run(t, fake{badTools: true}, Config{Token: secret}); rep.Bagua.Trigram != "xun" || rep.OK {
		t.Fatalf("fail should be xun: %+v", rep.Bagua)
	}
	rep := run(t, fake{noAuth: true}, Config{})
	if rep.Bagua.Trigram != "kan" || !rep.OK {
		t.Fatalf("blocked should be kan and ok: %+v %+v", rep.Bagua, rep.Checks)
	}
}

func TestTransportError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	u := srv.URL
	srv.Close()
	rep, err := Run(context.Background(), Config{URL: u, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasTransportError() || rep.OK {
		t.Fatalf("expected transport error: %+v", rep.Checks)
	}
}

func TestHeadersSent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Custom")
		w.WriteHeader(401)
	}))
	defer srv.Close()
	if _, err := Run(context.Background(), Config{URL: srv.URL, Headers: []string{"X-Custom: abc"}}); err != nil {
		t.Fatal(err)
	}
	if got != "abc" {
		t.Fatalf("header = %q", got)
	}
}

func TestRunConfigErrors(t *testing.T) {
	for _, c := range []Config{{URL: "nope"}, {URL: "ftp://x"}, {URL: "http://x", Profile: "bad"}, {URL: "http://x", Headers: []string{"bad"}}} {
		if _, err := Run(context.Background(), c); err == nil {
			t.Errorf("expected error for %+v", c)
		}
	}
}

func TestTokenNeverInReport(t *testing.T) {
	rep := run(t, fake{}, Config{Token: secret})
	var buf bytes.Buffer
	WriteJSON(&buf, rep)
	WriteText(&buf, rep)
	WriteHTML(&buf, rep)
	if strings.Contains(buf.String(), secret) {
		t.Fatal("token leaked")
	}
}

func TestSelectBagua(t *testing.T) {
	p := Check{Status: StatusPass}
	f := Check{Status: StatusFail}
	s := Check{Status: StatusSkip}
	so := Check{Status: StatusSkip, Optional: true}
	tests := []struct {
		name   string
		checks []Check
		want   string
		byte   int
	}{
		{"all pass", []Check{p, p}, "li", 197},
		{"optional skip", []Check{p, so}, "li", 197},
		{"blocked skip", []Check{p, s}, "kan", 2},
		{"fail", []Check{p, f}, "xun", 3},
		{"fail beats skip", []Check{s, f}, "xun", 3},
		{"empty", nil, "li", 197},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := SelectBagua(tc.checks)
			if b.Trigram != tc.want || b.Byte != tc.byte {
				t.Fatalf("got %s/%d", b.Trigram, b.Byte)
			}
		})
	}
}

func TestBaguaTags(t *testing.T) {
	tests := map[string]string{
		"li":   "[bagua:li:101:5:evidenced-policy:ground]",
		"kan":  "[bagua:kan:010:2:ontology-only:uncertainty]",
		"xun":  "[bagua:xun:011:3:typed-claim:tension]",
		"kun":  "[bagua:kun:000:0:ungrounded-prose:eof]",
		"qian": "[bagua:qian:111:7:full-triad-oracle:synthesize]",
	}
	for n, want := range tests {
		tr, ok := LookupTrigram(n)
		if !ok || tr.Tag() != want || NewBagua(n, 0, false, false).Tag() != want {
			t.Errorf("%s: %q", n, tr.Tag())
		}
	}
	if _, ok := LookupTrigram("zzz"); ok {
		t.Error("unexpected trigram")
	}
	if len(Trigrams) != 8 {
		t.Error("table size")
	}
}

func TestOracleByte(t *testing.T) {
	tests := []struct {
		code, rank    int
		parity, holds bool
		want          int
	}{
		{5, 0, false, false, 5},
		{5, 0, true, true, 197},
		{7, 2, true, false, 87},
		{0, 0, false, true, 128},
	}
	for _, tc := range tests {
		if got := OracleByte(tc.code, tc.rank, tc.parity, tc.holds); got != tc.want {
			t.Errorf("%+v = %d", tc, got)
		}
	}
}

func TestBaguaJSONShape(t *testing.T) {
	b, _ := json.Marshal(NewBagua("li", 0, true, true))
	want := `{"v":1,"trigram":"li","bits":"101","code":5,"meaning":"evidenced-policy","act":"ground","evidence_tier":"eval","evidence_rank":0,"pareto_parity":true,"holds":true,"byte":197}`
	if string(b) != want {
		t.Fatalf("%s", b)
	}
}

func TestValidateTools(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"valid", `{"tools":[{"name":"a","description":"d","inputSchema":{"type":"object"}}]}`, true},
		{"empty", `{"tools":[]}`, false},
		{"missing tools", `{}`, false},
		{"no name", `{"tools":[{"description":"d","inputSchema":{"type":"object"}}]}`, false},
		{"no description", `{"tools":[{"name":"a","inputSchema":{"type":"object"}}]}`, false},
		{"no schema", `{"tools":[{"name":"a","description":"d"}]}`, false},
		{"schema wrong type", `{"tools":[{"name":"a","description":"d","inputSchema":{"type":"string"}}]}`, false},
		{"schema not object", `{"tools":[{"name":"a","description":"d","inputSchema":"x"}]}`, false},
		{"not object", `[1]`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateTools(json.RawMessage(tc.in))
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestValidateInitializeAndCallIsError(t *testing.T) {
	if ValidateInitialize(json.RawMessage(`{"serverInfo":{}}`)) != nil || ValidateInitialize(json.RawMessage(`{"protocolVersion":"x"}`)) != nil {
		t.Error("should accept")
	}
	if ValidateInitialize(json.RawMessage(`{}`)) == nil || ValidateInitialize(json.RawMessage(`3`)) == nil {
		t.Error("should reject")
	}
	if !CallIsError(json.RawMessage(`{"isError":true}`)) || CallIsError(json.RawMessage(`{"isError":false}`)) || CallIsError(json.RawMessage(`{}`)) {
		t.Error("CallIsError")
	}
}

func TestParseEnvelope(t *testing.T) {
	tests := []struct {
		name, body, ct string
		ok             bool
	}{
		{"json result", `{"jsonrpc":"2.0","id":1,"result":{}}`, "application/json", true},
		{"json error", `{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"x"}}`, "application/json", true},
		{"sse", "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n\n", "text/event-stream; charset=utf-8", true},
		{"sse no data", "event: x\n\n", "text/event-stream", false},
		{"garbage", `<html>`, "text/html", false},
		{"neither", `{"jsonrpc":"2.0","id":1}`, "application/json", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseEnvelope([]byte(tc.body), tc.ct)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestParseHeader(t *testing.T) {
	n, v, err := ParseHeader("X-A:  b: c ")
	if err != nil || n != "X-A" || v != "b: c" {
		t.Fatalf("%q %q %v", n, v, err)
	}
	for _, bad := range []string{"", "nocolon", ": v", "a b: c"} {
		if _, _, err := ParseHeader(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestIsTailnetURL(t *testing.T) {
	tests := map[string]bool{
		"https://fleet.example.com:8470/": true,
		"http://host.tail1234.ts.net/":    true,
		"http://100.100.1.1/":             true,
		"http://100.128.0.1/":             false,
		"https://example.com/":            false,
		"http://127.0.0.1:8080/":          false,
	}
	for s, want := range tests {
		u, _ := url.Parse(s)
		if got := IsTailnetURL(u); got != want {
			t.Errorf("%s = %v", s, got)
		}
	}
}

func TestRedact(t *testing.T) {
	if Redact("a-"+secret, secret) != "a-***" || Redact("x", "") != "x" {
		t.Error("Redact")
	}
}

func TestTokenHeaderAndProfile(t *testing.T) {
	if TokenHeader("fleet") != "X-Fleet-Token" || TokenHeader("kiro") != "X-Kiro-Token" || TokenHeader("generic") != "X-Kiro-Token" {
		t.Error("TokenHeader")
	}
	if !ValidProfile("fleet") || ValidProfile("x") {
		t.Error("ValidProfile")
	}
}

func TestReportWriters(t *testing.T) {
	rep := run(t, fake{acceptHdr: "X-Kiro-Token", acceptQ: true}, Config{Token: secret})
	var b bytes.Buffer
	WriteText(&b, rep)
	for _, w := range []string{"NAME", "STATUS", "EVIDENCE", "[bagua:li:101:5:evidenced-policy:ground]"} {
		if !strings.Contains(b.String(), w) {
			t.Errorf("text missing %q", w)
		}
	}
	b.Reset()
	WriteJSON(&b, rep)
	var back map[string]any
	if err := json.Unmarshal(b.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"url", "checks", "bagua", "summary", "ok"} {
		if _, ok := back[k]; !ok {
			t.Errorf("json missing %q", k)
		}
	}
	b.Reset()
	if err := WriteHTML(&b, rep); err != nil {
		t.Fatal(err)
	}
	h := b.String()
	if !strings.Contains(h, "<style>") || !strings.Contains(h, "☲") || strings.Contains(h, "<script") {
		t.Error("html content")
	}
	b.Reset()
	WriteEndpoints(&b)
	if !strings.Contains(b.String(), "kiro-mcp") {
		t.Error("endpoints")
	}
}
