// Command mcp-conformance checks an MCP Streamable-HTTP endpoint.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/shaoyanji/mcp-conformance/conformance"
)

var version = "0.1.0"

const usage = `usage:
  mcp-conformance check --url URL [--token TOKEN] [--token-env VAR]
      [--header 'Name: value'] [--profile generic|fleet|kiro]
      [--timeout 20s] [--tool NAME] [--json] [--bagua] [--html PATH]
  mcp-conformance endpoints
  mcp-conformance version
`

type headerList []string

func (h *headerList) String() string     { return strings.Join(*h, "; ") }
func (h *headerList) Set(v string) error { *h = append(*h, v); return nil }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

// run returns the exit code: 0 ok, 1 required check failed, 2 usage/transport error.
func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "endpoints":
		conformance.WriteEndpoints(stdout)
		return 0
	case "version":
		fmt.Fprintln(stdout, "mcp-conformance "+version)
		return 0
	case "check":
		return runCheck(args[1:], stdout, stderr, getenv)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return 2
	}
}

func runCheck(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		url      = fs.String("url", "", "endpoint URL")
		token    = fs.String("token", "", "auth token")
		tokenEnv = fs.String("token-env", "", "env var holding the token")
		profile  = fs.String("profile", "generic", "generic|fleet|kiro")
		timeout  = fs.Duration("timeout", 20*time.Second, "per-request timeout")
		tool     = fs.String("tool", "", "read-only tool to call")
		asJSON   = fs.Bool("json", false, "JSON output")
		bagua    = fs.Bool("bagua", false, "print the canonical bagua object (text mode)")
		htmlPath = fs.String("html", "", "write HTML report to PATH")
		headers  headerList
	)
	fs.Var(&headers, "header", "extra header 'Name: value' (repeatable)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *url == "" {
		fmt.Fprintf(stderr, "--url is required\n%s", usage)
		return 2
	}
	if !conformance.ValidProfile(*profile) {
		fmt.Fprintf(stderr, "unknown profile %q (want generic|fleet|kiro)\n", *profile)
		return 2
	}
	tok := *token
	if tok == "" && *tokenEnv != "" {
		tok = getenv(*tokenEnv)
		if tok == "" {
			fmt.Fprintf(stderr, "environment variable %s is empty or unset\n", *tokenEnv)
			return 2
		}
	}
	rep, err := conformance.Run(context.Background(), conformance.Config{
		URL: *url, Token: tok, Headers: headers, Profile: *profile, Timeout: *timeout, Tool: *tool,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *htmlPath != "" {
		f, err := os.Create(*htmlPath)
		if err == nil {
			err = conformance.WriteHTML(f, rep)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "html report:", err)
			return 2
		}
	}
	if *asJSON {
		if err := conformance.WriteJSON(stdout, rep); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	} else {
		conformance.WriteText(stdout, rep)
		if *bagua {
			b, _ := json.Marshal(rep.Bagua)
			fmt.Fprintln(stdout, string(b))
		}
	}
	switch {
	case rep.HasTransportError():
		return 2
	case !rep.OK:
		return 1
	}
	return 0
}
