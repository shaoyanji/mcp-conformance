package conformance

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
	"text/tabwriter"
)

// Endpoint is one row of the known fleet endpoint table.
type Endpoint struct {
	Service, URL, Health, Auth, Tools string
}

// Endpoints mirrors docs/ENDPOINTS.md.
var Endpoints = []Endpoint{
	{"fleet-mcp", "https://fleet.bountystash.com/", "GET /healthz or GET /", "Bearer, X-Fleet-Token, ?token=; tailnet bypass on :8470", "fleet_*, nixconfig_*, sandbox_*, agent_turns_*, appflow_*, mail_*"},
	{"kiro-mcp", "https://mcp-kiro.bountystash.com/", "GET /healthz", "Bearer, X-Kiro-Token, ?token=", "kiro_run, kiro_resume, kiro_status, kiro_result, kiro_cancel, kiro_list"},
	{"resume-mcp", "tailnet-only per nixconfig", "/healthz", "bearer", "resume tools"},
	{"manifest hub", "https://mcp.bountystash.com/", "GET /", "none", "server directory (servers[])"},
}

// WriteEndpoints prints the endpoint table.
func WriteEndpoints(w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SERVICE\tURL\tHEALTH\tAUTH\tTOOLS")
	for _, e := range Endpoints {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", e.Service, e.URL, e.Health, e.Auth, e.Tools)
	}
	tw.Flush()
}

// WriteText prints the human table.
func WriteText(w io.Writer, r Report) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tEVIDENCE")
	for _, c := range r.Checks {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Name, strings.ToUpper(string(c.Status)), oneLine(c.Evidence))
	}
	tw.Flush()
	fmt.Fprintf(w, "\npass=%d fail=%d skip=%d ok=%v\n%s\n", r.Summary.Pass, r.Summary.Fail, r.Summary.Skip, r.OK, r.Bagua.Tag())
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// WriteJSON prints the report as indented JSON.
func WriteJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

var htmlTmpl = template.Must(template.New("r").Funcs(template.FuncMap{
	"glyph": func(name string) string { t, _ := LookupTrigram(name); return t.Glyph },
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>mcp-conformance report</title>
<style>
body{font:15px/1.5 ui-monospace,Menlo,monospace;background:#0d1117;color:#e6edf3;margin:2rem auto;max-width:960px;padding:0 1rem}
table{border-collapse:collapse;width:100%}th,td{border:1px solid #30363d;padding:.4rem .6rem;text-align:left}th{background:#161b22}
.pass{color:#3fb950}.fail{color:#f85149}.skip{color:#d29922}
.badge{display:inline-block;border:1px solid #58a6ff;border-radius:6px;padding:.1rem .5rem;color:#58a6ff}
.dim{color:#8b949e}
</style></head><body>
<h1>mcp-conformance</h1>
<p class="dim">{{.URL}}</p>
<p><span class="badge">{{glyph .Bagua.Trigram}} {{.Bagua.Trigram}} · {{.Bagua.Meaning}} · {{.Bagua.Act}}</span>
<code>{{.Tag}}</code> byte={{.Bagua.Byte}}</p>
<p>pass={{.Summary.Pass}} fail={{.Summary.Fail}} skip={{.Summary.Skip}} ok={{.OK}}</p>
<table><tr><th>Name</th><th>Status</th><th>Evidence</th></tr>
{{range .Checks}}<tr><td>{{.Name}}</td><td class="{{.Status}}">{{.Status}}</td><td>{{.Evidence}}</td></tr>
{{end}}</table></body></html>
`))

// WriteHTML renders a self-contained report page.
func WriteHTML(w io.Writer, r Report) error {
	return htmlTmpl.Execute(w, struct {
		Report
		Tag string
	}{r, r.Bagua.Tag()})
}
