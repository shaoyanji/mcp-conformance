// Package conformance runs conformance checks against an MCP Streamable-HTTP
// JSON-RPC 2.0 endpoint.
package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Status of a check.
type Status string

const (
	StatusPass Status = "pass"
	StatusFail Status = "fail"
	StatusSkip Status = "skip"
)

// Profiles.
const (
	ProfileGeneric = "generic"
	ProfileFleet   = "fleet"
	ProfileKiro    = "kiro"
)

// Check is one conformance result.
type Check struct {
	Name     string `json:"name"`
	Status   Status `json:"status"`
	Evidence string `json:"evidence"`
	// Optional marks checks that are skipped by default (not a blocked check).
	Optional bool `json:"-"`
	// Transport marks failures caused by network errors rather than the protocol.
	Transport bool `json:"-"`
}

// Summary counts statuses.
type Summary struct {
	Pass int `json:"pass"`
	Fail int `json:"fail"`
	Skip int `json:"skip"`
}

// Report is the full result.
type Report struct {
	URL     string  `json:"url"`
	Checks  []Check `json:"checks"`
	Bagua   Bagua   `json:"bagua"`
	Summary Summary `json:"summary"`
	OK      bool    `json:"ok"`
}

// Config configures a run.
type Config struct {
	URL     string
	Token   string
	Headers []string // "Name: value"
	Profile string
	Timeout time.Duration
	Tool    string
	Client  *http.Client // optional
}

// ValidProfile reports whether p is a known profile.
func ValidProfile(p string) bool {
	return p == ProfileGeneric || p == ProfileFleet || p == ProfileKiro
}

// TokenHeader returns the profile-specific token header name.
func TokenHeader(profile string) string {
	if profile == ProfileFleet {
		return "X-Fleet-Token"
	}
	return "X-Kiro-Token"
}

// ParseHeader splits "Name: value".
func ParseHeader(s string) (string, string, error) {
	name, value, ok := strings.Cut(s, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" || strings.ContainsAny(name, " \t\r\n") {
		return "", "", fmt.Errorf("invalid header %q, want 'Name: value'", s)
	}
	return name, strings.TrimSpace(value), nil
}

// IsTailnetURL reports whether the URL looks like a tailnet-bypass endpoint:
// port 8470, a *.ts.net host, or a 100.64.0.0/10 address.
func IsTailnetURL(u *url.URL) bool {
	if u.Port() == "8470" {
		return true
	}
	h := strings.ToLower(u.Hostname())
	if strings.HasSuffix(h, ".ts.net") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
		return cgnat.Contains(ip)
	}
	return false
}

// Redact removes the secret from s.
func Redact(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "***")
}

type resp struct {
	Status int
	Header http.Header
	Body   []byte
	Err    error
}

type runner struct {
	cfg     Config
	client  *http.Client
	base    *url.URL // origin
	rpcURL  string
	extra   [][2]string
	checks  []Check
	healthP string
}

// Run executes all checks. It returns an error only for invalid configuration.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if cfg.Profile == "" {
		cfg.Profile = ProfileGeneric
	}
	if !ValidProfile(cfg.Profile) {
		return Report{}, fmt.Errorf("unknown profile %q", cfg.Profile)
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Report{}, fmt.Errorf("invalid --url %q: want http(s)://host[:port]/", cfg.URL)
	}
	r := &runner{cfg: cfg, client: cfg.Client}
	if r.client == nil {
		to := cfg.Timeout
		if to <= 0 {
			to = 20 * time.Second
		}
		r.client = &http.Client{Timeout: to}
	}
	for _, h := range cfg.Headers {
		n, v, err := ParseHeader(h)
		if err != nil {
			return Report{}, err
		}
		r.extra = append(r.extra, [2]string{n, v})
	}
	r.base = &url.URL{Scheme: u.Scheme, Host: u.Host}
	rpc := *u
	rpc.Fragment = ""
	r.rpcURL = rpc.String()
	r.runAll(ctx, u)

	rep := Report{URL: Redact(cfg.URL, cfg.Token), Checks: r.checks}
	for _, c := range r.checks {
		switch c.Status {
		case StatusPass:
			rep.Summary.Pass++
		case StatusFail:
			rep.Summary.Fail++
		default:
			rep.Summary.Skip++
		}
	}
	rep.Bagua = SelectBagua(r.checks)
	rep.OK = rep.Summary.Fail == 0
	return rep, nil
}

// HasTransportError reports whether any check failed on a network error.
func (r Report) HasTransportError() bool {
	for _, c := range r.Checks {
		if c.Transport {
			return true
		}
	}
	return false
}

func (r *runner) add(c Check) {
	c.Evidence = Redact(c.Evidence, r.cfg.Token)
	r.checks = append(r.checks, c)
}

func (r *runner) pass(name, ev string, a ...any) {
	r.add(Check{Name: name, Status: StatusPass, Evidence: fmt.Sprintf(ev, a...)})
}
func (r *runner) fail(name, ev string, a ...any) {
	r.add(Check{Name: name, Status: StatusFail, Evidence: fmt.Sprintf(ev, a...)})
}
func (r *runner) skip(name, ev string, a ...any) {
	r.add(Check{Name: name, Status: StatusSkip, Evidence: fmt.Sprintf(ev, a...)})
}

// failResp records a failure, flagging transport errors.
func (r *runner) failResp(name string, p resp, ev string, a ...any) {
	if p.Err != nil {
		r.add(Check{Name: name, Status: StatusFail, Evidence: "transport error: " + p.Err.Error(), Transport: true})
		return
	}
	r.fail(name, ev, a...)
}

func (r *runner) do(ctx context.Context, method, target string, hdr map[string]string, body []byte) resp {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return resp{Err: err}
	}
	for _, h := range r.extra {
		req.Header.Set(h[0], h[1])
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := r.client.Do(req)
	if err != nil {
		return resp{Err: fmt.Errorf("%s", Redact(err.Error(), r.cfg.Token))}
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return resp{Status: res.StatusCode, Header: res.Header, Body: b, Err: err}
}

func (r *runner) healthURL(query string) string {
	u := *r.base
	u.Path = r.healthP
	u.RawQuery = query
	return u.String()
}

func (r *runner) bearer() map[string]string {
	if r.cfg.Token == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + r.cfg.Token}
}

func (r *runner) rpc(ctx context.Context, body []byte, withAuth bool) resp {
	h := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	if withAuth {
		for k, v := range r.bearer() {
			h[k] = v
		}
	}
	return r.do(ctx, http.MethodPost, r.rpcURL, h, body)
}

func (r *runner) call(ctx context.Context, method string, params any) (Envelope, resp, error) {
	msg := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		msg["params"] = params
	}
	b, _ := json.Marshal(msg)
	p := r.rpc(ctx, b, true)
	if p.Err != nil {
		return Envelope{}, p, p.Err
	}
	if p.Status != 200 {
		return Envelope{}, p, fmt.Errorf("HTTP %d", p.Status)
	}
	env, err := ParseEnvelope(p.Body, p.Header.Get("Content-Type"))
	return env, p, err
}

func (r *runner) runAll(ctx context.Context, u *url.URL) {
	r.healthP = "/healthz"
	hasToken := r.cfg.Token != ""
	tailnet := IsTailnetURL(u)

	// Probe health path (anonymous, so check 1 reuses the response).
	anon := r.do(ctx, http.MethodGet, r.healthURL(""), nil, nil)
	if anon.Err == nil && anon.Status == 404 {
		r.healthP = "/"
		anon = r.do(ctx, http.MethodGet, r.healthURL(""), nil, nil)
	}

	// 1. anonymous 401
	const n1 = "anonymous-401"
	switch {
	case tailnet:
		r.skip(n1, "tailnet-bypass URL; anonymous access is expected")
	case anon.Err != nil:
		r.failResp(n1, anon, "")
	case anon.Status == 401:
		r.pass(n1, "GET %s -> 401", r.healthP)
	case anon.Status == 200 && !hasToken:
		r.skip(n1, "GET %s -> 200 and no token supplied; endpoint appears not to require auth", r.healthP)
	default:
		r.fail(n1, "GET %s -> %d, want 401", r.healthP, anon.Status)
	}

	// 2. authenticated health
	const n2 = "health-json"
	p := r.do(ctx, http.MethodGet, r.healthURL(""), r.bearer(), nil)
	switch {
	case p.Err != nil:
		r.failResp(n2, p, "")
	case p.Status != 200:
		r.fail(n2, "GET %s -> %d, want 200", r.healthP, p.Status)
	default:
		var m map[string]json.RawMessage
		if err := json.Unmarshal(p.Body, &m); err != nil {
			r.fail(n2, "200 but body is not JSON object: %v", err)
		} else if _, ok := m["status"]; !ok {
			r.fail(n2, "200 JSON but no `status` field")
		} else {
			r.pass(n2, "200 JSON with status=%s", string(m["status"]))
		}
	}

	// 3. token forms
	th := TokenHeader(r.cfg.Profile)
	forms := []struct {
		name  string
		hdr   map[string]string
		query string
	}{
		{"token-bearer", map[string]string{"Authorization": "Bearer " + r.cfg.Token}, ""},
		{"token-" + strings.ToLower(th), map[string]string{th: r.cfg.Token}, ""},
		{"token-query", nil, "token=" + url.QueryEscape(r.cfg.Token)},
	}
	for _, f := range forms {
		if !hasToken {
			r.skip(f.name, "no token supplied")
			continue
		}
		q := r.do(ctx, http.MethodGet, r.healthURL(f.query), f.hdr, nil)
		switch {
		case q.Err != nil:
			r.failResp(f.name, q, "")
		case q.Status == 200:
			r.pass(f.name, "accepted -> 200")
		default:
			r.fail(f.name, "GET %s -> %d, want 200", r.healthP, q.Status)
		}
	}
	const n3 = "wrong-token-401"
	switch {
	case !hasToken:
		r.skip(n3, "no token supplied")
	case tailnet:
		r.skip(n3, "tailnet-bypass URL; auth not enforced")
	default:
		q := r.do(ctx, http.MethodGet, r.healthURL(""), map[string]string{"Authorization": "Bearer wrong-" + r.cfg.Token}, nil)
		switch {
		case q.Err != nil:
			r.failResp(n3, q, "")
		case q.Status == 401:
			r.pass(n3, "wrong token -> 401")
		default:
			r.fail(n3, "wrong token -> %d, want 401", q.Status)
		}
	}

	// 4. JSON-RPC
	env, p, err := r.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "mcp-conformance", "version": "0"},
	})
	switch {
	case err != nil:
		r.failResp("initialize", p, "initialize: %v", err)
	case env.Error != nil:
		r.fail("initialize", "JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	default:
		if err := ValidateInitialize(env.Result); err != nil {
			r.fail("initialize", "%v", err)
		} else {
			r.pass("initialize", "result with server/protocol info")
		}
	}

	env, p, err = r.call(ctx, "ping", nil)
	switch {
	case err != nil:
		r.failResp("ping", p, "ping: %v", err)
	case env.Error != nil:
		r.fail("ping", "JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	default:
		r.pass("ping", "result returned")
	}

	env, p, err = r.call(ctx, "tools/list", nil)
	switch {
	case err != nil:
		r.failResp("tools-list", p, "tools/list: %v", err)
	case env.Error != nil:
		r.fail("tools-list", "JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	default:
		if n, err := ValidateTools(env.Result); err != nil {
			r.fail("tools-list", "%v", err)
		} else {
			r.pass("tools-list", "%d tools, all with name, description, object inputSchema", n)
		}
	}

	// 5. errors
	env, p, err = r.call(ctx, "mcp-conformance/unknown-method", nil)
	switch {
	case p.Err != nil:
		r.failResp("unknown-method", p, "")
	case err != nil && p.Status != 200:
		r.fail("unknown-method", "HTTP %d, want JSON-RPC error -32601", p.Status)
	case err != nil:
		r.fail("unknown-method", "%v", err)
	case env.Error != nil && env.Error.Code == -32601:
		r.pass("unknown-method", "error -32601")
	case env.Error != nil:
		r.fail("unknown-method", "error code %d, want -32601", env.Error.Code)
	default:
		r.fail("unknown-method", "got a result, want error -32601")
	}

	mp := r.rpc(ctx, []byte(`{"jsonrpc":"2.0","id":1,"method":`), true)
	switch {
	case mp.Err != nil:
		r.failResp("malformed-json", mp, "")
	case mp.Status == 400:
		r.pass("malformed-json", "HTTP 400")
	default:
		e, perr := ParseEnvelope(mp.Body, mp.Header.Get("Content-Type"))
		if perr == nil && e.Error != nil && e.Error.Code == -32700 {
			r.pass("malformed-json", "HTTP %d with JSON-RPC parse error -32700", mp.Status)
		} else {
			r.fail("malformed-json", "HTTP %d, want 400 or error -32700", mp.Status)
		}
	}

	// 6. optional tools/call
	const n6 = "tools-call"
	if r.cfg.Tool == "" {
		r.add(Check{Name: n6, Status: StatusSkip, Evidence: "not requested (use --tool)", Optional: true})
		return
	}
	env, p, err = r.call(ctx, "tools/call", map[string]any{"name": r.cfg.Tool, "arguments": map[string]any{}})
	switch {
	case err != nil:
		r.failResp(n6, p, "tools/call %s: %v", r.cfg.Tool, err)
	case env.Error != nil:
		r.fail(n6, "JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	case CallIsError(env.Result):
		r.fail(n6, "tool %s returned isError:true", r.cfg.Tool)
	default:
		r.pass(n6, "tool %s returned without isError", r.cfg.Tool)
	}
}
