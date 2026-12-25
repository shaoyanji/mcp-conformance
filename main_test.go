package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func okServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" && r.Header.Get("X-Kiro-Token") != "tok" && r.URL.Query().Get("token") != "tok" {
			w.WriteHeader(401)
			return
		}
		if r.Method == "GET" {
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		var req struct {
			ID     json.RawMessage
			Method string
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		res := `{}`
		switch req.Method {
		case "initialize":
			res = `{"serverInfo":{}}`
		case "tools/list":
			res = `{"tools":[{"name":"a","description":"d","inputSchema":{"type":"object"}}]}`
		case "ping":
		default:
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"x"}}`))
			return
		}
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":` + res + `}`))
	}))
}

func exec(args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := run(args, &o, &e, func(k string) string {
		if k == "MY_TOK" {
			return "tok"
		}
		return ""
	})
	return code, o.String(), e.String()
}

func TestVersion(t *testing.T) {
	if version == "" {
		t.Fatal("empty version")
	}
	if c, o, _ := exec("version"); c != 0 || !strings.Contains(o, version) {
		t.Fatal(o)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := [][]string{
		{},
		{"bogus"},
		{"check"},
		{"check", "--url", "http://x", "--profile", "nope"},
		{"check", "--url", "http://x", "--token-env", "UNSET_VAR"},
		{"check", "--url", "not-a-url"},
		{"check", "--nope"},
	}
	for _, a := range tests {
		if c, _, _ := exec(a...); c != 2 {
			t.Errorf("%v exit %d, want 2", a, c)
		}
	}
}

func TestEndpoints(t *testing.T) {
	c, o, _ := exec("endpoints")
	if c != 0 || !strings.Contains(o, "fleet-mcp") {
		t.Fatal(o)
	}
}

func TestCheckExitCodes(t *testing.T) {
	srv := okServer()
	defer srv.Close()
	dir := t.TempDir()
	html := filepath.Join(dir, "r.html")

	c, o, _ := exec("check", "--url", srv.URL, "--token-env", "MY_TOK", "--html", html, "--bagua")
	if c != 0 {
		t.Fatalf("exit %d\n%s", c, o)
	}
	if !strings.Contains(o, "NAME") || !strings.Contains(o, `"trigram":"li"`) {
		t.Error(o)
	}
	if b, err := os.ReadFile(html); err != nil || !strings.Contains(string(b), "<table>") {
		t.Errorf("html: %v", err)
	}

	c, o, _ = exec("check", "--url", srv.URL, "--token", "tok", "--json")
	var rep struct {
		OK    bool
		Bagua map[string]any
	}
	if c != 0 || json.Unmarshal([]byte(o), &rep) != nil || !rep.OK || rep.Bagua["trigram"] != "li" {
		t.Fatalf("json exit %d: %s", c, o)
	}

	if c, _, _ = exec("check", "--url", srv.URL, "--token", "wrong"); c != 1 {
		t.Errorf("wrong token exit %d, want 1", c)
	}

	dead := httptest.NewServer(http.NotFoundHandler())
	u := dead.URL
	dead.Close()
	if c, _, _ = exec("check", "--url", u, "--timeout", "1s"); c != 2 {
		t.Errorf("transport exit %d, want 2", c)
	}
}
